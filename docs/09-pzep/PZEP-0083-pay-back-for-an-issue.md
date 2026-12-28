# PZEP-0083: Money back for a parcel that went wrong

## Status

Implemented, 2026-12-28.

## Requirement source

- The owner, 2026-12-28, went on with this after [PZEP-0082](./PZEP-0082-pay-buyers-back.md): the sum for the buyer is entered apart from the cost of the store, comes to the page **Pay buyers back**, and counts once in the reports. The details here are the agent's.

## Problem

An issue has the resolution `refund`, and `issueCost` for what it costs. What the buyer gets is in there together with other costs, or only in the notes. So it is not on the list of the money that a store owes, and somebody forgets it.

## Decisions

| Question | Decision |
|---|---|
| Where it is entered | A new amount of the fulfillment, `issueRefund`, in the form where a person says what is done about the issue |
| With which resolution | `refund` needs an amount above 0. With any other it may be there too, such as a print again and 5 dollars for the wait |
| How much | Up to the price of the parcel, and beyond it up to the shipping and the tax of the order. All parcels of an order share these two, so nobody gets more back than was paid |
| Paying it | It is a part of `refund` of the order. So the list, the button, taking back, and the page for the buyer are those of PZEP-0082 |
| Changing it | A new amount replaces the old one, also for a second issue of the same parcel. Less than what was already paid back is refused: take that payment back first |
| The parcel is cancelled later | The buyer gets the price of the parcel once, not twice |
| Margin | The part for the parcel is taken off its margin, the part for the shipping off the margin of the order. Tax is no income, so giving it back costs nothing |
| `issueCost` | Now only what it costs the store besides that, such as a second print |
| Orders where the buyer was removed | Refused, as nobody could pay it |
| Issues from before | Stay as they are. Their `issueCost` may have money for the buyer in it, and nobody knows how much or whether it was paid |
| The mail about a cancellation | Says what is still to be paid, so money that went back for an issue is not promised again |

## Contract

`pod.fulfillments` gets `issueRefund`, money, empty for work from before. The action `handleIssue` takes it as a new field that can be left out, and is refused with:

| Answer | When |
|---|---|
| 422 `issueRefund` | The resolution is `refund` and it is not above 0, or it is more than the buyer paid |
| 409 `rule_refused` | It is less than what was paid back, or the buyer was removed |

A client that sent `refund` without an amount gets the first one now.

One migration with one column. No new service, dependency, role or permission.

## Not in this

Several refunds for one parcel with their own reasons, a mail about it, and money from the partner or the carrier.

## Acceptance

| # | Criterion | Test |
|---|---|---|
| 1 | An amount makes the order owed, and paying it works as for a cancellation | `internal/podzone/ordering` |
| 2 | Several parcels together never give back more than was paid, also after a cancellation | `internal/podzone/domain/orders` |
| 3 | Income and margin count it once | `internal/podzone/domain/orders` |
| 4 | It cannot fall below what was paid back | `internal/podzone/ordering` |
| 5 | A person enters it in the form and sees it on the list | e2e |
