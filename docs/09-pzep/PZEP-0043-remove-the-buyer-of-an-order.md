# PZEP-0043: Remove the buyer of an order

## Status

Implemented, 2026-12-24. The project owner asked for work without questions, so the choices here are the agent's. They
are marked, and each can be changed.

## Requirement sources

- [SRS](../01-srs/podzone-srs.md): orders have the name, the contact and the address of a buyer.
- Privacy laws in many countries let a buyer ask a shop to delete them. This text is no legal advice.

## Problem

A shop had no way to do that. Nothing deletes an order, and a deleted record of metap keeps its data. Two more places
kept copies:

- `meta_outbox_events` had a full copy of every record at every change, for a message broker that podzone does not have.
  Nothing read it or cleaned it.
- The history of orders and fulfillments had the name of the buyer. Nobody can change a history.

## Design

An order that is done has **Remove the buyer** next to the address.

| Choice | Why |
|---|---|
| Fields are emptied, or get `-` where they may not be empty. No record is deleted | metap keeps the data of a deleted record, and the books need the order |
| Name, email, phone, address and the text of the notes go. The page for the buyer closes | People write phone numbers and addresses into notes |
| Products, amounts, country, reference and tracking numbers stay | The shop needs them for its books and for the partner |
| Only when each part is delivered or cancelled, and no issue is open | Until then somebody may have to reach the buyer |
| Who may work on orders may do it, after a question | They talk to the buyer. The history says who did it |
| One order at a time | A buyer asks about their orders, and the search finds them by name |
| The history does not take the name of a buyer or the key of their page any more | It can never be corrected |
| The outbox is cleaned after 7 days, by metap (`OUTBOX_KEEP_DAYS`, `OUTBOX_EVENTS_UNUSED`) | Every product on metap has the same need |

### Contract

| Route | Answer |
|---|---|
| `POST /api/pod.orders/{id}/actions/forgetBuyer` | `id`, `status`. Again changes nothing. 409 `rule_refused` while the order is not done |

The roles `store_manager` and `operator` get `update` on notes for this. A plain change of a note is refused as before.

## What stays

- The history from before this change has the names. It is a chain that cannot be changed.
- Outbox rows go after up to 7 days, and [copies of the databases](../03-architecture-detail-design/10-deployment.md#copies-of-the-databases)
  after 14, or 44 where they also go outside of the cluster. After a restore of an older copy, remove the buyer again.
- Texts about an issue, a shipment or a settlement, and pictures with a name on them.
- Files that a person gave to a partner.

## Acceptance

| # | Criterion | Test |
|---|---|---|
| 1 | Refused while something is on its way or an issue is open, and for a designer or viewer | `ordering` |
| 2 | Name, contact, address, notes and the link are gone, and the rest stays | `ordering`, flow in Docker |
| 3 | The history has no name and no key | `ordering` |
| 4 | A week later no table of the workspace has the name, the address or the email | dump of the database in Docker |
