# PZEP-0050: Events through Kafka, and views of products

## Status

Implemented, 2026-12-24. It is step 5 of [PZEP-0048](./PZEP-0048-architecture-for-high-load.md), whose owner approved Kafka
without RabbitMQ and asked for work without questions. The choices marked below are the agent's, and each can be changed.

## Requirement sources

- [PZEP-0048](./PZEP-0048-architecture-for-high-load.md): events of all workspaces, several readers, reading again from an
  earlier point.
- [PZEP-0049](./PZEP-0049-storefront.md): a change of a shop showed only after up to a minute.

## Problem

metap writes an event for each change into the database of the workspace, and nobody took them out. Its publisher empties one
database, and podzone has one for each workspace. So the storefront could not know of a change, and there was no way for many
small facts, such as "somebody looked at this product", that must not cost a write to Postgres each.

## Design

```mermaid
flowchart LR
    DB[("outbox of each workspace")] --> P["podzone"] -->|"pod.catalog"| K[("Kafka")]
    K -->|"pod.catalog, all copies"| S["storefront"]
    B["Buyer"] -->|"a look at a product"| S -->|"shop.views"| K
    K -->|"shop.views, one group"| W["podzone-worker"] --> V[("product_views of the workspace")]
    W -->|"a database that is away"| R["shop.views.retry"] --> W
```

| Topic | A message | Written by | Read by |
|---|---|---|---|
| `pod.catalog` | event, workspace, kind of event, record, time | podzone, from the outboxes | each copy of the storefront, from now on |
| `shop.views` | workspace, store, product, time | storefront | `podzone-worker`, together |
| `shop.views.retry` | the same | `podzone-worker` | `podzone-worker`, together |

No message says anything about a buyer, and none has the content of a record: a reader asks podzone, which checks what it may
see. Messages stay for a week.

| Choice (agent) | Why |
|---|---|
| The key is the workspace, not the store | Events of metap about a step of a workflow have no store in them. A workspace is one database, so its readers write to one place |
| metap has only a small interface, `outbox.Sender`, and podzone has the Kafka code | No other product needs it yet, and waap must not download it. It can move to metap later |
| Only the catalog leaves. No `pod.orders` and `pod.shipments` yet | Nobody would read them. One line adds them |
| A change empties all pages of the workspace, not one page | A page shows several records. Asking podzone again costs one request for each page that somebody opens |
| The storefront reads without a group and from now on | Each copy has pages of its own. What it misses gets old by time, as before |
| A view counts once for each visit of a browser, and the page of a product decides | No cookie, and nothing about the buyer. A script can count more, so the number is a hint and no proof |
| Views are counts for each day in the database of the workspace | Deleting or copying a workspace takes them along. Postgres gets one write for many views |
| Kafka may be away | Buyers and stores notice nothing. The storefront keeps 20,000 views in memory for later, and events wait in the outbox |

### Nothing lost, nothing twice

1. metap marks an event as sent only when Kafka has it on disk. It may come twice, which a reader of `pod.catalog` does not
   notice. Kafka has 10 seconds for an answer. Without this limit an open transaction would wait in the database for as long
   as Kafka is away. A test found that.
2. The reader of views writes the counts and the offset of the last message in **one transaction of the workspace**. A message
   that comes again is older than that offset, so it changes nothing.
3. When a database is away, its messages go to `shop.views.retry`, in **one transaction of Kafka** with the offset of the
   reader. So one database does not stop the others. A workspace that is away for more than a week loses its views, with an
   error in the log.

Three cases are left. A view that is only in the memory of a storefront is lost when that crashes. A storefront loses views
over 20,000 while Kafka is away; `storefront_views_total{outcome="lost"}` counts them. And a database that breaks during a
commit, and then does not answer for 20 tries, can count some views twice.

### Contract

| Route | Change |
|---|---|
| `POST /public/shops/{shopAddress}/products/{id}/views` | New, at the storefront only. No body. 204, also without Kafka. 404 for a product that nobody can see, 503 `unavailable` when nobody can tell |
| `POST /api/pod.products/{id}/actions/views` | New. `today`, `week` and `month`: views of today, of 7 and of 30 days with today. Days are UTC. Whoever may read the product |

podzone sets `X-Podzone-Workspace` and `X-Podzone-Store` on its answers for shops. The storefront keeps them for itself.

| Setting | Program | Without it |
|---|---|---|
| `KAFKA_BROKERS` | podzone, its worker, storefront | No events and no views. Set `OUTBOX_EVENTS_UNUSED=true` for podzone then |
| `KAFKA_REPLICAS` | podzone | 1. Three brokers need 3 |

Migration `0014` adds `product_views` and `view_offsets` to the database of a workspace. They are no records of metap: such a
number needs no history, no form and no list. When a view of a product is counted, its days older than 30 are removed.

## Measured

The Docker dev with 32 callers, as in PZEP-0049: 118 orders, 535 pages of podzone and 35,050 of the storefront a second, and no
request failed. An idle workspace costs about 12 statements a minute for each process that has it open, as before. After the
first start with Kafka the worker had 40 workspaces open, as it sent the events of the last week.

## Not in here

- A limit for views from one address. The ingress must have one, as for cached pages.
- Reports of views over all products, or views next to orders.
- An alarm when readers are behind, and copies that grow with it: step 7 of PZEP-0048.
- A stream that tells all copies of podzone about new roles. They still ask by time.

## Acceptance

| # | Criterion | Test |
|---|---|---|
| 1 | A reader that was off catches up. With readers, Kafka and a database stopping in between, each view counts once | `views` |
| 2 | One database that is away does not stop the others | `views` |
| 3 | Events wait while Kafka is away, and nothing of a record leaves | `events`, `outbox` in metap |
| 4 | Buyers see a change sooner than a page gets old | `storefront`, `make dev-check` |
| 5 | Shops go on without Kafka, and later the views of that time count | Docker |
| 6 | Only who may read a product sees its views | `views`, `make dev-check` |
