# PZEP-0063: Pods of a cell

## Status

Proposed, 2026-12-24. Nothing of it is built. It waits for the approval of the owner.

## Requirement sources

- The question of the owner: every pod serves every workspace in every database. Is that right with 100,000 workspaces?
- [PZEP-0051](./PZEP-0051-cells.md): a workspace belongs to a cell, which is one Postgres with its PgBouncer.

## Answer

**It is right for one or two cells, and wrong for 100,000 workspaces.** Cells divide the databases today. The pods, the workers
and the queue are still shared by all, and these stop first:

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

| Step | What | When |
|---|---|---|
| 1 | A process can be told its cells. It lists only their workspaces, and refuses others with 421 | With the second cell. Small: the registry of `tenant-manager` gets a filter, and then the look into idle databases, the schedules and the caches are small too |
| 2 | The edge finds the cell of a workspace by its address or `X-Tenant-ID`, and remembers it. A 421 makes it ask again | With step 1 |
| 3 | The database `podzone`, with the queue, for each cell | With step 1 |
| 4 | Kustomize makes a whole cell from one folder. HPA and KEDA count for each cell | With step 1 |
| 5 | Workspaces that nobody used for months go to the object storage, and come back with the first request | When idle ones cost more than busy ones |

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
| 1 | A process of one cell opens no database of another, and refuses its workspaces |
| 2 | A cell without any pod or without Postgres stops only its own workspaces |
| 3 | A workspace moves to another cell, and its next request arrives there |
| 4 | A process with one of ten cells looks into a tenth of the idle databases |
