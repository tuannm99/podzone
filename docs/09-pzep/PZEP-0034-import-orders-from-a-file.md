# PZEP-0034: Import orders from a file

## Status

Implemented, 2026-12-24. The project owner asked for work without questions, so the choices here are the agent's. They
are marked, and each can be changed.

## Requirement sources

- Connections to marketplaces come later, as the owner said. Until then the orders of other shops have to come in some
  other way.
- [SRS-ORDER-001](../01-srs/backoffice/SRS-ORDER-001-order-operations.md): the rules of an order, and that a repeated
  request creates one order.

## Problem

A store sells somewhere else and gets its orders there. Each shop can export them as a CSV file. Today a person types
every order into the form.

## Goals

- Read a CSV file, show what would be ordered and what is wrong, and place the good ones.
- The same file twice makes no order twice.

## The file

One row for each line of an order. Rows with the same reference are one order.

| Column | Also read as | Rule |
|---|---|---|
| `reference` | `order_id`, `order_number` | Required, up to 90 characters |
| `name` | `ship_name`, `customer_name` | Required |
| `email`, `phone` | `ship_phone` | |
| `address1`, `address2` | `ship_address1`, `street` | The first is required |
| `city`, `region`, `postal_code` | `state`, `province`, `zip` and with `ship_` | The city is required |
| `country` | `ship_country` | A code of two letters, or the name in English or Vietnamese |
| `sku`, `quantity` | | Required. The SKU of an active variant of an active product |
| `shipping`, `discount`, `tax` | `taxes`, `discount_amount` | Empty is 0. The first row of an order that has one counts |
| `total`, `currency` | | Only compared |

A file with a column `Lineitem sku` is read as an export of Shopify: `Name` is the reference, and the buyer is in the
columns that start with `Shipping`. The names of these columns are from its documentation. No real export was tried yet.

| Choice | Why |
|---|---|
| The browser reads the file and calls `place` for each order | `place` has all rules. A second way in would need them again |
| The `requestId` is `csv:` and the reference | `place` then returns the first order when the file comes twice. The order page shows the reference |
| The price is the one of the variant here, not the one in the file | The margin and the discount are counted from it. The page warns when the total differs from the file |
| An order with anything wrong is not placed, the others are | A half order is worse than none |
| Orders that the other shop cancelled, paid back or sent already are not placed, also when it did so for a part only | The file does not say which pieces are left |
| A work sheet for a partner is refused | It has the same columns, and would order everything again |
| At most 500 orders in a file | The page has to stay open while it works |

## Contract

No change of the API.

## Acceptance

| # | Criterion | Test |
|---|---|---|
| 1 | Rows of one order come together, also when only the first has the address | tests of `web/` |
| 2 | Amounts like `1,234.50`, `12,5` and `$5.00`, and countries by name | tests of `web/` |
| 3 | Unknown SKU, missing address, bad number and unknown country are named with the row | tests of `web/` |
| 4 | Import a file, then again: no order is made twice | flow in Docker |
| 5 | Somebody who may not place orders does not see the page | `useCanAccessEntity`, and `place` refuses |
