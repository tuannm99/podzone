# Design DB Design

Parent: [Design Service](./README.md). Source: `internal/design/migrations/sql`.

One Postgres database `design` for all workspaces.

| Table | Content |
|---|---|
| `designs` | `tenant_id`, `store_id`, name, status (`uploading`, `checking`, `ready`, `rejected`), storage keys, SHA-256, size of original and preview, `drawn` |
| `design_drafts` | the document of a product, its template, `number`, and the revision that was made of exactly this document. Key `(tenant_id, store_id, product_id)` |
| `design_versions` | the document of each revision, by revision id. Never changes |

A design is checked once, so the queue of the worker is a part of its row: `check_attempts`,
`check_at` (when a worker may take it, or when its lease ends), `lease_token`, and
`checked_at`, by which workspaces take turns.

`design_drafts.product_id` is a logical reference to `products` in Backoffice, and `revision_id` to
`design_revisions` in Mockup.

Drawn files are deleted a day after their check, since a revision has its own copy. The
files that people uploaded stay.

`design_placements.design_id` in the Mockup service holds ids of this table, and has its own
copy of the file.
