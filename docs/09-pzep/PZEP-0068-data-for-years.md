# PZEP-0068: Data for years

## Status

Implemented, 2026-12-25.

## Requirement sources

- The owner, 2026-12-25: approved the ten phases of [PZEP-0066](./PZEP-0066-ten-phases.md). This is phase 8.

## Problem

- **History has no end.** Each order writes about four entries, and nothing ever removes one. For a busy workspace it is the largest
  table after a year, also in each backup and each move to another cell.
- **Nobody makes the tables of the next months.** History has a table for each month. A migration makes them 12 months ahead, and podzone
  should go on, but since [PZEP-0059](./PZEP-0059-logins-of-postgres.md) its login may make no table. After a year without a
  release all history would be in one table that never ends.
- Nobody knows how a workspace with 1 million orders behaves, or how long it takes to bring one back.

## Decisions

1. **12 full months of history stay in the database.** `AUDIT_KEEP_MONTHS`, 0 keeps all. Older months go to the storage of the workspace,
   under `audit/`, in files of up to 20,000 entries.
2. **Two programs, each with what it may do.** The worker of podzone has the storage: each night it writes files, reads each back,
   computes the chain of hashes again, and only then notes it in `meta_audit_archives`. `tenant-manager` owns the tables: once a day it
   removes a month if every entry of it is in a noted file, and makes the tables of the next three months.
3. **The chain goes on over the files.** Each one starts with the hash where the one before ends. So a changed or missing file is
   found, and the check of the database starts where the files end.
4. **A person who reaches the end of a history is told** that older entries are in the archive. `podzone history restore <workspace>
   2026-01` brings a month back for 30 days, and it looks as before.
5. **Orders stay in the database**, all of them. Teams search in them, and 1 million are no problem, see below. Finished jobs already go
   after 7 days, and so do sent rows of an outbox. A finished job says nothing that the order and its history do not say, so none goes to
   the storage. This differs from the plan.

## Results

A workspace with 1,015,000 orders over 36 months, 4 million history entries and 5.9 GB, on the stack of this repository, with one person
asking at a time:

| | |
|---|---|
| First and next page of the orders, one order | 5, 5 and 3 ms |
| Search for a name, for words that no order has | 36 and 3 ms |
| Placing an order | 7 ms |
| Report of 3, 6, 12 months | 220, 300, 400 ms |
| Writing 2.58 million entries of 25 months to the storage | 3 min 19 s, 129 files, 240 MB |
| Checking all those files | 1 min 58 s |
| The database after the tables of these months were removed | 3.6 GB instead of 5.9 GB |
| One month back into the history | 12 s for 111,000 entries |
| Dump with `pg_dump`, back with `pg_restore` | at 4.9 GB: 1 min 3 s for a file of 659 MB, 3 min |

The search took 1.1 s at first and read the whole table, although each field had its index. The statement was prepared once for all
texts, and Postgres then takes one plan for all of them. metap now lets it plan a search for each text.

## Links Back To Delivery

- [SRS baseline](../01-srs/podzone-srs.md)
- [Traceability matrix](../01-srs/traceability-matrix.md)
- [Status](../STATUS_CURRENT.md)
