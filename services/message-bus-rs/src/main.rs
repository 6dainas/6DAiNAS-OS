//! The 6DAiNAS message bus: takes events and actions from the services and
//! delivers them to subscribers. A Rust pilot of `services/message-bus`,
//! with the same API, files and sockets.

mod auth;
mod bus;
mod cards;
mod client;
mod config;
mod http;
mod logger;
mod platform;
mod socketio;

use std::error::Error;
use std::net::IpAddr;
use std::os::unix::fs::{FileTypeExt, OpenOptionsExt};
use std::path::{Path, PathBuf};
use std::process::ExitCode;
use std::sync::Arc;
use std::time::Duration;
use std::{env, fs, io};

use hyper::server::conn::http1;
use hyper::service::service_fn;
use hyper_util::rt::{TokioIo, TokioTimer};
use tokio::io::{AsyncRead, AsyncWrite};
use tokio::net::{TcpListener, UnixListener};
use tokio::signal::unix::{SignalKind, signal};
use tokio::sync::watch;

use crate::http::{API_PATH, App};

/// How long requests may take to finish after a stop was asked for.
const SHUTDOWN_TIMEOUT: Duration = Duration::from_secs(20);
/// Longer than the 90 seconds after which Go's HTTP client drops an idle
/// connection, so that it is never closed just as a request is sent on it.
const IDLE_TIMEOUT: Duration = Duration::from_secs(120);

/// Set by the release build, like the Go services' version.
const VERSION: &str = match option_env!("MESSAGE_BUS_VERSION") {
    Some(version) => version,
    None => env!("CARGO_PKG_VERSION"),
};

fn main() -> ExitCode {
    let mut config_path = platform::config_dir().join("message-bus.conf");
    let mut args = env::args_os().skip(1);
    while let Some(arg) = args.next() {
        match (arg.to_str(), args.next()) {
            (Some("-v" | "--v"), _) => {
                println!("v{VERSION}");
                return ExitCode::SUCCESS;
            }
            (Some("-c" | "--c"), Some(path)) => config_path = PathBuf::from(path),
            _ => {
                eprintln!("Usage: 6dainas-message-bus [-c config file] [-v]");
                return ExitCode::from(2);
            }
        }
    }

    // One thread is plenty: a request takes microseconds, and the disk work
    // has its own threads.
    let result = tokio::runtime::Builder::new_current_thread()
        .enable_all()
        .build()
        .map_err(Into::into)
        .and_then(|runtime| runtime.block_on(run(&config_path)));
    let code = match result {
        Ok(()) => {
            info!("MessageBus service stopped");
            ExitCode::SUCCESS
        }
        Err(err) => {
            error!("MessageBus service stopped with an error", "error": err.to_string());
            ExitCode::FAILURE
        }
    };
    logger::flush();
    code
}

async fn run(config_path: &Path) -> Result<(), Box<dyn Error>> {
    let mut terminate = signal(SignalKind::terminate())?;
    let mut interrupt = signal(SignalKind::interrupt())?;

    let config = config::Config::load(config_path)?;
    logger::init(&config.log_path, &config.log_name, &config.log_ext);
    fs::create_dir_all(&config.runtime_path)?;

    let token_dir = platform::runtime_dir();
    let token = platform::ServiceToken::load_or_create(&token_dir).unwrap_or_else(|err| {
        error!(
            "failed to load the service token; calls to other services will be rejected",
            "error": err.to_string()
        );
        platform::ServiceToken::unloaded(&token_dir)
    });
    let app = Arc::new(App {
        auth: auth::Auth::new(&config.runtime_path, &platform::data_dir(), token),
        event_types: Default::default(),
        action_types: Default::default(),
        events: bus::Broker::new("event"),
        actions: bus::Broker::new("action"),
        socket_io: Default::default(),
        cards: cards::Cards::open(&config.db_path.join("message-bus/message-bus.db"))?,
    });
    app.event_types.register("ysk", "ysk:card:upsert", []);
    app.event_types.register("ysk", "ysk:card:delete", []);
    // The frontend's own event. Nothing else registers it.
    app.event_types.register("casaos-ui", "casaos-ui:app:mircoapp_communicate", []);

    let tcp = TcpListener::bind("127.0.0.1:0").await?;
    let unix = listen_unix(&config.runtime_path.join("message-bus.sock"))?;
    let address = format!("http://{}", tcp.local_addr()?);

    let background = {
        let (app, address) = (app.clone(), address.clone());
        let management = config.runtime_path.join("management.url");
        tokio::spawn(async move {
            let doc_path = format!("/doc{API_PATH}");
            let paths = [API_PATH, &doc_path];
            tokio::join!(
                client::keep_registered(&management, &app.auth.token, &address, &paths),
                app.socket_io.expire(),
            )
        })
    };

    write_address(&config.runtime_path.join("message-bus.url"), &address)?;
    match platform::notify_ready() {
        Ok(true) => info!("Notified systemd that message bus service is ready"),
        Ok(false) => info!("This process is not running as a systemd service."),
        Err(err) => {
            error!("Failed to notify systemd that message bus service is ready", "error": err.to_string())
        }
    }
    info!("MessageBus service is listening...", "address": address);

    // Each connection holds a receiver: a change tells it to finish, and
    // `closed` waits for all of them.
    let stop = watch::Sender::new(());
    loop {
        let accepted = tokio::select! {
            _ = terminate.recv() => break,
            _ = interrupt.recv() => break,
            c = tcp.accept() => c.map(|(stream, peer)| {
                let _ = stream.set_nodelay(true);
                serve(stream, Some(peer.ip()), &app, stop.subscribe());
            }),
            c = unix.accept() => c.map(|(stream, _)| serve(stream, None, &app, stop.subscribe())),
        };
        if let Err(err) = accepted {
            // Out of file descriptors, for example: don't spin.
            error!("accept failed", "error": err.to_string());
            tokio::time::sleep(Duration::from_millis(100)).await;
        }
    }

    background.abort();
    drop((tcp, unix));
    app.events.close();
    app.actions.close();
    app.socket_io.close_all();
    stop.send_replace(());
    if tokio::time::timeout(SHUTDOWN_TIMEOUT, stop.closed()).await.is_err() {
        return Err("requests were still running at the deadline".into());
    }
    Ok(())
}

fn serve<S>(stream: S, peer: Option<IpAddr>, app: &Arc<App>, mut stop: watch::Receiver<()>)
where
    S: AsyncRead + AsyncWrite + Unpin + Send + 'static,
{
    let app = app.clone();
    let connection = http1::Builder::new()
        .timer(TokioTimer::new())
        .header_read_timeout(IDLE_TIMEOUT)
        .serve_connection(TokioIo::new(stream), service_fn(move |request| app.clone().handle(request, peer)))
        .with_upgrades();
    tokio::spawn(async move {
        let mut connection = std::pin::pin!(connection);
        // An error here is a client that went away.
        tokio::select! {
            _ = &mut connection => return,
            _ = stop.changed() => connection.as_mut().graceful_shutdown(),
        }
        let _ = connection.await;
    });
}

/// Listens on a unix socket for root and the 6dainas group. A socket left by
/// an earlier run is replaced; any other file is an error (#24).
fn listen_unix(path: &Path) -> io::Result<UnixListener> {
    match fs::symlink_metadata(path) {
        Ok(meta) if meta.file_type().is_socket() => fs::remove_file(path)?,
        Ok(_) => return Err(io::Error::other(format!("{} exists and is not a socket", path.display()))),
        Err(err) if err.kind() == io::ErrorKind::NotFound => {}
        Err(err) => return Err(err),
    }
    let listener = UnixListener::bind(path)?;
    platform::chmod(path, 0o660)?;
    Ok(listener)
}

/// Publishes the address for the other services, readable by their group.
fn write_address(path: &Path, address: &str) -> io::Result<()> {
    let mut file = fs::OpenOptions::new().write(true).create(true).truncate(true).mode(0o640).open(path)?;
    io::Write::write_all(&mut file, address.as_bytes())
}
