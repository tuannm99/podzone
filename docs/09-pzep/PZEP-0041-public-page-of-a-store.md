# PZEP-0041: A public page of a store

## Status

Implemented, 2026-12-24. The project owner asked for work without questions, so the choices here are the agent's. They
are marked, and each can be changed.

## Requirement sources

- [SRS](../01-srs/podzone-srs.md): a storefront for buyers.
- [PZEP-0026](./PZEP-0026-mockup-platform.md) and those after it: approved designs have photos of the product.

## Problem

A store has products, prices and photos, and nobody outside of the workspace can see them. A whole storefront needs a
provider for payments, which the owner must choose. Showing the products does not.

## Design

A store gets the field `shopAddress`. While the store is active and has one, everybody can open
`https://<workspace>/shop/<shopAddress>`: the products on sale with photo and lowest price, a search, and a page for each
product with its photos, colors, sizes and prices. The page of the store in the backoffice says whether it is open, and
links to it.

| Choice | Why |
|---|---|
| Closed until somebody enters an address | An upgrade must not publish anything |
| A store that is a draft, inactive, or without an address gets the same 404 as one that does not exist | A guest learns no names of stores |
| Who may change the store may open its page: an admin and its store manager | No new right is needed |
| The routes list what they show, and never pass on a record. Costs, SKUs, partners and print files are not in them | A field that is added later stays private until somebody adds it here |
| Nobody can order | An order without a payment needs a decision of the owner |
| The routes are in the podzone service, in the package `showcase` | It only reads records that this service has |

### Contract

Both routes need no login. The address of the request names the workspace. Errors are 404, and 422 for a `search` of more
than 100 bytes.

| Route | Answer |
|---|---|
| `GET /public/shops/{shopAddress}?page=&search=` | `name`, `description`, `products` (12 a page: `id`, `title`, `productType`, `currency`, `fromPrice`, `photo`), `page`, `pages` |
| `GET /public/shops/{shopAddress}/products/{id}` | `id`, `title`, `description`, `productType`, `currency`, `variants` (`color`, `size`, `price`), `photos` (`color`, `view`, `url`, `smallUrl`) |

`photo` is one of `photos`, or `null`. Lists show the small photo of 600 pixels, which is made together with the large
one. A photo from before has only the large one, and the page falls back to it. The links work for an hour. The rate limit of metap holds for these routes too.

## Not in here

- Orders, a cart, payments and accounts of buyers.
- A domain for each store, and a look that a store can change.
- A cache. A page takes a few queries. It becomes useful with real visitors.
- Text for search engines. The page is made in the browser.

## Acceptance

| # | Criterion | Test |
|---|---|---|
| 1 | A page is closed without an address, and while the store is not active | `showcase` |
| 2 | Drafts, products of other stores, costs and SKUs do not get out | `showcase`, flow in Docker |
| 3 | Only photos of the approved design show, and no print file | `media` |
| 4 | An address is written in one form, and no two stores of a workspace have the same | `showcase` |
| 5 | A guest opens the shop, searches, and chooses a color, on a phone too | flow in Docker |
