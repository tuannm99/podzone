# PZEP-0077: The buyer gets an SMS when the order is on its way

## Status

Implemented, 2026-12-27.

## Requirement sources

- The owner, 2026-12-27: one message only, when the order is with the carrier, with its tracking number. Off until a store turns it on.
- [PZEP-0076](./PZEP-0076-watching-everything-on-rke2.md), step 6: metap can send SMS, and podzone sends none.

## Problem

A buyer learns that an order was sent only by opening its page. Most orders of a team have no such page open at all.

## Decisions

| Question | Decision |
|---|---|
| Which message | One, for each fulfillment that is on its way with a tracking number. Not for paid, delivered or late |
| Who turns it on | A person who may change the store, with the field `smsWhenShipped`. It is off, and stays off where the service has no SMS settings: turning it on is refused there |
| When | 2 minutes after both are known: the work is shipped, and it has a tracking number. A number that was typed wrong can be corrected in that time |
| Work that was sent before | Gets none when the store turns it on, also when somebody edits it later. Nor does work that is recorded as delivered at once |
| To which number | The phone of the buyer. `0901 234 567` gets the code of the country of the order, for Vietnam, the United States, Canada, the United Kingdom and Australia. Elsewhere it needs the `+`. A number that cannot be read gets nothing |
| The text | In Vietnamese for Vietnam, otherwise in English. Without accents and at most 160 characters, as one with accents costs up to three times as much |
| Abuse | A person who opens a workspace could send any text to anybody. So the text is ours. The names of the shop and the carrier and the tracking number have letters, digits and dashes only, and are cut: no link fits in. The [limits](../03-architecture-detail-design/10-deployment.md#sms-of-the-products) of metap come on top |
| Sent twice | No. The work remembers it in `buyerSms`, and metap by a key, should the job stop in between |
| What the team sees | `buyerSms` on the work: `waiting`, `sent`, `no_number` or `failed` |
| What the buyer is told | The page with the address says that the phone number may get the tracking number by SMS. For orders that a team enters, the team has to have asked |

It needs `golang.org/x/text`, which was there already for other packages, to take accents away.

## Not in this

Hours of the night, an answer such as STOP, other messages, other languages, mail to the buyer.

## Verification

```bash
go test ./internal/podzone/domain/orders/ ./internal/podzone/ordering/ -run 'SMS|Reach'
```
