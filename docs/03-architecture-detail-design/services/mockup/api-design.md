# Mockup API Design

Parent: [Mockup Service](./README.md). Contract: `api/proto/mockup/v1/mockup.proto`.
Generated description: `../../openapi/mockup/v1/`.

REST paths are under `/mockup/v1` on the gRPC gateway. Except for templates, every
request names `tenant_id` and `store_id`.

| RPC | REST | Permission |
|---|---|---|
| `ListTemplates`, `GetTemplate` | `GET /templates`, `/templates/{id}` | signed in, or a guest of the [Design service](../design/README.md#guests) |
| `CreateRevision` | none, gRPC only, for the [Design service](../design/api-design.md) | `store_config:update` |
| `ListRevisions`, `GetRevision` | `GET /revisions`, `/revisions/{id}` | `store_config:read` |
| `RenderRevision` | `POST /revisions/{id}:render` | `store_config:update` |
| `GetPrintFiles` | `GET /revisions/{id}/print-files` | `store:read` |
| `CheckRevision` | none, gRPC only | `store_config:update` |

- `CreateRevision` copies the art of each placement from the bucket of designs. In answers a
  placement has a link to the preview of that copy, so the Design service is not needed to
  show a revision. `design_id` only says where the art came from.
- `RenderRevision` starts missing images and retries failed ones. Repeating it is
  harmless.
- `RenderRevision` always makes the main view of each side with a design. `views` adds others;
  without it, the first scene that shows a design is added. A view that shows none is refused.
- A `Render` has a `view` when it is a mockup, and a `side` when it is a print file. A mockup may
  show several sides.
- `TemplateView` has the URLs of the layers of its photo, and a `surface` for each side that it
  shows, so that the editor can draw every view. `TemplateSide` has the size of the print.
- There are no events. The client asks again while jobs run.
- `CheckRevision` keeps the images of a revision that passes, so it needs permission to
  change.

## Errors

| Code | When |
|---|---|
| `InvalidArgument` | not allowed values, placement outside the print area, two sides that overlap, a view that is unknown or shows no design |
| `FailedPrecondition` | print files not ready, color not in the template |
| `ResourceExhausted` | 200 jobs of the workspace wait already |
| `NotFound` | also for ids of another workspace or store |
| `Unauthenticated`, `PermissionDenied`, `Unavailable` | see [Failure Modes](./README.md#failure-modes) |

## From Upload To Approval

```mermaid
sequenceDiagram
    actor Merchant
    participant D as Design API
    participant M as Mockup API
    participant S as Object storage
    participant W as Mockup worker
    participant BO as Backoffice

    Note over Merchant,D: upload and check, see the Design service
    Merchant->>D: PublishDraft
    D->>M: CreateRevision(placements with art)
    M->>S: copy the art
    Merchant->>M: RenderRevision(colors, views)
    W->>S: read layers and art, store images
    Merchant->>M: GetRevision until all are done
    Merchant->>BO: approveProductDesign(product, revision)
    BO->>M: CheckRevision(product, colors of active variants)
    M-->>BO: problems, or none
    BO-->>Merchant: product with the approved revision
```
