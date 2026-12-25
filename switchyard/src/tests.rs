//! The whole way from a caller to a cell and back, over real connections.

use std::{
    collections::HashMap,
    net::SocketAddr,
    sync::{
        Arc, Mutex,
        atomic::{AtomicBool, AtomicUsize, Ordering},
    },
    time::Duration,
};

use base64::{Engine, prelude::BASE64_URL_SAFE_NO_PAD};
use http_body_util::{BodyExt, Full};
use hyper::{Request, Response, StatusCode, body::Bytes, body::Incoming, header};
use hyper_util::rt::TokioIo;
use tokio::{
    io::{AsyncReadExt, AsyncWriteExt},
    net::{TcpListener, TcpStream},
    sync::{Notify, watch},
};
use uuid::Uuid;

use crate::{
    app,
    config::Service,
    proxy::{PER_CELL, Proxy},
    registry::{Memory, Registry},
    state::State,
};

/// The list of workspaces.
#[derive(Default)]
struct List {
    hosts: Mutex<HashMap<String, Uuid>>,
    cells: Mutex<HashMap<Uuid, String>>,
    down: AtomicBool,
    asked: AtomicUsize,
}

impl List {
    fn answer<V>(&self, value: Option<V>) -> Result<Option<V>, Arc<str>> {
        self.asked.fetch_add(1, Ordering::SeqCst);
        if self.down.load(Ordering::SeqCst) { Err("down".into()) } else { Ok(value) }
    }

    fn registry(self: &Arc<Self>) -> Registry {
        let (hosts, cells) = (self.clone(), self.clone());
        Registry::new(
            Memory::new(move |host: String| {
                let answer = hosts.answer(hosts.hosts.lock().unwrap().get(&host).copied());
                async move { answer }
            }),
            Memory::new(move |tenant: Uuid| {
                let answer = cells.answer(cells.cells.lock().unwrap().get(&tenant).cloned());
                async move { answer }
            }),
        )
    }
}

async fn listen<H, F>(handle: H) -> SocketAddr
where
    H: Fn(Request<Incoming>) -> F + Clone + Send + 'static,
    F: Future<Output = Response<Full<Bytes>>> + Send + 'static,
{
    let listener = TcpListener::bind("127.0.0.1:0").await.unwrap();
    let at = listener.local_addr().unwrap();
    let (stop, stopped) = watch::channel(());
    tokio::spawn(async move {
        let _stop = stop;
        app::serve(listener, stopped, move |request, _| handle(request)).await;
    });
    at
}

fn text(text: impl Into<Bytes>) -> Response<Full<Bytes>> {
    Response::new(Full::new(text.into()))
}

/// A service of a cell that serves only one workspace, and says what it got.
async fn stand(name: &'static str, serves: Arc<Mutex<Option<Uuid>>>, means: Uuid) -> SocketAddr {
    listen(move |request| {
        let here = *serves.lock().unwrap() == Some(means);
        async move {
            let (head, body) = request.into_parts();
            let body = body.collect().await.unwrap().to_bytes();
            if !here {
                let response = Response::builder().status(421).header("X-Tenant-Elsewhere", means.to_string());
                return response.body(Full::default()).unwrap();
            }
            let get = |name: &str| head.headers.get(name).map_or("", |value| value.to_str().unwrap()).to_string();
            let mut names: Vec<_> = head.headers.keys().map(|name| name.as_str()).collect();
            names.sort();
            let mut response = text(format!(
                "{name} {} {} {} {} [{}] {}",
                head.method,
                head.uri,
                get("host"),
                get("x-forwarded-for"),
                names.join(" "),
                String::from_utf8_lossy(&body[..body.len().min(20)]),
            ));
            response.headers_mut().insert(header::CONNECTION, "x-private".parse().unwrap());
            response.headers_mut().insert("x-private", "1".parse().unwrap());
            response
        }
    })
    .await
}

struct Stack {
    at: SocketAddr,
    state: Arc<State>,
    _stop: watch::Sender<()>,
}

async fn stack(list: &Arc<List>, cells: &[(&str, SocketAddr)]) -> Stack {
    let state = Arc::new(State::new().unwrap());
    let cells = cells.iter().map(|(name, at)| (name.to_string(), at.to_string().parse().unwrap())).collect();
    let service = Service { name: "podzone", port: 0, cells };
    let proxy = Arc::new(Proxy::new(service, Arc::new(list.registry()), state.clone()));
    let listener = TcpListener::bind("127.0.0.1:0").await.unwrap();
    let at = listener.local_addr().unwrap();
    let (stop, stopped) = watch::channel(());
    tokio::spawn(app::serve(listener, stopped, move |request, from| {
        let proxy = proxy.clone();
        async move { proxy.answer(request, from).await }
    }));
    Stack { at, state, _stop: stop }
}

impl Stack {
    /// The status and the whole answer.
    async fn ask(&self, host: &str, headers: &str, body: &str) -> (u16, String) {
        let length = body.len();
        self.raw(&format!(
            "POST /x?y=1 HTTP/1.1\r\nHost: {host}\r\nConnection: close\r\nX-Forwarded-For: 1.2.3.4\r\n{headers}Content-Length: {length}\r\n\r\n{body}"
        ))
        .await
    }

    async fn raw(&self, request: &str) -> (u16, String) {
        let mut stream = TcpStream::connect(self.at).await.unwrap();
        stream.write_all(request.as_bytes()).await.unwrap();
        let mut answer = String::new();
        stream.read_to_string(&mut answer).await.unwrap();
        (answer[9..12].parse().unwrap(), answer)
    }
}

const GOT: &str = "[content-length host x-forwarded-for] hello";

#[tokio::test]
async fn a_request_goes_to_the_cell_of_its_workspace() {
    let (acme, other) = (Uuid::from_u128(1), Uuid::from_u128(2));
    let list = Arc::new(List::default());
    list.hosts.lock().unwrap().insert("acme.example.com".into(), acme);
    list.cells.lock().unwrap().extend([(acme, "b".to_string()), (other, "default".to_string())]);
    let (in_default, in_b) = (Arc::new(Mutex::new(None)), Arc::new(Mutex::new(Some(acme))));
    let default = stand("default", in_default.clone(), acme).await;
    let b = stand("b", in_b.clone(), acme).await;
    let stack = stack(&list, &[("default", default), ("b", b)]).await;

    let want = format!("b POST /x?y=1 acme.example.com 1.2.3.4, 127.0.0.1 {GOT}");
    let (status, answer) = stack.ask("acme.example.com", "", "hello").await;
    assert_eq!(status, 200);
    assert!(answer.ends_with(&want), "{answer}");
    assert!(!answer.contains("x-private"), "{answer}");
    let before = list.asked.load(Ordering::SeqCst);
    assert!(stack.ask("acme.example.com", "", "hello").await.1.ends_with(&want));
    assert_eq!(list.asked.load(Ordering::SeqCst), before, "it is remembered");

    let claims = BASE64_URL_SAFE_NO_PAD.encode(format!(r#"{{"tenantId":"{acme}"}}"#));
    for header in [
        format!("Authorization: Bearer x.{claims}.x\r\n"),
        format!("Cookie: a=b; metap_session=x.{claims}.x\r\n"),
        format!("X-Tenant-ID: {acme}\r\n"),
    ] {
        let answer = stack.ask("nobody.example.com", &header, "").await.1;
        assert!(answer.contains("\r\n\r\nb POST"), "{header} {answer}");
    }

    // The cell knows better whose request it is, such as from the body of a sign-in.
    let header = format!("X-Tenant-ID: {other}\r\n");
    let answer = stack.ask("nobody.example.com", &header, "hello").await.1;
    assert!(answer.contains("\r\n\r\nb POST") && answer.ends_with(" hello"), "{answer}");

    // The list is away: what is known goes on.
    list.down.store(true, Ordering::SeqCst);
    assert_eq!(stack.ask("acme.example.com", "", "").await.0, 200);
    let (status, answer) = stack.ask("new.example.com", "", "").await;
    assert_eq!(status, 503);
    assert!(answer.contains(r#""code":"tenant_unavailable""#), "{answer}");
    list.down.store(false, Ordering::SeqCst);

    // The workspace moves. Nobody serves it at first.
    *in_b.lock().unwrap() = None;
    let (status, answer) = stack.ask("acme.example.com", "", "hello").await;
    assert_eq!(status, 503);
    assert!(answer.contains("retry-after: 5") && !answer.contains("elsewhere"), "{answer}");
    list.cells.lock().unwrap().insert(acme, "default".into());
    *in_default.lock().unwrap() = Some(acme);
    let answer = stack.ask("acme.example.com", "", "hello").await.1;
    assert!(answer.contains("\r\n\r\ndefault POST") && answer.ends_with(" hello"), "sent again: {answer}");

    let text = stack.state.answer(&Request::get("/metrics").body(()).unwrap());
    let text = String::from_utf8(text.into_body().collect().await.unwrap().to_bytes().to_vec()).unwrap();
    assert!(text.contains(r#"http_requests_total{method="POST",route="podzone",status="503"} 2"#), "{text}");
    assert!(text.contains("http_requests_in_flight 0"), "{text}");
}

#[tokio::test]
async fn headers_for_one_hop_stay_there_and_a_body_goes_on_whole() {
    let acme = Uuid::from_u128(1);
    let default = stand("default", Arc::new(Mutex::new(Some(acme))), acme).await;
    let stack = stack(&Arc::default(), &[("default", default)]).await;
    let answer = stack
        .raw("POST / HTTP/1.1\r\nHost: a\r\nConnection: close, X-Hop\r\nX-Hop: 1\r\nKeep-Alive: 5\r\nTE: trailers\r\nUpgrade: x\r\nTransfer-Encoding: chunked\r\n\r\n5\r\nhello\r\n0\r\n\r\n")
        .await
        .1;
    assert!(answer.ends_with("[host transfer-encoding x-forwarded-for] hello"), "{answer}");

    // Nobody asks for a cell with these, and the address in the first line counts more than the header.
    let answer = stack.raw("GET http://b.example.com/z HTTP/1.1\r\nHost: a\r\nConnection: close\r\n\r\n").await.1;
    assert!(answer.contains("default GET /z b.example.com 127.0.0.1"), "{answer}");
    assert_eq!(stack.raw("CONNECT a:443 HTTP/1.1\r\nHost: a:443\r\nConnection: close\r\n\r\n").await.0, 400);

    // Too large to be kept.
    let large = "a".repeat(3 << 20);
    let (status, answer) = stack.ask("a", "", &large).await;
    assert_eq!(status, 200);
    assert!(answer.ends_with(&"a".repeat(20)), "{answer}");
}

#[tokio::test]
async fn a_cell_that_is_gone_stops_only_its_own() {
    let acme = Uuid::from_u128(1);
    let list = Arc::new(List::default());
    list.cells.lock().unwrap().insert(acme, "b".into());
    let default = stand("default", Arc::new(Mutex::new(Some(acme))), acme).await;
    let stack = stack(&list, &[("default", default), ("b", "127.0.0.1:1".parse().unwrap())]).await;
    assert_eq!(stack.ask("a", &format!("X-Tenant-ID: {acme}\r\n"), "").await.0, 503);
    assert_eq!(stack.ask("a", "", "").await.0, 200);
}

#[tokio::test]
async fn a_cell_that_hangs_is_refused_when_it_is_full() {
    let slow = Uuid::from_u128(1);
    let list = Arc::new(List::default());
    list.cells.lock().unwrap().insert(slow, "b".into());
    let (arrived, release) = (Arc::new(AtomicUsize::new(0)), Arc::new(Notify::new()));
    let (count, wait) = (arrived.clone(), release.clone());
    let hangs = listen(move |_| {
        let (count, wait) = (count.clone(), wait.clone());
        async move {
            let released = wait.notified();
            count.fetch_add(1, Ordering::SeqCst);
            released.await;
            text("")
        }
    })
    .await;
    let works = listen(|_| async { text("") }).await;
    let stack = Arc::new(stack(&list, &[("default", works), ("b", hangs)]).await);
    let header = format!("X-Tenant-ID: {slow}\r\n");
    let waiting: Vec<_> = (0..PER_CELL)
        .map(|_| {
            let (stack, header) = (stack.clone(), header.clone());
            tokio::spawn(async move { stack.ask("a", &header, "hello").await.0 })
        })
        .collect();
    let all = async {
        while arrived.load(Ordering::SeqCst) < PER_CELL {
            tokio::time::sleep(Duration::from_millis(5)).await;
        }
    };
    tokio::time::timeout(Duration::from_secs(30), all).await.unwrap();
    assert_eq!(stack.ask("a", &header, "").await.0, 503);
    assert_eq!(stack.ask("a", "", "").await.0, 200);
    release.notify_waiters();
    for one in waiting {
        assert_eq!(one.await.unwrap(), 200);
    }
    let again = async {
        while arrived.load(Ordering::SeqCst) == PER_CELL {
            tokio::time::sleep(Duration::from_millis(5)).await;
        }
        release.notify_waiters();
    };
    let (answer, ()) = tokio::join!(stack.ask("a", &header, ""), again);
    assert_eq!(answer.0, 200, "there is room again");
}

#[tokio::test]
async fn a_websocket_goes_through() {
    let echo = listen(|mut request| async move {
        let upgrade = hyper::upgrade::on(&mut request);
        tokio::spawn(async move {
            let mut stream = TokioIo::new(upgrade.await.unwrap());
            let mut word = [0; 5];
            stream.read_exact(&mut word).await.unwrap();
            word.make_ascii_uppercase();
            stream.write_all(&word).await.unwrap();
        });
        let mut response = text("");
        *response.status_mut() = StatusCode::SWITCHING_PROTOCOLS;
        response.headers_mut().insert(header::CONNECTION, "Upgrade".parse().unwrap());
        response.headers_mut().insert(header::UPGRADE, "websocket".parse().unwrap());
        response
    })
    .await;
    let stack = stack(&Arc::default(), &[("default", echo)]).await;
    let mut stream = TcpStream::connect(stack.at).await.unwrap();
    stream.write_all(b"GET / HTTP/1.1\r\nHost: a\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n").await.unwrap();
    let mut answer = Vec::new();
    while !answer.ends_with(b"\r\n\r\n") {
        answer.push(stream.read_u8().await.unwrap());
    }
    let answer = String::from_utf8(answer).unwrap();
    assert!(answer.starts_with("HTTP/1.1 101") && answer.contains("upgrade: websocket"), "{answer}");
    stream.write_all(b"hello").await.unwrap();
    let mut word = String::new();
    stream.read_to_string(&mut word).await.unwrap();
    assert_eq!(word, "HELLO");
}

#[tokio::test]
async fn a_page_is_asked_again_when_the_cell_closed_the_connection() {
    let listener = TcpListener::bind("127.0.0.1:0").await.unwrap();
    let at = listener.local_addr().unwrap();
    tokio::spawn(async move {
        for turn in 0..u32::MAX {
            let (mut stream, _) = listener.accept().await.unwrap();
            let _ = stream.read(&mut [0; 1024]).await;
            if turn % 2 == 1 {
                stream.write_all(b"HTTP/1.1 200 OK\r\nContent-Length: 0\r\nConnection: close\r\n\r\n").await.unwrap();
            }
        }
    });
    let stack = stack(&Arc::default(), &[("default", at)]).await;
    assert_eq!(stack.raw("GET / HTTP/1.1\r\nHost: a\r\nConnection: close\r\n\r\n").await.0, 200);
    assert_eq!(stack.ask("a", "", "an order").await.0, 503, "it may have been placed");
}
