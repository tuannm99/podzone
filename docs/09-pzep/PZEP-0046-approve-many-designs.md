# PZEP-0046: Approve many designs

## Status

Implemented, 2026-12-24. The project owner asked for work without questions, so the choices here are the agent's. They
are marked, and each can be changed.

## Requirement sources

- [SRS-MOCKUP-001](../01-srs/mockup/SRS-MOCKUP-001-designs-mockups-and-print-files.md): a person approves what is printed.
- [PZEP-0044](./PZEP-0044-similar-products.md): one product becomes many, and each has a design of its own.

## Problem

A design was approved in the editor, one product at a time. Nothing showed which designs waited, so somebody had to open
each product to find out.

## Design

The list of products has **Approve designs** for everybody who may change designs. The page shows the photos and print files
of each design that waits, newest first. A person chooses some, or all that are ready, and approves them. Each is one call of
the existing action `approve`, so one refusal does not stop the others.

| Choice | Why |
|---|---|
| Only the last revision of a product waits, and only when no newer one is approved | An older one was given up when the design was made again |
| Designs of archived products are left out | Nobody orders them |
| A design that is not ready is shown with what it needs, and cannot be chosen | Otherwise nobody would see that it is stuck |
| The page says when an approval replaces a design in use | New orders print something else from then on |
| Images are still generated in the editor | It draws texts and layers in the browser, and the server does not |

The action `images` now also gives `needs` with codes, because `problems` is English only. The editor uses it too.

## Acceptance

| # | Criterion | Test |
|---|---|---|
| 1 | Only the last revision of a product waits | tests of `web/`, flow in Docker |
| 2 | Those that are ready can be approved together, and leave the page | flow in Docker |
| 3 | What is missing is said in the language of the reader | `TestWhatAPrintStillNeeds`, flow in Docker |

## Links Back To Delivery

- [SRS baseline](../01-srs/podzone-srs.md)
- [Traceability matrix](../01-srs/traceability-matrix.md)
- [Status](../STATUS_CURRENT.md)
