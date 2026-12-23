# PZEP-0027: Work on a fulfillment order in the browser

## Status
Implemented on 2026-12-23. The owner asked to continue with as much as possible, so
the choices below were made without a separate review.

## Date
2026-12-23

## Related Commit

## Requirement Sources
- Business: [Order operations event storming](../00-project-vision/11-backoffice-event-storming.md)
- Feature: the "later slice" of [PZEP-0025](./PZEP-0025-product-and-order-model.md)
- Functional Requirements: SRS-ORDER-001, SRS-SETTLEMENT-001
- Non-functional Requirements: SRS-NFR-004 (auditability)
- Acceptance Criteria: see mapping below
- UI Specs: described below

## Summary
A person with permission to edit the store works on each fulfillment order from the
order page: choose a partner when it is blocked, start production, record the shipment,
handle an issue, enter the costs, and set who is responsible and by when.

## Problem
1. All of this exists only in the API.
2. The API is not ready for people:
   - A wrong value, such as a missing carrier, returns `INTERNAL`.
   - A tracking number entered by mistake cannot be removed: empty means "keep".
   - `bulkUpdateRoutedOrders` stores any text as the settlement status.
   - Two people who work on one order overwrite each other. `advanceRoutedOrder`
     called twice skips production and marks the order shipped.
   - A shipped order can go back to "awaiting label" and still counts as shipped.
   - The tracking link can be any text.

## Goals
- Every step from a blocked order to a paid settlement works in the browser.
- Nobody overwrites a change they have not seen.
- Every refusal names the reason and, where one is at fault, the field.

## Non-Goals
- Changing several orders at once in the browser.
- Sending orders to partners, carriers or labels. Connections to others are deferred.
- Cancelling or refunding a customer order.
- Mails to buyers.

## Proposed Solution

### Rules

| Step | Allowed when |
|---|---|
| Choose a partner | blocked, and the partner can make every line for that country |
| Start production | queued, without an open or escalated issue |
| Shipment | a partner is chosen. In transit and delivered need a carrier |
| Shipment back to awaiting label or label ready | not shipped yet |
| Report an issue | no issue is open or escalated |
| Escalate or resolve | an issue is open or escalated |
| Cost and resolution of an issue | there is an issue, or the shipment has a delivery issue |
| Costs and settlement | always. Both costs are needed |
| Responsible person and due dates | always |

"In transit" and "delivered" also mark the fulfillment order as shipped, as today.

### Screen
Each fulfillment order on the order page gets the buttons that its state allows. A
button opens one form in the card; the others close. After saving, the page shows the
new state. If the order was changed in between, the form stays, says so and offers to
load the new state.

The partners are compared with the active products of the store. If a product was
archived after the order, or the order has no country, the form asks for the name of the
partner instead.

Without permission to edit, there are no buttons.

The Fulfillment list shows status as a badge, the shipment, who is responsible and the
due date of the shipment, marked when it has passed.

## Affected Components
- Backend: `internal/backoffice` (fulfillment, settlement, exception, order, operations)
- Frontend: `frontend-v2`, order page and Fulfillment list
- Database, messaging, deployment: none

## API Design
GraphQL, additions:

- `RoutedOrder.version: Int!`
- Optional `version: Int` in every input that changes one fulfillment order, and as an
  argument of `advanceRoutedOrder`. With another version the call fails with `CONFLICT`
  and changes nothing. Without it, it works as before.

Changes:

- `updateOrderShipment` stores carrier, tracking number and link as given. Empty clears
  them.
- The tracking link must start with `http://` or `https://`.
- `bulkUpdateRoutedOrders` accepts only the four settlement statuses.
- Wrong values return `BAD_USER_INPUT` with `field`, steps that are not allowed return
  `FAILED_PRECONDITION`. Both returned `INTERNAL`.

## Data Design
None. `aggregate_version` exists.

## Event Design
None.

## Authorization Design
Unchanged: `store:update` for every change, `store:read` for reading.

## Migration Plan
None. Backoffice before the frontend.

## Backward Compatibility
Only the frozen `frontend/` calls these operations, and its order screens stopped
working with PZEP-0025.

## Testing Strategy
Go tests for the rules and for versions, component tests for the forms, and a run in
the browser on the real services.

## Alternatives Considered
### Option A: a page of its own for each fulfillment order
Pros:
- Room for more.

Cons:
- The buyer, the products and the print files are on the order page.

### Option B: refuse an outdated change only when the same fields changed
Pros:
- Fewer conflicts.

Cons:
- Needs the old values in every call. Conflicts are rare in a small team.

## Risks And Tradeoffs
- A change by someone else interrupts, even in another part of the order.

## Impacted Delivery Tasks
- TASK-0001: rules, versions and error codes in Backoffice
- TASK-0002: forms on the order page and the list

## Acceptance Criteria Mapping

| Acceptance Criterion | Covered By | Verification |
|---|---|---|
| AC-1: a blocked order goes to a chosen partner and through production to delivered, only in the browser | TASK-0002 | browser |
| AC-2: an outdated change is refused and changes nothing | TASK-0001 | Go, browser |
| AC-3: starting production twice does not mark the order shipped | TASK-0001 | Go |
| AC-4: a tracking number can be corrected and removed | TASK-0001, 0002 | Go, browser |
| AC-5: a missing carrier is shown at the field | TASK-0001, 0002 | Go, component test |
| AC-6: an open issue stops production until it is resolved | TASK-0002 | browser |
| AC-7: the margin follows the entered costs | TASK-0002 | browser |
| AC-8: a viewer sees no buttons, and the API refuses the change | TASK-0002 | component test, browser |
