# PZEP-0066: Ten phases from what the load showed

## Status

Approved by the owner on 2026-12-25, all ten, with a merge of each when its checks are green. The change of `podzone-edge` below
and phases 1 to 8 are done, see [Results](#results).

## Requirement sources

- The owner, 2026-12-25: put load on `catalog` and the storefront, then plan the next ten phases.
- The targets of [PZEP-0048](./PZEP-0048-architecture-for-high-load.md): 20,000 reads of shops, 500 orders and 1,000 requests of
  teams in a second.

## What the load showed

The Docker dev on one computer with 4 cores, which the load shares. Each program had one core. `make load`, 32 to 200 callers:

| Way | Requests/s | p99 | Stops at |
|---|---|---|---|
| Storefront, page is kept | 32,700 to 36,700 | 6 to 27 ms | its core |
| `catalog`, answer is kept | 23,400 to 30,300 | 7 to 28 ms | its core |
| The storefront behind `cellproxy` | 8,300 | 44 ms | `cellproxy` |
| The storefront behind `podzone-edge`, 200 callers | 1,400 to 4,500 | 270 to 361 ms | `podzone-edge` |
| The same with more kept connections | 5,700 to 6,200 | 67 to 74 ms | `podzone-edge` |
| podzone makes the page of a shop | 780 to 900 | 62 to 83 ms | podzone and Postgres |
| A team lists 20 of about 5,400 orders | 210 to 230 | 382 to 414 ms | Postgres |
| The same, with an index for the time | 825 | 92 ms | podzone |
| Place an order | 156 to 181 | 437 to 529 ms | Postgres |

1. **The entrance was the first to stop.** Caddy kept only 32 unused connections to a service and opened new ones all the time. It
   keeps 512 now. Compression costs it another 13 to 25 %: it packs the same page again for each request.
2. **A list reads all orders of a shop.** No index has the time of creation, so Postgres reads and sorts everything for 20 rows. That
   is 99 % of its time, and it grows with each order. All lists of metap are like that.
3. **The rules of access are read four times for each page of a shop**, 22 % of the time of Postgres.
4. **An order costs 35 statements**, and most of its time is in five of them.

These numbers have 16 workspaces with much alike. Phase 4 brings the load closer to real shops.

## Phases

Each is a pull request or a few, with a PZEP of its own where it changes a contract. "metap" means a change there that is off
until a program asks for it, so waap stays as it is.

| # | Phase | Where | Done when |
|---|---|---|---|
| 1 | **Lists with an index**: an entity says that it is listed by time, and gets the index for its store and time. Orders, fulfillments, products, designs | metap, podzone, a migration | A list does 800 requests/s, and takes as long with 100,000 orders as with 1,000 |
| 2 | **Rules of access in memory**: read once, and read again when somebody changes them, in all pods | metap | No reads of `meta_policies` for a page. A right that was taken away ends within a second or two |
| 3 | **Pages of shops**: one question for a page in place of nine, and an answer that is compressed once, also in `catalog` | podzone, storefront, catalog | A new page: 2,500/s. Behind the entrance: 7,000/s for a core |
| 4 | **Load like real shops**: 1,000 shops of which few get most visits, 100,000 orders in one, sudden peaks, through all entrances. `make load` fails when a number falls | podzone-load | The table above for such shops, and what breaks first is mended |
| 5 | **Twice as many orders**: fewer and larger statements, the history written later in batches | metap, podzone | 350 orders/s for one core of Postgres, none lost and none twice |
| 6 | **Failures under load**: stop a pod, Postgres, PgBouncer, Kafka, Valkey and the storage while buyers order | podzone | A script does it. No order is lost, and all goes on by itself |
| 7 | **See it before the buyer does**: measures of each service in one form, dashboards and alerts for the targets, one id from the entrance to the SQL | metap, podzone, deployments | Each failure of phase 6 raises its alert |
| 8 | **Data that grows for years**: old history and finished jobs go to the storage in files, orders stay readable, and a restore is tried | metap, podzone | A workspace with 1 million orders lists, reports and restores in known times |
| 9 | **Many cells**: workspaces that nobody uses go to the storage and come back (step 5 of [PZEP-0063](./PZEP-0063-pods-of-a-cell.md)), `checkout` in a cell, `cellproxy` faster | tenant-manager, podzone | 1,000 workspaces on this computer, and one that sleeps answers again within seconds |
| 10 | **A page for blank products**: people of the platform add a product, its photos and print areas without a new version of podzone | catalog, web | A new product is in the editor a minute later. `catalog` gets a database and a login for this |
| 11 | **One design for all pages**, asked for by the owner on 2026-12-25: principles for the shared parts, then lists, forms, records and the workflow after them | design-system, platform-ui, web | Pictures before and after. The same thing is at the same place on every page |

### Order

1 to 3 are the largest gains for the least work. 4 comes before 5 and 6, as they need its load. 7 uses the failures of 6. 8 and 9 are
large and change how data is kept. 10 needs nothing of the others and can move.

### Risks

| Phase | Risk | Against it |
|---|---|---|
| 1 | An index on a large table stops writes while it is made | It is made without that lock, one workspace after the other |
| 2 | Somebody keeps a right that was taken away | It is told to all pods, and ends by time when they do not hear it |
| 5 | An order without its history | Both are in one transaction as now. Only the chain of hashes comes later, as today |
| 8, 9 | Data is lost on its way to the storage | It is read back and compared before anything is removed |

## Results

### Phases 1 to 3

| Way | Before | After | Stops at now |
|---|---|---|---|
| A team lists 20 of about 5,400 orders | 210 to 230/s, p99 400 ms | 838/s, p99 89 ms | podzone and Postgres alike |
| podzone makes the page of a shop | 780 to 900/s, 9 statements | 2,200 to 2,470/s, 1 statement | Postgres |
| The storefront behind `podzone-edge`, 96 callers | 5,900/s | 6,650/s with 0.84 of a core, so 7,900/s for one | the computer |
| `catalog` behind it, 96 callers | not measured | 6,300/s with 0.76 of a core | the computer |

- **Lists**: orders, fulfillments and checkouts have an index on the time of creation. Lists of a store with few orders use the
  index of the store, which Postgres chooses itself. Products and designs have none: a store has few of them.
- **Rules of access**: PZEP-0066 wanted messages between the pods. A number in the database of the workspace does it better.
  Triggers of metap count each change of a role, a grant or a policy, and the check of the session, which each request does,
  reads the number too. So a right ends with the next request, and there is no connection that could break. A request with an
  API key still waits up to 45 seconds.
- **Pages of shops**: `showcase/shop.sql` and `product.sql` read a page. They have the conditions for what a guest may see, so
  they change with the rules of `showcase`. The storefront and `catalog` compress an answer when they get it.
- **Memory of Go**: podzone and the edge used a fifth of their time to clean up 20 MB. `GOGC=400` with a limit gives 20 % more
  requests.

### Phase 4

50 workspaces with 1,000 shops, and 108,000 orders in the first. 96 callers for the edge, 32 for podzone.

| Way | Found | After |
|---|---|---|
| Visits of all shops, through the edge | 314/s, p99 2,487 ms | 6,446/s, p99 41 ms |
| A day: visits, teams and orders together | 1,049/s, p99 1,693 ms | 4,230/s, p99 65 ms |
| A peak in one shop | not measured | 6,043/s, p99 38 ms, 373 orders of 373 |
| A list, 50 busy workspaces | 98/s, p99 548 ms | 765/s, p99 104 ms |
| A list in the workspace with 108,000 orders | | 710/s, p99 81 ms, as fast as the others |

**What broke first is the number of connections to Postgres.** Each workspace has a database, so each needs a connection of its
own. When more workspaces are busy than there are connections, PgBouncer closes one to open another, and Postgres plans the
first statement of a new one for 15 ms. The 16 workspaces of the old load never showed it.

- **The storefront keeps a page for 5 minutes, and not for 10 seconds, while it hears of all changes.** Every 5 seconds it compares
  what it has read from Kafka with the end of the topic. When it cannot, a page is old after 10 seconds as before.
- **A workspace has one connection, and gets a second one only after a wait of a second.** Before it had two. With a wait of 50 ms it
  got worse: a busy Postgres makes requests wait, which opened connections, which made it busier.

This moves the limit and does not take it away: about 75 workspaces for each cell of today can be busy in the same second.
More need more memory for Postgres, or more cells.

### Phase 5

New orders of 16 workspaces with 32 callers, and one core for Postgres:

| | Before | After |
|---|---|---|
| Orders a second | 162 to 174 | 300 to 358 |
| SQL statements for an order | 35 | 9 |
| CPU of Postgres for an order | about 5 ms | 2.7 to 3.3 ms |

The goal of 350 is reached in quiet seconds only. When vacuum works, it is about 300. This is with the Alpine image of
`make dev`. The same inserts were 10 to 27 % faster with the Debian image, which our clusters have. Dev keeps Alpine: the two sort
text in different ways, so an index of an existing database would be wrong after a change.

- **An order with all that belongs to it goes to Postgres in one trip**, with `CreateAll` of metap. It has no savepoints and no lock.
  What is needed for it is read before its transaction. The rule that a request id is there once in a store finds a repeated
  request, which then gets the first order.
- **History is written in batches**: one statement for all entries that wait, which also removes them from the outbox. Before, each
  entry was a statement, was marked later, and two workers often did the same ones.
- **Ids of orders grow with the time**, so new rows are next to each other in most indexes.
- **Postgres** has a larger cache, fewer checkpoints with compressed pages, and a vacuum that rests longer.

**An order of a buyer costs about 2.5 times as much**, as it is three transactions: the checkout, its payment, and the order that the
worker makes of it. One core gets about 130 of them a second. Later payments wait and are not lost: of 4,308 paid checkouts in
the tests each became one order.

### Phase 6

`make break` takes 15 parts away while buyers order: podzone, both workers, `checkout`, the storefront, PgBouncer, Postgres, Kafka,
Valkey, the storage and `tenant-manager`. In the last run 3,635 payments were confirmed. Each has one order with its history,
and nobody gave up. All went on by itself. No request failed while Kafka, Valkey, the storage, `tenant-manager` or a worker was away. The buyers of this test load no pictures.

No order was lost before either, but some came late. The longest from a payment to its order, with the outage in it:

| Away | For | Before | After |
|---|---|---|---|
| The worker for orders | 10 s | 51 s | 2 s |
| PgBouncer | 10 s | 91 s | 20 s |
| PgBouncer, it hangs | 15 s | 67 s | 22 s |
| Postgres | 10 s, and 9 s to recover | 49 s | 28 s |
| Postgres, it hangs | 20 s | 22 s | 12 s |

These numbers differ between runs, as they depend on what was under way. What was changed, mostly in metap:

- An outbox that could not be read was looked at again only a minute later. It is at least every 5 seconds now.
- Jobs of a workspace whose database was away waited 15 seconds each time. It is 1 second at first.
- The orders of a worker that crashed waited a minute for another one. For this worker it is 15 seconds now.
- **Images were given up after 15 seconds without the storage**, and somebody had to ask again. Jobs now wait for a database or a
  storage that is away.

### Phase 7

[PZEP-0067](./PZEP-0067-see-what-is-wrong.md). `make break ALERTS=1` kept each of the 15 parts away until its alert fired:

- **Each failure has its alert after 62 to 83 seconds**, and it is gone 7 to 34 seconds after the part is back. An alert waits a
  minute, so that a restart tells nobody.
- **One id leads from an answer to its statement.** A page of a shop was slow because its table was locked. The `X-Request-ID` of the answer
  through the edge was in the log of podzone, at the slow statement of 1,597 ms.
- **The longer outages found what those of phase 6 did not.** Postgres hung for 75 seconds, and buyers went on trying. 1,600 requests
  waited in `checkout` until it had no memory left, again and again, and then the edge died too, and nothing went on by itself. Each program now takes
  500 requests at once and refuses more. After that Postgres hung for 83 seconds, and all went on 10 seconds later.
- In the run of the last seven parts, 6,350 payments were confirmed, and each has one order with its history.

### Phase 8

[PZEP-0068](./PZEP-0068-data-for-years.md). With 1 million orders the list answers in 5 ms and the report of a year in 0.4 s. A search
took 1.1 s and takes 3 to 36 ms after a correction in metap. History older than 12 months goes to the storage, which made the database
2.3 GB smaller. At 4.9 GB the database is dumped in 1 minute and is back after 3.

### Phase 9

[PZEP-0069](./PZEP-0069-many-cells.md). A workspace that nobody used for 30 days takes 0.25 MB in the storage in place of 11 MB in
Postgres, and answers again within a second. Tried with 1,016 workspaces, 853 of them asleep. `nextgen-gateway` in Rust replaces
`cellproxy`: 22,200 requests a second for a core in place of 10,000. `checkout` can be part of a cell.

### Phase 10

[PZEP-0071](./PZEP-0071-page-for-blank-products.md). People of the platform add a product at `platform.<base domain>`: photos,
print areas pulled over them, a test print. The editor had it 30 seconds after publishing. With this, all phases are done.

### Phase 11

[PZEP-0070](./PZEP-0070-one-design-for-all-pages.md). Seven principles, and lists, records, forms and the workflow after them. The
search of a list has a fixed place. The parts are in `design-system` and `platform-ui`, so each app on metap has them.

## Not in here

- Real payments and other shops (Shopify, Etsy): the owner put them off.
- Tests on a cluster: the owner does them.
- The speed of the editor on real graphics cards, Safari and phones: this needs real devices.
