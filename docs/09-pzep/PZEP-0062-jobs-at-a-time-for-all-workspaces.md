# PZEP-0062: Jobs at a time for all workspaces, and a limit for connections

## Status

Implemented, 2026-12-24. The owner approved both parts. The choices are the agent's, and each can be changed.

## Requirement sources

- The question of the owner: how does one job run for all workspaces at the same time?
- [PZEP-0053](./PZEP-0053-checkout.md): the address of a buyer who did not pay goes away after 7 days.
- [PZEP-0048](./PZEP-0048-architecture-for-high-load.md): the first limit is connections to Postgres.

## Problem

1. podzone had no job by the clock. A new checkout started the cleaning of old ones, so **a shop that nobody visited any more
   kept the addresses of its last buyers for ever**.
2. The databases `podzone` and `tenant_manager` are reached past PgBouncer. A program took as many connections to the second
   as its node has CPUs. All copies together could ask for more than the 300 of Postgres.

## Jobs at a time

```mermaid
flowchart LR
    C["19:17 UTC, any worker"] -->|"one transaction: the time is done, and a job for each workspace"| Q[("queue")]
    Q --> W1["worker"]
    Q --> W2["worker"]
```

"At the same time" has two meanings, and only the second is a job:

| Wanted | How |
|---|---|
| Something changes for everybody in the same second, such as a sale that starts | No job. Keep the time in the record, and compare it with the clock when reading |
| Work is done for everybody, for the same period | A schedule. All jobs carry the same time, and run when a worker is free |

`Options.Schedules` is new in metap, and `ordering.Schedules` is the list of podzone. It has one: `checkout.clean`, each night.

| Choice (agent) | Why |
|---|---|
| Each time is made once, by whichever worker is first. Time and jobs are one transaction | No leader, and no program of its own that can be down |
| After a pause only the last time is made up for. A workspace whose job still waits gets no second one | A job works up to its time, so one is enough |
| Starts are spread over an hour | Each workspace opens a database. See below |
| Suspended workspaces get none | Their next night after they open does it |
| No Kafka, and no CronJob of Kubernetes | The queue has retries and turns already. A CronJob for each workspace would be thousands of pods |
| The first job is the cleaning, not a report of sales | Reports come from the orders already, and nothing is slow there |

### Measured

The queue in one Postgres, all jobs from one schedule:

| Workspaces | To make all jobs | A worker takes one, when all wait | When spread over an hour |
|---|---|---|---|
| 1,000 | 12 ms | 5 ms | 2 ms |
| 10,000 | 80 ms | 38 ms | 3 ms |
| 100,000 | 1 s | **560 ms** | 18 ms |

## Connections past PgBouncer

| Program | `podzone` | `tenant_manager` | Copies at most | Together |
|---|---|---|---|---|
| podzone | 4 | 2 | 10 | 60 |
| podzone-worker | 2 | 2 | 20 | 80 |
| podzone-orders | 4 | 2 | 2 | 12 |

That is 152, and up to 190 while a new version starts. With 150 from PgBouncer and some for `tenant-manager`, 360 are
enough, so `max_connections` of the cluster goes from 300 to 360. Its 4 GB fit them.

## Risks

- **metap migration 0106** has to run first, as `setup.yml` does.
- A time without a worker is made up for when one starts, so by day.
- One time zone for all workspaces. A schedule by the zone of each shop needs a field that no workspace has.
- A Postgres of a cloud has its own `max_connections`. It needs 360 too.

## Acceptance criteria

| # | Criterion | Test |
|---|---|---|
| 1 | Eight processes at once make one job for each workspace | `queue` in metap |
| 2 | After a pause there is one job, and none is lost when the list of workspaces is away | `queue` in metap |
| 3 | A buyer who did not pay is forgotten without a new checkout | `checkoutapi` |
| 4 | The whole way with a real worker | Docker |
| 5 | Everything else works with the smaller pools | 153 checks of `make dev-check` |
