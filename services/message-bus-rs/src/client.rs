//! Calls to other local services: the gateway and the user service.

use std::net::IpAddr;
use std::path::Path;
use std::time::Duration;

use bytes::Bytes;
use http_body_util::{BodyExt, Full, Limited};
use hyper::{Method, Request, Uri};
use hyper_util::rt::TokioIo;
use tokio::net::TcpStream;
use tokio::time::{sleep, timeout};

use crate::platform::{SERVICE_TOKEN_HEADER, ServiceToken, is_loopback};
use crate::{error, info};

const TIMEOUT: Duration = Duration::from_secs(10);
const WATCH_INTERVAL: Duration = Duration::from_secs(5);
const MAX_BACKOFF: Duration = Duration::from_secs(30);

/// The address a service published, such as `http://127.0.0.1:41234`.
pub fn read_address(file: &Path) -> Result<String, String> {
    let text = std::fs::read_to_string(file).map_err(|e| format!("{}: {e}", file.display()))?;
    match text.trim() {
        "" => Err(format!("{} is empty", file.display())),
        address => Ok(address.to_string()),
    }
}

/// One request to a service on this machine. The service token is sent, so
/// any other address is refused.
pub async fn request(
    method: Method,
    url: &str,
    token: &str,
    json: Option<String>,
) -> Result<(u16, Bytes), String> {
    let uri: Uri = url.parse().map_err(|e| format!("{url}: {e}"))?;
    let host = uri.host().ok_or("address without a host")?;
    let local = host == "localhost" || host.trim_matches(['[', ']']).parse::<IpAddr>().is_ok_and(is_loopback);
    if uri.scheme_str() != Some("http") || !local {
        return Err(format!("{url} is not a local service"));
    }
    let authority = format!("{host}:{}", uri.port_u16().unwrap_or(80));

    let exchange = async {
        let stream = TcpStream::connect(&authority).await.map_err(|e| e.to_string())?;
        let (mut sender, connection) =
            hyper::client::conn::http1::handshake(TokioIo::new(stream)).await.map_err(|e| e.to_string())?;
        let connection = tokio::spawn(connection);
        let mut request = Request::builder()
            .method(method)
            .uri(uri.path_and_query().map_or("/", |p| p.as_str()))
            .header("host", &authority)
            .header(SERVICE_TOKEN_HEADER, token);
        if json.is_some() {
            request = request.header("content-type", "application/json");
        }
        let body = Full::new(Bytes::from(json.unwrap_or_default()));
        let request = request.body(body).map_err(|e| e.to_string())?;
        let response = sender.send_request(request).await.map_err(|e| e.to_string())?;
        let status = response.status().as_u16();
        let body = Limited::new(response.into_body(), 1 << 20).collect().await;
        connection.abort();
        Ok((status, body.map_err(|e| e.to_string())?.to_bytes()))
    };
    timeout(TIMEOUT, exchange).await.map_err(|_| format!("{url}: no answer in time"))?
}

/// Keeps `paths` routed to `target` at the gateway: retries with backoff,
/// and registers again when the gateway restarts on another address (#34).
pub async fn keep_registered(address_file: &Path, token: &ServiceToken, target: &str, paths: &[&str]) {
    let mut registered = String::new();
    loop {
        let current = read_address(address_file).unwrap_or_default();
        if registered.is_empty() || (!current.is_empty() && current != registered) {
            let mut wait = Duration::from_secs(1);
            let mut attempt = 1;
            registered = loop {
                match register(address_file, token, target, paths).await {
                    Ok(address) => break address,
                    Err(err) => error!(
                        format!("gateway routes: attempt {attempt} failed, retrying in {wait:?}"),
                        "error": err
                    ),
                }
                sleep(wait).await;
                attempt += 1;
                wait = (wait * 2).min(MAX_BACKOFF);
            };
            info!(format!("gateway routes: registered with {registered}"));
        }
        sleep(WATCH_INTERVAL).await;
    }
}

async fn register(
    address_file: &Path,
    token: &ServiceToken,
    target: &str,
    paths: &[&str],
) -> Result<String, String> {
    let address = read_address(address_file)?;
    let url = address.trim_end_matches('/').to_string() + "/v1/gateway/routes";
    for path in paths {
        let body = serde_json::json!({"path": path, "target": target}).to_string();
        let (status, answer) = request(Method::POST, &url, &token.reload(), Some(body)).await?;
        if status != 201 {
            let answer = String::from_utf8_lossy(&answer[..answer.len().min(512)]).into_owned();
            return Err(format!("register route {path}: gateway answered {status}: {answer}"));
        }
    }
    Ok(address)
}
