# Design DB Design

Parent: [Design Service](./README.md). Source: `internal/design/migrations/sql`.

One Postgres database `design` for all workspaces.

| Table | Content |
|---|---|
| `designs` | `tenant_id`, `store_id`, name, status (`uploading`, `checking`, `ready`, `rejected`), storage keys, SHA-256, size of original and preview |

A design is checked once, so the queue of the worker is a part of its row: `check_attempts`,
`check_at` (when a worker may take it, or when its lease ends), `lease_token`, and
`checked_at`, by which workspaces take turns.

`design_placements.design_id` in the Mockup service holds ids of this table, and has its own
copy of the file.
