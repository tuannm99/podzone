# PZEP-0090: Cancel some pieces, and parcels that come back

## Status

Proposed, 2027-01-02.

## Requirement sources

- The owner, 2027-01-02, asked for a proposal for the two gaps that [PZEP-0089](./PZEP-0089-print-again-and-another-partner.md) left open. The
  choices here are the agent's.
- [Epics 6 and 7](../00-project-vision/05-epics-and-user-stories.md): act when something went wrong, and know the margin.

## The two gaps

| Situation | Today |
|---|---|
| A buyer orders 3 shirts and writes an hour later that 2 are enough | The work of a partner can only be cancelled as a whole. So a person cancels all 3 and orders 2 again, which changes the day of the order and its page, or lets the partner print 3 and pays back the price of one |
| A buyer sends a parcel back | A person reports an issue and enters a refund. Nothing says that a parcel is expected, whether it came, or what was in it. So money can go out before the shirt is back, and a parcel that never came is forgotten |

## Decisions

### Cancel some pieces

| Question | Decision |
|---|---|
| How | The pieces move to a second fulfillment in the same order, which is `cancelled` from the start. All that exists for cancelled work then counts for them: what the buyer gets back, the mail, the page of the buyer and the settlement |
| When | While the work is `queued`, blocked or `in_production`. In production a person enters what the partner asks for these pieces, as for a whole cancellation |
| All pieces | Is refused. That is `cancel` |
| The price | The pieces take their part of the discount of the line, rounded down to the smallest unit. The rest stays with the line, so no cent is lost or counted twice |
| The costs of the rest | Are counted again with the prices of the partner now. In production they are, too, and the settlement corrects them |
| Shipping and tax | Stay, as with a cancelled part today. They go back when nothing of the order is left. A person can give more back with an issue |
| An issue with money for the buyer | Stays with the work that goes on. It is refused when that leaves more to pay back than the buyer paid |
| The order | Keeps its `pieces` and `total`: these say what was ordered |

### Parcels that come back

| Question | Decision |
|---|---|
| What it is | A record of its own, `pod.returns`: which pieces of which work, why, and how far it is. One order can have several |
| Who starts it | The team, when the buyer writes. A form on the page of the buyer is not in this |
| When | The work is `shipped` |
| States | `expected` → `arrived` → `closed`. `expected` can also become `dropped`, when the buyer keeps it |
| The money | A person enters it at `close`, from 0 up to what the buyer paid for these pieces, and may add shipping. It then is owed, and goes the way of [all money back](./PZEP-0082-pay-buyers-back.md): the list, the payment, the mail |
| Without a parcel | `close` also works while it is `expected`, for a buyer who may keep a wrong shirt. It needs a reason |
| Pieces | A piece comes back once. All returns of a line together have no more pieces than the line |
| The cost of the way back | A field at `close`. It takes off the margin of the order |
| Where the shirt goes | Nothing. What is printed to order is not put on sale again, and podzone has no stock |
| A second shirt instead | `printAgain` of PZEP-0089. A return with 0 to pay back goes with it |
| Removing the buyer from the order | Is refused while a return is `expected`, and while money is owed as today |
| What waits too long | The overview counts returns that are `expected` for more than 14 days |

Money for an issue and money for a return add up. Together they are never more than the buyer paid, which the rule of
[PZEP-0083](./PZEP-0083-pay-back-for-an-issue.md) checks for both.

## Contract

| Action | Input | Refused |
|---|---|---|
| `cancelPieces` on `pod.fulfillments` | `lines` (`lineId`, `quantity`), `cancelReason`, `fulfillmentCost` | 409 `rule_refused` when shipped, cancelled, or nothing would be left. 422 `lines` as for `printAgain` |
| `openReturn` on `pod.fulfillments` | `lines`, `reason` | 409 when not shipped. 422 when more comes back than was sent |
| `arrive` on `pod.returns` | none | 409 when it is not `expected` |
| `close` on `pod.returns` | `refund`, `cost`, `note` | 409 when closed or dropped. 422 `refund` above what the buyer paid, and `note` when nothing arrived |
| `drop` on `pod.returns` | `note` | 409 when it is not `expected` |

`pod.returns` has `orderId`, `fulfillmentId`, `status`, `reason`, `lines`, `pieces`, `currency`, `refund`, `cost`, `note`, `arrivedAt` and
`closedAt`. The roles that see buyers' payments see it, and the same may change it. `replaceReason` gets the value `pieces_cancelled`.

`GET /public/orders/{shareKey}` adds `returns` with `status` and `lines`, without the reason, the note and a sum.

One migration with one table and its grants. No new service, dependency or role.

## Steps

1. `cancelPieces`: rules, action, button "Cancel some pieces" on the page of the work, tests.
2. `pod.returns`: record, actions, a card on the page of the order, the list "Returns", the page of the buyer, the overview.
3. The designs of the service, `make dev-check` and `make e2e`.

Step 1 works without step 2.

## Acceptance

| # | Criterion | Test |
|---|---|---|
| 1 | Cancelling 1 of 3 pieces, and then the rest, gives back all that the buyer paid, to the cent, with a discount that does not divide | `internal/podzone/domain/orders` |
| 2 | The sheet of the partner has the pieces that are left | `internal/podzone/ordering` |
| 3 | The buyer gets one mail about the cancelled pieces, and the page shows both | `internal/podzone/ordering`, `internal/podzone/showcase` |
| 4 | Two people who cancel pieces at the same time cannot cancel more than there are | `internal/podzone/ordering` |
| 5 | A return owes nothing before `close`, and then exactly what was entered | `internal/podzone/ordering` |
| 6 | No piece comes back twice, and returns with issues never owe more than was paid | `internal/podzone/domain/orders` |
| 7 | A viewer, a designer and somebody of another store see and change no return | `internal/podzone/ordering` |
| 8 | Order, send, return, arrive, close, pay back | `make e2e` |

## Not in this

A form for the buyer, labels for the way back, an address for returns per partner, and stock.
