# PZEP-0025: Products with variants, orders with lines

## Status
Implemented — approved on 2026-12-22. Run on the Docker dev stack on 2026-12-23.

Decided with the approval: a new product starts in USD, and each product can use
another currency.

## Date
2026-12-22

## Related Commit

## Requirement Sources
- Business: Flows 2 and 3 in
  [POD operating model](../00-project-vision/04-dropship-operating-model.md),
  Epics 4 and 5 in [Epics and user stories](../00-project-vision/05-epics-and-user-stories.md)
- Functional Requirements: SRS-CAT-001, SRS-ORDER-001, SRS-SETTLEMENT-001. Each
  is one sentence today; TASK-0001 writes the rules below into them.
- Non-functional Requirements: SRS-NFR-002 (fail closed)
- Acceptance Criteria: see mapping below
- UI Specs: none yet; four screens described below

## Summary
A store has products with colors and sizes. An order has a delivery address and
any number of lines, and is split into one fulfillment order for each partner.
Amounts are numbers with a currency. Everything is entered by hand in
`frontend-v2`.

## Problem
1. A product is a "candidate" with exactly one color and size, created from a
   "draft" and "published" to a channel that does not exist.
2. An order holds one product. It records no color, size or address, so nobody
   could produce or ship it.
3. An order has one partner, so two products made by different partners need two
   orders for one buyer.
4. Amounts are text such as `$12.50` or `TBD`, always in dollars, and are parsed
   through floating point.
5. `frontend-v2` lists orders but cannot create a product or an order.

## Goals
- Create a product with variants, and an order with several of them, in the browser.
- Each partner's part of an order is routed, shipped and settled separately.
- Amounts that can be added in the database and never mix currencies.
- Existing products and orders survive.

## Non-Goals
- Connections to third parties: sales channels, print partners, carriers,
  payments. They come later and need their own PZEP.
- A storefront.
- Artwork and mockups: [PZEP-0026](./PZEP-0026-mockup-platform.md).
- Splitting the quantity of one line between partners, and several parcels for one
  fulfillment order.
- Cancelling, editing or refunding an order.
- Stock, tax calculation and currency conversion.

## Proposed Solution

### Products

| Object | Fields |
|---|---|
| Product | title, description, product type (`t-shirt`, `mug`, …), preferred partner, currency, status |
| Variant | SKU, color, size, base cost (may be unknown), retail price, status |

- Status is `draft`, `active` or `archived`. A product becomes active only with at
  least one active variant, and every active variant needs a price.
- Color and size may each be empty: a mug has no size. The pair is unique in a
  product, a SKU is unique in a store.
- A variant that was ordered can be archived, not deleted.

Draft and candidate become one object. "Publish" goes away until there is
somewhere to publish to.

### Orders

```mermaid
erDiagram
    customer_orders ||--|{ customer_order_lines : contains
    customer_orders ||--|{ routed_orders : "is split into"
    routed_orders ||--|{ customer_order_lines : produces
    products ||--|{ product_variants : has
    product_variants ||--o{ customer_order_lines : "ordered as"
```

- **Customer order**: buyer, address, currency, shipping charged, discount, tax.
- **Line**: variant and quantity, plus a copy of title, SKU, color, size, price and
  base cost. Later edits to the product do not change an order.
- **Fulfillment order**: the work of one partner. This is today's `routed_orders`
  row. It keeps its status, shipment, issue, settlement and activity log, and all
  existing actions on it.

Only active variants of active products can be ordered. All lines use the
currency of the order.

The status of a customer order is computed from its fulfillment orders and never
stored:

| Status | When |
|---|---|
| `needs_attention` | any is `routing_blocked`, or has an open or escalated issue |
| `shipped` | all are `shipped` |
| `partially_shipped` | some are `shipped` |
| `in_production` | any is `in_production` |
| `queued` | otherwise |

The first row that matches wins.

### Routing
The existing rules for one product (eligibility, margin, SLA, priority) stay.
For an order:

1. If a partner can make every line without a negative margin, it gets the whole
   order. Among several, today's ranking decides.
2. Otherwise each line is routed alone, and lines with the same partner form one
   fulfillment order.
3. Lines nobody can make form one blocked fulfillment order, with the reason. The
   operator reroutes it as today.

Product type comes from the product and the region from the address, instead of
being typed in. A partner's region matches when it is the country code, `eu` for a
member state, `uk` for `GB`, or `worldwide`. A partner without regions ships
anywhere, as today.

Shipping cost counts once for each fulfillment order.

### Money
A database amount is a `BIGINT` in the smallest unit plus an ISO 4217 code. The
number of decimals comes from the currency: 2 for USD, 0 for VND. An unknown amount is
`NULL`, not `TBD`. The API sends `{ amount: "12.50", currency: "USD" }`.

- Margin of a fulfillment order: price of its lines, less their share of the
  discount, less partner, shipping and issue costs.
- Margin of the order: the sum of those, plus the shipping the buyer paid. Tax is
  not revenue.
- The discount is divided by line value; the last line takes the rounding rest.
- If a cost is unknown or in another currency, the margin is unknown. It is never
  computed with zero. Today a partner without a shipping price for the region
  counts as `$0.00`, which makes it look cheaper than it is; it becomes unknown.

Partner costs have no currency today and are read as USD. An order in another
currency therefore shows an unknown margin, ranked as the existing rules do.

### Creating an order twice
`createOrder` takes a `requestId` made by the client. The same id in the same
store returns the first order, so a retry after a lost answer is safe. A reused
id with different content is refused.

### Screens
In `frontend-v2`, inside the store:

- **Products**: collection screen (ADR-0008) with search by title or SKU, filter
  by status and type.
- **Product**: details and a table of variants. Choosing colors and sizes fills
  in the combinations.
- **New order**: choose variants and quantities, buyer and address, then see the
  total.
- **Order**: buyer, lines, totals, margin, and one card for each fulfillment order
  with its shipment and activity. The Orders list links here.

Without permission to edit, all are read-only. Editing shipment, issues and
settlement in the browser came with [PZEP-0027](./PZEP-0027-fulfillment-operations.md).

## Affected Components
- Frontend: `frontend-v2/src/app/features/backoffice`, shell menu
- Gateway: none
- Backend: `internal/backoffice` (catalog, order, routing, settlement, shared)
- Worker: none
- Database: Backoffice tenant schemas
- External Integration: none

## Runtime Flow

```mermaid
sequenceDiagram
  actor Operator
  participant BO as Backoffice
  participant Partner
  participant DB as Tenant schema

  Operator->>BO: createOrder(requestId, lines, address)
  BO->>DB: requestId already used?
  BO->>DB: load variants, check active and currency
  BO->>Partner: active partners
  BO->>BO: choose partners, split lines
  BO->>DB: one transaction: order, lines, fulfillment orders, activity
  BO-->>Operator: order with its fulfillment orders
```

## API Contract Changes
Backoffice GraphQL.

| Operation | Permission | Note |
|---|---|---|
| `products(collection)`, `product(id)` | `store_config:read` | new |
| `createProduct`, `updateProduct`, `setProductStatus` | `store_config:update` | new; variants are part of the input |
| `orders(collection)`, `order(id)` | `store:read` | new |
| `createOrder` | `store:update` | new |
| `routedOrders` and the `RoutedOrder` actions | unchanged | `RoutedOrder` adds `customerOrderId` and `lines` |
| `routedOrderRecommendation` | `store:read` | input becomes `lines` and `country` |
| `productSetupSnapshot`, `createProductSetupDraft`, `promoteProductSetupCandidate`, `updateProductSetupCandidateStatus`, `createRoutedOrder` | | removed |

`updateProduct` sends the version it read. A newer one in the database gives
`CONFLICT` instead of overwriting.

Amounts already on `RoutedOrder` stay formatted text, so the present Orders screen
keeps working. The home page of `frontend-v2` counts products instead of drafts and
candidates. The frozen `frontend/` calls the removed operations and loses those
screens.

`Order.shippingAddress`, `email` and `phone` need `store:update`. For other readers
they are `null`; name and country remain visible.

## DB Contract Changes
One migration in the tenant schemas. It adds tables and columns, and gives the old
required columns of the order tables a default, because new rows no longer fill them.

| Table | Change |
|---|---|
| `products` | new: `id`, `store_id`, `version`, the fields above, `preferred_partner_id`, timestamps |
| `product_variants` | new: `id`, `store_id`, `product_id`, the fields above. Unique `(store_id, sku)` and `(product_id, color, size)` |
| `customer_order_lines` | new: `id`, `store_id`, `order_id`, `routed_order_id`, `product_id`, `variant_id`, `quantity`, copied fields, amounts |
| `customer_orders` | adds `request_id`, buyer contact, address columns, currency, amounts. Unique `(store_id, request_id)` where set |
| `routed_orders` | adds `customer_order_id`, `partner_id`, `aggregate_version`, currency, amounts |

Existing data:

- A candidate becomes a product with the same id, so old orders still find it.
  `ready` and `published_mock` become `active`, `archived` stays.
- A draft without a candidate becomes a `draft` product.
- A candidate whose price cannot be read becomes `draft`.
- An existing order becomes one customer order with one line and one fulfillment
  order with the same id. Its address is empty, and the screen says so.
- Text that is not an amount becomes `NULL`.

`aggregate_version` moves to `routed_orders`, because one customer order may now
have several fulfillment orders that change independently. The old tables and text
columns stay unused; a later migration drops them after this has run for a while.

## Event Contract Changes
- None. Backoffice publishes nothing to Kafka.

## Permission Changes
- None.

## Error Codes
Added to `extensions.code`:

- `BAD_USER_INPUT`: a field is missing or invalid; `field` names it.
- `CONFLICT`: SKU or color and size already used, stale version, or `requestId`
  reused with other content.

`FAILED_PRECONDITION` is used for an inactive product or variant, and for
activating a product without a priced variant. `NOT_FOUND` also covers an object of
another store. If Partner does not answer, the order is not created.

## Data Ownership
- Backoffice owns products, orders and fulfillment orders. Partner owns partners;
  a fulfillment order keeps the partner's id and a copy of the name.
- The empty `catalog` service gets nothing. Products are read and written together
  with orders, in the same tenant schema.

## Security Considerations
- Authorization: backend only.
- Tenant isolation: tenant schema and role as today; every query also filters by
  store. A variant id from another store is not found.
- Buyer data: addresses, emails and phones never go to logs or the activity log.
  The columns are nullable so that they can be erased later.

## Observability
- Logs: order id, number of lines and fulfillment orders, blocked reason.

## Rollout
Back up the tenant databases first. Stop the old Backoffice before starting the
new one: an old instance would write rows the migration has already passed. The
migration runs for each tenant as today. Then deploy `frontend-v2`.

Rolling back means restoring the old version. It still finds its tables, but not
what was created since.

## Alternatives Considered

### Option A: several lines inside one routed order
Pros:
- Smallest change.

Cons:
- One partner, one tracking number and one settlement for the whole order.

### Option B: keep drafts and candidates and add variants to them
Pros:
- No new product tables.

Cons:
- Two objects for one thing, and a "published" status that is not true.

### Option C: move products to the `catalog` service
Pros:
- A separate service for a separate subject.

Cons:
- Needs calls between services for every order, and gives nothing today.

## Test Plan
- Unit (Go): product and variant rules; splitting for one partner, several
  partners and a blocked line; region matching; margin with discount, unknown cost
  and another currency; currencies with 0 and 2 decimals; order status table.
- Integration (Postgres): migration with real old rows, including `TBD`; same
  `requestId` twice at once; two updates of one product; two fulfillment orders of
  one order changed at once; another store's ids.
- Unit (Angular): each screen with loading, error, empty and read-only states.
- E2E on local services: product with two colors and three sizes, order with two
  products from two partners, a blocked line, and a viewer who cannot see the
  address.

## Agent Implementation Plan
- TASK-0001: SRS text; money type; tables, migration and existing data; product
  domain and API.
- TASK-0002: order lines, splitting, `createOrder`, `orders`, margin; removal of the
  old operations. Depends on TASK-0001.
- TASK-0003: product screens and the home page. Depends on TASK-0001.
- TASK-0004: order screens. Depends on TASK-0002.

TASK-0001 to 0004 are released together, because TASK-0002 removes what the home
page reads.

## Acceptance Criteria Mapping

| AC | Task | Test |
|---|---|---|
| AC-1: create a product with several colors and sizes in the browser | TASK-0001, 0003 | Go + Angular + E2E |
| AC-2: create an order with several products and an address | TASK-0002, 0004 | Go + Angular + E2E |
| AC-3: an order with two partners has two fulfillment orders that ship separately | TASK-0002 | Go + Postgres |
| AC-4: a line nobody can make is visible and blocks only itself | TASK-0002, 0004 | Go + E2E |
| AC-5: later product edits do not change an order | TASK-0002 | Postgres |
| AC-6: a repeated `createOrder` creates one order | TASK-0002 | Postgres |
| AC-7: no margin is shown when a cost is unknown | TASK-0002 | Go |
| AC-8: existing products and orders are still there | TASK-0001, 0002 | Postgres |
| AC-9: a viewer sees no address, email or phone | TASK-0002 | Go + E2E |

## Differences From The Proposal
- The old Orders list is now **Fulfillment**, one row for each fulfillment order.
  Orders is a new list with one row for each buyer's order.
- The preferred partner of a product only decides between partners that rank equally.
- A forced reroute is refused when the chosen partner cannot make the products or
  ship to the country.
- `customer_order_lines` also has `product_type` and `position`.
- Supported currencies: USD, EUR, GBP, CAD, AUD, NZD, SGD, JPY, VND.
- Fulfillment orders inside `orders(collection)` have an empty activity log; read it
  from `order(id)`.
- `RoutedOrder.candidateId` stays, deprecated.
- Found while running it: Partner returned only part of each partner over gRPC, so
  routing never saw product types, regions, SLA or cost. Fixed as RS21 in
  [the recovery status](../07-problems/recovery-status-2026-12-22.md). Routing results
  can therefore differ from before.
