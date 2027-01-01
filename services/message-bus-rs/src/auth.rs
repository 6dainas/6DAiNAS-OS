//! Who may call the message bus (#4, #17, #18).

use std::path::{Path, PathBuf};
use std::time::{Duration, Instant};

use base64::Engine;
use base64::engine::general_purpose::URL_SAFE_NO_PAD;
use hyper::{HeaderMap, Method, header};
use p256::ecdsa::signature::Verifier;
use p256::ecdsa::{Signature, VerifyingKey};
use serde::Deserialize;

use crate::client;
use crate::platform::{Accounts, SERVICE_TOKEN_HEADER, ServiceToken, unix_now};

const KEY_TTL: Duration = Duration::from_secs(10);
const COOKIE: &str = "nas_session";

#[derive(Debug, PartialEq)]
pub enum Denied {
    Unauthorized,
    Forbidden,
}

pub struct Auth {
    runtime_path: PathBuf,
    accounts: Accounts,
    pub token: ServiceToken,
    key: tokio::sync::Mutex<Option<(VerifyingKey, Instant)>>,
}

#[derive(Deserialize)]
struct TokenHeader {
    alg: String,
}

#[derive(Deserialize)]
struct Claims {
    #[serde(default)]
    id: i64,
    #[serde(default)]
    iss: String,
    #[serde(default)]
    jti: String,
    exp: Option<f64>,
    nbf: Option<f64>,
    iat: Option<f64>,
}

impl Auth {
    pub fn new(runtime_path: &Path, data_dir: &Path, token: ServiceToken) -> Self {
        Self {
            runtime_path: runtime_path.into(),
            accounts: Accounts::new(data_dir),
            token,
            key: Default::default(),
        }
    }

    /// Checks a request that arrived over TCP. Connections on the unix
    /// socket are trusted and don't get here. Only facts a client can't
    /// forge count: never the Host header or whether it asks for an upgrade.
    pub async fn check(
        &self,
        method: &Method,
        path: &str,
        headers: &HeaderMap,
        client_ip: &str,
    ) -> Result<(), Denied> {
        let text = |name: &str| headers.get(name).and_then(|v| v.to_str().ok()).unwrap_or("");
        if self.token.trusts(text(SERVICE_TOKEN_HEADER), client_ip) {
            return Ok(());
        }

        // Browsers can't set headers on websockets, so those (and socket.io)
        // use the HttpOnly session cookie.
        let (token, issuer) = match text("authorization") {
            "" if cookie_allowed(method, path) => (session_cookie(headers), "browser"),
            token => (Some(token), "casaos"),
        };
        let claims = self.verify(token.ok_or(Denied::Unauthorized)?).await;
        let claims = claims.ok_or(Denied::Unauthorized)?;
        if claims.iss != issuer || self.accounts.is_revoked(claims.id, &claims.jti) {
            return Err(Denied::Unauthorized);
        }
        if self.accounts.is_admin(claims.id) { Ok(()) } else { Err(Denied::Forbidden) }
    }

    async fn verify(&self, token: &str) -> Option<Claims> {
        let (signed, signature) = token.rsplit_once('.')?;
        let (head, body) = signed.split_once('.')?;
        let head: TokenHeader = decode(head)?;
        if head.alg != "ES256" {
            return None;
        }
        let claims: Claims = decode(body)?;
        let signature = URL_SAFE_NO_PAD.decode(signature).ok()?;
        let signature = Signature::from_slice(&signature).ok()?;

        let now = unix_now() as f64;
        if claims.exp.is_some_and(|t| now >= t)
            || claims.nbf.is_some_and(|t| now < t)
            || claims.iat.is_some_and(|t| now < t)
        {
            return None;
        }
        self.public_key().await?.verify(signed.as_bytes(), &signature).ok()?;
        Some(claims)
    }

    /// The user service's public key, asked for at most every 10 seconds.
    async fn public_key(&self) -> Option<VerifyingKey> {
        let mut cached = self.key.lock().await;
        if let Some((key, at)) = &*cached
            && at.elapsed() < KEY_TTL
        {
            return Some(*key);
        }
        match self.fetch_key().await {
            Ok(key) => {
                *cached = Some((key, Instant::now()));
                Some(key)
            }
            Err(err) => {
                crate::error!("failed to get the user service's public key", "error": err);
                None
            }
        }
    }

    async fn fetch_key(&self) -> Result<VerifyingKey, String> {
        #[derive(Deserialize)]
        struct Key {
            x: String,
            y: String,
        }
        #[derive(Deserialize)]
        struct Keys {
            keys: Vec<Key>,
        }
        let address = client::read_address(&self.runtime_path.join("user-service.url"))?;
        let url = address.trim_end_matches('/').to_string() + "/.well-known/jwks.json";
        let (status, body) = client::request(Method::GET, &url, &self.token.reload(), None).await?;
        if status != 200 {
            return Err(format!("user service answered {status}"));
        }
        let keys: Keys = serde_json::from_slice(&body).map_err(|e| e.to_string())?;
        let key = keys.keys.first().ok_or("no keys found in JWKS")?;
        parse_key(&key.x, &key.y).ok_or_else(|| "the key in JWKS is not valid".into())
    }
}

fn decode<T: for<'a> Deserialize<'a>>(part: &str) -> Option<T> {
    serde_json::from_slice(&URL_SAFE_NO_PAD.decode(part).ok()?).ok()
}

/// A P-256 key from its coordinates, which may lack leading zeros.
fn parse_key(x: &str, y: &str) -> Option<VerifyingKey> {
    let mut point = vec![4u8];
    for coordinate in [x, y] {
        let bytes = URL_SAFE_NO_PAD.decode(coordinate).ok()?;
        point.resize(point.len() + 32usize.checked_sub(bytes.len())?, 0);
        point.extend(bytes);
    }
    VerifyingKey::from_sec1_bytes(&point).ok()
}

/// The bus's entries in `browserCookieRoutes` (pkg/platform/authtoken.go).
fn cookie_allowed(method: &Method, path: &str) -> bool {
    let get = method == Method::GET;
    path.strip_prefix("/v2/message_bus/event/").is_some_and(|rest| get && !rest.is_empty())
        || path.starts_with("/v2/message_bus/socket.io/") && (get || method == Method::POST)
}

fn session_cookie(headers: &HeaderMap) -> Option<&str> {
    headers
        .get_all(header::COOKIE)
        .iter()
        .filter_map(|v| v.to_str().ok())
        .flat_map(|v| v.split(';'))
        .filter_map(|pair| pair.trim().split_once('='))
        .find(|(name, _)| *name == COOKIE)
        .map(|(_, value)| value.trim_matches('"'))
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::platform::tests::temp_dir;
    use p256::ecdsa::SigningKey;
    use p256::ecdsa::signature::Signer;
    use serde_json::{Value, json};
    use std::fs;

    fn sign(key: &SigningKey, alg: &str, claims: Value) -> String {
        let part = |v: Value| URL_SAFE_NO_PAD.encode(v.to_string());
        let signed = format!("{}.{}", part(json!({"alg": alg})), part(claims));
        let signature: Signature = key.sign(signed.as_bytes());
        format!("{signed}.{}", URL_SAFE_NO_PAD.encode(signature.to_bytes()))
    }

    fn setup() -> (Auth, SigningKey) {
        let dir = temp_dir("auth");
        fs::create_dir(dir.join("auth")).unwrap();
        fs::write(dir.join("auth/user-roles.json"), r#"{"users":{"1":"admin","2":"member"}}"#).unwrap();
        let auth = Auth::new(&dir, &dir, ServiceToken::load_or_create(&dir).unwrap());
        let key = SigningKey::from_slice(&[7; 32]).unwrap();
        *auth.key.try_lock().unwrap() = Some((*key.verifying_key(), Instant::now()));
        (auth, key)
    }

    const EVENT: &str = "/v2/message_bus/event/casaos";
    const PUBLISH: &str = "/v2/message_bus/event/x/y";
    const SOCKET_IO: &str = "/v2/message_bus/socket.io/";

    #[tokio::test]
    async fn requests_are_checked() {
        use Denied::*;
        let (auth, key) = setup();
        let soon = unix_now() + 60;
        let token = |id: i64, iss: &str| sign(&key, "ES256", json!({"id": id, "iss": iss, "exp": soon}));
        let admin = token(1, "casaos");
        let browser = token(1, "browser");
        let service = auth.token.reload();
        let other = SigningKey::from_slice(&[9; 32]).unwrap();
        let cookie = |t: &str| format!("a=b; nas_session={t}");
        let (get, post) = (Method::GET, Method::POST);

        type Case<'a> = (&'a str, &'a Method, &'a str, &'static str, String, &'a str, Result<(), Denied>);
        let cases: Vec<Case> = vec![
            ("admin", &post, PUBLISH, "authorization", admin.clone(), "192.168.1.5", Ok(())),
            ("member", &post, PUBLISH, "authorization", token(2, "casaos"), "192.168.1.5", Err(Forbidden)),
            ("no role", &post, PUBLISH, "authorization", token(3, "casaos"), "192.168.1.5", Err(Forbidden)),
            (
                "refresh token",
                &post,
                PUBLISH,
                "authorization",
                token(1, "refresh"),
                "192.168.1.5",
                Err(Unauthorized),
            ),
            (
                "browser token in the header",
                &get,
                EVENT,
                "authorization",
                browser.clone(),
                "192.168.1.5",
                Err(Unauthorized),
            ),
            (
                "expired",
                &post,
                PUBLISH,
                "authorization",
                sign(&key, "ES256", json!({"id":1,"iss":"casaos","exp":unix_now()-1})),
                "192.168.1.5",
                Err(Unauthorized),
            ),
            (
                "not valid yet",
                &post,
                PUBLISH,
                "authorization",
                sign(&key, "ES256", json!({"id":1,"iss":"casaos","nbf":soon})),
                "192.168.1.5",
                Err(Unauthorized),
            ),
            (
                "other key",
                &post,
                PUBLISH,
                "authorization",
                sign(&other, "ES256", json!({"id":1,"iss":"casaos","exp":soon})),
                "192.168.1.5",
                Err(Unauthorized),
            ),
            (
                "alg none",
                &post,
                PUBLISH,
                "authorization",
                sign(&key, "none", json!({"id":1,"iss":"casaos","exp":soon})),
                "192.168.1.5",
                Err(Unauthorized),
            ),
            ("garbage", &post, PUBLISH, "authorization", "forged".into(), "192.168.1.5", Err(Unauthorized)),
            ("nothing, loopback", &post, PUBLISH, "x-none", "".into(), "127.0.0.1", Err(Unauthorized)),
            ("host: unix", &post, PUBLISH, "host", "unix".into(), "192.168.1.5", Err(Unauthorized)),
            ("upgrade only", &get, EVENT, "upgrade", "websocket".into(), "192.168.1.5", Err(Unauthorized)),
            ("cookie on websocket", &get, EVENT, "cookie", cookie(&browser), "192.168.1.5", Ok(())),
            ("cookie on socket.io", &post, SOCKET_IO, "cookie", cookie(&browser), "192.168.1.5", Ok(())),
            (
                "access token in the cookie",
                &get,
                EVENT,
                "cookie",
                cookie(&admin),
                "192.168.1.5",
                Err(Unauthorized),
            ),
            (
                "cookie on publish",
                &post,
                PUBLISH,
                "cookie",
                cookie(&browser),
                "192.168.1.5",
                Err(Unauthorized),
            ),
            (
                "cookie on event types",
                &get,
                "/v2/message_bus/event_type",
                "cookie",
                cookie(&browser),
                "192.168.1.5",
                Err(Unauthorized),
            ),
            ("service", &post, PUBLISH, SERVICE_TOKEN_HEADER, service.clone(), "127.0.0.1", Ok(())),
            (
                "service token from the LAN",
                &post,
                PUBLISH,
                SERVICE_TOKEN_HEADER,
                service,
                "192.168.1.5",
                Err(Unauthorized),
            ),
        ];
        for (name, method, path, header, value, ip, want) in cases {
            let mut headers = HeaderMap::new();
            headers.insert(hyper::header::HeaderName::from_static(header), value.parse().unwrap());
            assert_eq!(auth.check(method, path, &headers, ip).await, want, "{name}");
        }
    }

    #[test]
    fn short_coordinates_are_padded() {
        // 1/256 of all keys have a coordinate that starts with a zero byte.
        for seed in 1..=255u8 {
            for second in 0..8u8 {
                let mut secret = [seed; 32];
                secret[0] = second;
                let key = *SigningKey::from_slice(&secret).unwrap().verifying_key();
                let point = key.to_sec1_point(false);
                let (x, y) = (point.x().unwrap(), point.y().unwrap());
                let strip = |c: &[u8]| URL_SAFE_NO_PAD.encode(&c[c.iter().position(|b| *b != 0).unwrap()..]);
                assert_eq!(parse_key(&strip(x), &strip(y)), Some(key));
            }
        }
    }
}
