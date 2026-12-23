# Backoffice Service — API Design

Parent: [Services Index](../README.md) · [Backoffice README](./README.md) · [DB Design](./db-design.md)

## C3: Component View

```mermaid
flowchart TB
    Schema["controller/graphql/schema/*.graphqls"]
    Resolver["controller/graphql/resolver/*.resolvers.go"]
    Mid["tenant_middleware.go (TenantMiddleware)"]

    Catalog["domain/catalog (Product)"]
    Store["domain/store"]
    Order["domain/order (CustomerOrder)"]
    Routing["domain/routing (OrderRoutingRepository)"]
    Fulfillment["domain/fulfillment"]
    Settlement["domain/settlement (SettlementRecord aggregate)"]
    Exception["domain/exception"]
    Activity["domain/activity"]
    Shared["domain/shared"]

    RepoRouting["infrastructure/repository/routing"]
    RepoCatalog["infrastructure/repository/catalog"]
    RepoStore["infrastructure/repository (store)"]
    PartnerDir["infrastructure/partnerdirectory"]
    Tenancy["runtime/tenancy"]

    Schema --> Resolver
    Resolver --> Mid
    Resolver --> Catalog
    Resolver --> Store
    Resolver --> Order
    Resolver --> Routing
    Resolver --> Fulfillment
    Resolver --> Settlement
    Resolver --> Exception
    Resolver --> Activity

    Catalog --> RepoCatalog
    Store --> RepoStore
    Routing --> RepoRouting
    Settlement --> RepoRouting
    Exception --> RepoRouting
    Activity --> RepoRouting

    Mid --> Tenancy
    Resolver --> PartnerDir
```

Domain subdomains confirmed from `internal/backoffice/domain/`: `activity`,
`catalog`, `exception`, `fulfillment`, `order`, `routing`, `settlement`,
`store` (plus `shared`, common code, not a subdomain). `catalog` and
`settlement` use explicit DDD aggregate roots with domain events
(`Product`, `SettlementRecord.UpdateSettlement`/`UpdateIssueHandling`) — the others are simpler
CRUD-shaped usecases over the `routing` repository, which backs
`routed_orders`/`customer_orders`/`routed_order_activities` for all of
routing, fulfillment, settlement, exception, and activity concerns (see
[DB Design](./db-design.md) — one wide table set, several domain packages
reading/writing it).

## GraphQL API Surface

Schema files: `internal/backoffice/controller/graphql/schema/
{store,catalog,routing,common}.graphqls`. Full operation list already
enumerated in [README.md](./README.md#interfaces) — summarized here by
subdomain:

| Subdomain | Queries | Mutations |
|---|---|---|
| store | `stores`, `store` | `createStore`, `activateStore`, `deactivateStore` |
| catalog | `products`, `product` | `createProduct`, `updateProduct`, `setProductStatus`, `approveProductDesign` |
| order | `orders`, `order` | `createOrder` |
| routing | `routedOrders`, `routedOrderRecommendation` | `forceRerouteBlockedOrder`, `advanceRoutedOrder`, `bulkUpdateRoutedOrders` |
| exception | — | `openOrderException`, `updateOrderExceptionStatus` |
| fulfillment | — | `updateOrderShipment` |
| settlement | — | `updateOrderSettlement`, `updateOrderIssueHandling` |
| activity | `routedOrderActivities` | — |
| operator queue | — | `updateOrderQueueControl` |

All mutations/queries go through `TenantMiddleware` (`InterceptOperation` +
per-field `InterceptField`) before reaching a resolver — see Runtime Flows
in [README.md](./README.md#runtime-flows) for that request path, not
repeated here.

### Request scope headers

| Header | Rule |
|---|---|
| `Authorization` | Required. The tenant always comes from the token's `active_tenant_id`. |
| `X-Tenant-ID` | Optional. When present it must equal the token's tenant, otherwise the request fails with `TENANT_MISMATCH` before authorization runs. It never selects the tenant. |
| `X-Store-ID` | Required by store-scoped operations. |

### Error codes

Returned in `errors[].extensions.code`: `UNAUTHENTICATED`, `FORBIDDEN` (with
`permission` and `resource`), `TENANT_MISMATCH`, `NOT_FOUND`,
`FAILED_PRECONDITION`, `INTERNAL`, `BAD_USER_INPUT` (with `field` when one field is at
fault) and `CONFLICT`: a SKU or option pair already used, an outdated `version`, or a
`requestId` reused with other content.

A client that receives `UNAUTHENTICATED` (HTTP status 200, like every GraphQL
error) refreshes its access token and resends the request once. Nothing has run
at that point, so this is safe for mutations too. A failure to reach auth is
`INTERNAL`, not `UNAUTHENTICATED`.

A client that receives `TENANT_MISMATCH` may switch the session back to its own
tenant and resend a query. It must not resend a mutation automatically. See
[PZEP-0021](../../../09-pzep/PZEP-0021-frontend-v2-workspace-entry.md).

## C4: Sequences Per Usecase

### Approve Product Design

`approveProductDesign` asks the Mockup service whether the revision belongs to the
product, shows the color of every active variant and has all its images. If not, it
fails with `FAILED_PRECONDITION` and every reason, or with `NOT_FOUND`. Changing the
variants at the same time gives `CONFLICT`. Variants added later are not checked again.
Sequence: [Mockup API Design](../mockup/api-design.md#from-upload-to-approval).

### Create Order

`createOrder` is safe to repeat: the same `requestId` with the same content returns the
first order. Rules for choosing partners and splitting lines are in
[PZEP-0025](../../../09-pzep/PZEP-0025-product-and-order-model.md).

```mermaid
sequenceDiagram
    participant UI as Backoffice UI
    participant BO as Backoffice Service
    participant Partner as Partner Service
    participant BODB as Backoffice DB (Postgres)

    UI->>BO: createOrder(requestId, lines, buyer, address)
    BO->>BODB: order with this requestId?
    BO->>BODB: load variants, check active and currency
    BO->>Partner: list active partners
    Partner-->>BO: product types, regions, costs, SLA
    BO->>BO: choose partners, split lines
    BO->>BODB: one transaction: order, fulfillment orders, lines, activity
    BO-->>UI: order with its fulfillment orders
```

If a product changed between reading and writing, the write is refused.

### Update Product

`updateProduct` sends the `version` it read and all variants. A newer version in the
database gives `CONFLICT`. Removing a variant that was ordered is refused.

### Work on a fulfillment order

`RoutedOrder.version` goes up with every change. The inputs that change one routed order,
and `advanceRoutedOrder`, take it as an optional `version`. If the order has another
version, the call gives `CONFLICT` and changes nothing. Without `version`, the last change
wins. `bulkUpdateRoutedOrders` has no version.

- `updateOrderShipment` stores carrier, tracking number and link as given; empty clears
  them. "In transit" and "delivered" need a carrier and mark the order as shipped. A
  shipped order cannot go back to "awaiting label" or "label ready". The link must start
  with `http://` or `https://`.
- A new exception is refused while one is open or escalated.
- `settlementStatus` is one of `pending`, `reconciled`, `paid` and `disputed`.

A wrong value gives `BAD_USER_INPUT` with `field`, a step that the state does not allow
gives `FAILED_PRECONDITION`. Rules and screens:
[PZEP-0027](../../../09-pzep/PZEP-0027-fulfillment-operations.md).

### Open Order Exception → Update Exception Status

```mermaid
sequenceDiagram
    participant UI as Backoffice UI
    participant Resolver as routing.resolvers.go
    participant RepoRouting as routing repository (Postgres)

    UI->>Resolver: openOrderException(input)
    Resolver->>RepoRouting: load order (routed_orders)
    RepoRouting-->>Resolver: order
    Resolver->>Resolver: set exception_type, exception_status = open
    Resolver->>RepoRouting: UPDATE routed_orders, INSERT activity entry
    RepoRouting-->>Resolver: ok
    Resolver-->>UI: updated order

    UI->>Resolver: updateOrderExceptionStatus(input)
    Resolver->>RepoRouting: UPDATE exception_status, append activity entry
    Resolver-->>UI: updated order
```

### Settlement Update (DDD Aggregate)

```mermaid
sequenceDiagram
    participant UI as Backoffice UI
    participant Resolver as routing.resolvers.go
    participant Agg as SettlementRecord aggregate
    participant RepoRouting as routing repository (Postgres)

    UI->>Resolver: updateOrderSettlement(input)
    Resolver->>RepoRouting: rehydrate SettlementRecord from order row (RehydrateSettlementRecord)
    RepoRouting-->>Resolver: SettlementRecord snapshot
    Resolver->>Agg: UpdateSettlement(cmd)
    Agg->>Agg: compute realized_margin, raise SettlementUpdated event, append timeline entry
    Agg-->>Resolver: updated snapshot + events
    Resolver->>RepoRouting: persist snapshot (settlement_status, settlement_notes, realized_margin)
    Resolver-->>UI: updated order
```

`updateOrderIssueHandling` follows the same aggregate-rehydrate-persist
shape via `SettlementRecord.UpdateIssueHandling` — not diagrammed
separately, same pattern.

## Cross-Service Dependencies

| Direction | Target/Caller | Protocol | Purpose |
|---|---|---|---|
| Outbound | `auth` service | gRPC (`AuthServiceClient.GetSession`) | Session validation in `TenantMiddleware` |
| Outbound | `iam` service | gRPC (`GetTenantMembership`, `CheckPermission`) | Tenant membership + per-field permission checks |
| Outbound | `partner` service | gRPC (`infrastructure/partnerdirectory/adapter.go`) | Partner capability/directory read-through |
| Outbound | Postgres (tenant-routed) | `pkg/pdtenantdb` | All domain reads/writes — DB route resolved from the KV projection onboarding publishes |
| Inbound | Frontend (`frontend-v2`) | GraphQL over HTTPS, via APISIX `/backoffice/graphql` → rewritten to `/query` | Only inbound caller — see
[knowledge base: backoffice GraphQL 404](../../../10-knowledge-base/local-dev/2026-07-11-backoffice-graphql-404.md)
for why that route exists instead of hitting the service's own port directly |

No inbound gRPC/REST — this service has no server-to-server callers besides
the frontend through the gateway.
