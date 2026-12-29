# PZEP-0085: The buyer gets a mail when money was paid back

## Status

Implemented, 2026-12-29.

## Requirement source

- The owner, 2026-12-29: a mail with the sum, the day and the link, without the number of the payment, with a switch of its own that is
  off. It waits 2 minutes, and clearing old orders sends none.

## Problem

A buyer hears that the order was cancelled and how much goes back, and then nothing. Only the page of the order says when it was
paid, so buyers write to the shop and ask.

## Decisions

It works as the other mails to buyers do, [PZEP-0079](./PZEP-0079-mail-when-ordered.md) to
[PZEP-0081](./PZEP-0081-mail-when-cancelled.md). Here is what is special to it.

| Question | Decision |
|---|---|
| Who turns it on | A person who may change the store, with the field `mailWhenPaidBack`. It is refused where the service has no mail server |
| When | 2 minutes after a person noted the payment. One that is taken back in that time gives no mail |
| Several payments of an order | A mail for each, with its own sum |
| Taken back after the mail | No mail says so. The team knows what was wrong and writes itself. A new payment gives a new mail |
| Many at once | One mail for each order. They count for `MAIL_PER_TENANT`, 1,000 in 24 hours |
| **Mark old orders** | No mails: the buyers were paid long ago. The page sends `quiet` for it |
| The text | The shop, the sum, the day, that the bank may need some days, and the link when the page is open |
| The number of the payment | Not in the mail. It is for the team, as on the page of the order |
| How it ended | `buyerMail` on the payment: `waiting`, `sent`, `no_address` or `failed`. The page of the order shows it |
| Sent twice | No. metap knows a mail by the payment |

## Contract

- `pod.stores`: `mailWhenPaidBack`, true or false.
- `pod.refunds`: `buyerMail`, written by the actions and the job only.
- `payBackMany`: `quiet`, true or false. With `true` no buyer gets a mail.
- Job `refund.mail`.

Migration 0026 adds the two columns. No role or dependency.

## Not in this

Sending this mail again by hand, and a mail when a payment is taken back.

## Acceptance

| # | Criterion | Test |
|---|---|---|
| 1 | Off until the store turns it on, and refused without a mail server | `internal/podzone/ordering`, `internal/podzone/guard` |
| 2 | The mail has the sum, the day and the link, and not the number | `internal/podzone/domain/orders`, `internal/podzone/ordering` |
| 3 | One that is taken back within 2 minutes gives no mail, and the next payment does | `internal/podzone/ordering`, e2e |
| 4 | `quiet` gives none | `internal/podzone/ordering`, `web/src/orders/refund.test.ts` |
| 5 | Without an address, turned off meanwhile and a mail server that is away end as they should | `internal/podzone/ordering` |
