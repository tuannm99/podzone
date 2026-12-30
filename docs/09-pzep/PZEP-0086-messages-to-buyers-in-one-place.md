# PZEP-0086: The messages to buyers in one place

## Status

Implemented, 2026-12-30.

## Requirement source

- The owner, 2026-12-30: a card of its own on the page of a store, where each message is turned on and off, says when it goes out and
  what is in it, and says why when the server cannot send it.

## Problem

A store can send four mails and an SMS ([PZEP-0077](./PZEP-0077-sms-when-shipped.md), [0079](./PZEP-0079-mail-when-ordered.md),
[0080](./PZEP-0080-mail-when-shipped.md), [0081](./PZEP-0081-mail-when-cancelled.md), [0085](./PZEP-0085-mail-when-paid-back.md)). The switches
were between other properties, and to change one a person had to edit the whole store. Nothing said what a buyer gets.

## Decisions

| Question | Decision |
|---|---|
| Where | A card on the page of the store, below the shipping prices. The five fields are no longer in the form and the properties |
| A change | Is saved at once, with the version of the store that was read. Who may not change the store sees the card and cannot change it |
| The server cannot send | It refuses the field, as before. The page then says so next to the switch, in the language of the reader |
| A new store | Has none turned on, as before. The card is there once the store is made |

Only `web/` changes: no new field, route or migration.

## Not in this

Seeing a message before it goes out, sending one to oneself, and own texts of a store.

## Acceptance

| # | Criterion | Test |
|---|---|---|
| 1 | Two changes right after each other are both kept | e2e |
| 2 | Only a refusal of the field says that the server cannot send | `web/src/shop/messages.test.ts` |
