# Design API Design

Parent: [Design Service](./README.md). Contract: `api/proto/design/v1/design.proto`.
Generated description: `../../openapi/design/v1/`.

REST paths are under `/design/v1` on the gRPC gateway. Every request but the first names `tenant_id`
and `store_id`.

| RPC | REST | Permission |
|---|---|---|
| `CreateGuestSession` | `POST /guest-sessions` | none; limited at the gateway |
| `CreateDesignUpload` | `POST /designs` | `store_config:update` |
| `CompleteDesignUpload` | `POST /designs/{id}:complete` | `store_config:update` |
| `ListDesigns`, `GetDesign` | `GET /designs`, `/designs/{id}` | `store_config:read` |
| `GetDraft` | `GET /drafts/{product_id}` | `store_config:read` |
| `SaveDraft` | `PUT /drafts/{product_id}` | `store_config:update` |
| `PublishDraft` | `POST /drafts/{product_id}:publish` | `store_config:update` |

- `CreateGuestSession` answers with a token and the seconds that it works for.
- `ListDesigns` can search by name and sort by `name` or `createdAt`.
- The file goes to `upload_url` with `PUT` and `Content-Type: image/png`, without the
  token of the session.
- `CreateDesignUpload` with `drawn` is for files that the editor made for `PublishDraft`. They
  are not in `ListDesigns`, cannot be a layer, and are deleted after a day.
- `GetDraft` answers with the number 0 when the product has no draft.
- `SaveDraft` takes the number of the draft that was changed and answers with the next one. With
  another number it changes nothing.
- `PublishDraft` publishes the saved draft with that number. `drawn` names a file for each side
  that is more than [one unchanged picture](./document.md#who-draws). The answer is the id of a
  revision in the Mockup service, where the client reads it and starts its images.
- There are no events. The client asks again while a file is checked.

## Errors

| Code | When |
|---|---|
| `InvalidArgument` | not allowed values; a document that is not valid, or names a design of another store; what Mockup refuses, such as a placement outside the print area |
| `FailedPrecondition` | file not uploaded, design not ready, a picture below the minimum resolution, a side without its drawn file or with one of another size; guest sessions are switched off |
| `Aborted` (409) | the draft has another number, because it was changed elsewhere |
| `ResourceExhausted` | 200 files of the workspace wait already |
| `NotFound` | also for ids of another workspace or store |
| `Unauthenticated`, `PermissionDenied`, `Unavailable` | see [Failure Modes](./README.md#failure-modes) |

A file that is refused is not an error of the request: the design becomes `rejected`
with the reason in `error`.

## Upload

```mermaid
sequenceDiagram
    actor Merchant
    participant D as Design API
    participant S as Object storage
    participant W as Design worker

    Merchant->>D: CreateDesignUpload
    D-->>Merchant: upload URL
    Merchant->>S: PUT the PNG
    Merchant->>D: CompleteDesignUpload
    W->>S: check, store the copy and a preview
    Merchant->>D: GetDesign until it is ready or rejected
```

The rest of the way is in [Mockup](../mockup/api-design.md#from-upload-to-approval).

## From Draft To Revision

```mermaid
sequenceDiagram
    actor Merchant
    participant E as Editor
    participant D as Design API
    participant M as Mockup API

    Merchant->>E: changes layers
    E->>D: SaveDraft(document, number), a second after each step
    Merchant->>E: Generate
    E->>E: draw each side that is more than one picture at 300 DPI
    E->>D: upload the drawn files, wait for their check
    E->>D: PublishDraft(number, drawn files)
    D->>M: GetTemplate
    D->>D: check sides, resolution and size of the files
    D->>M: CreateRevision(one placement for each side)
    E->>M: RenderRevision(colors, views), GetRevision until all are done
```
