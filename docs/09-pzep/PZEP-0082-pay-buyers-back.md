# PZEP-0082: Know which buyers still get money back

## Status

Implemented, 2026-12-28. The owner approved it the same day.

## Requirement source

- The owner, 2026-12-28: a list of the orders that owe a buyer money, a button that says it was paid back, with the reference and the day, and the state on the page for the buyer.
- [PZEP-0032](./PZEP-0032-cancel-change-and-note-orders.md): "A record for each refund … gets its own proposal".

## Problem

`refund` of an order says how much goes back after a cancellation, and [a mail](./PZEP-0081-mail-when-cancelled.md) promises it to the buyer. Nothing says whether it was paid. So a shop forgets a buyer, or pays one twice.

## Scenarios

| Who | What happens |
|---|---|
| Operator | Sees on the overview that 3 orders owe money, opens the list, pays at the bank, and notes the day and the reference |
| Operator | Marked the wrong order. Takes that back with a reason, and the order owes the money again |
| Two operators | Both mark the same order. The second is refused and sees that it is done |
| Operator | Cancels another part after the first one was paid back. The order owes only the difference |
| Buyer | Sees on the page of the order that the money is on its way, and later the day it was paid |

## Decisions

| Question | Decision |
|---|---|
| What is owed | `refund` of the order minus what was paid back. Only a cancellation makes it, as today |
| How much is paid at once | All that is owed. The caller sends the amount that it saw, and another one is refused. So a cancellation in between cannot be marked as paid by accident |
| Where it is kept | A record for each payment, `pod.refunds`. An order that is cancelled in parts has several, and a real payment provider needs one for each later |
| A mistake | The payment gets the status `taken_back` with a reason, and does not count any more. Nobody deletes or changes one |
| Who | Who may cancel an order: a store manager, an operator and an admin. Only they read the payments. All who read the order see its state |
| How the bank or the provider is told | It is not. A person moves the money and notes it here |
| What the buyer sees | "Your money is on its way back", or "Paid back on" with the day. No sum and no reference, as the link can end up with other people and that page has no prices |
| Removing the buyer | Refused while money is owed, as nobody could pay it then. The payments stay, as they have nothing about the buyer. The field for the reference says to write no names |
| Orders from before | Those with a `refund` start as owed, as nobody knows better. The shop marks what it paid |
| Orders paid with the mock | As all others, so that it can be tried in dev. The list shows that it was a test payment |
| The reports | Stay as they are. They take `refund` off the income as soon as something is cancelled |

Kept as fields of the order, a second payment would replace the first. Then nobody could take back one of them without losing the other.

## Contract

`pod.refunds`, a record of a store, written by actions only, with history:

| Field | Type | Rule |
|---|---|---|
| `orderId` | order of the same store | Required |
| `amount`, `currency` | money | Required, above 0 |
| `paidOn` | day | Required. Not in the future and not before the order, with a day more on both sides, as shops are not in UTC |
| `reference` | text | Up to 100 characters, may be empty. For cash or a voucher there is none |
| `status` | `paid`, `taken_back` | |
| `takenBackReason` | text | Up to 2,000 characters, required with `taken_back` |

`pod.orders` gets two fields that follow from these:

| Field | Values |
|---|---|
| `refunded` | The sum of the payments that count |
| `refundStatus` | Empty when nothing goes back, `owed`, or `paid`. The list can filter by it |

| Action | Input | Refused with |
|---|---|---|
| `payBack` of `pod.orders` | `amount`, `paidOn`, `reference` | 409 `refund_changed` when `amount` is not what is owed now, also when nothing is |
| `takeBack` of `pod.refunds` | `reason` | 409 `refund_changed` when it was taken back before |
| `forgetBuyer` of `pod.orders` | as before | 409 `refund_owed`, new |

Each action holds the lock of the order, as cancelling does. The page for the buyer, `GET /public/orders/{key}`, gets `refund`: `null`, or `status` and `paidOn`, which is the day of the last payment.

One migration: the table, the two fields with an index on `refundStatus`, and `owed` for orders with a `refund`. No new service, dependency or permission.

## Pages

| Page | What is new |
|---|---|
| Overview | A line with the number of orders that owe money, with a link. None when there are none |
| **Pay buyers back**, new, in the menu | Two steps, _Owed_ and _Paid_, the store, and the sum for each currency. A row has the order, the buyer, the amount and the button. The list goes into a file |
| Order | A card with what is owed and each payment, the button, and "Take back" |
| Page for the buyer | One line with the state |

## Not in this

- Moving money. With a real payment provider `payBack` starts the refund there, and the record gets the states between.
- Paying back a part of what is owed, or money for a parcel that arrived broken. An issue with the resolution `refund` still has only its `issueCost`.
- A mail when it was paid. The mail about the cancellation has the link to the page.

## Slices

1. `domain/orders`, the entity, migration, roles and the three actions, with tests.
2. The pages of the team and of the buyer.
3. The numbered docs, and the flow in `make e2e`: cancel, owed, paid, seen by the buyer.

## Acceptance

| # | Criterion | Test |
|---|---|---|
| 1 | A cancellation makes an order owed, paying makes it paid, and one more cancelled part makes it owed for the difference | `internal/podzone/ordering` |
| 2 | Two people pay at the same moment: one payment is kept, the other is refused | `internal/podzone/ordering` |
| 3 | A payment that is taken back does not count, and stays to be seen | `internal/podzone/ordering` |
| 4 | A designer and a viewer cannot read or write payments, and nobody sees those of another store | `internal/podzone/roles` |
| 5 | A buyer is not removed while money is owed | `internal/podzone/ordering` |
| 6 | The page for the buyer has the state and no sum | `internal/podzone/showcase`, e2e |
| 7 | Orders from before with a `refund` are owed after the migration | `internal/podzone/ordering` |
