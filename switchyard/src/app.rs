//! Listens for each service on its own port, so the edge only gets another name for them.

use std::{
    convert::Infallible,
    net::{IpAddr, Ipv4Addr, Ipv6Addr},
    pin::pin,
    sync::{Arc, atomic::Ordering},
    time::Duration,
};

use hyper::{Request, Response, body::Incoming, server::conn::http1, service::service_fn};
use hyper_util::rt::{TokioIo, TokioTimer};
use tokio::{
    net::TcpListener,
    signal::unix::{SignalKind, signal},
    sync::{mpsc, watch},
    task::JoinSet,
};

use crate::{config::Config, log, proxy::Proxy, registry::Registry, state::State};

const STATE_PORT: u16 = 4005;
/// Longer than the edge keeps a connection that nobody uses, so that it does not send into one that just ends.
const IDLE: Duration = Duration::from_secs(150);
/// How long requests may still run after the stop.
const LAST: Duration = Duration::from_secs(10);

pub async fn run() -> Result<(), String> {
    let config = Config::from_env()?;
    let state = Arc::new(State::new().map_err(|error| error.to_string())?);
    let registry = Arc::new(Registry::from_postgres(config.list));
    let (stop, stopped) = watch::channel(());
    let mut all = JoinSet::new();
    for service in config.services {
        let listener = listen(service.port).await?;
        let proxy = Arc::new(Proxy::new(service, registry.clone(), state.clone()));
        all.spawn(serve(listener, stopped.clone(), move |request, from| {
            let proxy = proxy.clone();
            async move { proxy.answer(request, from).await }
        }));
    }
    let states = state.clone();
    all.spawn(serve(listen(STATE_PORT).await?, stopped, move |request, _| {
        let response = states.answer(&request);
        async move { response }
    }));

    let mut terminate = signal(SignalKind::terminate()).map_err(|error| error.to_string())?;
    tokio::select! {
        _ = terminate.recv() => {}
        _ = tokio::signal::ctrl_c() => {}
    }
    state.stopping.store(true, Ordering::Relaxed);
    tokio::time::sleep(config.shutdown_delay).await;
    drop(stop);
    all.join_all().await;
    Ok(())
}

async fn listen(port: u16) -> Result<TcpListener, String> {
    // The first one takes both kinds of address, and a machine may be without it.
    let listener = match TcpListener::bind((Ipv6Addr::UNSPECIFIED, port)).await {
        Ok(listener) => Ok(listener),
        Err(_) => TcpListener::bind((Ipv4Addr::UNSPECIFIED, port)).await,
    };
    listener.map_err(|error| format!("port {port}: {error}"))
}

/// Answers until the sender of `stopped` is gone, and ends the requests that run.
pub async fn serve<H, F, B>(listener: TcpListener, mut stopped: watch::Receiver<()>, handle: H)
where
    H: Fn(Request<Incoming>, IpAddr) -> F + Clone + Send + 'static,
    F: Future<Output = Response<B>> + Send + 'static,
    B: hyper::body::Body + Send + 'static,
    B::Data: Send,
    B::Error: Into<Box<dyn std::error::Error + Send + Sync>>,
{
    // Closed when every connection is gone.
    let (running, mut none_left) = mpsc::channel::<()>(1);
    loop {
        let (stream, from) = tokio::select! {
            accepted = listener.accept() => match accepted {
                Ok(accepted) => accepted,
                Err(error) => {
                    // Such as no file handle left. It may have one again soon.
                    log::error("a connection failed", error);
                    tokio::time::sleep(Duration::from_millis(100)).await;
                    continue;
                }
            },
            _ = stopped.changed() => break,
        };
        let _ = stream.set_nodelay(true);
        let handle = handle.clone();
        let service = service_fn(move |request| {
            let answer = handle(request, from.ip());
            async move { Ok::<_, Infallible>(answer.await) }
        });
        let (mut stopped, running) = (stopped.clone(), running.clone());
        tokio::spawn(async move {
            let _running = running;
            let mut connection = pin!(
                http1::Builder::new()
                    .timer(TokioTimer::new())
                    .header_read_timeout(IDLE)
                    .serve_connection(TokioIo::new(stream), service)
                    .with_upgrades()
            );
            // It ends with an error each time that a caller leaves early.
            tokio::select! {
                _ = connection.as_mut() => {}
                _ = stopped.changed() => {
                    connection.as_mut().graceful_shutdown();
                    let _ = connection.await;
                }
            }
        });
    }
    drop((listener, running));
    let _ = tokio::time::timeout(LAST, none_left.recv()).await;
}
