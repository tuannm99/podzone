# PZEP-0054: A worker for orders

## Status

Implemented, 2026-12-24. The owner asked for this proposal and its implementation together. The choices marked below are the
agent's, and each can be changed.

## Requirement sources

- [PZEP-0053](./PZEP-0053-checkout.md#measured): orders and images share the slots of the worker.
- [PZEP-0048](./PZEP-0048-architecture-for-high-load.md): 500 orders a second for five minutes, none lost and none twice.

## Problem

A paid checkout becomes an order in a job. `podzone-worker` does all jobs, one at a time, and an image takes about a second
where an order takes 10 ms. So a buyer who has paid waits behind the images of the team. More workers help, but each needs the
memory for images, 768 MB, to do work that needs a tenth of it.

## Design

```mermaid
flowchart LR
    Q[("meta_queue_jobs")] --> O["podzone-orders<br/>only checkout.place, 4 slots"]
    Q --> W["podzone-worker<br/>every job, 1 slot"]
    O --> T[("databases of the workspaces")]
    W --> T
```

`podzone-orders` is the program `podzone` once more, with other settings. Nothing changes in the queue or in the job.

| Setting | Value | Why |
|---|---|---|
| `JOBS_KINDS` | `checkout.place` | New in metap. `a,b` does only these kinds and `-a,-b` all others. A name that the service does not know stops the start, because such jobs would wait without a word |
| `JOBS_SLOTS` | `4` | To place an order is mostly waiting for the database |
| `COUNT_VIEWS` | `false` | New in podzone. More copies must not make Kafka sort the readers of views again |
| `AUDIT_DRAIN_SWEEP_SECONDS` | `0` | `podzone-worker` looks after databases that nobody uses |

| Choice (agent) | Why |
|---|---|
| `podzone-worker` still places orders as well | A paid order must not wait because one deployment is broken. The price: in a peak it also spends time on orders |
| The setting is in metap, not here | Every service with jobs can need it |
| It belongs to the component `checkout` in Kubernetes | Without the checkout there is nothing for it to do |

## Not in here

- Scaling by itself. Only production has KEDA, and production has no checkout yet. When it sells, `podzone-orders` needs what
  `podzone-worker` has there: a scaler that counts `checkout.place`, the network policies, and the settings for its Postgres.
- An index by kind in the queue. With 20,000 images waiting, to take one order costs 5.7 ms and not 1.3 ms.

## Measured

`make load LOAD="-only checkout -seconds 10"` on one computer with 4 cores, which also ran the load. All 16 workspaces are on
one Postgres. "Wait" is the time from the payment to the order.

| Case | Postgres | Checkouts a second | Wait: half, 95 %, longest | Orders lost, twice |
|---|---|---|---|---|
| Only `podzone-worker`, as before | 1 CPU | 168 | 25 s, 41 s, 44 s | 0 |
| Both | 1 CPU | 114 to 129 | 7 to 10 s, 12 to 15 s, 16 s | 0 |
| Only `podzone-orders`, while 20,000 images wait that nobody makes | 1 CPU | 157 | 14 s, 24 s, 26 s | 0 |
| Both | 3 CPU | 229 to 234 | 8 to 9 s, 13 s, 14 s | 0 |

- **Orders no longer depend on images.** They go on while no image is made at all.
- **The limit is the CPU of Postgres, not the number of workers.** With one CPU it was at 100 % while half of the computer had
  nothing to do. So faster orders took some of the checkouts at the same time, and more workers would take more.
- With one CPU of Postgres about 50 orders a second went the whole way from the checkout to the order. If that holds for more,
  **500 a second need about 10 CPUs of Postgres**. That is a calculation and not a measurement. Workspaces on several servers
  ([PZEP-0051](./PZEP-0051-cells.md)) are how to get them, but one shop is on one server only.

## Acceptance

| # | Criterion | Test |
|---|---|---|
| 1 | A process does only the kinds that it is told, and refuses unknown names | `pkg/app` of metap |
| 2 | Orders go on while the images do not | [Measured](#measured) |
| 3 | As many orders as paid checkouts | `make load` |
| 4 | Each setting reaches its program, and the files are valid | `kustomize build`, `kubeconform` |
