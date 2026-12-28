# PZEP-0081: The buyer gets a mail when the order is cancelled

## Status

Implemented, 2026-12-28.

## Requirement source

- The owner, 2026-12-28: a mail that says whether all or a part is cancelled and how much goes back, without the reason, with a switch of its own that is off.

## Problem

A buyer who paid hears nothing when the team cancels the order. Only the page of the order says so, and nobody looks there without a cause.

## Decisions

It works as the other two mails to buyers do, [PZEP-0079](./PZEP-0079-mail-when-ordered.md) and [PZEP-0080](./PZEP-0080-mail-when-shipped.md). Here is what is special to it.

| Question | Decision |
|---|---|
| Who turns it on | A person who may change the store, with the field `mailWhenCancelled`. It is refused where the service has no mail server |
| Which orders | All with an email, also those that a team entered |
| When | 2 minutes after a cancellation, so that parts that are cancelled one after the other come in one mail. Cancelling is final, so the time is not for taking it back |
| Cancelled in several steps | What is cancelled after a mail went out gives another mail, which says how it is now |
| The text | The shop, whether all or a part is cancelled, what the order still [owes](./PZEP-0082-pay-buyers-back.md), and the link when the page is open. No sum when nothing goes back |
| The reason | Not in the mail. `cancelReason` is for the team |
| Paying back | The mail only says the sum. Payments are a mock, and nothing here moves money |
| How it ended | `cancelMail` on the order: `waiting`, `sent`, `no_address` or `failed` |
| Sent twice | No. metap knows a mail by the order and the number of its fulfillments that are cancelled. When another one is cancelled while a mail goes out, the job runs again and sends a new one |

## Not in this

Paying back, sending this mail again by hand, a mail when a buyer has to wait longer.

## Verification

```bash
go test ./internal/podzone/domain/orders/ ./internal/podzone/ordering/ ./internal/podzone/guard/ -run 'Mail|Cancelled|Messages'
make e2e     # with `make dev`
```
