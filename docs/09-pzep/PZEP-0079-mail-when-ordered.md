# PZEP-0079: The buyer gets a mail with the link to the order

## Status

Implemented, 2026-12-27. The owner asked for the next work of podzone without naming it, so the choices here are the agent's, and
each can be changed.

## Requirement sources

- [SRS](../01-srs/podzone-srs.md): buyers follow their orders.
- [PZEP-0053](./PZEP-0053-checkout.md), which left mails to buyers for later.

## Problem

A buyer who paid in a shop sees the page of the order once. Who closes it has no way back, and no proof of having ordered. The shop
does not know either that the buyer lost the link.

[PZEP-0042](./PZEP-0042-page-for-the-buyer-of-an-order.md) decided that podzone sends no mail to buyers. Then only a team entered orders,
and talked to the buyer in its own channel. An order of the shop has no such channel.

## Decisions

| Question | Decision |
|---|---|
| Which mail | One, after the order of a paid checkout was made. It has the name of the shop, the total and the link. No advertising, so it needs no consent |
| Which orders | Those that buyers made in the shop. A team that enters an order still sends the link itself |
| Who turns it on | A person who may change the store, with the field `mailWhenOrdered`. It is off, as the [SMS](./PZEP-0077-sms-when-shipped.md) is, so no store writes to people without knowing. Turning it on is refused where the service has no mail server |
| When | As soon as the order is made. A checkout from before the switch was turned on gets none, and none goes out after it was turned off |
| The link | At the address where the buyer ordered, kept with the checkout as `origin`. The service has looked that address up, so nobody can put another one there. No mail goes out when the team closed the page before |
| The text | In Vietnamese for an order to Vietnam, otherwise in English. Plain text |
| Abuse | Whoever fills in a checkout chooses the address, and whoever opens a workspace the name of the shop. So the text is ours, the name has letters, digits and dashes only and is cut, and the names of products are not in it. metap limits the mails to 10 for an address in an hour, 1,000 for a workspace and 10,000 for a service in a day |
| Sent twice | No. The order remembers it in `buyerMail`, and metap by a key, should the job stop in between |
| What the team sees | `buyerMail` on the order: `waiting`, `sent`, `no_address` or `failed` |
| Sent again | A person who may work on orders sends it once more with the action `mailAgain`, such as after correcting the address. Only for an order that had one. The link is at the address where that person works |
| What the buyer is told | The page with the address says that the link may go to the email |
| Speed of orders | The mail is a job of its own, `order.mail`, in `podzone-worker`. A slow mail server holds up no order. A store that has it off costs nothing more |

metap has the sending with its limits in `pkg/messaging/outmail`, for every product.

## Risks

- A mail server that does not answer holds a slot of `podzone-worker` for 10 seconds for each try. Images wait then.
- Shops sell with a mock payment for now. So anybody can make a shop send such a mail to any address, up to the limits. That ends with a
  real payment provider.
- A store with more than 1,000 orders in a day needs a higher `MAIL_PER_TENANT`. The alert `MailLimit` says so.

## Not in this

A mail when the order is sent, which is [PZEP-0080](./PZEP-0080-mail-when-shipped.md), or cancelled, which is [PZEP-0081](./PZEP-0081-mail-when-cancelled.md), or late, a mail for orders of the team, a design in HTML, a sender for
each store, other languages.

## Verification

```bash
go test ./internal/podzone/domain/orders/ ./internal/podzone/ordering/ ./internal/podzone/guard/ ./internal/podzone/checkoutapi/ -run 'Mail|SMS'
```
