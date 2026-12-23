# ADR-0010: Designs are a service of their own, open to guests for a limited time

## Status
Accepted by the project owner on 2026-12-23

## Date
2026-12-23

## Related Commit

## Context
The Mockup service (ADR-0009) owns uploaded designs, placements, templates and rendering. The
editor of [PZEP-0028](../09-pzep/PZEP-0028-mockup-views-and-design-editor.md) adds documents,
drafts and visitors without an account. The project owner asked on 2026-12-23 to separate
designing from the rest, and to let the public try it, for example for 30 minutes.

## Decision
1. `internal/design` is a service with its own Postgres database and a small worker. It owns
   uploaded files, documents, drafts and guest sessions.
2. Mockup keeps templates, revisions and rendering. It copies the finished art of a revision
   from the bucket of Design into its own, so nothing that happens to a design changes an approved product.
3. Design calls Mockup over gRPC with the token of the user. Mockup never calls Design.
   Backoffice still knows only Mockup and revision ids.
4. A guest gets a signed token of the Design service that ends 30 minutes after it was
   issued. It is not an account, has no workspace, and only opens templates.
5. The work of a guest stays in their browser. The servers store no guest files and render
   nothing for guests.
6. The editor is a part of `frontend-v2` that loads by itself, at a public address and inside
   a store. There is no second web app (ADR-0007).

## Alternatives Considered

### Option A: documents and drafts inside Mockup
Pros:
- One service less, and no data to move.

Cons:
- Public traffic would reach the service that renders the images of paying stores.

### Option B: guest files and mockups on the server
Pros:
- A guest can go on with another device, and sees the final images.

Cons:
- Anybody could fill the storage and the render queue, or use us to host files. This needs
  cleanup, moderation and protection against bots before the first visitor.

## Consequences
- One more service, worker and database to run in development and production.
- Both services need S3 storage and the same permission check. These moved from Mockup to
  `pkg/pds3` and `pkg/pdstoreauth`.
- Uploaded designs move from the `mockup` database to `design` once, with an operator command.
- Guest previews come from the browser. They look like the mockups but are smaller.
- A guest who clears the browser or changes the device loses the work. The editor says so.

## Rule Of Thumb
Design is what people change. Mockup is what we made from it.
