# podzone service

The service on [metap](https://github.com/metap-org/metap) that takes over from Partner and Backoffice, see
[PZEP-0030](../../../09-pzep/PZEP-0030-move-to-metap.md) and
[PZEP-0031](../../../09-pzep/PZEP-0031-full-move-to-metap-and-stores.md). Today it has stores, partners,
products and orders. The old services still run and are not connected to it.

## Parts

| Path | Content |
|---|---|
| `cmd/podzone` | Start of the service |
| `internal/podzone/entities` | The records. metap makes tables, REST routes, checks and audit from them |
| `internal/podzone/guard` | Rules that a field cannot say |
| `internal/podzone/domain/orders`, `domain/money` | The rules of orders, routing and partner work, without storage |
| `internal/podzone/ordering` | The [actions](#actions) of orders: read, apply the rules, write in one transaction |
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
| `GET`, `POST /api/<entity>` | List and create, for each entity under [records](#records) |
| `GET`, `PATCH`, `DELETE /api/<entity>/{id}` | One record. A change sends the `version` it read |
| `POST /api/<entity>/{id}/transitions/{action}` | Change the status |
| `GET /api/<entity>/{id}/audit-events` | History |
| `POST /api/<entity>/actions/{action}`, `POST /api/<entity>/{id}/actions/{action}` | The [actions](#actions) |
| `GET`, `POST /admin/users` | Members, for an admin |
| `POST /admin/users/{id}/roles` | Give a role: `role`, and for one store `scopeType` = `store` and `scopeId` |

## Roles

| Role | Held in | Stores | Partners | Products, variants | Orders | Buyer contact |
|---|---|---|---|---|---|---|
| `admin` | workspace | everything | everything | everything | everything | everything |
| `member` | workspace | nothing | read | nothing | nothing | nothing |
| `store_manager` | a store | read and change its own | nothing | everything | read and work | read |
| `designer` | a store | read its own | nothing | everything | read | nothing |
| `operator` | a store | read its own | nothing | read | read and work | read |
| `viewer` | a store | read its own | nothing | read | read | nothing |

- A role held in the workspace works in all stores. Give a store role with a scope, never without one.
- Everybody who works in a store also needs `member`, to read the partners.
- The declaration is in `internal/podzone/roles`. New workspaces get it from a migration, so a change needs both. The test
  fails when they differ, and when an entity has no line that says what each role may do.

## Records of a store

Products, variants, orders and what belongs to an order are records of a store. `entities.StoreRecord` turns an entity
into one:

- `storeId` is required, and `guard.StoreRecord` refuses to change it.
- Unique fields are unique in the store.
- A role in a store reaches its records only.
- `entities.SameStoreRef` makes a reference that the database keeps inside the store.

`roles.StoreRecords` gives the roles their rights on it.

## Records

All tables are in the schema `pod`. metap adds `id`, `version`, `deleted`, and who created and changed a record when.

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

### `pod.products`

| Field | Type | Rule |
|---|---|---|
| `storeId` | store | Required, cannot change. So in all tables below |
| `title` | text | Required, up to 200 characters |
| `description` | text | Up to 5,000 characters |
| `productType` | text | Required, up to 64 characters, lower case |
| `currency` | AUD, CAD, EUR, GBP, JPY, NZD, SGD, USD, VND | Required. A change must fit the amounts of the variants |
| `preferredPartnerId` | partner | Active when it is set |
| `status` | `draft`, `active`, `archived` | Starts as `draft`. `activate`, `withdraw`, `archive`, `archiveDraft`, `restore` |

An active product has at least one active variant, and each active variant has a price. Every change that would break
this is refused with 409 `rule_refused`.

### `pod.variants`

| Field | Type | Rule |
|---|---|---|
| `productId` | product of the same store | Required, cannot change. A product has up to 250 variants |
| `sku` | text | Required, up to 64 characters, stored in upper case, unique in the store |
| `color`, `size` | text | Up to 64 characters. The pair is unique in the product, upper and lower case are the same |
| `baseCost`, `retailPrice` | money | 0 or more, with the decimals of the currency. Empty is unknown, not free |
| `status` | `active`, `archived` | Starts as `active`. `archive`, `restore`. A variant that was ordered cannot be deleted |

### `pod.orders`

What one buyer ordered. Written by the [actions](#actions) only, like the three tables below. Nobody can delete an order.

| Field | Type | Rule |
|---|---|---|
| `requestId` | text | Unique in the store, up to 100 characters |
| `title`, `pieces` | text, number | Made from the lines |
| `customerName`, `country` | text | The country is an ISO 3166-1 code of two letters |
| `currency`, `subtotal`, `discount`, `shippingCharged`, `tax`, `total` | money | `total` = `subtotal` − `discount` + `shippingCharged` + `tax` |
| `margin` | money | `shippingCharged` and the margins of the fulfillments. Empty while one of these is unknown |
| `status` | see below | Follows from the fulfillments |

| Status | When |
|---|---|
| `needs_attention` | A fulfillment is blocked, or has an issue that is not resolved |
| `shipped` | All are shipped |
| `partially_shipped` | One is shipped |
| `in_production` | One is in production |
| `queued` | None of these |

### `pod.order_contacts`

Email, phone and address of the buyer, one record for each order: `orderId`, `email`, `phone`, `addressLine1`,
`addressLine2`, `city`, `region`, `postalCode`. It is a table of its own because fewer people may read it than the
order. It has no history, so there is no second copy.

### `pod.order_lines`

A copy of the variant when it was ordered, so a later change of the product does not change the order: `orderId`,
`fulfillmentId`, `position`, `variantId`, `title`, `productType`, `sku`, `color`, `size`, `quantity`, `unitPrice`,
`unitBaseCost`, `discount`. The discount of the order is divided by the value of the lines, and the last line takes the
rest.

### `pod.fulfillments`

The work of one partner for an order. An order has one for each partner, and one more for the lines that no partner can
make.

| Field | Type | Rule |
|---|---|---|
| `orderId`, `partnerId` | order, partner | No partner while it is blocked |
| `title`, `customerName`, `country`, `pieces`, `currency`, `total` | copies | `total` is what the buyer paid for its lines |
| `status` | `queued`, `routing_blocked`, `in_production`, `shipped` | |
| `summary`, `blockCode`, `blockReason` | text | Why this partner, or why nobody |
| `assignee`, `shipBy`, `resolveIssueBy` | text, time | The plan |
| `fulfillmentCost`, `shippingCost`, `issueCost`, `margin` | money | `margin` = `total` − the three costs |
| `issueType` | `artwork_issue`, `partner_delay`, `address_hold`, `reprint_request` | |
| `issueStatus` | `open`, `escalated`, `resolved` | |
| `issueResolution`, `issueNotes` | `monitor`, `reprint`, `refund`, `carrier_claim`, `address_retry` | |
| `shipmentStatus` | `awaiting_label`, `label_ready`, `in_transit`, `delivered`, `delivery_issue` | |
| `carrier`, `trackingNumber`, `trackingUrl`, `shipmentNotes`, `shippedAt`, `deliveredAt` | text, time | The link is http or https |
| `settlementStatus`, `settlementNotes` | `pending`, `reconciled`, `paid`, `disputed` | |

## Actions

The body is `{"input": {...}}`. An unknown field is refused with 400, a wrong value with 422 and the field, and a request
that the present state refuses with 409 `rule_refused`. An amount is a number or a text such as `"12.50"`.

### On `pod.orders`

| Action | Input | Answer |
|---|---|---|
| `place` | `storeId`, `requestId`, `customerName`, `email`, `phone`, `addressLine1`, `addressLine2`, `city`, `region`, `postalCode`, `country`, `lines` of `variantId` and `quantity`, `shippingCharged`, `discount`, `tax` | `id`, `status`, `created` |
| `recommend` | `storeId`, `country`, `lines`, `discount` | `currency`, `subtotal`, `summary`, `options`, `parts`. Changes nothing |

- The same `requestId` returns the first order with `created` = `false`. With different content it is refused with 409
  `request_id_reused`.
- An order takes up to 100 lines, each variant once, 1 to 10,000 pieces, one currency, and only active variants of active
  products.
- One partner gets the whole order when it can make it without a loss. Otherwise each line goes to the best partner for
  it. A known profit is better than an unknown margin. The preferred partner wins a tie, then the shorter SLA, the higher
  priority and the name.
- Costs of a partner are in USD. For an order in another currency they are unknown, because nothing is converted.

### On `pod.fulfillments`

Each needs the right to update. The answer is `id`, `status` and `orderStatus`.

| Action | Input | Rule |
|---|---|---|
| `advance` | none | `queued` → `in_production` → `shipped`. Refused while blocked or with an issue that is not resolved |
| `partnerOptions` | none | Answers `currency` and `options`. Changes nothing |
| `reroute` | `partnerId` | Only while blocked. Takes a loss, but no partner that cannot make the lines |
| `openIssue` | `issueType` | One issue at a time |
| `setIssueStatus` | `issueStatus` | A resolved issue stays resolved |
| `handleIssue` | `issueCost`, `issueResolution`, `issueNotes` | Needs an issue or a shipment with `delivery_issue` |
| `ship` | `shipmentStatus`, `carrier`, `trackingNumber`, `trackingUrl`, `shipmentNotes` | Replaces all of them. `in_transit` and `delivered` need a carrier and make the work `shipped` |
| `settle` | `fulfillmentCost`, `shippingCost`, `settlementStatus`, `settlementNotes` | Both costs are required |
| `plan` | `assignee`, `shipBy`, `resolveIssueBy` | Replaces all three |

One change at a time touches an order, so its status always fits its fulfillments.

## Limits

- Two changes of a product at the same moment can leave it active without a price. `place` checks the price again.
- An order cannot be cancelled or changed after it was placed. The old Backoffice could not do it either.

- `go.mod` names commits of metap and `tenant-manager` that are not in a release yet. Use the releases once they are out.
- The first history entries of a new workspace can take 30 seconds to appear.
