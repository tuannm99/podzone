# PZEP-0049: A storefront of its own

## Status

Implemented, 2026-12-24. It is step 4 of [PZEP-0048](./PZEP-0048-architecture-for-high-load.md), whose owner approved the
direction and asked for work without questions. The choices marked below are the agent's, and each can be changed.

## Requirement sources

- [PZEP-0048](./PZEP-0048-architecture-for-high-load.md): 20,000 reads of shops a second, most of them from a cache.
- [PZEP-0041](./PZEP-0041-public-page-of-a-store.md): the public page of a store and its contract.

## Problem

podzone answers 581 pages of shops a second on the development machine, with 25 statements each. A shop with a popular post
would take the database from the team that packs its orders. A CDN could not help: each answer had new signed links to the
same photos.

## Design

```mermaid
flowchart LR
    B["Buyer"] --> CDN["CDN, optional"] --> E["edge"] --> S["storefront"]
    S --> V[("Valkey")]
    S -->|"no page, or an old one"| P["podzone"] --> D[("database, S3")]
```

`storefront` is a program with no database, no secret and no metap besides `pkg/kit`. It answers the routes of
PZEP-0041 at the same addresses. All other public routes stay with podzone.

| Age of a page | A buyer gets |
|---|---|
| up to 10 seconds | that page. podzone hears nothing |
| up to 1 minute | that page at once, while one request brings the new one |
| older | the new page. When podzone fails: the old one, up to a day |

| Choice (agent) | Why |
|---|---|
| Pages get old by time, and no event empties them | It needs nothing new in podzone. A change of a price shows within a minute, or three behind a CDN. The publisher of step 5 can shorten this |
| Each process has its own memory, and Valkey is shared | Most answers need no network. Valkey helps a new copy, and saves podzone the same question from each |
| Valkey may be away or empty | Each copy then asks podzone itself |
| "There is no such shop" takes the place of the page at once, a failure does not | A shop that somebody closed must go. One whose database is away must not |
| A search stays out of Valkey | Guests make up words, and those would push out the pages |
| podzone hears the address of the caller | Its rate limit still holds for what is not in the cache. When it refuses one caller, others ask themselves |
| podzone hears no cookie, no login and no `X-Tenant-ID` | Everybody gets the same answer, so nothing of one buyer may change it |

### Photos

Photos of approved designs are at `/public/photos/{store}/{hash}.jpg` and `…-small.jpg`, at the address of the workspace. The
name is the hash of the design, the color and the view, so a new design has new names, and everybody may keep a file for
ever. Print files and pictures of a store still have signed links that end.

A photo stays open to whoever has its name, also after its product went off sale, until its file is deleted. Before, a link
ended after an hour. Nobody can guess a name, and the photo was public already.

### Contract

| Route | Change |
|---|---|
| `GET /public/shops/{shopAddress}`, `…/products/{id}` | `url` and `smallUrl` of a photo are paths at the same address, and never end. `ETag`, and `Cache-Control` for a CDN: a minute, and up to a day when we do not answer. 503 `unavailable` when nobody has the page |
| `GET /public/photos/{store}/{name}` | New: `image/jpeg`, or 404 |

podzone answers 503 in place of 404 for these when it cannot read the list of workspaces.

The storefront has `/health`, `/ready`, and `/metrics` with `storefront_answers_total` by where an answer came from.

## Measured

The Docker dev with 32 callers and 16 shops. Each program had one CPU at most.

| | podzone | storefront |
|---|---|---|
| Pages a second | 581 | 36,956, and 38,750 in a run of 25 seconds |
| p99 | 109 ms | 5 ms |
| SQL for each page | 25 | 0 |

With podzone stopped, and then Valkey too, the pages went on.

This is one computer, and the callers used it too. All pages were warm, and a real shop has more of them. It says that the
storefront is not the limit, and not what a cluster does.

## Not in here

- Pages made on the server for search engines, and a look that a store can change.
- A CDN. The headers are ready, and staging has none.
- Rate limits in Valkey. The ingress must stop who asks for cached pages too often.
- Orders of buyers, see step 8 of PZEP-0048.

## Acceptance

| # | Criterion | Test |
|---|---|---|
| 1 | 20 times the reads of today, and none reaches Postgres while a page is fresh | `make load` |
| 2 | A page gets old as in the table above, and stands in for podzone | `storefront` |
| 3 | A closed shop is gone for all copies | `storefront` |
| 4 | Without Valkey it goes on | `storefront`, Docker |
| 5 | Nothing of one buyer is in the question to podzone | `storefront` |
| 6 | A photo is public only in its own workspace, and a print file never | `media`, `make dev-check` |
