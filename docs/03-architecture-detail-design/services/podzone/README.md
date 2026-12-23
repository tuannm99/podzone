# podzone service

The service on [metap](https://github.com/metap-org/metap) that takes over from Partner and Backoffice, see
[PZEP-0030](../../../09-pzep/PZEP-0030-move-to-metap.md) and
[PZEP-0031](../../../09-pzep/PZEP-0031-full-move-to-metap-and-stores.md). Today it has stores and partners. The old services still run
and are not connected to it.

## Parts

| Path | Content |
|---|---|
| `cmd/podzone` | Start of the service |
| `internal/podzone/entities` | The records. metap makes tables, REST routes, checks and audit from them |
| `internal/podzone/guard` | Rules that a field cannot say |
| `internal/podzone/roles` | What each role may do |
| `internal/podzone/migrations` | SQL, written by `go run ./cmd/podzone migrate generate <name>` and reviewed |
| `deployments/docker/metap.yml` | Docker dev: PostgreSQL, Caddy, `tenant-manager`, `podzone`, Mailpit |

## Workspaces

Each workspace has its own database, `tenant_<id>`. `tenant-manager` makes it at signup and runs the migrations of
this service in it. Accounts, sessions, records and the audit trail of a workspace are all in there.

Each has an address, asked for at signup: `acme` answers at `acme.localhost:8090` in Docker dev. A browser finds names
under `localhost` by itself. `TENANT_BASE_DOMAIN` of `tenant-manager` sets the part after `acme`.

Until a person is signed in, the workspace is the one in the header `X-Tenant-ID`, or else the one of the address. After
that it is the one in the token, and neither has an effect. A workspace that is unknown, suspended or deleted is
refused.

## API

All routes come from metap. A signed-in client sends a bearer token, or the session cookie with the CSRF header.

| Route | Use |
|---|---|
| `POST /signup/request`, `POST /signup/verify` | Sign up, in `tenant-manager`. The answer has the address as `hostname` |
| `POST /auth/login`, `POST /auth/logout` | Sign in and out |
| `GET`, `POST /api/pod.stores`, `/api/pod.partners` | List and create |
| `GET`, `PATCH`, `DELETE /api/<entity>/{id}` | One record. A change sends the `version` it read |
| `POST /api/<entity>/{id}/transitions/{action}` | Change the status |
| `GET /api/<entity>/{id}/audit-events` | History |

| `GET`, `POST /admin/users` | Members, for an admin |
| `POST /admin/users/{id}/roles` | Give a role: `role`, and for one store `scopeType` = `store` and `scopeId` |

## Roles

| Role | Held in | Stores | Partners | Records of a store |
|---|---|---|---|---|
| `admin` | workspace | everything | everything | everything |
| `member` | workspace | nothing | read | nothing |
| `store_manager` | a store | read and change its own | nothing | everything in its store |
| `designer`, `operator` | a store | read its own | nothing | read, and write where the entity says so |
| `viewer` | a store | read its own | nothing | read |

- A role held in the workspace works in all stores. Give a store role with a scope, never without one.
- Everybody who works in a store also needs `member`, to read the partners.
- The declaration is in `internal/podzone/roles`. New workspaces get it from a migration, so a change needs both. The test
  fails when they differ, and when an entity has no line that says what each role may do.

## Records of a store

No entity uses this yet, products and orders come in step C. `entities.StoreRecord` turns an entity into one:

- `storeId` is required, and `guard.StoreRecord` refuses to change it.
- Unique fields are unique in the store.
- A role in a store reaches its records only.
- `entities.SameStoreRef` makes a reference that the database keeps inside the store.

`roles.StoreRecords` gives the roles their rights on it.

## Records

Both tables are in the schema `pod`. metap adds `id`, `version`, `deleted`, and who created and changed a record when.

### `pod.stores`

| Field | Type | Rule |
|---|---|---|
| `name` | text | Required, up to 200 characters, unique in the workspace |
| `description` | text | Up to 2,000 characters |
| `status` | `draft`, `active`, `inactive` | Starts as `draft`. `activate`, `deactivate`, `reactivate` |

A store is also a scope with the name `store`, for [roles](#roles) in one store only.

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

- `go.mod` names commits of metap and `tenant-manager` that are not in a release yet. Use the releases once they are out.
- The first history entries of a new workspace can take 30 seconds to appear.
