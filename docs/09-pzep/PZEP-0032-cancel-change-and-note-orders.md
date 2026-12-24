# PZEP-0032: Cancel an order, correct its address, and write notes

## Status

Implemented, 2026-12-24. The project owner asked for work without questions, so the choices here are the agent's. They
are marked, and each can be changed.

## Requirement sources

- The limit "An order cannot be cancelled or changed after it was placed" in
  [the podzone service](../03-architecture-detail-design/services/podzone/README.md#limits).
- "The list of notes" under "Not carried over" in [the current status](../STATUS_CURRENT.md).

## Problem

An order that was placed stays for ever. A buyer changes their mind, a partner cannot deliver, or the street has a typing
mistake: today people can only write it down somewhere else. The order then stays in the lists as work to do, and its
margin counts money that goes back to the buyer.

## Goals

- Cancel one part of an order, or the whole order.
- Correct the name, the contact and the address of the buyer.
- Write notes on an order that everybody who works on it can read.

## Not in here

- Paying back. There are no payments yet. The order shows how much a person has to pay back, without the tax of single
  lines, which nobody knows.
- Changing the lines or the country. Both decide who makes the order, so this is a new order.
- Undoing a cancellation. A new order does that, and the history stays clear.

## Cancelling

A fulfillment gets the status `cancelled`, with `cancelReason` and `cancelledAt`. An order gets the status `cancelled`
when all its fulfillments have it.

| Rule | Why |
|---|---|
| Work that was shipped cannot be cancelled | The goods are on their way. That is an issue with the resolution `refund` |
| A reason is required | The next person must know why |
| The one who cancels says what the partner still asks for. Empty means nothing | Work in production may cost money. Nobody else knows how much |
| The margin becomes 0 minus that cost and the cost of an issue | The buyer does not pay for it. `total` stays as it was ordered |
| When all parts are cancelled, the shipping that the buyer paid is no income either | The buyer gets everything back |
| An open issue is resolved with it | Nobody has to look at it any more |
| Without a cost the settlement is `reconciled` | There is nothing to settle. With a cost it stays as it is and can still be settled |
| After that nothing changes a cancelled fulfillment but `settle` | |
| Cancelling the order works while nothing is in production or shipped. It is all parts or none | With work in production each partner has its own cost, so these are cancelled one by one |

The status of an order follows from the parts that are not cancelled.

## Correcting the buyer

The action `changeContact` of an order replaces the name, email, phone and address. It checks them as `place` does. It is
refused when each part is cancelled or delivered. An address can change after shipping, because a parcel can come back
and be sent again.

`pod.order_contacts` has no history, so that nothing keeps a second copy of an address. This stays so. The history of the
order shows a new name only.

A repeated `place` with the old content gets 409 `request_id_reused` after a correction, as the order is a different one
now. That is acceptable: a repeat comes within seconds.

## Notes

`pod.order_notes` has `orderId` and `text`, up to 2,000 characters. metap adds who wrote it and when. A note cannot be
changed. Only the store manager and the operator read and write notes: people write phone numbers and addresses into them,
and the other roles may not see these.

## Contract

| Where | Change |
|---|---|
| `pod.fulfillments` | Status `cancelled`. Fields `cancelReason` (up to 2,000), `cancelledAt` |
| `pod.orders` | Status `cancelled`. Field `refund`: the price of the cancelled lines, and the shipping and the tax when all are cancelled |
| `pod.order_notes` | New |
| `POST /api/pod.fulfillments/{id}/actions/cancel` | Input `cancelReason`, `fulfillmentCost`. Answer as the other actions |
| `POST /api/pod.orders/{id}/actions/cancel` | Input `cancelReason`. Answer `id`, `status` |
| `POST /api/pod.orders/{id}/actions/changeContact` | Input: the buyer fields of `place` without `country`. Answer `id`, `status` |
| Errors | 422 with the field, 409 `rule_refused`. No new code |
| Roles | Store manager and operator: update `pod.order_contacts`, read and create `pod.order_notes` |

## Other ways

- **Delete the order.** Then a mistake loses data, and the numbers of a month change afterwards. Refused.
- **A record for each refund.** That belongs to payments and gets its own proposal.

## Acceptance

| # | Criterion | Test |
|---|---|---|
| 1 | Cancelling queued work sets its costs and margin to 0 and the order follows | `domain/orders`, `ordering` |
| 2 | Cancelling work in production keeps the cost that was given | the same |
| 3 | Shipped work cannot be cancelled, cancelled work cannot be advanced, shipped, routed or reported | the same |
| 4 | An order with work in production is not cancelled as a whole, and no part changes | `ordering` |
| 5 | A corrected address is what the page and the work sheet show. The designer cannot do it | `ordering` |
| 6 | A viewer and a designer cannot read notes. Nobody can change one | `ordering`, `roles` |
| 7 | All of it works in the browser | flow in Docker |
