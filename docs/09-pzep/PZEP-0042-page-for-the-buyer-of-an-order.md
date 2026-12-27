# PZEP-0042: A page for the buyer of an order

## Status

Implemented, 2026-12-24. The project owner asked for work without questions, so the choices here are the agent's. They
are marked, and each can be changed.

## Requirement sources

- [SRS](../01-srs/podzone-srs.md): buyers follow their orders.
- [PZEP-0040](./PZEP-0040-tracking-file-for-the-other-shop.md): tracking numbers go back to the other shop as a file. An
  order that somebody entered by hand has no other shop.

## Problem

A buyer who asks where the order is waits until a person has looked it up.

## Design

The page of an order has **Page for the buyer**. It makes a link, `https://<workspace>/order/<key>`, that a person sends to
the buyer. The page shows the store, the reference, the date, and each parcel with its products, its state and its tracking
number. The same place closes the link.

| Choice | Why |
|---|---|
| A link for one order, made when somebody asks for it | No page is open that nobody needs |
| The key has 160 random bits. It is no id of the order | Ids are in files for partners. Nobody can guess a key |
| No name, address, email or price on the page | People pass links on |
| The states are preparing, being made, on its way, delivered and cancelled. Problems with a partner show as preparing | They are for the shop to solve, and to tell in its own words |
| A tracking number shows when the parcel has left | Before that it leads nowhere |
| A link that was closed never works again. A new one has another key | The shop can take back a link that went to the wrong person |
| Who may work on orders may make and close the link | They talk to the buyer |
| podzone sends no mail to the buyer | The shop writes to its buyers in its own channel. Mails to them need the consent rules of the shop. Since [PZEP-0079](./PZEP-0079-mail-when-ordered.md) a store can send the link of an order that the buyer made in the shop |

### Contract

| Route | Answer |
|---|---|
| `POST /api/pod.orders/{id}/actions/share` with `open` | `shareKey`, or `null` when it was closed. Opening twice gives the same key |
| `GET /public/orders/{shareKey}`, without a login | `store`, `reference`, `orderedAt`, `parcels` (`status`, `carrier`, `trackingNumber`, `trackingUrl`, `sentAt`, `deliveredAt`, `lines` with `title`, `color`, `size`, `quantity`) |

An unknown key is a 404. The answer is never cached, and the page asks search engines to stay away.

Everybody who can read the order can read its `shareKey`. They see more in the order than the page has.

## Acceptance

| # | Criterion | Test |
|---|---|---|
| 1 | Only who works on orders makes a link, and an open one stays the same | `showcase` |
| 2 | The page has no name, address, price, partner, SKU or reason | `showcase`, flow in Docker |
| 3 | Each state shows, and a number only after the parcel left | `showcase` |
| 4 | A closed link, an id and a wrong key are a 404 | `showcase`, flow in Docker |
