# PZEP-0051: Workspaces on several Postgres servers

## Status

Implemented, 2026-12-24. It is step 6 of [PZEP-0048](./PZEP-0048-architecture-for-high-load.md), whose owner approved cells and
asked for work without questions. The choices marked below are the agent's, and each can be changed.

## Requirement sources

- [PZEP-0048](./PZEP-0048-architecture-for-high-load.md): one Postgres is full at some number of workspaces. A cell is one
  Postgres with its PgBouncer. A workspace moves while others work, and a stopped cell stops only its own.

## Problem

Every workspace has a database of its own, but all of them were on one server. That server was the limit of podzone, and when it
stopped, everybody stopped.

## Design

```mermaid
flowchart LR
    R[("list of workspaces: cell")] --> P["podzone, worker"]
    P --> A["PgBouncer"] --> PA[("Postgres, cell default")]
    P --> B["PgBouncer b"] --> PB[("Postgres, cell b")]
    M["tenant-manager move-tenant"] -->|"copies"| PB
    PA -->|"reads"| M
```

The row of a workspace names its cell. The operator names the servers in the environment, so the list still holds no address
and no password. All of it is in `tenant-manager`, whose README has the settings and what to do when a move breaks. podzone
only reads the same settings. Without them everything is in the cell `default`, as before.

| Choice (agent) | Why |
|---|---|
| New workspaces go only to cells in `TENANT_NEW_CELLS`, the one with the fewest | A cell for one big customer must not fill up by itself |
| Migrations go cell by cell and stop before the next one after a failure | A first cell with test workspaces shows a bad migration before customers see it |
| A move copies with `pg_dump`, and the workspace is closed meanwhile | Logical replication would close it for seconds only, but needs settings on each server and handles no change of tables. A workspace is small |
| The old database refuses writes before the copy starts | A copy of podzone remembers for 30 seconds where a workspace is. No promise of ours has to hold for the data to be right |
| The old database stays, as `moved_…` | Nobody can open it by accident, and a person can look at it. The sweep of `TENANT_DROP_AFTER_SECONDS` removes it when that is on |
| `move-tenant` is a command and no button | An operator does this seldom. It needs `pg_dump`, so it has an image of its own (`move` in the Dockerfile) |

### A server that hangs

A server that is stopped refuses at once. One that hangs says nothing, and that was worse. A test with a paused Postgres found
two places where it held up workspaces on the other server. Both are fixed in metap:

1. Audit entries, jobs and events were taken from the databases one after the other. With one server paused for 40 seconds,
   those of a healthy workspace waited for 30. Now each server has its own round.
2. A job took its slot of the worker for up to 5 minutes, and used up its three attempts within seconds while its workspace
   moved. Now the worker asks first, for 5 seconds at most, and the job waits without an attempt.

The readers of Kafka also said no goodbye when a worker stopped, so views waited for up to 45 seconds after each new version. Now
they do, and after a crash it takes 15 seconds.

### Contract

| Setting | Program | Without it |
|---|---|---|
| `TENANT_CELLS` | podzone, its worker, tenant-manager | One cell, `default` |
| `TENANT_DSN_TEMPLATE_<NAME>` | the same | The program does not start when a cell of `TENANT_CELLS` has none |
| `TENANT_ADMIN_DATABASE_URL_<NAME>` | tenant-manager | The same |
| `TENANT_NEW_CELLS` | tenant-manager | `default` |

A workspace that moves answers 503, as for `migrating` before. A new cell goes to podzone first and to tenant-manager after it.

## Measured

The Docker dev with `deployments/docker/metap/cells.yml`, two workspaces that write twice a second:

| What | The workspace | The one in the other cell |
|---|---|---|
| Moves to the other server | closed for 30 seconds. 133 writes got an answer, and 133 records are there | no failed request |
| Its server is stopped for 25 seconds | 503, and works 7 seconds after the start | no failed request |
| Its server hangs for 40 seconds | requests wait until they give up | no failed request. Audit entries leave within a second, a picture is checked in 0.6 to 1.5 seconds, a view counts in 0.3 |

## Not in here

- A cell in staging. [PZEP-0052](./PZEP-0052-kubernetes-for-several-nodes.md) has the files for a cluster of several nodes.
- Requests for a server that hangs wait for up to 15 seconds in PgBouncer. Many of them could fill a copy of podzone. A limit for
  each workspace is a later step.
- The list of workspaces and the accounts of the service are still on the first server. PZEP-0048 gives them one of their own.
- Moving many workspaces with one command, and a move without a closed minute.

## Acceptance

| # | Criterion | Test |
|---|---|---|
| 1 | Each write that got an answer is there after a move, also from a program that did not hear of it | `cells` in tenant-manager, Docker |
| 2 | A move that fails changes nothing, and one that broke off can go on or be cancelled | `cells` in tenant-manager |
| 3 | Nobody can read or write the old database after a move | `cells` in tenant-manager |
| 4 | A bad migration stops before the next cell | `cells` in tenant-manager |
| 5 | A cell that stops or hangs stops only its own | `outbox`, `queue` and `app` in metap, Docker |
