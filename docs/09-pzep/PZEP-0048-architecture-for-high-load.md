# PZEP-0048: Architecture for high load on metap

## Status

Approved on 2026-12-24, with all four proposals under [Choices](#choices-for-the-owner). Steps 1 to 4 are
done: see [Connections to Postgres](../03-architecture-detail-design/10-deployment.md#connections-to-postgres),
[Load](../03-architecture-detail-design/10-deployment.md#load) and
[Metrics](../03-architecture-detail-design/10-deployment.md#watching-it) and
[When a part is away](../03-architecture-detail-design/10-deployment.md#when-a-part-is-away), and the
[storefront](./PZEP-0049-storefront.md). Steps 5 to 8 are open.

## Summary

podzone exists to learn how a system under very high load is built. The move to metap gave it a clean product and a simple
runtime: two programs and one PostgreSQL. This document measures that runtime, and says what has to change, in which order.

- **metap stays for the backoffice.** It checks sessions, roles and audit on every request, which is right there and too
  much for a public shop. Traffic of buyers gets a path of its own, as waap has for its edge.
- **The first limit is connections to Postgres, not CPU.** One database for each workspace, times the number of pods, killed
  Postgres in a test with 16 workspaces. PgBouncer fixes this, and nothing else should come before it.
- **Kafka is for streams, and podzone needs no RabbitMQ.** Long jobs stay in the queue in Postgres.
- **gRPC is for calls between our own services** where a measurement shows the need. It stays out of metap.
- Everything that metap needs for this is an addition that is off by default, so waap does not notice.

## What was measured

Docker on one machine with 4 cores, which also ran the load. 16 workspaces with 12 orders each. The numbers compare
choices with each other. They are no promise for a cluster.

| One pod with 1 CPU, 32 callers, Postgres with 2 CPU | Requests/s | p50 | p99 | SQL statements for one |
|---|---|---|---|---|
| Read one order | 1,408 | 17 ms | 59 ms | 9 |
| List 20 orders | 577 | 63 ms | 99 ms | 13 |
| Place an order | 205 | 153 ms | 371 ms | about 75, and 2 more transactions for each audit entry later |
| Public page of a shop, 3 products, Postgres with 3 CPU | 643 | 49 ms | 96 ms | not counted |

A pod uses about 50 MB of memory under this load. A profile shows no single hot spot in Go: it is spread over JSON,
SQL and the check of the token. More pods help until Postgres is full.

| Three pods, 96 callers place orders | Connections to workspaces | Memory of Postgres | Orders/s | p99 |
|---|---|---|---|---|
| Straight to Postgres | 235 | 1.38 GB | 186 | 1,623 ms |
| Through PgBouncer, transaction mode | 48 | 0.57 GB | 253 | 869 ms |

| One pod, 32 callers, Postgres limited to 512 MB | Result |
|---|---|
| Straight to Postgres | The kernel killed Postgres. 276 of 885 requests failed, for every workspace |
| Through PgBouncer | No failure in 10 seconds. Step 1 showed that this does not last, see below |

**What step 1 added.** With three pods and 48 connections, 512 MB were not enough either: Postgres was killed in the fifth run,
as a connection grows to about 7 MB while it lives. So PgBouncer alone does not save Postgres. A limit for all connections
together does, with memory that fits: 150 MB, and 7 MB for each. Three pods and 96 callers, Postgres with 1 CPU and 1 GB:

| Connections for each workspace | For all | Used | Orders/s in two runs |
|---|---|---|---|
| 3 | 40 | 40 | 79 and 76. Workspaces take connections from each other |
| 3 | 60 | 48 | 114 and 158 |
| 2 | 40 | 32 | 132 and 179 |
| 2 | 60 | 32 | 152 and 183 |

So two for each workspace are enough here.

**What step 2 added.** `make load` on the dev of step 1, Postgres with 1 CPU:

| Case, 32 callers and one podzone | Requests/s in two runs | p99 | SQL for each | Waited for a connection |
|---|---|---|---|---|
| Read one order | 1,447 and 1,591 | 49 ms | 9 | 0.2 ms |
| List 20 orders | 638 and 613 | 102 ms | 13 | 0.2 ms |
| Place an order | 155 and 162 | 305 ms | 77 | 0.6 ms |
| Public page of a shop | 612 and 638 | 100 ms | 26 | 2.7 ms |

Three copies of podzone with 96 callers gave 1,547, 682, 192 and 582, so Postgres is the limit here and not podzone.

**Looking for work reads all unused events.** Every pod asks the outbox of each open workspace for jobs and audit entries, twice a
second each. No index has the topic, so this reads every event that waits there too. podzone publishes none and keeps them
for 7 days: 1,731 rows after 284 orders. For a big shop this gets slower every day, also at night.

**What step 3 added.** The same dev:

| | Before | After |
|---|---|---|
| Requests that failed while the list of workspaces was away | all, after 30 seconds | none of 6,840 in 15 minutes. Then errors, as set. It worked again at once when the list was back |
| Statements a second for an open workspace that nobody uses | about 5 for each pod | 0.2, and most of these are for the metrics |
| SQL to read one order | 9 | 7. Three checks of the session are one |
| Changes that go into the history in a second, in one workspace | 740 to 980 | 7,200. They go in batches |

Orders in a second did not change: 135 to 187 in four runs, 155 and 162 before, with about 75 statements each. Step 8 has
to look at that.

The test found one more thing. The web app asked `tenant-manager` at each start whether its address is one of a workspace. So
a browser showed an error while the API worked. podzone answers this itself now, `GET /public/workspace`.

Other facts:

| Fact | Value | Meaning |
|---|---|---|
| A workspace without data | 19 MB and about 790 files | A disk of 2 GB, as staging had, is full at about 100 workspaces |
| Statements while nobody works | 149 transactions/s for 2 pods and 16 open workspaces, so about 5 for each pod and workspace | 10 pods and 500 open workspaces would do over 20,000/s for nothing |
| The database of `tenant-manager` cannot be reached | All fine for up to 30 s, then **every** request of every workspace gets 503 | The smallest database is the one that stops everything |
| `GET /health` over HTTP and JSON | 0.2 ms | The protocol is not what makes a request slow. SQL is |

## Target

These are assumptions to design and test against. The owner may change them.

| | Target |
|---|---|
| Workspaces | 5,000, of which 500 work at the same moment |
| Reads of public shops | 20,000/s, p99 under 100 ms, most of them from a cache |
| Orders | 500/s for a few minutes, no order lost and none twice |
| Events, such as views and updates of parcels | 20,000/s |
| Backoffice | 1,000/s, p99 under 300 ms |
| Failure | One pod, one node or one broker can go away. A broken database stops only its own workspaces |

## Shape

```mermaid
flowchart LR
    Buyer --> CDN --> SF["storefront: only reads"]
    SF --> V[("Valkey: published shops")]
    Buyer -->|"order"| CO["checkout"]
    CO -->|"gRPC"| P
    Team["Team of a shop"] --> E["edge"] --> P["podzone on metap"]
    SF -->|"views"| K[("Kafka")]
    HOOK["ingest: webhooks"] --> K
    P -->|"outbox"| K
    K --> PUB["publisher of shops"] --> V
    K --> AN["analytics"]
    W["worker: images"] --> PB
    P --> PB["PgBouncer of a cell"] --> PG[("Postgres of a cell")]
    P --> TM[("list of workspaces")]
```

| Part | Built on | State |
|---|---|---|
| podzone, worker | metap | exists |
| storefront | `metap/pkg/kit` only, like the edge of waap | exists |
| checkout, ingest, publisher | the same | new, each when its step comes |

A service is added when its load or its failures differ from the others, not for each entity.

## Workspaces and databases

**A database for each workspace stays.** It gives strong separation, a restore of one customer, and no filter that
somebody can forget. The price is connections, files and migrations, so:

1. **PgBouncer in transaction mode** in front of every Postgres. A workspace gets at most 4 connections in total, however
   many pods there are, so one busy workspace cannot take all of them. Reading, listing and placing orders ran
   through it without a change. The worker and all checks of `make dev-check` did too. Migrations, `CREATE DATABASE` and
   backups go straight to Postgres, as a migration holds a lock for its session.
2. **Cells.** A cell is one Postgres with its replica and its PgBouncer. The list of workspaces says in which cell each
   one is. The pods stay shared, as a pod can open any cell. A cell is full at 1,000 workspaces or 100 at work, a first
   guess that step 3 must test. A big customer gets a cell alone. waap plans cells too, in its ADR-0041.
3. **Moving a workspace** uses the state `migrating`, which exists: answer 503, copy, switch the cell, go on.
4. **Migrations** run cell by cell, a test cell first. New code must work with the old and the new schema.

metap needs no change for the addresses of cells (step 6 found that a server that hangs held up the others, and fixed it): it asks the product for the connection of a workspace. `tenant-manager` needs a field
`cell` and one connection template for each cell. waap does not use `tenant-manager`.

### The list of workspaces must not stop everything

- When the list cannot be read, use the last known answer for up to 15 minutes. A workspace that was suspended in this
  time stays open for as long. This is a choice, so it is a setting.
- The list gets a replica of its own, apart from every cell.

## Cache

| Data | Where | How long | Emptied by |
|---|---|---|---|
| Workspace and its state | memory of a pod, exists | 30 s | time, later an event |
| Roles and policies | memory of a pod, exists | 45 s | a change in the same pod at once, in others by time |
| Policies for records and fields | memory of a pod, [metap 208](https://github.com/metap-org/metap/pull/208) | 45 s | the same |
| Whether a session was ended | never | | |
| Published shop and products | Valkey, and memory of a pod | a minute, and a day when podzone is away | time, later the publisher |
| Pages and photos of a shop | CDN | a minute, and for ever for files with a version in the name | a new name |
| Counters of rate limits | Valkey | the window | time |

- Orders, money and stock are never read from a cache to decide something.
- The storefront goes on when Valkey is empty or away: it asks podzone, one request for each shop at a time.
- Photos of a shop have public names that change with their content, so a CDN can keep them.
- **Rate limits count in each pod today**, so ten pods allow ten times as much. The strict limits, for sign-in and orders,
  move to Valkey. The rough one belongs to the ingress.

## Jobs, events and calls

| Need | Use | Why |
|---|---|---|
| Work that must happen once somebody saved something: images, mails | the queue of metap in Postgres | Saved together with the record. Exists |
| Few events between services, with a route for each | RabbitMQ, the default of metap | waap has it. podzone has no such case |
| Many events, several readers, reading again from an earlier point | **Kafka** | views of shops, changes of products and orders, webhooks, updates of parcels |
| An answer is needed now, from another of our services | **gRPC**, by the rule below | |
| Browser, partner, admin, CRUD | REST of metap | Exists |

podzone runs Kafka and no RabbitMQ. waap already decided on both: RabbitMQ for control and Kafka for telemetry, in its
ADR-0022. The rule is the same, only podzone has no control events.

### Kafka

- The key of a message is the id of the store, so its events stay in order. A very big store gets its own topic.
- A message can come twice. Every reader remembers the id of the event, which is the id of the outbox row.
- Topics: `pod.catalog`, `pod.orders`, `pod.shipments`, `shop.views`, `in.webhooks`. Personal data of buyers stays out:
  an event has ids, and removing a buyer must not need a search through Kafka.
- A message that fails goes to a retry topic, then to a dead letter topic that raises an alarm.
- No Debezium. It needs a replication slot for each database, so for each workspace.

**Two gaps in metap stand in the way:**

1. `outbox-publisher` empties one database. With a database for each workspace nobody publishes events. podzone hides this
   with `OUTBOX_EVENTS_UNUSED`.
2. `eventbus` says that a second broker is only a new implementation. It is not: `ConsumedEvent` holds a private delivery of
   RabbitMQ. That package is promised to be stable and waap uses it, so it stays as it is. Publishing gets a small new
   interface, and the Kafka code is a **module of its own**, so waap does not even download it. Readers use a Kafka
   library directly, as groups and offsets have no match in RabbitMQ.

### gRPC

metap removed gRPC in November, and that was right for it: each operation was written three times. It does not come back
there. A call in podzone uses gRPC when all three are true:

1. it is between two of our services, inside the cluster;
2. it is called more than some hundred times a second, or it is a stream, or it has less than 5 ms;
3. a measurement says that the call matters. 0.2 ms of HTTP next to 10 ms of SQL does not.

First cases: `checkout` asks for prices and places the order, and a stream tells all pods that a workspace changed, in place
of asking every 30 s. Kubernetes spreads connections, not calls, and gRPC keeps one connection. So clients balance
themselves over a headless service, or a new pod gets no traffic.

## Kubernetes

| Workload | Copies | Grows with | Nodes |
|---|---|---|---|
| edge, storefront | 3 and more | CPU | general, over 3 zones |
| podzone | 3 and more | CPU, up to what PgBouncer can take | general, over 3 zones |
| worker | 0 to 20 | waiting jobs, with KEDA | cheap ones that may disappear. A job can run twice |
| readers of Kafka | 1 to the number of partitions | lag, with KEDA | general |
| PgBouncer | 2 for each cell | by hand. Two share the limit of a workspace | near its Postgres |
| Postgres | primary and replica for each cell | new cells, not more pods | own nodes with fast local disks |
| Kafka, Valkey | 3 each | by hand | own disks |

Missing before step 7, in [the manifests](../03-architecture-detail-design/10-deployment.md):

- Postgres is one pod, and its copies are from the last night. A crash loses up to
  a day. It needs a replica and continuous archiving of its log.
- No autoscaling, no spreading over nodes, no network policies, no TLS.
- Nothing collects the metrics, and there are no alarms.

### On own servers and in a cloud

One base with Kustomize and two overlays. Our programs know protocols and not products, so the image is the same.

| | Own servers | Cloud |
|---|---|---|
| Cluster | k3s or RKE2, MetalLB | EKS, GKE or AKS |
| Postgres | CloudNativePG, archive in S3 | the managed one. One server for each cell |
| PgBouncer | ours | also ours, so limits and behavior are the same |
| Files | SeaweedFS | S3 |
| Kafka | Strimzi | managed, or Strimzi |
| Valkey | a chart, with a replica | managed |
| Secrets | OpenBao, which metap knows | the one of AWS or Google, which metap knows |
| CDN | any outside, or a cache at the ingress | the one of the cloud |
| Certificates | cert-manager with a DNS challenge | the same, or the one of the cloud |

A pod in a cloud uses its own identity for S3: leave `S3_ACCESS_KEY`, `S3_SECRET_KEY` and `S3_ENDPOINT` empty. Not tried in a
cloud yet.

## metap and waap

waap and podzone share metap, and waap must not break. Its state after the merge of 29 pull requests today:

| Check of metap `master` against waap | Result |
|---|---|
| Build, vet and unit tests of its three Go modules | pass |
| Integration tests of management and the distributor, with Postgres and Redis | pass |
| Public Go API against 1.2.0 | nothing removed. Three structs can no longer be compared with `==`, and waap builds |
| REST contract | only additions |
| Database | one new table, migration 0104. **waap must run its migration before the new version** |

Not run: the tests of waap with ClickHouse, and its web app against the new `platform-ui` and `design-system`.

waap pins 1.2.0, so it gets nothing until it wants to. Its CI therefore also said nothing about a change in metap, though the
docs of metap claim so. [metap 207](https://github.com/metap-org/metap/pull/207) builds and tests waap, `tenant-manager` and
podzone on every pull request of metap.

Rules for a change in metap:

1. It adds. Something new is off, or behaves as before, until a product turns it on.
2. The packages promised as stable keep every name and signature. `gorelease` compares them before a release.
3. A new dependency such as Kafka or gRPC is a module of its own.
4. The job of metap 207 is green.
5. What only podzone needs is in podzone, or in `tenant-manager`.

| Change in metap | Default for waap |
|---|---|
| Policies for records in memory, metap 208 | off |
| Last known answer when the list of workspaces is away | off. waap has no list |
| `GET /ready` | new address |
| Look for outbox rows after a write, not twice a second | as today |
| Session, member and last use in one round trip in place of three | the same answers |
| S3 without a fixed key | only when no key is set |
| Publish events of all workspaces, over a small interface | off |

## Steps

Each ends with a load test that is compared with the one before.

| # | Step | Done when |
|---|---|---|
| 1 | PgBouncer in Docker and staging. Limits and disk of Postgres | **Done.** The test that killed Postgres passes with three pods |
| 2 | The load test in the repository, `make load`, and metrics of pools, queue and outbox | **Done.** One command gives the table above |
| 3 | The additions to metap without Kafka, and an index of the outbox by topic | **Done.** The list of workspaces can be away for 10 minutes. An idle workspace costs nearly nothing |
| 4 | Storefront: published shops in Valkey, public photos, CDN headers | **Done**, in [PZEP-0049](./PZEP-0049-storefront.md): 63 times. 20 times the reads of today on the same machine, and none reaches Postgres |
| 5 | Kafka: events of all workspaces, changes of shops, views | **Done**, in [PZEP-0050](./PZEP-0050-events-through-kafka.md), where the key of a message is the workspace and not the store: a reader that was off for an hour catches up, and nothing is lost or counted twice |
| 6 | Cells in `tenant-manager`, and moving a workspace | **Done**, in [PZEP-0051](./PZEP-0051-cells.md): a workspace moves while others work. A stopped cell stops only its own |
| 7 | Kustomize base with both overlays, autoscaling, replicas, archive, network policies | **Files are written**, in [PZEP-0052](./PZEP-0052-kubernetes-for-several-nodes.md). Open, on a cluster: a node goes away under load, and no order is lost |
| 8 | Checkout, with gRPC to podzone | **Done with a mock payment**, in [PZEP-0053](./PZEP-0053-checkout.md): no order lost and none twice. Open: 500 orders/s for five minutes. One computer did 146 |

Steps 1 to 3 help whatever comes later. Steps 4 to 8 can change order.

## Not chosen

| Idea | Why not |
|---|---|
| One database with a `workspace_id` in each table | Best for connections, but metap has no such column by design, and one missing filter shows the data of others |
| A schema for each workspace | Fewer connections, but as many files, and no restore of one workspace. PgBouncer solves the connections |
| Kafka in place of the queue for images | A job needs its own retries and time limit. A slow one would stop its whole partition |
| gRPC for everything between services | Two contracts for the same thing, and no gain where SQL takes the time |
| A service mesh now | One more system to run, for few calls between services. Look again after step 8 |

## Choices for the owner

All approved as proposed, on 2026-12-24.

1. The numbers under [Target](#target).
2. Storefront and checkout as programs of their own, apart from metap. Proposed: yes.
3. Only Kafka in podzone, without RabbitMQ. Proposed: yes.
4. Keep a database for each workspace, with cells. Proposed: yes.
