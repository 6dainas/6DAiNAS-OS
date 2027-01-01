//! What the Go services share through `pkg/platform`: folders, the service
//! token, account roles, revoked tokens and the client's address.

use std::collections::HashMap;
use std::ffi::CString;
use std::io::{self, Write};
use std::net::IpAddr;
use std::os::unix::fs::{MetadataExt, OpenOptionsExt};
use std::path::{Path, PathBuf};
use std::sync::Mutex;
use std::time::{Duration, Instant, SystemTime, UNIX_EPOCH};
use std::{env, fs};

use hyper::HeaderMap;
use serde::Deserialize;
use serde::de::DeserializeOwned;

fn env_or(key: &str, default: &str) -> PathBuf {
    match env::var_os(key) {
        Some(v) if !v.is_empty() => v.into(),
        _ => default.into(),
    }
}

pub fn config_dir() -> PathBuf {
    env_or("SIXDAINAS_CONFIG_DIR", "/etc/6dainas-os")
}
pub fn data_dir() -> PathBuf {
    env_or("SIXDAINAS_DATA_DIR", "/var/lib/6dainas-os")
}
pub fn runtime_dir() -> PathBuf {
    env_or("SIXDAINAS_RUNTIME_DIR", "/var/run/6dainas-os")
}
pub fn log_dir() -> PathBuf {
    env_or("SIXDAINAS_LOG_DIR", "/var/log/6dainas-os")
}

// ── Time ────────────────────────────────────────────────────────────────────

/// A moment in the system's time zone.
pub struct LocalTime {
    tm: libc::tm,
    nanos: u32,
}

pub fn local_time(t: SystemTime) -> LocalTime {
    let d = t.duration_since(UNIX_EPOCH).unwrap_or_default();
    let secs = d.as_secs() as _;
    // SAFETY: both pointers are valid for the call, and every field of tm is
    // an integer or a pointer, for which zero is a valid value.
    let tm = unsafe {
        let mut tm: libc::tm = std::mem::zeroed();
        libc::localtime_r(&secs, &mut tm);
        tm
    };
    LocalTime { tm, nanos: d.subsec_nanos() }
}

impl LocalTime {
    fn date_time(&self, separator: char) -> String {
        let t = &self.tm;
        format!(
            "{:04}-{:02}-{:02}T{:02}{separator}{:02}{separator}{:02}",
            t.tm_year + 1900,
            t.tm_mon + 1,
            t.tm_mday,
            t.tm_hour,
            t.tm_min,
            t.tm_sec
        )
    }

    fn zone(&self, separator: &str) -> String {
        let minutes = self.tm.tm_gmtoff / 60;
        if minutes == 0 {
            return "Z".into();
        }
        let sign = if minutes < 0 { '-' } else { '+' };
        let m = minutes.abs();
        format!("{sign}{:02}{separator}{:02}", m / 60, m % 60)
    }

    /// `2006-01-02T15:04:05Z07:00`
    pub fn rfc3339(&self) -> String {
        self.date_time(':') + &self.zone(":")
    }
    /// The same with nanoseconds.
    pub fn rfc3339_nanos(&self) -> String {
        format!("{}.{:09}{}", self.date_time(':'), self.nanos, self.zone(":"))
    }
    /// `2006-01-02T15:04:05.000Z0700`
    pub fn iso8601_millis(&self) -> String {
        format!("{}.{:03}{}", self.date_time(':'), self.nanos / 1_000_000, self.zone(""))
    }
    /// `2006-01-02T15-04-05.000`
    pub fn file_stamp(&self) -> String {
        format!("{}.{:03}", self.date_time('-'), self.nanos / 1_000_000)
    }
}

pub fn unix_now() -> i64 {
    SystemTime::now().duration_since(UNIX_EPOCH).map_or(0, |d| d.as_secs() as i64)
}

/// Random bytes as lower-case hex.
pub fn random_hex<const N: usize>() -> io::Result<String> {
    let mut buf = [0u8; N];
    getrandom::fill(&mut buf).map_err(|e| io::Error::other(e.to_string()))?;
    Ok(buf.iter().map(|b| format!("{b:02x}")).collect())
}

// ── Service token (#4) ──────────────────────────────────────────────────────

/// Carries the service token on requests between local services.
pub const SERVICE_TOKEN_HEADER: &str = "x-6dainas-service-token";
const TOKEN_LEN: usize = 64;
const TOKEN_RELOAD: Duration = Duration::from_secs(2);

/// The per-boot secret that local services prove themselves with.
pub struct ServiceToken {
    file: PathBuf,
    cached: Mutex<(String, Option<Instant>)>,
}

impl ServiceToken {
    /// Reads the token, creating it if no service has done so yet. The file
    /// is published with a hard link, so readers never see a partial token.
    pub fn load_or_create(dir: &Path) -> io::Result<Self> {
        let this = Self::unloaded(dir);
        let token = match this.read() {
            Err(err) if err.kind() == io::ErrorKind::NotFound => {
                fs::create_dir_all(dir)?;
                this.create(dir)?
            }
            other => other?,
        };
        this.store(token);
        Ok(this)
    }

    /// A token that is read when it is first needed.
    pub fn unloaded(dir: &Path) -> Self {
        Self { file: dir.join("service-token"), cached: Mutex::default() }
    }

    fn create(&self, dir: &Path) -> io::Result<String> {
        let token = random_hex::<32>()?;
        let tmp = dir.join(format!(".service-token-{}", random_hex::<8>()?));
        let written = fs::OpenOptions::new()
            .write(true)
            .create_new(true)
            .mode(0o640)
            .open(&tmp)
            .and_then(|mut f| f.write_all(token.as_bytes()).and_then(|()| f.sync_all()))
            // The umask may have removed the group's permission.
            .and_then(|()| chmod(&tmp, 0o640))
            .and_then(|()| fs::hard_link(&tmp, &self.file));
        let _ = fs::remove_file(&tmp);
        match written {
            Ok(()) => Ok(token),
            // Another service was first; use its token.
            Err(err) if err.kind() == io::ErrorKind::AlreadyExists => self.read(),
            Err(err) => Err(err),
        }
    }

    fn read(&self) -> io::Result<String> {
        let token = fs::read_to_string(&self.file)?.trim().to_string();
        if token.len() != TOKEN_LEN {
            return Err(io::Error::other("service token file is malformed"));
        }
        Ok(token)
    }

    fn store(&self, token: String) {
        *lock(&self.cached) = (token, Some(Instant::now()));
    }

    /// The token, read again if that hasn't happened in the last moments.
    pub fn reload(&self) -> String {
        let (cached, at) = lock(&self.cached).clone();
        if !cached.is_empty() && at.is_some_and(|t| t.elapsed() < TOKEN_RELOAD) {
            return cached;
        }
        let token = self.read().unwrap_or(cached);
        self.store(token.clone());
        token
    }

    /// Whether a request comes from another local service or the CLI.
    pub fn trusts(&self, header: &str, client_ip: &str) -> bool {
        if header.is_empty() || !client_ip.parse::<IpAddr>().is_ok_and(is_loopback) {
            return false;
        }
        let mut token = lock(&self.cached).0.clone();
        if token.is_empty() {
            token = self.reload();
        }
        if !token.is_empty() && constant_time_eq(header, &token) {
            return true;
        }
        let fresh = self.reload();
        !fresh.is_empty() && fresh != token && constant_time_eq(header, &fresh)
    }
}

fn constant_time_eq(a: &str, b: &str) -> bool {
    a.len() == b.len()
        && std::hint::black_box(a.bytes().zip(b.bytes()).fold(0, |acc, (x, y)| acc | (x ^ y))) == 0
}

pub fn chmod(path: &Path, mode: u32) -> io::Result<()> {
    use std::os::unix::fs::PermissionsExt;
    fs::set_permissions(path, fs::Permissions::from_mode(mode))
}

pub fn lock<T>(m: &Mutex<T>) -> std::sync::MutexGuard<'_, T> {
    m.lock().unwrap_or_else(|e| e.into_inner())
}

// ── Client address ──────────────────────────────────────────────────────────

/// Whether `ip` is loopback, also when written as an IPv4-mapped address.
pub fn is_loopback(ip: IpAddr) -> bool {
    ip.to_canonical().is_loopback()
}

/// The address of the client behind a request. X-Forwarded-For counts only
/// on loopback connections, and is read from the right: the first address
/// that is not loopback is the client.
pub fn client_ip(peer: IpAddr, headers: &HeaderMap) -> String {
    if is_loopback(peer) {
        let values: Vec<_> = headers.get_all("x-forwarded-for").iter().collect();
        for value in values.iter().rev() {
            for hop in value.as_bytes().rsplit(|b| *b == b',') {
                let hop = String::from_utf8_lossy(hop);
                let hop = hop.trim();
                if hop.is_empty() {
                    continue;
                }
                match hop.trim_matches(['[', ']']).parse::<IpAddr>() {
                    // Not an address: it must not pass for a local caller.
                    Err(_) => return hop.to_string(),
                    Ok(ip) if !is_loopback(ip) => return ip.to_canonical().to_string(),
                    Ok(_) => {}
                }
            }
        }
    }
    peer.to_canonical().to_string()
}

// ── Files the user service writes (#17, #18) ────────────────────────────────

/// A JSON file that is read again when it has changed, checked at most once
/// a second. A missing file is the empty state. If it can't be read or
/// parsed, the last good state stays.
struct WatchedFile<T> {
    path: PathBuf,
    state: Mutex<Watched<T>>,
}

struct Watched<T> {
    value: T,
    checked: Option<Instant>,
    /// Device, inode, size, modification time.
    identity: Option<(u64, u64, u64, i64, i64)>,
}

impl<T: Default + DeserializeOwned> WatchedFile<T> {
    fn new(path: PathBuf) -> Self {
        let state = Watched { value: T::default(), checked: None, identity: None };
        Self { path, state: Mutex::new(state) }
    }

    fn with<R>(&self, read_now: bool, f: impl FnOnce(&T) -> R) -> R {
        let mut s = lock(&self.state);
        if read_now || s.checked.is_none_or(|t| t.elapsed() >= Duration::from_secs(1)) {
            s.checked = Some(Instant::now());
            self.refresh(&mut s);
        }
        f(&s.value)
    }

    fn refresh(&self, s: &mut Watched<T>) {
        let meta = match fs::metadata(&self.path) {
            Ok(meta) => meta,
            Err(err) => {
                if err.kind() == io::ErrorKind::NotFound {
                    (s.value, s.identity) = (T::default(), None);
                }
                return;
            }
        };
        let identity = Some((meta.dev(), meta.ino(), meta.size(), meta.mtime(), meta.mtime_nsec()));
        if identity == s.identity {
            return;
        }
        if let Ok(data) = fs::read(&self.path)
            && let Ok(value) = serde_json::from_slice(&data)
        {
            (s.value, s.identity) = (value, identity);
        }
    }
}

#[derive(Default, Deserialize)]
struct Roles {
    users: Option<HashMap<String, String>>,
}

#[derive(Default, Deserialize)]
struct Revocations {
    /// The lowest token version still accepted for a user.
    users: Option<HashMap<String, i64>>,
    /// Logged-out sessions, and when that can be forgotten.
    sessions: Option<HashMap<String, i64>>,
}

pub struct Accounts {
    roles: WatchedFile<Roles>,
    revocations: WatchedFile<Revocations>,
}

impl Accounts {
    pub fn new(data_dir: &Path) -> Self {
        Self {
            roles: WatchedFile::new(data_dir.join("auth/user-roles.json")),
            revocations: WatchedFile::new(data_dir.join("auth/token-revocations.json")),
        }
    }

    /// Whether the account may use the message bus: the owner and admins
    /// only. None of the routes open to members and guests is on the bus
    /// (`nonAdminRoutes` in pkg/platform/roles.go).
    pub fn is_admin(&self, user: i64) -> bool {
        let role =
            |now| self.roles.with(now, |r| r.users.as_ref().and_then(|u| u.get(&user.to_string())).cloned());
        // An account made in the last second: look again before refusing.
        let role = role(false).or_else(|| role(true));
        matches!(role.as_deref(), Some("owner" | "admin"))
    }

    /// Whether a token with this id (`<version>.<session>`) was revoked.
    pub fn is_revoked(&self, user: i64, token_id: &str) -> bool {
        // Tokens from before #18 have no id: version 0, no session.
        let (version, session) = match token_id.split_once('.') {
            None => (0, ""),
            Some((v, session)) => match v.parse::<i64>() {
                Ok(v) if v >= 0 => (v, session),
                _ => return true,
            },
        };
        self.revocations.with(false, |r| {
            let lowest = r.users.as_ref().and_then(|u| u.get(&user.to_string())).copied();
            if version < lowest.unwrap_or(0) {
                return true;
            }
            let until = r.sessions.as_ref().and_then(|s| s.get(session)).copied();
            !session.is_empty() && until.is_some_and(|until| unix_now() < until)
        })
    }
}

// ── systemd ─────────────────────────────────────────────────────────────────

/// Tells systemd the service is ready. Returns false outside systemd.
pub fn notify_ready() -> io::Result<bool> {
    use std::os::unix::ffi::OsStrExt;
    let Some(path) = env::var_os("NOTIFY_SOCKET") else { return Ok(false) };
    let bytes = path.as_bytes();
    let socket = std::os::unix::net::UnixDatagram::unbound()?;
    if let Some(name) = bytes.strip_prefix(b"@") {
        use std::os::linux::net::SocketAddrExt;
        let addr = std::os::unix::net::SocketAddr::from_abstract_name(name)?;
        socket.send_to_addr(b"READY=1", &addr)?;
    } else {
        CString::new(bytes)?; // no NUL inside
        socket.send_to(b"READY=1", &path)?;
    }
    Ok(true)
}

#[cfg(test)]
pub mod tests {
    use super::*;

    pub fn temp_dir(name: &str) -> PathBuf {
        let dir = env::temp_dir().join(format!("mb-{name}-{}", random_hex::<8>().unwrap()));
        fs::create_dir_all(&dir).unwrap();
        dir
    }

    fn forwarded(values: &[&str]) -> HeaderMap {
        let mut h = HeaderMap::new();
        for v in values {
            h.append("x-forwarded-for", v.parse().unwrap());
        }
        h
    }

    #[test]
    fn client_ip_reads_from_the_right() {
        let local: IpAddr = "127.0.0.1".parse().unwrap();
        let lan: IpAddr = "192.168.1.9".parse().unwrap();
        for (peer, header, want) in [
            (local, vec![], "127.0.0.1"),
            (local, vec!["127.0.0.1, 192.168.1.5"], "192.168.1.5"),
            (local, vec!["192.168.1.5, 127.0.0.1"], "192.168.1.5"),
            (local, vec!["10.0.0.1", "192.168.1.5"], "192.168.1.5"),
            (local, vec!["unknown, ::1"], "unknown"),
            (local, vec!["[2001:db8::1]"], "2001:db8::1"),
            (local, vec!["::ffff:127.0.0.1"], "127.0.0.1"),
            (lan, vec!["127.0.0.1"], "192.168.1.9"),
        ] {
            assert_eq!(client_ip(peer, &forwarded(&header)), want, "{peer} {header:?}");
        }
    }

    #[test]
    fn service_token_needs_loopback_and_the_right_value() {
        let dir = temp_dir("token");
        let token = ServiceToken::load_or_create(&dir).unwrap();
        let value = token.reload();
        assert_eq!(value.len(), 64);
        assert_eq!(fs::metadata(dir.join("service-token")).unwrap().mode() & 0o777, 0o640);
        assert_eq!(ServiceToken::load_or_create(&dir).unwrap().reload(), value);
        assert!(token.trusts(&value, "127.0.0.1") && token.trusts(&value, "::1"));
        assert!(!token.trusts(&value, "192.168.1.5"));
        assert!(!token.trusts(&value, "unknown"));
        assert!(!token.trusts("", "127.0.0.1"));
        assert!(!token.trusts("not-the-token", "127.0.0.1"));
        assert_eq!(fs::read_dir(&dir).unwrap().count(), 1, "no temporary file is left");
    }

    #[test]
    fn roles_and_revocations() {
        let dir = temp_dir("roles");
        fs::create_dir(dir.join("auth")).unwrap();
        let accounts = Accounts::new(&dir);
        assert!(!accounts.is_admin(1));
        // Accounts without a role are looked up again at once.
        fs::write(
            dir.join("auth/user-roles.json"),
            r#"{"users":{"1":"owner","2":"admin","3":"member","4":"guest","5":"user"}}"#,
        )
        .unwrap();
        let admins: Vec<i64> = (0..7).filter(|id| accounts.is_admin(*id)).collect();
        assert_eq!(admins, [1, 2]);

        fs::write(
            dir.join("auth/token-revocations.json"),
            format!(r#"{{"users":{{"1":2}},"sessions":{{"out":{},"old":5}}}}"#, unix_now() + 60),
        )
        .unwrap();
        for (id, token, revoked) in [
            (1, "1.a", true),
            (1, "", true),
            (1, "2.a", false),
            (1, "2.out", true),
            (1, "2.old", false),
            (2, "", false),
            (2, "x.a", true),
            (2, "-1.a", true),
        ] {
            assert_eq!(accounts.is_revoked(id, token), revoked, "{id} {token}");
        }
    }
}
