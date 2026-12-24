# PZEP-0059: podzone owns nothing in Postgres

## Status

Implemented, 2026-12-24. It is step 3 of the review of workspaces from the same day. The owner asked to go on with it. The
choices are the agent's, and each can be changed.

## Requirement sources

- [PZEP-0048](./PZEP-0048-architecture-for-high-load.md): one server has the databases of many workspaces.
- The review of workspaces, 2026-12-24: one login of Postgres could do everything, and in staging it was a superuser.

## Problem

podzone answers everybody in the internet, and connected with the same login as the migrations. In Docker and staging that
was `postgres`, a superuser. One hole in podzone was then enough to run programs on the server of Postgres, to drop all databases and to
read the accounts and sign-ups of `tenant-manager`.

## Design

| Login | Used by | May |
|---|---|---|
| `postgres-credentials`, an administrator | only the first step of `podzone-setup`, and the nightly copies in staging. Nobody with CloudNativePG | everything |
| `postgres-owner`: `podzone_owner` | `tenant-manager`, migrations, `move-tenant` | make databases, and everything in its own. No superuser |
| `postgres-app`: `podzone_app` | podzone, its workers, PgBouncer | read, add, change and delete rows |

In `tenant_manager` podzone may read the list of workspaces, and change only the five columns that schedule a deletion or
cancel it, with their version. It cannot see accounts and sign-ups there.

- **[`roles.sh`](../../deployments/kubernetes/base/roles.sh) makes both logins**, on each server and with each version. Docker
  and Kubernetes run the same file. The passwords in the secrets count: it sets them each time.
- **Databases of before change their owner there too**, each in one transaction. Nobody has to throw data away.
- **`tenant-manager` opens each database of a workspace** to the login in `TENANT_APP_ROLE`, after each migration and after
  a move. It is off without that setting.
- **`podzone_owner` is a member of `podzone_app`.** Without it Postgres refuses to end the connections of podzone, and a workspace could
  not be dropped or moved while somebody uses it.

## Not chosen

| Idea | Why not |
|---|---|
| A login for each workspace | podzone serves all of them, so it would know all passwords. PgBouncer would need them too, and could no longer limit all workspaces together. A connection of Postgres reaches one database only, so a hole in SQL does not lead to another workspace |
| `pg_read_all_data` and `pg_write_all_data` | No grants to keep up, but they open every database, and also the hashes of all passwords |

## Risks

- **Who takes over podzone still reads and changes the rows of every workspace.** This change protects the server, the
  tables, the accounts of `tenant-manager` and the way back.
- `tenant-manager` answers the internet too, for sign-ups. Its login can drop databases, but is no superuser any more.
- A migration that adds a table needs `tenant-manager migrate-tenants` as before. Without it podzone gets "permission denied"
  in place of "no such table".

## Acceptance criteria

| # | Criterion | Test |
|---|---|---|
| 1 | podzone works without any other right | 153 checks of `make dev-check` with the new login. No refusal in the logs |
| 2 | It cannot change a table, empty one, make a database or read passwords | `cells` of `tenant-manager`, in both cells |
| 3 | A workspace can be moved and dropped while podzone is connected, without a superuser | the same test, and a deletion on the Docker stack |
| 4 | Of `tenant_manager` it sees only the list | the same test, and a look at an empty server |
| 5 | An old environment goes on with its data | 84 databases of the Docker stack changed their owner, and everything worked |
| 6 | It works on Postgres 15 and 16, with a superuser, with an administrator that is none, and as the owner alone | `roles.sh` twice on empty servers, then all migrations |

Not checked: a cluster, CloudNativePG and the Postgres of a cloud. Their files are rendered and valid.
