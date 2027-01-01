//! The HTTP API described in `services/message-bus/api/message_bus/openapi.yaml`.

use std::collections::BTreeMap;
use std::convert::Infallible;
use std::net::IpAddr;
use std::sync::Arc;
use std::time::{Duration, Instant, SystemTime};

use bytes::Bytes;
use futures_util::{SinkExt, StreamExt};
use http_body_util::{BodyExt, Full, Limited};
use hyper::body::Incoming;
use hyper::header::{self, HeaderValue};
use hyper::{HeaderMap, Method, Request, Response, StatusCode};
use hyper_util::rt::TokioIo;
use serde::de::DeserializeOwned;
use serde_json::{Value, json};
use tokio::time::timeout;
use tokio_tungstenite::WebSocketStream;
use tokio_tungstenite::tungstenite::handshake::derive_accept_key;
use tokio_tungstenite::tungstenite::protocol::{Role, WebSocketConfig};
use tokio_tungstenite::tungstenite::{Message as Frame, Utf8Bytes};

use crate::auth::{Auth, Denied};
use crate::bus::{Broker, Message, TypeBody, Types};
use crate::cards::Cards;
use crate::platform::{client_ip, local_time, random_hex};
use crate::socketio::{Poll, SocketIo};
use crate::{info, logger};

pub const API_PATH: &str = "/v2/message_bus";
const DOC_HTML: &str = include_str!("../../message-bus/api/index.html");
const DOC_YAML: &str = include_str!("../../message-bus/api/message_bus/openapi.yaml");

const MAX_BODY: usize = 16 << 20;
/// How often websocket subscribers are pinged, to detect dead connections.
const HEARTBEAT: Duration = Duration::from_secs(10);
const WRITE_TIMEOUT: Duration = Duration::from_secs(30);

type Reply = Response<Full<Bytes>>;

pub struct App {
    pub auth: Auth,
    pub event_types: Types,
    pub action_types: Types,
    pub events: Broker,
    pub actions: Broker,
    pub socket_io: SocketIo,
    pub cards: Cards,
}

#[derive(Clone, Copy, PartialEq)]
enum Kind {
    Event,
    Action,
}

impl App {
    /// `peer` is None on the unix socket, whose callers are trusted.
    pub async fn handle(
        self: Arc<Self>,
        mut request: Request<Incoming>,
        peer: Option<IpAddr>,
    ) -> Result<Reply, Infallible> {
        let started = Instant::now();
        let path = decode_path(request.uri().path());
        let reply = match path.trim_start_matches('/').split('/').next() {
            Some("doc") => doc(&path),
            Some("v2") => {
                let ip = peer.map_or(String::new(), |ip| client_ip(ip, request.headers()));
                let method = request.method().clone();
                let header = |name| request.headers().get(name).and_then(|v| v.to_str().ok());
                let host = header(header::HOST).unwrap_or("").to_string();
                let agent = header(header::USER_AGENT).unwrap_or("").to_string();
                let bytes_in = header(header::CONTENT_LENGTH).unwrap_or("").to_string();

                let allowed = match peer {
                    None => Ok(()),
                    Some(_) => self.auth.check(&method, &path, request.headers(), &ip).await,
                };
                let reply = match allowed {
                    Ok(()) => self.route(&mut request, &ip).await,
                    Err(Denied::Unauthorized) => message(StatusCode::UNAUTHORIZED, "invalid or expired jwt"),
                    Err(Denied::Forbidden) => {
                        message(StatusCode::FORBIDDEN, "This account's role does not allow this.")
                    }
                };
                let took = started.elapsed();
                // The path only: query strings are never written to the log (#18).
                logger::access(
                    json!({
                        "time": local_time(SystemTime::now()).rfc3339_nanos(),
                        "id": "",
                        "remote_ip": ip,
                        "host": host,
                        "method": method.as_str(),
                        "path": path,
                        "user_agent": agent,
                        "status": reply.status().as_u16(),
                        "error": "",
                        "latency": took.as_nanos() as u64,
                        "latency_human": format!("{took:?}"),
                        "bytes_in": bytes_in.parse::<u64>().unwrap_or(0),
                        "bytes_out": http_body::Body::size_hint(reply.body()).lower(),
                    })
                    .to_string(),
                );
                reply
            }
            _ => message(StatusCode::NOT_FOUND, "not found"),
        };
        Ok(reply)
    }

    async fn route(self: &Arc<Self>, request: &mut Request<Incoming>, remote: &str) -> Reply {
        let Some(rest) = request.uri().path().strip_prefix("/v2/message_bus/") else {
            return not_found();
        };
        let parts: Vec<String> = rest.split('/').map(decode_path).collect();
        let parts: Vec<&str> = parts.iter().map(String::as_str).collect();
        let method = request.method().clone();
        let (get, post) = (method == Method::GET, method == Method::POST);

        match parts[..] {
            ["socket.io"] | ["socket.io", ""] if get || post => self.socket_io(request, remote).await,
            ["ysk"] if get => match self.cards.list().await {
                Ok(cards) => reply(StatusCode::OK, &json!({"data": cards})),
                Err(err) => message(StatusCode::INTERNAL_SERVER_ERROR, &err),
            },
            ["ysk", id] if method == Method::DELETE && !id.is_empty() => {
                match self.cards.delete(id.to_string()).await {
                    Ok(()) => message(StatusCode::OK, "success"),
                    Err(err) => message(StatusCode::INTERNAL_SERVER_ERROR, &err),
                }
            }

            ["event_type"] if get => list(&self.event_types),
            ["action_type"] if get => list(&self.action_types),
            ["event_type"] if post => register(&self.event_types, request).await,
            ["action_type"] if post => register(&self.action_types, request).await,
            ["event_type", source] if get && !source.is_empty() => of_source(&self.event_types, source),
            ["action_type", source] if get && !source.is_empty() => of_source(&self.action_types, source),
            ["event_type", source, name] if get && !name.is_empty() => one(&self.event_types, source, name),
            ["action_type", source, name] if get && !name.is_empty() => one(&self.action_types, source, name),

            ["event", source] if get && !source.is_empty() => {
                self.subscribe(Kind::Event, request, source, remote)
            }
            ["action", source] if get && !source.is_empty() => {
                self.subscribe(Kind::Action, request, source, remote)
            }
            ["event", source, name] if post && !name.is_empty() => {
                self.publish(Kind::Event, request, source, name).await
            }
            ["action", source, name] if post && !name.is_empty() => {
                if self.action_types.get(source, name).is_none() {
                    return message(StatusCode::NOT_FOUND, "record not found");
                }
                self.publish(Kind::Action, request, source, name).await
            }

            ["event_type" | "action_type" | "ysk" | "socket.io"]
            | ["event_type" | "action_type" | "event" | "action" | "ysk", _]
            | ["event_type" | "action_type" | "event" | "action", _, _]
                if !parts[1..].contains(&"") || parts[0] == "socket.io" =>
            {
                message(StatusCode::BAD_REQUEST, "method not allowed")
            }
            _ => not_found(),
        }
    }

    async fn publish(&self, kind: Kind, request: &mut Request<Incoming>, source: &str, name: &str) -> Reply {
        let mut properties: BTreeMap<String, String> = match read_json(request).await {
            Ok(properties) => properties,
            Err(reply) => return *reply,
        };
        if kind == Kind::Action {
            // The Go service's request parser adds the parts of the path to
            // an action's properties, as they were sent. Clients may have
            // come to use them.
            let mut parts = request.uri().path().rsplit('/');
            for key in ["name", "source_id"] {
                let value = parts.next().unwrap_or_default();
                properties.entry(key.into()).or_insert_with(|| value.into());
            }
        }
        let uuid = match kind {
            Kind::Action => None,
            Kind::Event => match uuid_v4() {
                Ok(uuid) => Some(uuid),
                Err(err) => return message(StatusCode::INTERNAL_SERVER_ERROR, &err.to_string()),
            },
        };
        let now = SystemTime::now();
        let msg = Message {
            source_id: source.into(),
            name: name.into(),
            properties,
            timestamp: crate::platform::unix_now(),
            uuid,
        };
        let text = Utf8Bytes::from(msg.api_json(&local_time(now).rfc3339()));

        // Nothing here waits, so events from one publisher stay in order.
        if !self.socket_io.is_empty() {
            self.socket_io.publish(name, &msg.socket_io_json());
        }
        match kind {
            Kind::Event => {
                self.events.publish(source, name, &text);
                if source == "ysk" {
                    self.cards.on_event(name, |p| msg.properties.get(p).cloned().unwrap_or_default());
                }
            }
            Kind::Action => self.actions.publish(source, name, &text),
        }
        json_reply(StatusCode::OK, text.into())
    }

    /// Opens a websocket that gets the events (or actions) of one source,
    /// limited to the names in the query if there are any.
    fn subscribe(
        self: &Arc<Self>,
        kind: Kind,
        request: &mut Request<Incoming>,
        source: &str,
        remote: &str,
    ) -> Reply {
        let types = if kind == Kind::Event { &self.event_types } else { &self.action_types };
        let mut names = query(request, "names");
        if names.is_empty() {
            names = types.of_source(source).iter().map(|t| t.name().to_string()).collect();
            if names.is_empty() && kind == Kind::Event {
                return message(StatusCode::BAD_REQUEST, "event types not found");
            }
        } else if names.iter().any(|name| types.get(source, name).is_none()) {
            return message(StatusCode::BAD_REQUEST, "record not found");
        }

        let (upgrade, reply) = match upgrade(request) {
            Ok(upgrade) => upgrade,
            Err(reply) => return *reply,
        };
        let (app, source, remote) = (self.clone(), source.to_string(), remote.to_string());
        tokio::spawn(async move {
            let (broker, what) = match kind {
                Kind::Event => (&app.events, "events"),
                Kind::Action => (&app.actions, "actions"),
            };
            // Before the handshake finishes, so that nothing is missed.
            let Some(mut subscription) = broker.subscribe(&source, names) else { return };
            let Some(mut ws) = upgrade.await else { return };
            info!(format!("a websocket connection has started for {what}"), "remote_addr": remote);

            let mut heartbeat = tokio::time::interval(HEARTBEAT);
            heartbeat.reset();
            loop {
                let frame = tokio::select! {
                    text = subscription.messages.recv() => match text {
                        None => break, // the bus is stopping
                        Some(text) => {
                            info!(
                                format!("sending {} via websocket", what.trim_end_matches('s')),
                                "remote_addr": remote,
                                "message": text.as_str()
                            );
                            match kind {
                                Kind::Event => Frame::Text(text),
                                Kind::Action => Frame::Binary(text.into()),
                            }
                        }
                    },
                    _ = heartbeat.tick() => Frame::Ping(Bytes::new()),
                    // Clients have nothing to say, but this notices when
                    // they leave.
                    incoming = ws.next() => match incoming {
                        Some(Ok(Frame::Close(_)) | Err(_)) | None => break,
                        Some(Ok(_)) => continue,
                    },
                };
                match timeout(WRITE_TIMEOUT, ws.send(frame)).await {
                    Ok(Ok(())) => {}
                    _ => break,
                }
            }
            let _ = timeout(Duration::from_secs(1), ws.close(None)).await;
            info!("websocket connection ended", "remote_addr": remote);
        });
        reply
    }

    async fn socket_io(self: &Arc<Self>, request: &mut Request<Incoming>, remote: &str) -> Reply {
        let first = |key| query(request, key).into_iter().next().unwrap_or_default();
        let (transport, id) = (first("transport"), first("sid"));
        let websocket = transport == "websocket";
        if !websocket && transport != "polling" {
            return text(StatusCode::BAD_REQUEST, format!("invalid transport: {transport}"));
        }
        let existing = match id.as_str() {
            "" => None,
            id => match self.socket_io.get(id) {
                Some(session) => Some(session),
                None => return text(StatusCode::BAD_REQUEST, format!("invalid sid value: {id}")),
            },
        };

        if websocket {
            let (upgrade, reply) = match upgrade(request) {
                Ok(upgrade) => upgrade,
                Err(reply) => return *reply,
            };
            let (app, remote) = (self.clone(), remote.to_string());
            tokio::spawn(async move {
                let Some(ws) = upgrade.await else { return };
                let upgrading = existing.is_some();
                let session = match existing {
                    Some(session) => session,
                    None => match app.socket_io.open(true, &remote) {
                        Ok(session) => session,
                        Err(_) => return,
                    },
                };
                app.socket_io.serve(session, ws, upgrading).await;
            });
            return reply;
        }

        let session = match existing {
            Some(session) if request.method() == Method::POST => {
                return match read_body(request).await {
                    Ok(body) if self.socket_io.post(&session, &body) => text(StatusCode::OK, "ok".into()),
                    Ok(_) => text(StatusCode::BAD_REQUEST, "invalid payload".into()),
                    Err(reply) => *reply,
                };
            }
            Some(session) => session,
            None => match self.socket_io.open(false, remote) {
                Ok(session) => session,
                Err(err) => return text(StatusCode::INTERNAL_SERVER_ERROR, err.to_string()),
            },
        };
        match self.socket_io.poll(&session).await {
            Poll::Packets(payload) => text(StatusCode::OK, payload),
            Poll::Refused => text(StatusCode::BAD_REQUEST, "overlapping poll".into()),
        }
    }
}

// ── Types ───────────────────────────────────────────────────────────────────

fn list(types: &Types) -> Reply {
    reply(StatusCode::OK, &types.all().iter().map(|t| t.api_json()).collect())
}

fn of_source(types: &Types, source: &str) -> Reply {
    reply(StatusCode::OK, &types.of_source(source).iter().map(|t| t.model_json()).collect())
}

fn one(types: &Types, source: &str, name: &str) -> Reply {
    match types.get(source, name) {
        Some(found) => reply(StatusCode::OK, &found.model_json()),
        None => message(StatusCode::NOT_FOUND, "record not found"),
    }
}

async fn register(types: &Types, request: &mut Request<Incoming>) -> Reply {
    let body: Vec<TypeBody> = match read_json(request).await {
        Ok(body) => body,
        Err(reply) => return *reply,
    };
    for t in body {
        types.register(&t.source_id, &t.name, t.property_type_list.into_iter().map(|p| p.name));
    }
    reply(StatusCode::OK, &json!({}))
}

// ── Requests ────────────────────────────────────────────────────────────────

async fn read_body(request: &mut Request<Incoming>) -> Result<Bytes, Box<Reply>> {
    match Limited::new(request.body_mut(), MAX_BODY).collect().await {
        Ok(body) => Ok(body.to_bytes()),
        Err(err) => Err(message(StatusCode::BAD_REQUEST, &err.to_string()).into()),
    }
}

async fn read_json<T: DeserializeOwned>(request: &mut Request<Incoming>) -> Result<T, Box<Reply>> {
    let bad = |text: &str| Box::new(message(StatusCode::BAD_REQUEST, text));
    let content_type = request.headers().get(header::CONTENT_TYPE).and_then(|v| v.to_str().ok());
    let media_type = content_type.unwrap_or("").split(';').next().unwrap_or("").trim();
    if !media_type.eq_ignore_ascii_case("application/json") {
        return Err(bad("request body has an error: the content type must be application/json"));
    }
    let body = read_body(request).await?;
    serde_json::from_slice(&body).map_err(|err| bad(&format!("request body has an error: {err}")))
}

/// Every value of `key` in the query string.
fn query(request: &Request<Incoming>, key: &str) -> Vec<String> {
    parse_query(request.uri().query().unwrap_or(""), key)
}

fn parse_query(query: &str, key: &str) -> Vec<String> {
    query
        .split('&')
        .map(|pair| pair.split_once('=').unwrap_or((pair, "")))
        .filter(|(k, _)| decode_path(&k.replace('+', " ")) == key)
        .map(|(_, v)| decode_path(&v.replace('+', " ")))
        .collect()
}

/// Undoes percent-encoding. Anything malformed stays as it is.
fn decode_path(text: &str) -> String {
    if !text.contains('%') {
        return text.into();
    }
    let bytes = text.as_bytes();
    let mut out = Vec::with_capacity(bytes.len());
    let mut i = 0;
    while i < bytes.len() {
        let hex = |at: usize| bytes.get(at).and_then(|b| (*b as char).to_digit(16));
        if bytes[i] == b'%'
            && let (Some(high), Some(low)) = (hex(i + 1), hex(i + 2))
        {
            out.push((high * 16 + low) as u8);
            i += 3;
        } else {
            out.push(bytes[i]);
            i += 1;
        }
    }
    String::from_utf8_lossy(&out).into_owned()
}

type Socket = WebSocketStream<TokioIo<hyper::upgrade::Upgraded>>;

/// Checks a websocket handshake. Returns the answer, and the websocket that
/// exists once the answer is sent.
fn upgrade(
    request: &mut Request<Incoming>,
) -> Result<(impl Future<Output = Option<Socket>> + use<>, Reply), Box<Reply>> {
    let bad = |text: &str| Err(Box::new(message(StatusCode::BAD_REQUEST, text)));
    let headers = request.headers();
    let Some(key) = headers.get("sec-websocket-key") else {
        return bad("this address is for websocket clients");
    };
    if !has_token(headers, "upgrade", "websocket")
        || !has_token(headers, "connection", "upgrade")
        || headers.get("sec-websocket-version").is_none_or(|v| v != "13")
    {
        return bad("not a websocket handshake");
    }

    let mut reply = Response::new(Full::default());
    *reply.status_mut() = StatusCode::SWITCHING_PROTOCOLS;
    let out = reply.headers_mut();
    out.insert(header::UPGRADE, HeaderValue::from_static("websocket"));
    out.insert(header::CONNECTION, HeaderValue::from_static("Upgrade"));
    if let Ok(accept) = derive_accept_key(key.as_bytes()).parse() {
        out.insert("sec-websocket-accept", accept);
    }

    let upgraded = hyper::upgrade::on(request);
    let socket = async move {
        let io = TokioIo::new(upgraded.await.ok()?);
        // Small buffers: clients hardly send anything.
        let config = WebSocketConfig::default()
            .read_buffer_size(4096)
            .write_buffer_size(4096)
            .max_message_size(Some(1 << 20))
            .max_frame_size(Some(1 << 20));
        Some(WebSocketStream::from_raw_socket(io, Role::Server, Some(config)).await)
    };
    Ok((socket, reply))
}

fn has_token(headers: &HeaderMap, name: &str, token: &str) -> bool {
    headers
        .get_all(name)
        .iter()
        .filter_map(|v| v.to_str().ok())
        .flat_map(|v| v.split(','))
        .any(|v| v.trim().eq_ignore_ascii_case(token))
}

fn uuid_v4() -> std::io::Result<String> {
    let hex = random_hex::<16>()?;
    let variant = match hex.as_bytes()[16] {
        b'0'..=b'3' => '8',
        b'4'..=b'7' => '9',
        b'8'..=b'b' => 'a',
        _ => 'b',
    };
    Ok(format!("{}-{}-4{}-{variant}{}-{}", &hex[..8], &hex[8..12], &hex[13..16], &hex[17..20], &hex[20..]))
}

// ── Replies ─────────────────────────────────────────────────────────────────

fn with_type(status: StatusCode, body: Bytes, content_type: &'static str) -> Reply {
    let mut reply = Response::new(Full::new(body));
    *reply.status_mut() = status;
    reply.headers_mut().insert(header::CONTENT_TYPE, HeaderValue::from_static(content_type));
    reply
}

fn json_reply(status: StatusCode, body: Bytes) -> Reply {
    with_type(status, body, "application/json")
}

fn reply(status: StatusCode, body: &Value) -> Reply {
    json_reply(status, body.to_string().into())
}

fn message(status: StatusCode, text: &str) -> Reply {
    reply(status, &json!({"message": text}))
}

/// The Go service answers 400 here too.
fn not_found() -> Reply {
    message(StatusCode::BAD_REQUEST, "no matching operation was found")
}

fn text(status: StatusCode, body: String) -> Reply {
    with_type(status, body.into(), "text/plain; charset=UTF-8")
}

/// The API description. The gateway lets only signed-in admins here (#40).
fn doc(path: &str) -> Reply {
    match path.strip_prefix("/doc").and_then(|p| p.strip_prefix(API_PATH)) {
        Some("") => with_type(StatusCode::OK, DOC_HTML.into(), "text/html; charset=utf-8"),
        Some("/openapi.yaml") => with_type(StatusCode::OK, DOC_YAML.into(), "text/plain; charset=utf-8"),
        _ => not_found(),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn decoding() {
        assert_eq!(decode_path("a%3Ab%zz%4"), "a:b%zz%4");
        assert_eq!(parse_query("names=a%3Ab&x=1&names=c+d", "names"), ["a:b", "c d"]);
        assert!(parse_query("", "names").is_empty());
    }

    #[test]
    fn uuids_are_version_4() {
        for _ in 0..50 {
            let uuid = uuid_v4().unwrap();
            assert_eq!(uuid.len(), 36);
            assert_eq!(&uuid[14..15], "4");
            assert!("89ab".contains(&uuid[19..20]), "{uuid}");
        }
    }
}
