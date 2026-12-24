# PZEP-0060: Fewer statements for an order

## Status

Implemented, 2026-12-24. It is step 4 of the review of workspaces from the same day. The owner asked for it. The choices are
the agent's, and each can be changed.

## Requirement sources

- [PZEP-0048](./PZEP-0048-architecture-for-high-load.md): the target is 500 orders in a second for a few minutes.
- [PZEP-0054](./PZEP-0054-orders-apart-from-other-jobs.md): the CPU of Postgres is the limit, and not the workers.

## Problem

An order of a buyer, from the basket to its history, took 90 statements. Where the time of Postgres went, with one buyer at
a time:

| Part | ms for an order |
|---|---|
| The records themselves: checkout, order, address, parcel, line | 8 |
| Outbox: write 10 rows, find them, mark them | 5 |
| History of the records | 4 |
| The queue | 3 |

Seven of the ten rows in the outbox were events that no program reads. A third of all statements only opened and closed
transactions and savepoints.

## Design

Most of it is in metap, where each product gets it.

| Change | Where | On for |
|---|---|---|
| Events that nobody reads are not written. podzone names the ones for Kafka, or none without Kafka | `app.Options.EventsWanted` | who sets it |
| A read alone needs no transaction | `tenancy.Router.View` | each product with a database for each workspace |
| The steps of a checkout run without savepoints | `tenancy.WithoutSavepoints` | the calls that ask for it |
| An entry of the history is written without a look whether it is there. The index refuses the second one | `audit` | all |
| Of two copies that take the same entries, the second goes on with other work | `audit` | all |
| Rows of the outbox are marked together, and nobody waits for another copy | `outbox.MarkDone` | all |

The last one also ends a deadlock between two copies that marked the same rows. Nothing was lost by it, as the work was
done again.

## What it brought

Docker on one machine, Postgres with 1 CPU, 32 buyers in 16 shops for 10 seconds. Old and new took turns, two runs each:

| | Before | After |
|---|---|---|
| Statements for an order | 90 | 44.5 |
| CPU of Postgres for an order | 24.5 and 26.4 ms | 17.4 and 18.6 ms |
| Paid checkouts in a run | 1,385 and 1,510 | 2,011 and 2,045 |

So half of the statements are gone, but only 29% of the CPU: those that went were the cheap ones. **For 500 orders in a second
Postgres still needs about 9 CPUs**, on one server or on several cells. It was about 13.

## Not chosen

| Idea | Why not |
|---|---|
| Keep the plan of the query that takes a job, 2 ms each time | The plan of an empty queue is slow in a full one, and a peak is when that would happen |
| Keep products and prices of a basket in memory | Three cheap reads, against a buyer who pays an old price |
| No history for checkouts and orders | The team needs it |

## Risks

- **A new reader of events must be named in `internal/podzone/events`.** Events of before that do not exist.
- In a checkout nobody may go on after a refused write. Then nothing is kept, and the caller gets an error.

## Acceptance criteria

| # | Criterion | Test |
|---|---|---|
| 1 | Each paid checkout has one order | All 71,672 of the 16 shops, over all runs |
| 2 | Everything else works as before | 153 checks of `make dev-check`, Go tests of podzone, all integration tests of metap |
| 3 | An entry that comes twice is in the history once, and its chain is whole | `audit` in metap |
| 4 | A step without savepoints keeps all or nothing | `tenancy` in metap |
| 5 | Shops still change on the page at once | `make dev-check`, with Kafka |
