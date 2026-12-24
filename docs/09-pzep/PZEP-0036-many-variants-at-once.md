# PZEP-0036: Many variants at once

## Status

Implemented, 2026-12-24. The project owner asked for work without questions, so the choices here are the agent's. They
are marked, and each can be changed.

## Requirement sources

- [SRS-CAT-001](../01-srs/backoffice/SRS-CAT-001-product-setup-readiness.md): a product is ready when its variants and prices
  are.

## Problem

A shirt in 3 colors and 5 sizes has 15 variants. Today a person fills in the same form 15 times, and again to change the
price. A color that is written differently from the [product template](../03-architecture-detail-design/services/podzone/product-templates.md)
is found only when the mockups are made.

## Design

A product gets the tab **Prices**:

- **Add colors and sizes**: choose colors and sizes, and one price and cost. The page shows which variants are new, makes a
  SKU for each and creates them. The colors of the templates of this product type are offered.
- **A table of all variants** with cost and price to type into, one value for all, and one button to save what changed.

| Choice | Why |
|---|---|
| Each variant is one call to the routes of metap | The rules of a variant stay in one place. One refusal does not undo the others |
| A pair of color and size that exists is left out, also when it is archived | It is unique in the product |
| The SKU is made from the title, the color and the size, without accents | People read it on labels. The start of it can be changed |
| A color that no template has is allowed, with a warning | The product may not be printed from a template |

## Contract

No change of the API.

## Acceptance

| # | Criterion | Test |
|---|---|---|
| 1 | Only new pairs are made, each with a SKU of its own, 200 at most in a product | tests of `web/` |
| 2 | Add 6 variants, change the price of all and of one, and put the product on sale | flow in Docker |
| 3 | Somebody who cannot change variants sees no fields to type into | `useCanAccessEntity`, and the server refuses. Not tried in a browser |
