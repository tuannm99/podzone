# PZEP-0040: Give tracking numbers back to the other shop

## Status

Implemented, 2026-12-24. The project owner asked for work without questions, so the choices here are the agent's. They
are marked, and each can be changed.

## Requirement sources

- [PZEP-0034](./PZEP-0034-import-orders-from-a-file.md): orders of another shop come in as a file.
- [PZEP-0033](./PZEP-0033-hand-over-work-to-partners.md): tracking numbers of partners come in as a file.
- Connections to other platforms come later, as the owner said.

## Problem

The buyer ordered in the other shop and waits for a message from it. The tracking number is only here, so a person copies
each one by hand.

## Design

The list of fulfillments has **Tracking file**. The page shows what was sent in the last 1, 7, 30 or 90 days, and downloads it as
a CSV file with one row for each line:

`reference`, `sku`, `quantity`, `carrier`, `tracking_number`, `tracking_url`, `shipped_at`

| Choice | Why |
|---|---|
| Only orders with a `reference` are in it. The page says how many were left out | The other shop knows no other number |
| One row for each line, with its quantity | An order can go in several parcels, and the other shop must know what is in each |
| Nothing remembers what was downloaded | The other shop can refuse a number it has. A mark here would hide parcels when a download was lost |
| No name and no address | The other shop has them, and a file should hold no more than it needs |

The page uses the normal routes, so there is no new contract. Who can read fulfillments can download the file.

## Not in here

The file is not in the format of one platform. An app that imports into Shopify asks which column is which.

## Acceptance

| # | Criterion | Test |
|---|---|---|
| 1 | An order in two parcels has a row for each, with the right number | tests of `web/`, flow in Docker |
| 2 | Work that was not sent, or whose order has no reference, is not in the file | flow in Docker |
