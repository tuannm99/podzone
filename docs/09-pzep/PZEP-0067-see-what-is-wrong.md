# PZEP-0067: See what is wrong

## Status

Implemented, 2026-12-25.

## Requirement sources

- The owner, 2026-12-25: approved the ten phases of [PZEP-0066](./PZEP-0066-ten-phases.md). This is phase 7.
- Phase 6 took parts away one after the other. Nobody would have been told of any of them.

## Problem

- podzone and `tenant-manager` had the measures of metap. The storefront, `checkout` and `catalog` had a few counters of their own,
  without times or errors, and `cellproxy` had none. Nothing collected them.
- A program that is up can be of no use, because Kafka or the storage is away. No measure said that.
- An error in a log could not be matched to the request of a buyer, and a slow statement not to who asked for it.

## Decisions

1. **Each program has the same measures**, from metap: requests by route and status, their times, and its own counters. For those
   that metap does not run, `internal/measures` does it.
2. **Each program asks what it needs whether it answers**, every 15 seconds: `metap_dependency_up{name}`. podzone asks the
   database of the service, those of the workspaces on their way through PgBouncer, the storage and Kafka. `/ready` does not use
   it: else a Kafka that is away would take all of podzone away.
3. **One id for a request.** The first program behind the edge makes it, and it is in the answer as `X-Request-ID`. The storefront and
   `checkout` pass it on to podzone. Errors have it in the log, and so has each statement that takes longer than
   `LOG_SLOW_QUERIES_MS`, 500. A job has its own id, that of its row in `meta_queue_jobs`. Statements are logged without values,
   as those are data of customers.
4. **Prometheus with rules, and Grafana with one dashboard**, in `deployments/kubernetes/monitoring`. Docker uses the same files:
   `make watch`. A cluster that has its own needs only the rules and the dashboard.
5. **Rules are about what a person notices or loses**, and about what is away. None is about CPU or memory.
6. **The rules are tried.** `make break ALERTS=1` keeps each part away until its alert fires, and fails if none does.

## Not in here

- Who gets the alerts, and how: the owner decides. Prometheus shows them until then.
- Tracing with spans, and a store for logs. The id finds a request in the logs that a cluster collects anyway.
- Measures of Postgres, PgBouncer and Kafka themselves. Each needs one more program, and what they do to us is measured.

## Links Back To Delivery

- [SRS baseline](../01-srs/podzone-srs.md)
- [Traceability matrix](../01-srs/traceability-matrix.md)
- [Status](../STATUS_CURRENT.md)
