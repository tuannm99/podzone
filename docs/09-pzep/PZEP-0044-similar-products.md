# PZEP-0044: Make similar products

## Status

Implemented, 2026-12-24. The project owner asked for work without questions, so the choices here are the agent's. They
are marked, and each can be changed.

## Requirement sources

- [Epics](../00-project-vision/05-epics-and-user-stories.md): get a store ready to sell quickly.
- [PZEP-0036](./PZEP-0036-many-variants-at-once.md): the variants of one product are made at once.

## Problem

A shop for print on demand sells the same shirt with many prints. Each one needed the same type, partner, colors, sizes
and prices typed in again, and its design started empty.

## Design

A product has the tab **Make similar**. A person writes titles, one in each line, and gets a product for each. The page uses
the normal routes of products, variants and designs, so the server checks everything and there is no new contract.

| Choice | Why |
|---|---|
| The new product has the type, description, currency, preferred partner, and the active variants with their cost and price | These are the same for the next print. An archived variant is not sold |
| SKUs are new, made from the title, color and size | A SKU names one variant in the store. One that is taken gets a number |
| New products are drafts | Nothing should be sold by accident |
| The design is copied as something to work on, and not its revision | What is printed must be looked at and approved for each product. The copy uses the same pictures |
| Up to 50 titles at once | Each takes a request for each variant |

A title that is in use is allowed, as the server allows it.

## Not done

One product takes several requests, so a failure can leave a product with only some variants. The title stays in the field,
and another try goes on with the same product as long as the page is open.

## Acceptance

| # | Criterion | Test |
|---|---|---|
| 1 | The variants, costs and prices are the same, and no SKU is taken | tests of `web/`, flow in Docker |
| 2 | A try after a failure adds what is missing, and makes no second product | tests of `web/`, flow in Docker |
| 3 | The new products are drafts and have a design to work on | flow in Docker |

## Links Back To Delivery

- [SRS baseline](../01-srs/podzone-srs.md)
- [Traceability matrix](../01-srs/traceability-matrix.md)
- [Status](../STATUS_CURRENT.md)
