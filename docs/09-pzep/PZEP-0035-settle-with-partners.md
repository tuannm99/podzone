# PZEP-0035: Settle with partners

## Status

Implemented, 2026-12-24. The project owner asked for work without questions, so the choices here are the agent's. They
are marked, and each can be changed.

## Requirement sources

- [SRS-SETTLEMENT-001](../01-srs/backoffice/SRS-SETTLEMENT-001-margin-and-settlement-visibility.md): settlement readiness,
  and currencies are never added together.
- [PZEP-0027](./PZEP-0027-fulfillment-operations.md): the four states of a settlement, one work at a time.

## Problem

A partner sends one invoice for many orders. Today a person opens each fulfillment, compares its costs and marks it. Nobody
sees what a partner gets in total, and a work that was invoiced twice is easy to miss.

## Goals

- See what is owed to a partner, for each currency.
- Compare an invoice with our costs in one step, and find what differs or was paid already.
- Mark many as paid, with the number of the payment.

## Design

The new page **Pay partners** shows one partner in four steps:

| Step | Work in it |
|---|---|
| To check | `pending`, shipped, or cancelled with a cost |
| Disputed | `disputed` |
| To pay | `reconciled` with a cost above 0 |
| Paid | `paid` with a cost above 0, to look something up |

A person downloads the open work as a file, or takes the file of the partner. It needs `reference` or
`tracking_number`, and `fulfillment_cost` and `shipping_cost`, with `currency` if there is one.

| Choice | Why |
|---|---|
| Equal costs are chosen when the invoice was read, others are not | A person looks at the difference and then agrees or disputes |
| To agree takes over the costs of the invoice | The margin then counts what was really paid |
| A row for work that is not open is shown on its own, with its state | This is how an invoice for the same work twice is found |
| `issueCost` is not part of what the partner gets | Often it is money for the buyer. The page of the work shows it |
| podzone moves no money | It only remembers what was paid and how |
| Many changes are many calls | As in [PZEP-0033](./PZEP-0033-hand-over-work-to-partners.md) |

## Contract

`settle` takes one more field, `from`: the state that the caller saw. If the work has another state now, it is refused with
409 `settlement_changed`. Without `from` it works as before. This stops an old page from paying twice or from undoing a
payment.

## Acceptance

| # | Criterion | Test |
|---|---|---|
| 1 | `settle` with an old `from` changes nothing | `internal/podzone/ordering` |
| 2 | An invoice is matched by reference or tracking number. Equal, different, unknown, repeated and wrong rows are told apart | tests of `web/` |
| 3 | Check, agree, dispute and pay, with sums for each currency | flow in Docker |
| 4 | Notes that were there are kept | flow in Docker |
