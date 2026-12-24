# SRS-SETTLEMENT-001 Margin And Settlement Visibility

Parent: [Podzone SRS](../podzone-srs.md) · [Traceability Matrix](../traceability-matrix.md)

The system shall help merchants and platform operators understand commercial
health and settlement readiness.

- Every amount is a number with a currency. Currencies are never added together.
- Margin of a fulfillment order: price of its lines, less their share of the discount,
  less partner, shipping and issue costs. The margin of an order adds the shipping the
  buyer paid. Tax is not revenue.
- If a cost is unknown or in another currency, the margin is shown as unknown.
- Before a sale, a product shows what one piece of each variant would earn in a country.

Linked docs:

- `../../00-project-vision/04-dropship-operating-model.md`
- `../../00-project-vision/05-epics-and-user-stories.md`
- [PZEP-0025](../../09-pzep/PZEP-0025-product-and-order-model.md)
- [PZEP-0027](../../09-pzep/PZEP-0027-fulfillment-operations.md)
- [PZEP-0045](../../09-pzep/PZEP-0045-expected-margins-of-a-product.md)
