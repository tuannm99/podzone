# PZEP-0084: Note many payments to buyers at once

## Status

Implemented, 2026-12-29.

## Requirement source

- The owner, 2026-12-29, approved this after the rehearsal of an update: choose several orders and mark them once, see and download the
  whole list, and clear the old orders of a store from the page. The details here are the agent's.

## Problem

After the update of [PZEP-0082](./PZEP-0082-pay-buyers-back.md) each order from before with a refund is owed. A store with years of
orders gets thousands of them. The page shows the 100 oldest and marks one at a time, so the new ones are out of sight, and only
a person with the database can clear the old ones.

## Decisions

| Question | Decision |
|---|---|
| Several at once | An action of the server takes up to 100 orders. One request for each order would use up the limit of the workspace |
| One of them is refused | The others are noted. Each order is a transaction of its own, and the answer says why one was refused |
| The amount | Sent for each order as the caller saw it, as in `payBack`. So a sum that changed meanwhile is refused and not noted |
| One day and one number | For all of them, as one transfer to several buyers or one file at the bank has one |
| The whole list | 100 more at a time, the oldest or the newest first. The file always has all of them |
| Old orders | A person picks a day, sees how many orders from before it are owed and how much, and confirms. The page then sends them, 100 at a time. It uses the same action, so the history has each one, and each can be taken back |
| Who | Who may note one payment may note many: store managers and operators, in their stores |
| Closed in the middle | What was sent is noted. The rest is still owed, and a second try goes on with it |

No job in the queue: this is needed once after an update. On a dev computer 3,001 orders took 26 seconds with the page open, and the file
with them less than one.

## Contract

`payBackMany` on `pod.orders`, for the entity: `orders` (1 to 100, each `id` and `amount`), `paidOn`, `reference`. It answers `orders`, in the
same order, each with `id` and `error`. `error` is empty for one that was noted, and else says why not. 422 `orders` for none or more than 100.

No new record, column, migration, role or dependency.

## Not in this

Taking many payments back at once, and a file from the bank that says who was paid.

## Acceptance

| # | Criterion | Test |
|---|---|---|
| 1 | Some are refused, and the others are paid | `internal/podzone/ordering` |
| 2 | An order twice in one request is paid once | `internal/podzone/ordering` |
| 3 | Orders of a store where the caller has no role are not changed | `internal/podzone/ordering` |
| 4 | Many are sent in parts, and what was refused is collected | `web/src/orders/refund.test.ts` |
| 5 | A person marks several, and clears those from before a day | e2e |
