//! Finds the cell of a request, and remembers it. It decides nothing about rights: a cell checks a request as if nobody
//! stood in front.

use std::{
    collections::HashMap,
    hash::{BuildHasher, Hash, Hasher, RandomState},
    sync::{Arc, Mutex},
    time::Duration,
};

use base64::{
    Engine, alphabet,
    engine::{DecodePaddingMode, GeneralPurpose, GeneralPurposeConfig},
};
use futures_util::{
    FutureExt,
    future::{BoxFuture, Shared},
};
use hyper::{HeaderMap, header};
use indexmap::IndexMap;
use tokio::time::{Instant, timeout};
use tokio_postgres::{NoTls, types::Type};
use uuid::Uuid;

use crate::{config::DEFAULT_CELL, log};

/// How long an answer counts before somebody asks again.
const REMEMBERED: Duration = Duration::from_secs(30);
/// How long an older answer is still used, while a new one comes or the list of workspaces is away. A cell says when it
/// is wrong.
const KEPT: Duration = Duration::from_secs(3600);
/// How long nobody asks again after a failure.
const PAUSE: Duration = Duration::from_secs(5);
/// Bounds a question.
const LIMIT: Duration = Duration::from_secs(3);
/// Bounds the memory, as anybody can make up addresses.
const MOST: usize = 200_000;

type Answer<V> = Result<Option<V>, Arc<str>>;
type Question<V> = Shared<BoxFuture<'static, Answer<V>>>;

/// Remembers answers to one kind of question.
pub struct Memory<K, V>(Arc<Inner<K, V>>);

struct Inner<K, V> {
    ask: Box<dyn Fn(K) -> BoxFuture<'static, Answer<V>> + Send + Sync>,
    known: Mutex<IndexMap<K, Known<V>>>,
    asking: Mutex<HashMap<K, Question<V>>>,
}

#[derive(Clone)]
struct Known<V> {
    value: Option<V>,
    /// When to ask again, and until when the answer may be used.
    next: Instant,
    end: Instant,
}

impl<K, V> Memory<K, V>
where
    K: Hash + Eq + Clone + Send + Sync + 'static,
    V: Clone + Send + Sync + 'static,
{
    pub fn new<F>(ask: impl Fn(K) -> F + Send + Sync + 'static) -> Self
    where
        F: Future<Output = Answer<V>> + Send + 'static,
    {
        Self(Arc::new(Inner {
            ask: Box::new(move |key| ask(key).boxed()),
            known: Mutex::default(),
            asking: Mutex::default(),
        }))
    }

    /// Only the first question about a key waits: later there is an answer, and a new one comes on the side. So a list
    /// that hangs stops nobody who was here before. That something does not exist is worth a new question.
    pub async fn get(&self, key: K) -> Answer<V> {
        let have = self.0.read(&key);
        let now = Instant::now();
        match have {
            Some(have) if now < have.next => Ok(have.value),
            Some(have) if have.value.is_some() && now < have.end => {
                drop(self.question(key));
                Ok(have.value)
            }
            _ => self.fresh(key).await,
        }
    }

    /// Waits for a new answer. The one before stands in when there is none.
    pub async fn fresh(&self, key: K) -> Answer<V> {
        self.question(key).await
    }

    /// Asks, once for all who want to know the same at a time.
    fn question(&self, key: K) -> Question<V> {
        let mut asking = self.0.asking.lock().unwrap();
        if let Some(question) = asking.get(&key) {
            return question.clone();
        }
        let inner = self.0.clone();
        let about = key.clone();
        let question = async move {
            let answer = inner.answer(&about).await;
            inner.asking.lock().unwrap().remove(&about);
            answer
        }
        .boxed()
        .shared();
        asking.insert(key, question.clone());
        // It is for all who wait, also when the first one leaves.
        tokio::spawn(question.clone());
        question
    }
}

impl<K: Hash + Eq + Clone, V: Clone> Inner<K, V> {
    async fn answer(&self, key: &K) -> Answer<V> {
        let answer = timeout(LIMIT, (self.ask)(key.clone())).await;
        let now = Instant::now();
        let error = match answer {
            Ok(Ok(value)) => {
                self.write(key, Known { value: value.clone(), next: now + REMEMBERED, end: now + KEPT });
                return Ok(value);
            }
            Ok(Err(error)) => error,
            Err(_) => "the list of workspaces hangs".into(),
        };
        match self.read(key).filter(|have| now < have.end) {
            Some(have) => {
                log::warn("the list of workspaces does not answer, going on with the last answer", error);
                self.write(key, Known { next: now + PAUSE, ..have.clone() });
                Ok(have.value)
            }
            None => Err(error),
        }
    }

    fn read(&self, key: &K) -> Option<Known<V>> {
        self.known.lock().unwrap().get(key).cloned()
    }

    fn write(&self, key: &K, value: Known<V>) {
        let mut known = self.known.lock().unwrap();
        if known.len() >= MOST && !known.contains_key(key) {
            // Any one goes. Whoever makes up addresses mostly pushes out the own ones.
            let any = RandomState::new().build_hasher().finish() as usize % known.len();
            known.swap_remove_index(any);
        }
        known.insert(key.clone(), value);
    }
}

/// Knows the workspaces. All services share one.
pub struct Registry {
    tenants: Memory<String, Uuid>,
    cells: Memory<Uuid, String>,
}

impl Registry {
    pub fn new(tenants: Memory<String, Uuid>, cells: Memory<Uuid, String>) -> Self {
        Self { tenants, cells }
    }

    /// Reads the list that tenant-manager keeps.
    pub fn from_postgres(config: tokio_postgres::Config) -> Self {
        let list = Arc::new(List { config, client: tokio::sync::Mutex::default() });
        let same = list.clone();
        Self::new(
            Memory::new(move |host: String| {
                let list = list.clone();
                async move {
                    let sql = "SELECT id FROM tm.tm_tenants WHERE lower(hostname) = $1 AND state = 'active' AND deleted = false";
                    list.ask(sql, &(host, Type::TEXT)).await
                }
            }),
            Memory::new(move |tenant: Uuid| {
                let list = same.clone();
                async move {
                    let sql = "SELECT coalesce(cell, $2)::text FROM tm.tm_tenants WHERE id = $1";
                    list.ask(sql, &(tenant, Type::UUID)).await
                }
            }),
        )
    }

    /// The workspace and the cell of a request, if it names one. The workspace comes from the session, then from
    /// X-Tenant-ID, then from the address. A cell that thinks of another one says so.
    pub async fn find(&self, headers: &HeaderMap, host: &str) -> Result<(Option<Uuid>, Option<String>), Arc<str>> {
        let mut tenant =
            claimed(headers).or_else(|| headers.get("x-tenant-id").and_then(|id| parse(id.to_str().ok()?)));
        if tenant.is_none()
            && let Some(host) = hostname(host)
        {
            tenant = self.tenants.get(host).await?;
        }
        match tenant {
            Some(id) => Ok((tenant, self.cells.get(id).await?)),
            None => Ok((None, None)),
        }
    }

    /// Asks although an answer is there, because a cell said that it is wrong.
    pub async fn again(&self, tenant: Uuid) -> Result<Option<String>, Arc<str>> {
        self.cells.fresh(tenant).await
    }
}

/// The workspace that the token of a request names. Nobody checked the token: whoever makes one up is sent to a cell that
/// refuses it.
fn claimed(headers: &HeaderMap) -> Option<Uuid> {
    const BASE64: GeneralPurpose = GeneralPurpose::new(
        &alphabet::URL_SAFE,
        GeneralPurposeConfig::new()
            .with_decode_padding_mode(DecodePaddingMode::RequireNone)
            .with_decode_allow_trailing_bits(true),
    );
    #[derive(serde::Deserialize)]
    struct Claims {
        #[serde(rename = "tenantId")]
        tenant: String,
    }
    let bearer = headers.get(header::AUTHORIZATION).and_then(|value| value.to_str().ok()?.strip_prefix("Bearer "));
    let token = bearer.or_else(|| {
        let lines = headers.get_all(header::COOKIE).into_iter().filter_map(|line| line.to_str().ok());
        lines.flat_map(|line| line.split(';')).find_map(|cookie| cookie.trim().strip_prefix("metap_session="))
    })?;
    let mut parts = token.split('.');
    let (Some(_), Some(body), Some(_), None) = (parts.next(), parts.next(), parts.next(), parts.next()) else {
        return None;
    };
    let claims: Claims = serde_json::from_slice(&BASE64.decode(body).ok()?).ok()?;
    parse(&claims.tenant)
}

pub fn parse(id: &str) -> Option<Uuid> {
    Uuid::try_parse(id).ok().filter(|id| !id.is_nil())
}

/// The name in a Host header, in the form of the list. None when no workspace can have it.
fn hostname(raw: &str) -> Option<String> {
    let host = raw.split(':').next()?.trim();
    let host = host.strip_suffix('.').unwrap_or(host).to_ascii_lowercase();
    let good = |c: u8| c.is_ascii_lowercase() || c.is_ascii_digit() || c == b'-' || c == b'.';
    (!host.is_empty() && host.len() <= 253 && host.bytes().all(good)).then_some(host)
}

/// One connection is enough: it takes many questions at a time, and there are few.
struct List {
    config: tokio_postgres::Config,
    client: tokio::sync::Mutex<Option<Arc<tokio_postgres::Client>>>,
}

impl List {
    async fn ask<P, V>(&self, sql: &str, (value, kind): &(P, Type)) -> Answer<V>
    where
        P: tokio_postgres::types::ToSql + Sync,
        V: for<'a> tokio_postgres::types::FromSql<'a>,
    {
        let failed = |error: tokio_postgres::Error| {
            // Its own text only says "db error".
            Arc::from(match std::error::Error::source(&error) {
                Some(source) => format!("{error}: {source}"),
                None => error.to_string(),
            })
        };
        let client = self.client().await.map_err(failed)?;
        // Not prepared: behind PgBouncer the next statement may run on another connection.
        let mut params: Vec<(&(dyn tokio_postgres::types::ToSql + Sync), Type)> = vec![(value, kind.clone())];
        if sql.contains("$2") {
            params.push((&DEFAULT_CELL, Type::TEXT));
        }
        // Whoever gives up while it waits leaves a connection that may hang, and the next one makes another.
        let mut hangs = Hangs { list: self, client: Some(&client) };
        let rows = client.query_typed(sql, &params).await;
        hangs.client = None;
        match rows.map_err(failed)?.first() {
            Some(row) => Ok(Some(row.try_get(0).map_err(failed)?)),
            None => Ok(None),
        }
    }

    async fn client(&self) -> Result<Arc<tokio_postgres::Client>, tokio_postgres::Error> {
        let mut client = self.client.lock().await;
        if let Some(client) = client.as_ref().filter(|client| !client.is_closed()) {
            return Ok(client.clone());
        }
        let (made, connection) = self.config.connect(NoTls).await?;
        tokio::spawn(async move {
            if let Err(error) = connection.await {
                log::warn("the connection to the list of workspaces ended", error);
            }
        });
        Ok(client.insert(Arc::new(made)).clone())
    }
}

struct Hangs<'a> {
    list: &'a List,
    client: Option<&'a Arc<tokio_postgres::Client>>,
}

impl Drop for Hangs<'_> {
    fn drop(&mut self) {
        if let Some(hanging) = self.client
            && let Ok(mut client) = self.list.client.try_lock()
            && client.as_ref().is_some_and(|client| Arc::ptr_eq(client, hanging))
        {
            *client = None;
        }
    }
}

#[cfg(test)]
mod tests {
    use std::sync::atomic::{AtomicU8, Ordering};

    use super::*;

    #[tokio::test(start_paused = true)]
    async fn a_list_that_hangs_stops_nobody_who_was_here() {
        // 0 hangs, 1 fails, 2 knows nobody, and all else is the answer.
        let now = Arc::new(AtomicU8::new(b'a'));
        let says = now.clone();
        let memory = Memory::new(move |_: &str| {
            let says = says.load(Ordering::SeqCst);
            async move {
                match says {
                    0 => std::future::pending().await,
                    1 => Err("away".into()),
                    2 => Ok(None),
                    some => Ok(Some(some)),
                }
            }
        });
        let set = |value| now.store(value, Ordering::SeqCst);
        assert_eq!(memory.get("acme").await, Ok(Some(b'a')));
        set(0);
        for _ in 0..20 {
            tokio::time::advance(REMEMBERED).await;
            let begin = Instant::now();
            assert_eq!(memory.get("acme").await, Ok(Some(b'a')));
            assert_eq!(begin.elapsed(), Duration::ZERO, "nobody waits");
            tokio::time::sleep(LIMIT).await;
        }
        let begin = Instant::now();
        memory.get("new").await.unwrap_err();
        assert!(begin.elapsed() < LIMIT + Duration::from_millis(5));

        // A changed answer comes on the side, or at once when a cell said that the old one is wrong.
        tokio::time::advance(REMEMBERED).await;
        set(b'b');
        assert_eq!(memory.get("acme").await, Ok(Some(b'a')));
        tokio::time::sleep(Duration::from_millis(5)).await;
        assert_eq!(memory.get("acme").await, Ok(Some(b'b')));
        set(b'c');
        assert_eq!(memory.fresh("acme").await, Ok(Some(b'c')));

        set(1);
        assert_eq!(memory.fresh("acme").await, Ok(Some(b'c')));
        tokio::time::advance(KEPT).await;
        memory.get("acme").await.unwrap_err();

        // Something that did not exist may exist now.
        set(2);
        assert_eq!(memory.get("later").await, Ok(None));
        set(b'a');
        assert_eq!(memory.get("later").await, Ok(None));
        tokio::time::advance(REMEMBERED).await;
        assert_eq!(memory.get("later").await, Ok(Some(b'a')));
    }

    #[tokio::test]
    async fn invented_addresses_do_not_grow_the_memory() {
        let memory = Memory::new(|_: usize| async { Ok(None::<u8>) });
        let now = Instant::now();
        for key in 0..MOST + 1000 {
            memory.0.write(&key, Known { value: None, next: now, end: now });
        }
        assert_eq!(memory.0.known.lock().unwrap().len(), MOST);
    }

    #[test]
    fn a_hostname_has_one_form() {
        assert_eq!(hostname("ACME.example.com.:8080").as_deref(), Some("acme.example.com"));
        for bad in ["", ":80", "[::1]:80", "a_b.example.com", "a/b", &"a".repeat(254)] {
            assert_eq!(hostname(bad), None, "{bad}");
        }
    }
}
