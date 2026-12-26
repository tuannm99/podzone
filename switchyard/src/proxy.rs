//! Sends requests to one service, which every cell has.

use std::{
    collections::HashMap,
    error::Error,
    fmt,
    net::IpAddr,
    pin::Pin,
    sync::Arc,
    task::{Context, Poll},
    time::Duration,
};

use http_body_util::{BodyExt, Either, Full, Limited};
use hyper::{
    HeaderMap, Method, Request, Response, StatusCode, Uri,
    body::{Body, Bytes, Frame, Incoming, SizeHint},
    header::{self, HeaderName, HeaderValue},
    http::{request::Parts, uri::Authority},
};
use hyper_util::{
    client::legacy::{Client, connect::HttpConnector},
    rt::{TokioExecutor, TokioIo, TokioTimer},
};
use tokio::sync::{OwnedSemaphorePermit, Semaphore};

use crate::{
    config::{self, DEFAULT_CELL},
    log,
    registry::{Registry, parse},
    state::{Measure, State},
};

/// With this header a cell names the workspace that it does not serve.
const ELSEWHERE: &str = "x-tenant-elsewhere";
/// The largest body that is kept, to send it again to another cell.
const REPLAYABLE: u64 = 1 << 20;
/// How much of them all requests together keep. Beyond it a request is sent once only.
const REPLAYABLE_ALL: usize = 64 << 20;
/// The most requests at a time to one service of one cell. More are refused and do not wait here, as a cell that hangs
/// would take the memory of all others.
pub const PER_CELL: usize = 1000;

const FORWARDED_FOR: HeaderName = HeaderName::from_static("x-forwarded-for");

/// What goes to a cell: a body that is kept, or one that goes on as it comes.
type Sent = Either<Full<Bytes>, Incoming>;

pub struct Proxy {
    name: &'static str,
    registry: Arc<Registry>,
    state: Arc<State>,
    cells: HashMap<String, Cell>,
    kept: Arc<Semaphore>,
    client: Client<HttpConnector, Sent>,
}

struct Cell {
    at: Authority,
    places: Arc<Semaphore>,
}

#[derive(Debug)]
enum Failure {
    /// No cell serves this workspace right now.
    Moving,
    /// The caller sent something that is no request.
    Bad,
    Away(String),
}

impl fmt::Display for Failure {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            Self::Moving => f.write_str("no cell serves this workspace right now"),
            Self::Bad => f.write_str("this is no request"),
            Self::Away(why) => f.write_str(why),
        }
    }
}

impl Proxy {
    pub fn new(service: config::Service, registry: Arc<Registry>, state: Arc<State>) -> Self {
        let mut connector = HttpConnector::new();
        connector.set_connect_timeout(Some(Duration::from_secs(3)));
        connector.set_keepalive(Some(Duration::from_secs(30)));
        // A pod whose node lost its power says nothing, and its connections would stay for minutes. The kernel of the pod
        // answers this and not the program, so a slow request does not count.
        #[cfg(target_os = "linux")]
        connector.set_tcp_user_timeout(Some(Duration::from_secs(10)));
        connector.set_nodelay(true);
        let client = Client::builder(TokioExecutor::new())
            .pool_timer(TokioTimer::new())
            .pool_idle_timeout(Duration::from_secs(60))
            .pool_max_idle_per_host(PER_CELL)
            .build(connector);
        let cells = service.cells.into_iter();
        Self {
            name: service.name,
            registry,
            state,
            cells: cells.map(|(name, at)| (name, Cell { at, places: Arc::new(Semaphore::new(PER_CELL)) })).collect(),
            kept: Arc::new(Semaphore::new(REPLAYABLE_ALL)),
            client,
        }
    }

    pub async fn answer(&self, request: Request<Incoming>, from: IpAddr) -> Response<Answer> {
        let mut measure = self.state.measure(self.name, request.method());
        let path = request.uri().path().to_string();
        let id = request.headers().get("x-request-id").and_then(|id| id.to_str().ok()).unwrap_or_default().to_string();
        let (response, place) = match self.forward(request, from).await {
            Ok((response, place)) => (response.map(Either::Left), Some(place)),
            Err(failure) => {
                if let Failure::Away(_) = &failure {
                    log::failed("a cell does not answer", &id, format!("{}{path}: {failure}", self.name));
                }
                (refusal(&failure).map(Either::Right), None)
            }
        };
        measure.status = response.status().as_u16();
        response.map(|body| Answer { body, _until_sent: (place, measure) })
    }

    /// Sends a request to the cell of its workspace, and once more when that one says that the workspace is in another
    /// cell. It did nothing with the request then.
    async fn forward(
        &self,
        mut request: Request<Incoming>,
        from: IpAddr,
    ) -> Result<(Response<Incoming>, OwnedSemaphorePermit), Failure> {
        // The service finds the workspace by the address that the caller used.
        if let Some(host) = request.uri().authority().and_then(|host| HeaderValue::from_str(host.as_str()).ok()) {
            request.headers_mut().insert(header::HOST, host);
        }
        let host = request.headers().get(header::HOST).and_then(|host| host.to_str().ok()).unwrap_or_default();
        let found = self.registry.find(request.headers(), host).await;
        let (mut tenant, cell) = found.map_err(|why| Failure::Away(why.to_string()))?;
        let name = cell.as_deref().unwrap_or(DEFAULT_CELL);

        let caller = request.headers().contains_key(header::UPGRADE).then(|| hyper::upgrade::on(&mut request));
        let (mut head, body) = request.into_parts();
        let upgrade = strip(&mut head.headers);
        let caller = caller.filter(|_| upgrade.is_some());
        if let Some(protocol) = upgrade {
            head.headers.insert(header::UPGRADE, protocol);
            head.headers.insert(header::CONNECTION, HeaderValue::from_static("upgrade"));
        }
        forwarded_for(&mut head.headers, from);

        // A body that is small enough is kept, so that it can be sent twice.
        let size = body.size_hint().exact();
        let room = size.filter(|size| *size <= REPLAYABLE);
        let room = room.and_then(|size| self.kept.clone().try_acquire_many_owned(size as u32).ok());
        let mut kept = None;
        let first = if room.is_some() {
            let bytes = body.collect().await.map_err(|_| Failure::Bad)?.to_bytes();
            kept = Some(bytes.clone());
            Either::Left(Full::new(bytes))
        } else {
            Either::Right(body)
        };

        let (response, place) = match self.send(name, &head, first).await {
            Err((_, true)) if kept.as_ref().is_some_and(Bytes::is_empty) && head.method.is_safe() => {
                self.send(name, &head, Either::Left(Full::default())).await
            }
            other => other,
        }
        .map_err(|(failure, _)| failure)?;
        if response.status() != StatusCode::MISDIRECTED_REQUEST {
            return self.finish(response, place, caller);
        }

        let named = response.headers().get(ELSEWHERE).and_then(|id| parse(id.to_str().ok()?));
        tenant = named.or(tenant);
        // Reading it to its end leaves the connection for others.
        let _ = Limited::new(response.into_body(), 64 << 10).collect().await;
        drop(place);
        let (Some(tenant), Some(bytes)) = (tenant, kept) else {
            return Err(Failure::Moving);
        };
        let other = self.registry.again(tenant).await.map_err(|why| Failure::Away(why.to_string()))?;
        // The same one: the workspace moved a moment ago, and that cell did not hear of it.
        let other = other.filter(|other| other != name && self.cells.contains_key(other)).ok_or(Failure::Moving)?;
        let sent = self.send(&other, &head, Either::Left(Full::new(bytes))).await;
        let (response, place) = sent.map_err(|(failure, _)| failure)?;
        if response.status() == StatusCode::MISDIRECTED_REQUEST {
            return Err(Failure::Moving);
        }
        self.finish(response, place, caller)
    }

    /// Sends to a cell. An error says whether the cell only closed a connection that had been idle.
    async fn send(
        &self,
        name: &str,
        head: &Parts,
        body: Sent,
    ) -> Result<(Response<Incoming>, OwnedSemaphorePermit), (Failure, bool)> {
        let away = |why: String| (Failure::Away(format!("cell {name}: {why}")), false);
        let cell = self.cells.get(name).ok_or_else(|| away("it has no address here".into()))?;
        let place = cell.places.clone().try_acquire_owned();
        let place = place.map_err(|_| away("it has too many requests".into()))?;
        let path = head.uri.path_and_query().filter(|_| head.method != Method::CONNECT).cloned();
        let at = Uri::builder().scheme("http").authority(cell.at.clone());
        let at = at.path_and_query(path.ok_or((Failure::Bad, false))?).build();
        let mut request = Request::new(body);
        *request.method_mut() = head.method.clone();
        *request.uri_mut() = at.map_err(|_| (Failure::Bad, false))?;
        *request.headers_mut() = head.headers.clone();
        match self.client.request(request).await {
            Ok(response) => Ok((response, place)),
            Err(error) => Err((away(reasons(&error)).0, closed(&error))),
        }
    }

    fn finish(
        &self,
        mut response: Response<Incoming>,
        place: OwnedSemaphorePermit,
        caller: Option<hyper::upgrade::OnUpgrade>,
    ) -> Result<(Response<Incoming>, OwnedSemaphorePermit), Failure> {
        let upgrade = strip(response.headers_mut());
        if response.status() != StatusCode::SWITCHING_PROTOCOLS {
            return Ok((response, place));
        }
        let (Some(caller), Some(protocol)) = (caller, upgrade) else {
            return Err(Failure::Away("it changes the protocol and nobody asked".into()));
        };
        let service = hyper::upgrade::on(&mut response);
        response.headers_mut().insert(header::UPGRADE, protocol);
        response.headers_mut().insert(header::CONNECTION, HeaderValue::from_static("upgrade"));
        // The request ends with this answer, and the connection keeps a place of its own.
        let own = place.semaphore().clone().try_acquire_owned();
        let own = own.map_err(|_| Failure::Away("it has too many requests".into()))?;
        tokio::spawn(async move {
            let _own = own;
            if let (Ok(caller), Ok(service)) = tokio::join!(caller, service) {
                // It ends when one of them leaves.
                let _ = tokio::io::copy_bidirectional(&mut TokioIo::new(caller), &mut TokioIo::new(service)).await;
            }
        });
        Ok((response, place))
    }
}

/// Takes out the headers that are only for the next one on the way. The result is the protocol to change to, if any.
fn strip(headers: &mut HeaderMap) -> Option<HeaderValue> {
    let mut named = Vec::new();
    let mut upgrades = false;
    for line in headers.get_all(header::CONNECTION) {
        for name in line.to_str().unwrap_or_default().split(',').map(str::trim) {
            upgrades |= name.eq_ignore_ascii_case("upgrade");
            named.extend(HeaderName::from_bytes(name.as_bytes()));
        }
    }
    let upgrade = headers.remove(header::UPGRADE).filter(|_| upgrades);
    for name in named {
        headers.remove(name);
    }
    const ONE_HOP: [HeaderName; 8] = [
        header::CONNECTION,
        HeaderName::from_static("keep-alive"),
        HeaderName::from_static("proxy-connection"),
        header::PROXY_AUTHENTICATE,
        header::PROXY_AUTHORIZATION,
        header::TE,
        header::TRAILER,
        header::TRANSFER_ENCODING,
    ];
    for name in ONE_HOP {
        headers.remove(name);
    }
    upgrade
}

/// Keeps what the proxies in front said about the caller, and adds the last one, as each does.
fn forwarded_for(headers: &mut HeaderMap, from: IpAddr) {
    let mut all = Vec::new();
    for line in headers.get_all(FORWARDED_FOR) {
        all.extend_from_slice(line.as_bytes());
        all.extend_from_slice(b", ");
    }
    all.extend_from_slice(from.to_canonical().to_string().as_bytes());
    if let Ok(value) = HeaderValue::from_bytes(&all) {
        headers.insert(FORWARDED_FOR, value);
    }
}

fn refusal(failure: &Failure) -> Response<Full<Bytes>> {
    let (status, code, message) = match failure {
        Failure::Bad => (StatusCode::BAD_REQUEST, "bad_request", "This is no request that can be sent on."),
        Failure::Moving => {
            (StatusCode::SERVICE_UNAVAILABLE, "tenant_unavailable", "This workspace moves right now. Try again.")
        }
        Failure::Away(_) => {
            (StatusCode::SERVICE_UNAVAILABLE, "tenant_unavailable", "The service does not answer right now. Try again.")
        }
    };
    let body = serde_json::json!({"error": {"code": code, "message": message}}).to_string();
    let mut response = Response::new(Full::new(body.into()));
    *response.status_mut() = status;
    response.headers_mut().insert(header::CONTENT_TYPE, HeaderValue::from_static("application/json"));
    if status == StatusCode::SERVICE_UNAVAILABLE {
        response.headers_mut().insert(header::RETRY_AFTER, HeaderValue::from_static("5"));
    }
    response
}

fn chain<'a>(error: &'a (dyn Error + 'static)) -> impl Iterator<Item = &'a (dyn Error + 'static)> {
    std::iter::successors(Some(error), |error| (*error).source())
}

fn reasons(error: &(dyn Error + 'static)) -> String {
    chain(error).map(ToString::to_string).collect::<Vec<_>>().join(": ")
}

fn closed(error: &(dyn Error + 'static)) -> bool {
    chain(error).any(|error| {
        error.downcast_ref::<hyper::Error>().is_some_and(hyper::Error::is_incomplete_message)
            || error.downcast_ref::<std::io::Error>().is_some_and(|e| e.kind() == std::io::ErrorKind::ConnectionReset)
    })
}

/// A body with what ends when the caller has all of it.
pub struct Answer {
    body: Either<Incoming, Full<Bytes>>,
    _until_sent: (Option<OwnedSemaphorePermit>, Measure),
}

impl Body for Answer {
    type Data = Bytes;
    type Error = Box<dyn Error + Send + Sync>;

    fn poll_frame(
        mut self: Pin<&mut Self>,
        cx: &mut Context<'_>,
    ) -> Poll<Option<Result<Frame<Self::Data>, Self::Error>>> {
        Pin::new(&mut self.body).poll_frame(cx)
    }

    fn is_end_stream(&self) -> bool {
        self.body.is_end_stream()
    }

    fn size_hint(&self) -> SizeHint {
        self.body.size_hint()
    }
}
