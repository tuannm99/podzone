# PZEP-0061: Limits of a workspace

## Status

Implemented, 2026-12-24. It is step 5 of the review of workspaces from the same day. The owner asked for it. The choices are
the agent's, and each can be changed.

## Requirement sources

- [PZEP-0048](./PZEP-0048-architecture-for-high-load.md): many workspaces share the pods and one Postgres.
- [PZEP-0056](./PZEP-0056-heavy-pictures-and-a-smooth-editor.md): 20 GB for pictures, the same for all.

## Problem

One workspace could take podzone from the others. The only limits were for an address and for connections to Postgres. A
script with 300 requests a second from many addresses made the pages of another workspace five times slower. And nobody
could give one customer more than the others without a new release.

## Limits

| Name | For everybody | Counts |
|---|---|---|
| `requestsPerSecond` | 50 for each process, and up to 250 at once after a pause | Requests with a login or an API key |
| `stores` | 50 | Stores, whatever their status |
| `productsPerStore` | 5,000 | Products of one store, whatever their status. Each has at most 200 variants |
| `pictureGB` | 20 | Uploads of all stores. Copies and images do not count |

Over a limit the answer is 429 `too_many_requests` with `Retry-After`, or 409 `rule_refused` with a text that says how many.
What is there already stays, also when a limit goes down.

**Buyers are not counted.** They have no login, and a shop with a sale must not close because many people come. Each address
still has its own limit.

An operator gives one workspace other numbers. 0 is no limit, and nothing after `=` is the number of everybody again:

```bash
kubectl exec deploy/tenant-manager -- tenant-manager limit-tenant <id> stores=100 requestsPerSecond=200
```

All processes know it after 30 seconds, without a restart.

## Where it is

| Part | What |
|---|---|
| `tenant-manager` | Has the numbers of a workspace in `tm.tenants.limits`, and the command. podzone can read them and not change them |
| metap | Reads them with the list of tenants, so a request costs no query more. Counts requests. Off without `TENANT_REQUESTS_PER_SECOND` |
| podzone | `limits` has the names and the numbers of everybody. `guard` counts stores and products, and `media` pictures |

Stores, products and uploads are counted under a lock. Ten requests at once cannot all take the last place.

## Measured

One process of podzone with 1 CPU. A loud workspace sends 300 requests a second for a list of orders. Another one opens the
same list from time to time:

| Limit of the loud one | It gets | The other one waits, median | 95 of 100 below |
|---|---|---|---|
| (nobody loud) | | 9 ms | 11 ms |
| none | 189 a second | 43 ms | 55 ms |
| 100 | 102 a second | 9 ms | 23 ms |
| 50 | 50 a second | 9 ms | 15 ms |

A new product takes 6 ms in a store that has 5,000, and 3 ms without a limit.

**It does not stop an attack.** 64 callers that send again at once after each refusal, 3,000 times a second, still slow the
others down to 50 ms: a refusal is cheap, but not free. That has to stop before podzone, at the ingress.

## Not chosen

| Idea | Why not |
|---|---|
| Count requests over all pods, in Valkey | A call for each request, and everything waits when Valkey is away. So more pods allow more |
| A limit for jobs | Workspaces already take turns in the queue, and a store may have 200 images that wait |
| Plans, such as free and paid | Nobody sells podzone yet. A plan can write the same numbers later |
| A page for operators | The command is enough for now |

## Risks

- `tenant-manager` has to migrate first, as `setup.yml` does. Otherwise podzone writes a warning and uses the numbers of
  everybody.
- **A wrong name is no error.** `tenant-manager` does not know the names of podzone.
- Orders and the size of a database have no limit. A shop must not stop selling because it sold a lot.

## Acceptance criteria

| # | Criterion | Test |
|---|---|---|
| 1 | A workspace over its requests is refused, and another one is not | `web` in metap |
| 2 | Nobody uses up the requests of another workspace with a header | `web` in metap |
| 3 | Ten new stores at once stop at the limit, and so do products and uploads | `guard`, `media` |
| 4 | A number of its own counts before that of everybody, and 0 is no limit | `tenancy` in metap, `guard`, `media`, `tenant-manager` |
| 5 | Without the column `limits` podzone still works | `tenancy` in metap |
| 6 | Everything else works as before | 153 checks of `make dev-check` |
