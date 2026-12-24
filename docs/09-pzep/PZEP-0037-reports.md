# PZEP-0037: Reports, and a date to ship by

## Status

Implemented, 2026-12-24. The project owner asked for work without questions, so the choices here are the agent's. They
are marked, and each can be changed.

## Requirement sources

- [Epics 6, 7 and 8](../00-project-vision/05-epics-and-user-stories.md): which partner causes repeated delays, and the margin of
  a store.

## Problem

The first page shows 30 days. Nobody can see whether a store grows, or which partner is late again and again. The date to
ship by is nearly always empty, so even the list of late work stays empty.

## Design

**A date to ship by.** When a partner gets work, `shipBy` becomes that day plus the `slaDays` of the partner. A person can
change it. A date that a person set stays when the work goes to another partner.

**Two numbers for each work**: `daysToShip` and `daysLate`. They are set once, when the work leaves.

**The page Reports** for the last 3, 6 or 12 months, for one store or all:

- income, margin and orders of each month, as a chart, a table and a file;
- each partner: how much work, days until it was sent, days promised, how often late, how often with an issue;
- the 10 variants that were ordered most.

| Choice | Why |
|---|---|
| The browser asks the grouped numbers of metap | The rights and the stores of the reader apply there already |
| One currency at a time | Nothing here knows an exchange rate |
| The days count from the order | This is what the buyer waits for |
| No date for a partner that promises 0 days | 0 is what many leave in the field |
| Cancelled orders count among the most ordered | A line does not know that its order was cancelled. The page says so |

## Contract

`pod.fulfillments` has `daysToShip` and `daysLate`, see the
[service design](../03-architecture-detail-design/services/podzone/README.md#podfulfillments). Migration `0009_shipping_time` adds
the columns and fills them for work that has a shipment date. Dates to ship by are not added to old work.

## Acceptance

| # | Criterion | Test |
|---|---|---|
| 1 | Work gets a date from its partner, and none when the partner promises nothing | `TestTiming`, tests of `ordering` |
| 2 | Work that leaves late has the days, also a minute late. Work in time has none | `TestTiming`, tests of `ordering` |
| 3 | A month without orders is shown, and currencies stay apart | tests of `web/` |
| 4 | Reports for 24 orders in six months, the file, an empty store and a phone | flow in Docker |
