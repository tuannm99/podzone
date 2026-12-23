# podzone service

The service on [metap](https://github.com/metap-org/metap) that takes over from Partner and Backoffice, see
[PZEP-0030](../../../09-pzep/PZEP-0030-move-to-metap.md). Today it has stores and partners. The old services still run
and are not connected to it.

## Parts

| Path | Content |
|---|---|
| `cmd/podzone` | Start of the service |
| `internal/podzone/entities` | The records. metap makes tables, REST routes, checks and audit from them |
| `internal/podzone/guard` | Rules that a field cannot say |
| `internal/podzone/tenants` | Reads the workspaces of `tenant-manager` |
| `internal/podzone/migrations` | SQL, written by `go run ./cmd/podzone migrate generate <name>` and reviewed |
| `deployments/docker/metap.yml` | Docker dev: PostgreSQL, Caddy, `tenant-manager`, `podzone`, Mailpit |

## Workspaces

Each workspace has its own database, `tenant_<id>`. `tenant-manager` makes it at signup and runs the migrations of
this service in it. Accounts, sessions, records and the audit trail of a workspace are all in there.

A request names its workspace in the header `X-Tenant-ID` until it is signed in. After that the workspace is the one in
the token, and the header has no effect. A workspace that is unknown, suspended or deleted is refused.

## API

All routes come from metap. A signed-in client sends a bearer token, or the session cookie with the CSRF header.

| Route | Use |
|---|---|
| `POST /signup/request`, `POST /signup/verify` | Sign up, in `tenant-manager` |
| `POST /auth/login`, `POST /auth/logout` | Sign in and out |
| `GET`, `POST /api/pod.stores`, `/api/pod.partners` | List and create |
| `GET`, `PATCH`, `DELETE /api/<entity>/{id}` | One record. A change sends the `version` it read |
| `POST /api/<entity>/{id}/transitions/{action}` | Change the status |
| `GET /api/<entity>/{id}/audit-events` | History |

## Records

Both tables are in the schema `pod`. metap adds `id`, `version`, `deleted`, and who created and changed a record when.

### `pod.stores`

| Field | Type | Rule |
|---|---|---|
| `name` | text | Required, up to 200 characters, unique in the workspace |
| `description` | text | Up to 2,000 characters |
| `status` | `draft`, `active`, `inactive` | Starts as `draft`. `activate`, `deactivate`, `reactivate` |

A store is also a scope with the name `store`, for roles in one store only. No such role is defined yet.

### `pod.partners`

| Field | Type | Rule |
|---|---|---|
| `partnerCode` | text | Unique. Made from the name when empty. Cannot change |
| `name` | text | Required, up to 200 characters |
| `partnerType` | `print_on_demand`, `fulfillment`, `dropship_supplier` | Required |
| `contactName`, `contactEmail`, `notes` | text | The email is stored in lower case |
| `supportedProductTypes`, `supportedRegions` | lists of text | Lower case, each once |
| `slaDays`, `routingPriority` | number | 0 or more |
| `baseFulfillmentCost` | money, `numeric(18,4)` | 0 or more |
| `shippingCostRules` | list of `region` and `cost` | Each region once, cost 0 or more |
| `status` | `active`, `inactive` | Starts as `active`. `deactivate`, `activate`. Carries no other field |

The field is not called `code`, because metap has a column of that name and does not make it unique.

## Limits

- Signing in needs a change in metap that no release has. Docker dev builds with it as a patch.
- Only members with the role `admin` can do something.
- The first history entries of a new workspace can take 30 seconds to appear.
