# PZEP-0047: Products for another shop

## Status

Implemented, 2026-12-24. The project owner asked for work without questions, so the choices here are the agent's. They
are marked, and each can be changed.

## Requirement sources

- [PZEP-0039](./PZEP-0039-import-products-from-a-file.md): products come from another shop as a file.
- [SRS-MOCKUP-001](../01-srs/mockup/SRS-MOCKUP-001-designs-mockups-and-print-files.md): approved designs have photos.

## Problem

Products are designed and priced here, and the public page of a store does not sell. Orders of another shop can be imported
by SKU, but somebody had to type each product there again and upload its photos.

## Design

The list of products has **Export for Shopify** for everybody who may read products. A person chooses a store and up to 300
of its active products, and the browser makes a CSV file with their variants on sale, prices, costs and photos. The owner put
connections with other platforms off, and this is none: nobody signs in anywhere, and a person carries the file.

The new action `photos` on `pod.products` gives links to the photos of the approved designs. They work for 7 days without an
account, because Shopify copies the photos itself when it imports the file.

| Choice | Why |
|---|---|
| The products arrive in Shopify as drafts that are not published | Somebody should look at them before they are sold |
| The SKUs are the same | Orders from there find the variants here |
| Whoever has the file can open its photos for 7 days | They are photos for buyers. Print files are not in it. S3 allows no longer links |
| Products without an approved design are exported without photos, and the page names them | The photos can be added there |
| One file has one currency | The file has no field for it. Shopify takes prices in the currency of the shop |
| Shopify may sell without stock, and the weight is 0 | Each piece is made for its order, and nothing here knows weights |
| The file has the older headings of Shopify, such as `Handle` | They are widely known, and guides say Shopify still takes them. The import here reads both, old and new |

## Acceptance

| # | Criterion | Test |
|---|---|---|
| 1 | The file has the variants, prices and photos, and the import here reads the same products from it | tests of `web/`, flow in Docker |
| 2 | The links open without an account and end after 7 days | flow in Docker |
| 3 | Only photos of approved designs are given, and unknown products are refused | `TestFromADesignToAnOrder` |
| 4 | The import reads the new headings of Shopify | test of `web/` |

Nobody has imported a file in a real shop of Shopify yet. The headings come from a search and not from its sample file, which
could not be opened. Links to a storage on `localhost` do not work for Shopify, so a trial needs staging.

## Links Back To Delivery

- [SRS baseline](../01-srs/podzone-srs.md)
- [Traceability matrix](../01-srs/traceability-matrix.md)
- [Status](../STATUS_CURRENT.md)
