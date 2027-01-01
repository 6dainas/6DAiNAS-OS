//! Socket.IO for the old UI: protocol 3 (the 2.x client), over websocket or
//! polling. Every client gets every event and action in the main namespace.

use std::collections::{HashMap, VecDeque};
use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant};

use futures_util::{SinkExt, StreamExt};
use serde_json::json;
use tokio::sync::Notify;
use tokio::time::timeout;
use tokio_tungstenite::WebSocketStream;
use tokio_tungstenite::tungstenite::{Message as Frame, Utf8Bytes};

use crate::platform::{lock, random_hex};
use crate::{error, info};

const PING_INTERVAL: Duration = Duration::from_secs(20);
/// A client that is silent for this long is gone.
const PING_TIMEOUT: Duration = Duration::from_secs(60);
/// How long a packet may take to send.
const WRITE_TIMEOUT: Duration = Duration::from_secs(30);
const QUEUE_SIZE: usize = 256;

#[derive(Default)]
pub struct SocketIo {
    sessions: Mutex<HashMap<String, Arc<Session>>>,
}

pub struct Session {
    pub id: String,
    state: Mutex<State>,
    /// Something was queued, or the session's state changed.
    changed: Notify,
}

struct State {
    queue: VecDeque<Utf8Bytes>,
    dropped: u64,
    last_seen: Instant,
    /// The client is moving from polling to a websocket.
    upgrading: bool,
    websocket: bool,
    polling: bool,
    closed: bool,
}

#[derive(Debug, PartialEq)]
pub enum Poll {
    Packets(String),
    /// Another poll is waiting already, or the session has moved on.
    Refused,
}

impl SocketIo {
    /// Starts a session and queues its first packets.
    pub fn open(&self, websocket: bool, remote: &str) -> std::io::Result<Arc<Session>> {
        // Session ids used to be 1, 2, 3...
        let id = random_hex::<16>()?;
        let upgrades: &[&str] = if websocket { &[] } else { &["websocket"] };
        let hello = json!({
            "sid": id,
            "upgrades": upgrades,
            "pingInterval": PING_INTERVAL.as_millis() as u64,
            "pingTimeout": PING_TIMEOUT.as_millis() as u64,
        });
        let session = Arc::new(Session {
            id: id.clone(),
            state: Mutex::new(State {
                queue: [format!("0{hello}").into(), "40".into()].into(),
                dropped: 0,
                last_seen: Instant::now(),
                upgrading: false,
                websocket,
                polling: false,
                closed: false,
            }),
            changed: Notify::new(),
        });
        lock(&self.sessions).insert(id, session.clone());
        info!("a socketio connection has started", "remote_addr": remote);
        Ok(session)
    }

    pub fn get(&self, id: &str) -> Option<Arc<Session>> {
        lock(&self.sessions).get(id).cloned()
    }

    /// Whether anybody listens, so that messages need to be encoded.
    pub fn is_empty(&self) -> bool {
        lock(&self.sessions).is_empty()
    }

    /// Queues an event for every client. It never waits.
    pub fn publish(&self, name: &str, data: &serde_json::Value) {
        let packet = Utf8Bytes::from(format!("42{}", json!([name, data])));
        for session in lock(&self.sessions).values() {
            session.send(packet.clone());
        }
    }

    pub fn close(&self, session: &Session, reason: &str) {
        if lock(&self.sessions).remove(&session.id).is_some() {
            info!("a socketio connection is disconnected", "reason": reason);
        }
        lock(&session.state).closed = true;
        session.changed.notify_waiters();
        session.changed.notify_one();
    }

    pub fn close_all(&self) {
        let sessions: Vec<_> = lock(&self.sessions).values().cloned().collect();
        for session in sessions {
            self.close(&session, "the service is stopping");
        }
    }

    /// Ends the sessions of clients that went away without a word.
    pub async fn expire(&self) {
        loop {
            tokio::time::sleep(Duration::from_secs(10)).await;
            let silent: Vec<_> = lock(&self.sessions)
                .values()
                .filter(|s| lock(&s.state).last_seen.elapsed() > PING_TIMEOUT)
                .cloned()
                .collect();
            for session in silent {
                self.close(&session, "ping timeout");
            }
        }
    }

    /// Handles what a client sent on either transport.
    fn receive(&self, session: &Session, packet: &str) {
        lock(&session.state).last_seen = Instant::now();
        let mut chars = packet.chars();
        match chars.next() {
            Some('1') => self.close(session, "client namespace disconnect"),
            Some('2') => session.send(format!("3{}", chars.as_str()).into()),
            Some('4') => {
                let message = chars.as_str();
                if message.starts_with('1') && !message[1..].starts_with('/') {
                    self.close(session, "client namespace disconnect");
                } else if let Some(ack) = ack_id(message) {
                    // No client event means anything here, but a client that
                    // asked for an answer gets one.
                    session.send(format!("43{ack}[]").into());
                }
            }
            _ => {}
        }
    }

    // ── Polling ─────────────────────────────────────────────────────────────

    /// Waits for packets, and returns them as a polling payload.
    pub async fn poll(&self, session: &Session) -> Poll {
        {
            let mut state = lock(&session.state);
            if state.polling || state.websocket {
                return Poll::Refused;
            }
            state.polling = true;
            state.last_seen = Instant::now();
        }
        // Also when the client gives up and this future is dropped.
        let _done = Done(session);
        let deadline = tokio::time::Instant::now() + PING_TIMEOUT;
        loop {
            {
                let mut state = lock(&session.state);
                if !state.queue.is_empty() {
                    return Poll::Packets(state.queue.drain(..).map(|p| encode(&p)).collect());
                }
                if state.closed {
                    return Poll::Packets(encode("1"));
                }
                if state.upgrading {
                    return Poll::Packets(encode("6"));
                }
            }
            if tokio::time::timeout_at(deadline, session.changed.notified()).await.is_err() {
                return Poll::Packets(encode("6"));
            }
        }
    }

    /// Takes a payload a polling client posted. False if it is malformed.
    pub fn post(&self, session: &Session, body: &[u8]) -> bool {
        let Some(packets) = decode(body) else { return false };
        for packet in packets {
            self.receive(session, &packet);
        }
        true
    }

    // ── Websocket ───────────────────────────────────────────────────────────

    /// Serves a session over a websocket until either side ends it.
    /// `upgrade` says that the session started with polling.
    pub async fn serve<S>(&self, session: Arc<Session>, mut ws: WebSocketStream<S>, upgrade: bool)
    where
        S: tokio::io::AsyncRead + tokio::io::AsyncWrite + Unpin,
    {
        if upgrade && !take_over(&session, &mut ws).await {
            // The session goes on with polling.
            lock(&session.state).upgrading = false;
            return;
        }

        let reason = loop {
            let (packets, closed): (Vec<_>, _) = {
                let mut state = lock(&session.state);
                (state.queue.drain(..).collect(), state.closed)
            };
            let send = async {
                for packet in packets {
                    ws.feed(Frame::Text(packet)).await?;
                }
                ws.flush().await
            };
            match timeout(WRITE_TIMEOUT, send).await {
                Ok(Ok(())) => {}
                Ok(Err(err)) => break err.to_string(),
                Err(_) => break "write timeout".into(),
            }
            if closed {
                break "closed".into();
            }

            tokio::select! {
                () = session.changed.notified() => {}
                frame = ws.next() => match frame {
                    Some(Ok(Frame::Text(text))) => self.receive(&session, &text),
                    Some(Ok(Frame::Close(_))) | None => break "client closed".into(),
                    Some(Ok(_)) => {}
                    Some(Err(err)) => break err.to_string(),
                }
            }
        };
        self.close(&session, &reason);
        let _ = timeout(Duration::from_secs(1), ws.close(None)).await;
    }
}

/// The handshake that moves a polling session to a websocket.
async fn take_over<S>(session: &Session, ws: &mut WebSocketStream<S>) -> bool
where
    S: tokio::io::AsyncRead + tokio::io::AsyncWrite + Unpin,
{
    let handshake = async {
        loop {
            let text = match ws.next().await? {
                Ok(Frame::Text(text)) => text,
                Ok(Frame::Ping(_) | Frame::Pong(_)) => continue,
                _ => return None,
            };
            match text.as_str() {
                "2probe" => {
                    ws.send(Frame::text("3probe")).await.ok()?;
                    lock(&session.state).upgrading = true;
                    // Ends a waiting poll, which the client waits for.
                    session.changed.notify_one();
                }
                "5" => {
                    let mut state = lock(&session.state);
                    if !state.upgrading || state.websocket || state.closed {
                        return None;
                    }
                    (state.upgrading, state.websocket) = (false, true);
                    return Some(());
                }
                _ => return None,
            }
        }
    };
    matches!(timeout(PING_TIMEOUT, handshake).await, Ok(Some(())))
}

struct Done<'a>(&'a Session);

impl Drop for Done<'_> {
    fn drop(&mut self) {
        lock(&self.0.state).polling = false;
    }
}

impl Session {
    fn send(&self, packet: Utf8Bytes) {
        let mut state = lock(&self.state);
        if state.queue.len() >= QUEUE_SIZE {
            state.dropped += 1;
            if state.dropped == 1 || state.dropped.is_multiple_of(100) {
                error!("socketio client is not keeping up; dropping message", "dropped": state.dropped);
            }
            return;
        }
        state.queue.push_back(packet);
        drop(state);
        self.changed.notify_one();
    }
}

/// The id in `2<id>[...]` or `2/namespace,<id>[...]`.
fn ack_id(message: &str) -> Option<&str> {
    let rest = message.strip_prefix('2')?;
    let id = &rest[..rest.find(|c: char| !c.is_ascii_digit())?];
    (!id.is_empty()).then_some(id)
}

/// `<length>:<packet>`, with the length JavaScript would count. Like the
/// original server, text is never sent in the binary form, which garbles
/// anything that is not ASCII.
fn encode(packet: &str) -> String {
    format!("{}:{packet}", packet.encode_utf16().count())
}

/// Splits a payload, in the text form or the binary form, into packets.
fn decode(body: &[u8]) -> Option<Vec<String>> {
    let mut packets = Vec::new();
    if body.first() == Some(&0) {
        let mut rest = body;
        while let Some(packet) = rest.strip_prefix(&[0]) {
            let end = packet.iter().position(|b| *b == 0xff)?;
            let mut len = 0usize;
            for digit in &packet[..end] {
                len = len.checked_mul(10)?.checked_add((*digit).into()).filter(|_| *digit < 10)?;
            }
            let data = packet[end + 1..].get(..len)?;
            packets.push(std::str::from_utf8(data).ok()?.to_string());
            rest = &packet[end + 1 + len..];
        }
        return rest.is_empty().then_some(packets);
    }
    let mut rest = std::str::from_utf8(body).ok()?;
    while !rest.is_empty() {
        let (len, data) = rest.split_once(':')?;
        let len: usize = len.parse().ok()?;
        let mut units = 0;
        let mut end = 0;
        for c in data.chars() {
            if units >= len {
                break;
            }
            units += c.len_utf16();
            end += c.len_utf8();
        }
        if units != len {
            return None;
        }
        packets.push(data[..end].to_string());
        rest = &data[end..];
    }
    Some(packets)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn payloads_round_trip() {
        let packets = ["42[\"a\",\"தமிழ் 😀\"]", "2", "40"];
        let payload: String = packets.iter().map(|p| encode(p)).collect();
        assert_eq!(decode(payload.as_bytes()).unwrap(), packets);
        assert_eq!(decode(b"\x00\x01\xff2\x00\x02\xff40").unwrap(), ["2", "40"]);
        for bad in [&b"5:2"[..], b"x", b"1:\xff", b"\x00\x05\xff2", b"99999999999999999999:2"] {
            assert_eq!(decode(bad), None, "{bad:?}");
        }
    }

    #[tokio::test]
    async fn polling_session() {
        let io = SocketIo::default();
        let s = io.open(false, "test").unwrap();
        let Poll::Packets(hello) = io.poll(&s).await else { panic!() };
        assert!(hello.contains(r#""upgrades":["websocket"]"#) && hello.ends_with("2:40"), "{hello}");

        // A poll that waits gets the next event; a second one is refused.
        let (first, second, ()) = tokio::join!(io.poll(&s), io.poll(&s), async {
            tokio::task::yield_now().await;
            io.publish("n", &json!({"a": 1}));
        });
        assert_eq!(second, Poll::Refused);
        assert_eq!(first, Poll::Packets(r#"15:42["n",{"a":1}]"#.into()));

        // Ping, an event that wants an answer, and goodbye.
        assert!(io.post(&s, b"6:2probe8:427[\"x\"]"));
        assert_eq!(io.poll(&s).await, Poll::Packets("6:3probe5:437[]".into()));
        assert!(io.post(&s, b"2:41"));
        assert_eq!(io.poll(&s).await, Poll::Packets("1:1".into()));
        assert!(io.get(&s.id).is_none());
    }

    #[test]
    fn a_stuck_client_is_bounded() {
        let io = SocketIo::default();
        let s = io.open(false, "test").unwrap();
        for _ in 0..QUEUE_SIZE * 2 {
            io.publish("n", &json!(null));
        }
        assert_eq!(lock(&s.state).queue.len(), QUEUE_SIZE);
    }
}
