# PZEP-0089: Print again, and give started work to another partner

## Status

Implemented, 2027-01-02. The owner approved it on the same day.

## Requirement sources

- The owner, 2027-01-02, went on with the plan, whose next step was a review of the way of an order from the payment to the money back. The choices here are the agent's.
- [Epics 6 and 7](../00-project-vision/05-epics-and-user-stories.md): act when something went wrong, and know the margin.

## What the review found

Each step works, from the payment to the money back. Two things that are common with print on demand have no step:

| Situation | Today |
|---|---|
| The print is wrong or the parcel is lost, and the buyer gets a new one | A person marks the issue `reprint`. This is only a word: no partner gets work. The person then makes a second order by hand with a discount of 100 %. Nothing connects the two, the page of the buyer does not show the new parcel, and the reports count one more order and more pieces |
| A partner cannot finish what it started | `reroute` takes only work that nobody can make. So a person cancels the work, and the service says that the buyer gets the money back, although the buyer still wants the shirt. It may also send a mail that says so |

Also found, and not in this: cancelling one piece of several that a partner makes, and a parcel that the buyer sends back.

## Decisions

Both make a second fulfillment in the same order, with a new id, so the sheet, the tracking numbers and the invoice of each partner stay apart.

### Print again

| Question | Decision |
|---|---|
| When | The work is `shipped` and has an issue that is not resolved. This resolves the issue as `reprint` in the same step, so a second click is refused and prints nothing twice |
| What | Any of its lines, each up to the pieces that were ordered |
| Which design | The one that was printed, or the one that is approved now, when the design was wrong |
| Who | The same partner first. A person can choose another one that can make it |
| The buyer pays | Nothing. The new work has the total 0, and its cost takes off the margin of the order |
| `issueCost` of the first work | Stays what it was. The second print is not put in there, as it has its own costs |
| The order | Is `partially_shipped` again until the new parcel leaves. The page of the buyer shows it as "Sent again", and the mail and SMS with the tracking number go out as for each parcel |
| The reports | The pieces do not count as ordered once more. The work counts for its partner |
| An order whose buyer was removed | Is refused, as there is no address |
| Cancelling it | As other work. The buyer gets nothing back for it by itself, as the price is in the first work. A person can give money back there |

### Another partner

| Question | Decision |
|---|---|
| When | `queued` or `in_production`, with or without an issue. Blocked work stays with `reroute` |
| Work that did not start | The same fulfillment gets the other partner and its costs, as `reroute` does |
| Work that started | It ends as `cancelled`, with the reason and what the first partner still asks for, so that it can be settled. The new fulfillment takes the lines, the price, what was promised for an issue, and the day to ship by |
| The buyer | Owes and gets nothing, sees one parcel, and hears nothing of it |
| An issue that is open | Goes along, as a wrong address or design is still wrong. One about a late partner is resolved |
| A late tracking number of the first partner | Is refused, as its work is cancelled |

## Contract

`pod.fulfillments` gets `replaces` (the fulfillment that this one follows) and `replaceReason` (`printed_again` or `other_partner`), both empty for all others. `pod.order_lines` gets `again`, true for a
line that is printed once more.

| Action on `pod.fulfillments` | Input | Refused |
|---|---|---|
| `printAgain` | `lines` (`lineId`, `quantity`), `partnerId`, `newDesign` | 409 `rule_refused` when it is not shipped, has no open issue, or the partner cannot make it. 422 `lines` for a line of other work, none, or more pieces than were ordered. 409 with `newDesign` when no design is approved |
| `changePartner` | `partnerId`, `reason`, `fulfillmentCost` | 409 `rule_refused` when it is blocked, shipped or cancelled, it is the same partner, or the new one cannot make it. 422 for work in production without `reason` |

`partnerOptions` takes `lines` too, and then prices them as a second print.

Both answer as the other actions, and `id` is the work that goes on. Both need the right to update the work, as `reroute` does.

One migration with three columns. No new service, dependency, role or permission.

## Steps

1. The rules in `domain/orders`, the columns and the two actions with their tests.
2. The page of the work: a button "Print again" at the issue and "Another partner" at the work, and a link between the two works.
3. The page of the buyer, the reports, the designs of the service and the check in Docker.

## Acceptance

| # | Criterion | Test |
|---|---|---|
| 1 | A second print makes work with the right lines and design, no price, and the margin of the order falls by its costs | `internal/podzone/ordering` |
| 2 | Two clicks at the same time print once | `internal/podzone/ordering` |
| 3 | A partner change in production leaves `refund`, `total` and `refundStatus` of the order as they were, and both partners can be settled | `internal/podzone/ordering` |
| 4 | No mail about a cancellation goes out for it | `internal/podzone/ordering` |
| 5 | Money that was promised or paid back for the first work is counted once after the change | `internal/podzone/domain/orders` |
| 6 | The buyer sees one parcel after a partner change, and "Sent again" for a second print | `internal/podzone/showcase`, tests of `web/` |
| 7 | Most ordered pieces do not change by a second print | tests of `web/` |
| 8 | A viewer, a designer and somebody of another store can do neither | `internal/podzone/ordering` |
| 9 | Issue, print again, sheet, tracking number, page of the buyer | `make dev-check`, `make e2e` |
