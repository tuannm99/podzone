# PZEP-0045: Expected margins of a product

## Status

Implemented, 2026-12-24. The project owner asked for work without questions, so the choices here are the agent's. They
are marked, and each can be changed.

## Requirement sources

- [Epics](../00-project-vision/05-epics-and-user-stories.md), epic 7: see the estimated margin of a product, to choose what
  to sell.
- [SRS-SETTLEMENT-001](../01-srs/backoffice/SRS-SETTLEMENT-001-margin-and-settlement-visibility.md)

## Problem

The margin was only there for an order. Somebody who sets a price saw a base cost, but not what the partners take for the
work and the shipping, and learned from the first order that a small size makes a loss.

## Design

The action `margins` of a product takes a country and answers for each active variant: the best partner, its two costs and
the margin. The tab **Prices** shows them under the prices. The numbers come from the routing of orders, so an order of one
piece gets the same partner and the same margin.

| Choice | Why |
|---|---|
| One piece that is sent alone | It is the worst case, as shipping counts once in an order |
| What the buyer pays for shipping is left out, and the page says so | It is set for each order, and a product does not know it |
| A loss is shown with its partner. An order would wait for a person instead | The number is what tells how much the price is short |
| An unknown cost gives an unknown margin, also for a currency other than that of the partners | As for an order: nothing is converted, and unknown is not free |
| Only saved prices count | The server counts, and there is one set of rules |
| Who may read products and partners may see it | They can read all these numbers already |

## Acceptance

| # | Criterion | Test |
|---|---|---|
| 1 | The best partner, the costs and the margin of each active variant, also of a draft and with a loss | `TestMargins` |
| 2 | The code of the reason when nobody can make it, and an unknown margin without a price | `TestMargins` |
| 3 | A saved price changes the numbers at once, and another country asks again | flow in Docker |

## Links Back To Delivery

- [SRS baseline](../01-srs/podzone-srs.md)
- [Traceability matrix](../01-srs/traceability-matrix.md)
- [Status](../STATUS_CURRENT.md)
