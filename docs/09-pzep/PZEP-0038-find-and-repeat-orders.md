# PZEP-0038: Find an order by its number, and order it again

## Status

Implemented, 2026-12-24. The project owner asked for work without questions, so the choices here are the agent's. They
are marked, and each can be changed.

## Requirement sources

- [Epics 5 and 6](../00-project-vision/05-epics-and-user-stories.md): see an order quickly, and act when something went wrong.
- [PZEP-0034](./PZEP-0034-import-orders-from-a-file.md): imported orders have a number of another shop.

## Problem

A buyer asks about "order 1001". That number is only inside the request id, and no search finds it. When a parcel is
lost, a person types the whole order in again, with its address.

## Design

- An order has a `reference`: its number in the shop where the buyer ordered. The import fills it in, the form of a new order
  has a field for it, and the list shows and searches it.
- **Order again** on the page of an order opens the form with the same store, buyer and pieces. What is not on sale any
  more is left out and named. Nothing is placed before the person confirms.

| Choice | Why |
|---|---|
| The same reference can be there twice | Two shops can use the same number, and a reprint may keep the old one. Only `requestId` prevents a second order |
| Shipping, discount and tax start empty | A reprint is often free, and nobody should charge by accident |
| The new order does not name the old one | It is a normal order. A note can say why it exists |

## Contract

`pod.orders` has `reference`, and `place` takes it, see the
[service design](../03-architecture-detail-design/services/podzone/README.md#podorders). A repeated request with another `reference`
still returns the first order. Migration `0010_order_reference` adds the column and fills it for imported orders.

## Acceptance

| # | Criterion | Test |
|---|---|---|
| 1 | The reference is trimmed, and one of 91 characters is refused | tests of `ordering` |
| 2 | An imported order has its number, and the list finds it | flow in Docker, tests of `web/` |
| 3 | An order again has the buyer, the pieces, and says what is gone | flow in Docker, tests of `web/` |
