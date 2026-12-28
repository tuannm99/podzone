# PZEP-0080: The buyer gets a mail when the order is on its way

## Status

Implemented, 2026-12-28.

## Requirement source

- The owner, 2026-12-28: a mail with the tracking number when the work is with the carrier, with a switch of its own that is off.

## Problem

Only an [SMS](./PZEP-0077-sms-when-shipped.md) tells a buyer that the order was sent. It costs money, and needs a mobile number in a country that
the service sends to. Whoever orders in a shop always gives an email.

## Decisions

It works as the SMS does, so only what is special to it is here.

| Question | Decision |
|---|---|
| Who turns it on | A person who may change the store, with the field `mailWhenShipped`. It is refused where the service has no mail server. A store can have the SMS, the mail, both or none |
| When, and for which work | As the SMS: one for each fulfillment, 2 minutes after it is shipped and has a tracking number. Work that was sent before gets none |
| Which orders | All with an email, also those that a team entered. For these the team has to have asked the buyer |
| The text | The shop, the carrier, the tracking number, the link to the order when its page is open, and how many parcels the order has when there are more. In Vietnamese for Vietnam, otherwise in English |
| The link | At the address of the workspace where the person worked who sent it. The link to the carrier is not in the mail, as people type it by hand |
| Abuse | As in [PZEP-0079](./PZEP-0079-mail-when-ordered.md): our text, names without anything that makes a link, and the limits of metap |
| How it ended | `buyerMail` on the fulfillment: `waiting`, `sent`, `no_address` or `failed` |
| Next to the SMS | A job of its own, `fulfillment.mail`. When one of them fails, the other one is not sent again |

## Not in this

Sending this mail again by hand, mails when an order is delivered, late or cancelled.

## Verification

```bash
go test ./internal/podzone/domain/orders/ ./internal/podzone/ordering/ ./internal/podzone/guard/ -run 'Mail|Way|Messages'
```
