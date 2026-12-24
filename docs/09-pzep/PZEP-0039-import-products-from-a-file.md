# PZEP-0039: Import products from a file

## Status

Implemented, 2026-12-24. The project owner asked for work without questions, so the choices here are the agent's. They
are marked, and each can be changed.

## Requirement sources

- [Epics](../00-project-vision/05-epics-and-user-stories.md): get a store ready to sell quickly.
- [PZEP-0034](./PZEP-0034-import-orders-from-a-file.md): orders come from a file, and each names SKUs that must be here.

## Problem

A shop that moves here has its products elsewhere. Orders can be imported, but only for SKUs that exist, so each product has
to be typed in first.

## Design

The list of products has **Import products**. The page reads a CSV file in the browser, shows what is wrong with each
product, and adds the good ones when the person confirms. It uses the normal routes of products and variants, so the
server checks everything again and there is no new contract.

| Choice | Why |
|---|---|
| A product here is found by the SKUs of the file, and by its title if no SKU is known | A title can change, a SKU rarely does |
| A product that exists only gets the variants it misses. No price, text or state of a variant changes | An old file must not undo work that was done here |
| The person chooses the currency. A product here with another one is refused | The files do not name a currency, and an amount in the wrong one is a wrong price |
| New products are drafts, unless **Put them on sale at once** is chosen | Nothing should be sold by accident |
| A variant without a SKU gets one from the title, color and size | As in [PZEP-0036](./PZEP-0036-many-variants-at-once.md) |
| An option that is neither color nor size is an error when it has several values | A variant here has no other option, and two of them would look the same |
| Pictures are not taken over | A picture of a product is made from a design here |

Up to 300 products in one file. An export of Shopify works as it is.

## Not done

One product takes several requests, so a failure can leave a product with only some variants. The page shows the reason, and
another try adds the rest.

## Acceptance

| # | Criterion | Test |
|---|---|---|
| 1 | A plain file and an export of Shopify are read, with rows of pictures and any order of options | tests of `web/` |
| 2 | What is wrong is said for each product, and it is not added | tests of `web/`, flow in Docker |
| 3 | The same file again adds nothing, and a product that exists keeps its prices | flow in Docker |
| 4 | A product with a variant without a price stays a draft, and the page says why | flow in Docker |
