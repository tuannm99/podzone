# PZEP-0053: Buyers order and pay

## Status

Implemented with a mock payment, 2026-12-24. The target of 500 orders a second is [not shown](#measured). It is step 8 of [PZEP-0048](./PZEP-0048-architecture-for-high-load.md). The owner decided that the
payment is a **mock** for now, and asked for work without questions. The choices marked below are the agent's, and each can
be changed.

## Requirement sources

- [PZEP-0048](./PZEP-0048-architecture-for-high-load.md): 500 orders a second for five minutes, none lost and none twice.
  gRPC between our own programs where many small questions make it worth it.
- [PZEP-0041](./PZEP-0041-public-page-of-a-store.md) and [PZEP-0049](./PZEP-0049-storefront.md): the pages that buyers see.

## Problem

A shop shows products, and nobody can buy them there. The team types orders or imports them. To place an order takes about
75 SQL statements, because it chooses partners and writes several records. Buyers cannot wait for that in a peak.

## Design

```mermaid
sequenceDiagram
    participant B as Buyer
    participant C as checkout
    participant P as podzone
    participant W as podzone-worker
    B->>C: POST /public/checkouts/quote
    C->>P: Quote (gRPC)
    B->>C: POST /public/checkouts
    C->>P: Start: keeps the prices of now
    C-->>B: address of the payment page
    B->>C: pays, on the page of the mock
    C->>P: Paid: the payment and the job, in one transaction
    W->>W: places the order from the kept prices
    B->>C: GET /public/checkouts/{key}, until there is an order
```

`checkout` is a program with no database and no metap besides `pkg/kit`. It limits callers, knows the payment provider, and
asks podzone for everything else.

| Choice (agent) | Why |
|---|---|
| A paid checkout is safe before it is an order. A job places the order | The peak costs two small writes for each buyer, and the long work waits in the queue |
| A checkout keeps the prices, names and costs of its start | The buyer gets what they paid for, also when the team changes a price in between |
| The buyer sends the total that they saw. Another total is refused with the new one | Nobody pays a price that they did not see |
| The buyer has one key for the checkout and for the page of the order | One link that works from the payment to the delivery |
| A store sells only when it has shipping prices | Shops that are open today sell nothing until somebody decides so |
| Prices include tax. There are no vouchers and no accounts | Smaller first step |
| The order says how it was paid, and the team sees "test payment" | Nobody should send goods for a payment that was none |
| No provider without the setting `PAYMENTS`. Only Docker dev and staging have the mock | The mock lets everybody order for free |

### What can go wrong

| Case | What happens |
|---|---|
| The buyer sends the order twice | The same `requestId` returns the first checkout |
| The provider tells us twice | The second time changes nothing |
| Two copies place the same order | The request id of the order is that of the checkout, and one waits for the other |
| The amount or the currency is not what we asked for | Refused, and in the log |
| A second, different payment for one checkout | Refused, and in the log: somebody has to pay it back |
| The payment comes after the checkout has ended | The address is gone, so there is no order. The checkout becomes `stuck` and says that somebody has to pay it back |
| The order cannot be placed | The checkout becomes `stuck` with the reason. The overview shows it, and the team can try again |
| The database is away when the provider tells us | The provider gets an error and tells us again. The mock asks the buyer to try again |

### Records

`pod.checkouts`, a record of a store: `status` (`open`, `paid`, `placed`, `stuck`, `ended`), `key`, `requestId`, `currency`,
`subtotal`, `shipping`, `total`, `country`, `buyer`, `lines`, `paidWith`, `payment`, `orderId`, `problem`. Store managers and
operators read it, as the contacts of buyers. Only its actions change it, and it has no history, because it has the address
of the buyer. That goes away once there is an order, or when nobody paid for 7 days. This cleaning runs once a day in a
workspace with checkouts, so the last ones of a workspace that nobody visits any more stay.

`pod.stores` gets `shippingPrices`, a list of `region`, `currency` and `price`. A region is a country, `eu`, `uk` or
`worldwide`, and the most exact one counts. `pod.orders` gets `paidWith`.

### Contract

| Route | |
|---|---|
| `POST /public/checkouts/quote` | `shop`, `country` (may be empty), `lines` of `variantId` and `quantity`. Answers with the lines, `currency`, `subtotal`, `shipping` and `total` |
| `POST /public/checkouts` | The same, `requestId`, the buyer, and `total`. Answers with `key` and `paymentUrl`. 409 `price_changed` when the total is another now |
| `POST /public/checkouts/{key}/payment` | `paymentUrl` again, while nobody paid |
| `GET /public/checkouts/{key}` | `status` (`open`, `paid`, `placed`, `ended`), `shop`, `currency`, `total`. `stuck` is `paid` for a buyer |
| `/public/payments/{provider}/…` | Belongs to the provider. The mock has its page there |

`GET /public/shops/{shop}` and `…/products/{id}` get `sells`, and each variant gets its `id`. Limits for each address: 600
looks, 300 quotes and 30 checkouts a minute, 429 `too_many_requests`. Valkey counts for all copies, and each counts alone without it.

gRPC, `internal/checkoutpb/checkout.proto`: `Quote`, `Start`, `Get`, `Paid`. Every call has `CHECKOUT_TOKEN`, and podzone
does not open the port without one. The caller names the address of the shop, and podzone finds the workspace. `checkout`
finds all copies of podzone over DNS and takes turns. A connection ends after half a minute, so new copies are found.

### A real provider later

It implements `checkout.Provider`: `Start` makes a payment and returns its page, and `Mount` adds the routes where the
provider reports, which must check the signature before they call `settle`. Money back stays work by hand until then: a
cancelled order shows what to pay back, as today.

## Not in here

- A real provider, refunds, mails to buyers, vouchers, tax by country, stock.
- Production in Kubernetes: `onprem` and `cloud` have no checkout, as they have no provider.

## Measured

`make load LOAD="-only checkout -seconds 10"` on one computer with 4 cores, which also ran the load, one copy of each program
and two Postgres. One checkout is an order with its payment.

| | |
|---|---|
| Checkouts a second | 233 and 308 in two runs, with 32 callers on 16 workspaces |
| Time for both requests | half in 99 to 119 ms, 95 % in 177 to 218 ms |
| Failed | 0 |
| After all loads and some orders by hand | 22,081 paid checkouts, 22,081 orders, none stuck |
| SQL for each checkout | 32, with what follows from it in that time |
| One worker with one slot | about 85 orders a second, and 40 to 60 while the load runs beside it |

So nothing gets lost and nothing is ordered twice, but **500 a second for five minutes is not shown**. It needs more copies
and more than this one computer.

The first measurement was 146 to 162 a second, with 58 statements each. A worker placed about 2 orders a second until up to
45 seconds after a load, then about 40. Two changes in metap made the difference:

- The admin role, which jobs and the checkout have, reads no policies any more. No policy binds it.
- Taking a job from the queue costs by the workspaces that wait, and not by the jobs. Before, one claim read all waiting jobs,
  and with the statistics of Postgres from before a peak it took 0.3 s with 2,000 of them.

What would help next:

1. A peak waits for the workers. At 85 orders a second for each, 500 a second need 6 or more, or a peak that is worked off
   later. Buyers see "we make your order" until then.
2. Orders and images share the slots of the worker. A worker that only places orders would keep them apart.

## Acceptance

| # | Criterion | Test |
|---|---|---|
| 1 | A buyer orders in a shop, pays on the mock, and sees the order. The team has it in its list | `make dev-check`, browser |
| 2 | The order has the prices of the start, also after a change | `checkoutapi` |
| 3 | Nothing is ordered twice: same request, same payment, same job | `checkoutapi` |
| 4 | Wrong amounts, other workspaces and calls without the token are refused | `checkoutapi` |
| 5 | An order that cannot be placed is visible, and can be tried again | `checkoutapi` |
| 6 | The address of the buyer leaves the checkout | `checkoutapi` |
| 7 | As many orders as paid checkouts after a load | `make load` |
