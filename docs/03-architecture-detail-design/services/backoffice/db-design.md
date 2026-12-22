# Backoffice Service — DB Design

Parent: [Services Index](../README.md) · [backoffice README](./README.md)

Database: **Postgres only**, tenant-scoped, resolved per-tenant through
`pkg/pdtenantdb` (no shared cross-tenant schema). Migrations:
`internal/backoffice/migrations/sql/` (goose).

**No MongoDB.** `docs/06-recovery/legacy-inventory.md` lists this service
as "Postgres + Mongo (store-scoped runtime)" — a direct grep for `mongo.`
across `internal/backoffice` and review of every repository package
(`store`, `catalog`, `routing`) found no Mongo client, driver import, or
collection anywhere. Correct that inventory entry.

See also: [Data Ownership](../../../02-architecture-overall/04-data-ownership.md),
[Legacy Inventory](../../../06-recovery/legacy-inventory.md),
[DDD And Clean Architecture](../../03-ddd-clean-architecture.md).

## Entity-Relationship Diagram

```mermaid
erDiagram
    stores ||--o{ products : "store_id (logical)"
    stores ||--o{ customer_orders : "store_id (logical)"
    products ||--|{ product_variants : "product_id"
    customer_orders ||--|{ customer_order_lines : "order_id"
    customer_orders ||--|{ routed_orders : "customer_order_id"
    routed_orders ||--|{ customer_order_lines : "routed_order_id"
    product_variants ||--o{ customer_order_lines : "variant_id (logical)"
    routed_orders ||--o{ routed_order_activities : "order_id (logical)"
```

Links marked "logical" are plain `TEXT` columns checked by the application. The others
are foreign keys, added by migration `0019`.

## Amounts

An amount is a nullable `BIGINT` in the smallest unit (`*_amount`) and the row or its
parent has an ISO 4217 `currency`. `NULL` means unknown. The number of decimals comes
from the currency.

## Tables

### `stores`

- Owner: backoffice (store lifecycle within backoffice scope; does not
  own provisioning — see [onboarding](../onboarding/README.md)).
- Scope: tenant-scoped conceptually (resolved via `pdtenantdb` per
  tenant), not itself carrying a `tenant_id` column — the tenant
  boundary is the Postgres database/schema selected by `pdtenantdb`, not
  a row-level column.
- No indexes beyond the primary key found in migrations.
- No secrets.

### `products`

- Owner: backoffice (catalog). Store-scoped.
- `version` increases with every change and is used to refuse an outdated update.
- `status` is `draft`, `active` or `archived`. `preferred_partner_id` is optional.
- `approved_design_revision_id` is what new orders print: a logical reference to the
  Mockup service, `NULL` without an approved design.
- Index: `(store_id, created_at DESC)`.

### `product_variants`

- Owner: backoffice (catalog). Store-scoped; belongs to one product.
- Unique: `(store_id, lower(sku))` and `(product_id, lower(color), lower(size))`.
- `base_cost_amount` and `retail_price_amount` may be `NULL`.

### `customer_orders`

- Owner: backoffice (order). What the buyer bought. Store-scoped.
- Buyer name, email, phone and address (personal data, nullable so that it can be
  erased; empty for orders made before migration `0019`), currency, shipping charged,
  discount and tax.
- `request_id` is unique in a store where set, so a repeated request creates one order.
- The status is computed from `routed_orders`, never stored.
- Index: `(store_id, created_at DESC)`.

### `customer_order_lines`

- Owner: backoffice (order). A variant and quantity with a copy of title, product type,
  SKU, color, size, price and base cost.
- `routed_order_id` is the fulfillment order that makes the line.
- `design_revision_id` is copied from the product when the order is placed and never
  changes.
- Indexes: `(order_id, position)`, `(routed_order_id, position)`, `(variant_id)`.

### `routed_orders`

- Owner: backoffice (routing, fulfillment, settlement, exception). The part of an order
  one partner makes. Store-scoped.
- `aggregate_version` is used to refuse an outdated update.
- Indexes: `(store_id, created_at DESC)`, `(customer_order_id)`.

### `routed_order_activities`

- Owner: backoffice (activity subdomain — audit trail for order changes).
- Scope: store-scoped (`store_id`, migration `0014`) and order-scoped
  (`order_id`).
- Indexes (5 total, all covering different query shapes): by `created_at`
  globally, by `order_id`, by `activity_type`+`created_at`, by
  `order_id`+`created_at`, by `actor`+`created_at`, by non-system
  activity (`WHERE activity_type <> 'system'`) — this table is read with
  several distinct filter patterns (global feed, per-order feed, per-actor
  feed, human-only feed), the index set reflects that.
- No secrets.

### Unused since migration `0019`

`product_setup_drafts`, `product_setup_candidates`, the amount text columns of
`routed_orders`, and the product, amount and status columns of `customer_orders`. They
stay for a rollback; a later migration drops them.

## Verification

`internal/backoffice/migrations/products_and_orders_test.go` runs migration `0019` on
rows of the old form. The repository tests run on the migrated schema.
