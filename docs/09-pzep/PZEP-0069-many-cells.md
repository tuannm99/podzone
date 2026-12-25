# PZEP-0069: Many cells

## Status

Implemented, 2026-12-25.

## Requirement sources

- The owner, 2026-12-25: approved the ten phases of [PZEP-0066](./PZEP-0066-ten-phases.md). This is phase 9.
- The owner, 2026-12-25: `nextgen-gateway` is there to do the routing.
- [PZEP-0063](./PZEP-0063-pods-of-a-cell.md), step 5: workspaces that nobody uses go to the storage.

## Problem

- **An empty workspace costs as much as a used one.** Its database takes 12 MB, is migrated with each release, and each round of the
  background work opens it. Most of 100,000 would be trials that nobody opens again.
- **Every request passes `cellproxy`**, and it used 130 µs of a core for each, more than the storefront for a page from its cache.
- **Shops in a cell could not sell** in Kubernetes, as `checkout` was not part of one.

## Decisions

1. **A workspace that nobody used for 30 days sleeps** (`TENANT_SLEEP_AFTER_DAYS`, 0 for none). Used means a session, an API key, a
   change in the history or an event. One with waiting events or jobs, or with more than `TENANT_SLEEP_MAX_MB` (200), stays.
2. **The storage counts only after it was read back.** The program `sleeper` closes the workspace, waits until every service knows,
   writes the database to the files of the workspace, reads it back, compares the checksum, and only then drops the database.
3. **The first request wakes it and waits**, for up to 20 seconds. All others for the same workspace wait for the same try. After that
   they get 503 with `Retry-After`. Background work, migrations and the rounds of jobs leave a sleeping workspace alone. It is
   migrated when it wakes.
4. **The program is one of its own, with one copy.** It needs the login that makes databases and the storage. Without it, sleeping
   workspaces answer 503, and all others go on.
5. **`nextgen-gateway` in Rust replaces the `cellproxy` in Go**, with the same settings, ports, measures and place. The Go one is
   deleted here and in tenant-manager, as two would have to agree on each rule. It was an experiment with routes in a file, a fixed
   key, limits and an open page to change routes. None of this is left: the edge limits callers, metap checks who they are, and
   the routes come from the list of workspaces.
6. **`checkout` can be part of a cell**: `components/cell-checkout` in each cell and `components/cellproxy-checkout` once. Both are off
   in `onprem` and `cloud`, as payments are a mock.

## Results

### nextgen-gateway, now `switchyard`

Both programs with the same list in Postgres, one core, and the same service behind them, which answers with a page of 11 KB. Each
number is from two runs of 8 seconds:

| | Go | Rust |
|---|---|---|
| 96 callers | 9,600 to 10,900 requests a second | 22,200 |
| CPU for each | 81 to 94 µs | 35 µs |
| 400 callers | 7,000 to 9,100 requests a second | 17,400 to 17,900 |
| Most memory | 65 to 68 MB | 49 to 50 MB |

The Go one here is already faster than the one of PZEP-0063, which reused fewer connections.

- The list of workspaces hung for 40 seconds under load: no request of a known workspace failed or waited. One for a new address got
  503 after 3 seconds, and worked when the list was back. A restart of Postgres needs nothing.
- All 153 steps of `make dev-check` pass with it and two cells, and it uses 13 MB there.

### Workspaces that sleep

1,016 workspaces on one computer with 4 cores that also runs the two cells, 853 of them asleep:

| | Awake | Asleep |
|---|---|---|
| Space of one that is nearly empty | 11 MB in Postgres | 0.25 MB in the storage |
| Opened by a round of the background work, a migration and a dump | yes | no |

- **To sleep:** 170 take about 2 minutes. 70 seconds of that are two waits of 35, so that every service knows.
- **To wake one:** 0.75 to 0.95 seconds until the answer to the first request.
- **To wake many at the same time:** 1.5 to 2 each second, 4 at a time, as the restore keeps the processors busy. With 20 at the
  same moment most buyers get 503 after 5 seconds, which is how long the storefront waits, and see the shop when they try again. All
  others are not affected.
- `sleeper` uses 7 MB when idle and up to 38 MB at work.

A database of a sleeping workspace was left once in 340: `autovacuum` worked in it, and only a superuser may end that. The drop now
tries the way in which Postgres stops it, and each round removes what is left.

## Not in here

- Workspaces that share tables. metap does not have them by design.
- A second copy of `sleeper`. A wake of one workspace is safe with two, but one is enough and simpler to watch.
- The daily dumps of Postgres do not have sleeping workspaces. They are in the storage, which has a copy of its own, see
  [10-deployment.md](../03-architecture-detail-design/10-deployment.md).

## Links Back To Delivery

- [SRS baseline](../01-srs/podzone-srs.md)
- [Traceability matrix](../01-srs/traceability-matrix.md)
- [Status](../STATUS_CURRENT.md)
