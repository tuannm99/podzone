# SRS-ORDER-001 Order Operations

Parent: [Podzone SRS](../podzone-srs.md) · [Traceability Matrix](../traceability-matrix.md)

The system shall let store operators record orders and manage their routing and
fulfillment.

- An order has a buyer, a delivery address and one or more lines. A line keeps the
  title, SKU, options, price and base cost the variant had when it was ordered.
- Only active variants of active products can be ordered, all in one currency.
- One partner gets the whole order if it can make every line without a negative
  margin. Otherwise the order is split into one fulfillment order for each partner.
- Lines nobody can make are blocked with a reason and do not block the others.
- The status of an order follows from its fulfillment orders.
- A repeated request to create the same order creates one order.
- Production starts only with a partner and without an active issue. Shipping needs a
  carrier.
- A change to a fulfillment order that someone else changed in between is refused.
- Only people who can update the store see the buyer's address, email and phone.

Linked docs:

- `../../00-project-vision/11-backoffice-event-storming.md`
- `../../00-project-vision/12-backoffice-ddd-discovery.md`
- [PZEP-0025](../../09-pzep/PZEP-0025-product-and-order-model.md)
- [PZEP-0027](../../09-pzep/PZEP-0027-fulfillment-operations.md)
