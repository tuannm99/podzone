# PZEP-0073: Orders that wait are made together

## Status

Implemented, 2026-12-25.

## Requirement sources

- The owner, 2026-12-25: go on with the core, not with connections to other platforms.
- [PZEP-0053](./PZEP-0053-checkout.md): 500 orders a second, none lost and none twice. [PZEP-0054](./PZEP-0054-worker-for-orders.md)
  showed that the CPU of Postgres is the limit.

## Problem

The worker made one order at a time. Each needed its own turn at the queue, its own reads of the same partners and designs, and
two transactions. During a load it fell behind: about 1,600 paid checkouts waited when the load ended, and the last buyer got the
order 22 seconds later.

## Decisions

| Question | Decision |
|---|---|
| Who goes together | Up to 20 paid checkouts of one workspace that wait at that moment. With nothing to wait for, an order is made alone as before, so nobody waits for a group to fill |
| One of them is wrong | Nothing of the group is written, and each runs alone. Only the wrong one is tried again, and gets `stuck` in the end |
| All or none | One transaction has the orders and their checkouts. A checkout that another worker has changed meanwhile keeps the whole group back, as it did for one |
| Workspaces | They take turns as before. A turn is up to 20 orders now and not one |
| Where it is | In metap, for any job: `queue.Handler.RunMany`, and `action.Changer`, which creates and changes records in one trip, with one statement for the records of an entity |

## Measured

The same load of 15 seconds on the same computer with 4 cores, on which the load runs too, one version right after the other:

| | One by one | Together |
|---|---|---|
| CPU of Postgres for an order | 15.9 ms | 7.6 ms |
| CPU of all programs for an order | 30.5 ms | 15.9 ms |
| Paid checkouts that wait when the load ends | 1,624 | 3 |
| Checkouts a second | 161 | 197 |
| Orders lost, or made twice | 0 | 0 |

500 a second still needs more than this computer: at these costs about 4 cores for Postgres and 4 for the rest, without the
program that makes the load. It is not shown.

## Verification

```bash
go test ./internal/podzone/checkoutapi/      # TestManyOrdersAreMadeTogether
make load LOAD="-only checkout -seconds 15"
```
