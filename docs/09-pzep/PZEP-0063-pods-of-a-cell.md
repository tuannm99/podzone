# PZEP-0063: Pods of a cell

## Status

Implemented, steps 1 to 4 on 2026-12-24 and step 5 with [PZEP-0069](./PZEP-0069-many-cells.md) on 2026-12-25. Steps 1 to 3 were
tried with two cells in [Docker](../../deployments/docker/metap/cells.yml). The files of step 4 are valid, but nobody has run them
on a cluster yet.

## Requirement sources

- The question of the owner: every pod serves every workspace in every database. Is that right with 100,000 workspaces?
- [PZEP-0051](./PZEP-0051-cells.md): a workspace belongs to a cell, which is one Postgres with its PgBouncer.

## Answer

**It is right for one or two cells, and wrong for 100,000 workspaces.** [PZEP-0051](./PZEP-0051-cells.md) divided only the
databases. With pods, workers and a queue for all, these stop first:

| What | With 100,000 workspaces |
|---|---|
| Each process looks into the database of every idle workspace every 5 minutes, for entries that somebody left | 333 new connections a second for **each** process. It would not finish in time |
| All jobs are in one queue, and a worker looks at every workspace that waits | 560 ms to take one job when all wait, measured in [PZEP-0062](./PZEP-0062-jobs-at-a-time-for-all-workspaces.md) |
| Each pod opens a pool for each workspace that it sees, and sees all of them | 20 pods and 5,000 busy workspaces are up to 100,000 pools. PgBouncer takes 5,000 callers in each copy |
| Each pod remembers roles, limits and addresses of all | More pods, fewer hits, and more questions to the database |
| A mistake, or a cell that hangs, fills the pods | Everybody notices it, not one cell |

## Design

A cell gets everything that works for its workspaces. Only little stays for all.

```mermaid
flowchart LR
    B["Browser"] --> E["edge: which cell?"]
    E --> A1["podzone, workers"]
    E --> B1["podzone, workers"]
    subgraph A["cell a: 1,000 workspaces"]
        A1 --> AQ[("queue")]
        A1 --> AP["PgBouncer"] --> AD[("Postgres")]
    end
    subgraph C["cell b"]
        B1 --> BQ[("queue")]
        B1 --> BP["PgBouncer"] --> BD[("Postgres")]
    end
    E -.-> T[("tenant-manager: list of workspaces")]
```

- **In a cell every pod still serves every workspace.** So a pod may die, and a workspace needs no pod of its own.
- **More workspaces are more cells**, and no cell gets bigger. What was tested with one is true for the hundredth.
- A big customer gets a cell alone. A new version goes to one cell first.

Which cell? The list of workspaces says it, in the column `cell`. It is no calculation from the id, so a workspace can move and
a new cell changes nothing for the others. A new workspace goes to the open cell with the fewest.

| Step | What | When |
|---|---|---|
| 1 | A process can be told its cells. It lists only their workspaces, and refuses others with 421 | With the second cell. Small: the registry of `tenant-manager` gets a filter, and then the look into idle databases, the schedules and the caches are small too |
| 2 | The edge finds the cell of a workspace by its address or `X-Tenant-ID`, and remembers it. A 421 makes it ask again | With step 1 |
| 3 | The database `podzone`, with the queue, for each cell | With step 1 |
| 4 | Kustomize makes a whole cell from one folder. HPA and KEDA count for each cell | With step 1 |
| 5, see [PZEP-0069](./PZEP-0069-many-cells.md) | Workspaces that nobody used for months go to the object storage, and come back with the first request | When idle ones cost more than busy ones |

## How steps 1 to 3 work

| Part | What it does |
|---|---|
| `CELL=b` | Tells `podzone`, its workers and `storefront` their cell. `DATABASE_URL` and `TENANT_DSN_TEMPLATE` are then those of the cell. Without `CELL` a process has all cells, as before |
| Another cell's workspace | `podzone` answers 421 with `X-Tenant-Elsewhere: <id>`. The storefront passes this on and does not keep it |
| `cellproxy`, now [`nextgen-gateway`](../../nextgen-gateway/README.md) in Rust, see [PZEP-0069](./PZEP-0069-many-cells.md) | Stands between the edge and the cells. It finds the workspace by the session, `X-Tenant-ID` or the address, and remembers its cell. After 30 seconds it asks again, but still uses the old answer meanwhile, for up to an hour. After a 421 it waits for the new answer and sends the request once more, if the body has at most 1 MB. Each copy sends at most 1,000 requests at a time to one service of a cell, and refuses more with 503 |
| Queue | In the database `podzone` of each cell. `move-tenant` takes the waiting jobs along, with `TENANT_JOBS_DATABASE=podzone` |
| Kafka | One for all. The topics of the cell `b` begin with `b.`, those of the first cell have the names they had |
| Photos of blank products | Each cell has its own rows. A new version has the same id in every cell, and is also written to the storage, where a cell finds one that it does not have. So a design still opens after its workspace moved |

Shared by all cells: `tenant-manager` and its list, `cellproxy`, the pages, the storage, Kafka and the keys for sessions.
`cellproxy` checks no permission. A wrong answer sends a request to a cell that refuses it.

## Kubernetes

| Folder | Content |
|---|---|
| `programs` | What serves workspaces, for every environment. The ConfigMap `podzone-cell` says where its databases are |
| `components/cell` | Copies that grow with the load of this cell alone |
| `components/new-cell` | The job that makes the queue of each cell after the first |
| `components/cellproxy` | The proxy, for environments with several cells |
| `onprem/cells/b`, `cloud/cells/b` | A whole cell. In a cloud its Postgres is another server of it. A copy of it with another letter is the next one, see [10-deployment.md](../03-architecture-detail-design/10-deployment.md) |

All cells are in one namespace, so they share the secrets, and their names end with the cell. Every selector has the label `cell`.
The list of workspaces is read through the PgBouncer of the first cell. Straight to its Postgres, each new cell would take up to 60 of
its 360 connections, and the second one would be too many.

A script rendered three cells and compared them: each service, disruption budget and scaling finds only the pods of its cell, and
each address and certificate exists.

## Measured

Two cells on one machine, with a write and a page of the shop 5 times a second for one workspace in each:

| What | Cell `default` | Cell `b` |
|---|---|---|
| All 153 steps of `make dev-check` | one of its two workspaces is here | and one here |
| All programs of `b` killed, started again after 9 s | no request failed | 503 for 10 s |
| Postgres of `b` hangs for 12 s | no request failed | requests wait |
| A workspace moves to `b` while it is used | 503 for its writes for 30 s, its pages stay. All 249 writes that were answered with 201 are there, and so are its 3 waiting jobs | no request of the other workspace failed |

`cellproxy` adds 0.2 ms to a request, and at most 1 ms to 99 of 100. It uses 8 MB of memory. The programs of `b` have no
connection to the workspaces of `default`, only one or two to the list of workspaces.

### `cellproxy` under load

One copy, on a machine with 4 cores that it shared with the callers and two empty services, for 107 workspaces:

| What | Result |
|---|---|
| As much as it can do | 15,000 to 17,000 requests a second, with about 130 µs of CPU each. So a core does about 7,500 |
| 2,500 callers wait for a cell that hangs | 1,000 of them have a place and the others get 503. A caller of the other cell gets an answer in 82 ms or less in 99 of 100, while refusing 43,000 requests a second used all cores |
| 8,000 requests a second for shops that do not exist | the others get an answer in 6 ms or less in 99 of 100 |
| The list of workspaces hangs for 45 s | 99 of 100 in 3.4 ms or less, and the slowest in 7 ms. At first it was 1,488 ms and 3 s, as everybody waited for the list each time that an answer was older than 30 seconds |

A copy in Kubernetes may use one core, and there are 3 to 10, so together they do 22,000 to 75,000 requests a second.

Not measured: many cells, and big answers.

## What a database for each workspace costs

An empty workspace has 12 MB. 100,000 are 1.2 TB, in about 100 cells with a replica each, also when only a few thousand work. If
most of them are free trials, that is too much, and step 5 comes before more cells. Tables that all share would be cheaper. They
would need a workspace in each row, which metap does not have by design, and one forgotten filter would show the data of others.

## Not chosen

| Idea | Why not |
|---|---|
| A pod for each workspace | 100,000 pods, most of them idle |
| The edge sends a workspace always to the same pod | Helps the caches, but queue, workers and mistakes stay shared. It can come later, in a cell |
| Everything now | One cell carries what there is. The first two cells need steps 1 to 4, not the hundredth |

## Open

- How many workspaces a cell carries. 1,000 is a guess, to be measured.
- The list of workspaces is then the only thing that all need. It needs a replica, and pods already go on for 15 minutes without it.

## Acceptance criteria

| # | Criterion |
|---|---|
| 1 | A process of one cell opens no database of another, and refuses its workspaces. Done |
| 2 | A cell without any pod or without Postgres stops only its own workspaces. Done |
| 3 | A workspace moves to another cell, and its next request arrives there. Done |
| 4 | A process with one of ten cells looks into a tenth of the idle databases. It lists only its own workspaces, tested with two cells |
