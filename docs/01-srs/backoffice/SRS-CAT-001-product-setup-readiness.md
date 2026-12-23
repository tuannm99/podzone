# SRS-CAT-001 Product Setup Readiness

Parent: [Podzone SRS](../podzone-srs.md) · [Traceability Matrix](../traceability-matrix.md)

The system shall let a store define the products it sells before it takes orders.

- A product has a title, description, product type, currency, optional preferred
  partner, and variants. A variant has a SKU, color, size, base cost and price.
- A product is `draft`, `active` or `archived`. Only a product with an active variant
  can be active, and every active variant needs a price.
- Color and size may be empty. The pair is unique in a product and a SKU is unique in
  a store.
- A variant that was ordered can be archived, not deleted.
- A change based on an outdated version is refused.

Linked docs:

- `../../00-project-vision/03-domain-map.md`
- `../../00-project-vision/05-epics-and-user-stories.md`
- [PZEP-0025](../../09-pzep/PZEP-0025-product-and-order-model.md)
