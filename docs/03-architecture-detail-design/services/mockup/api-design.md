# Mockup API Design

Parent: [Mockup Service](./README.md). Contract: `api/proto/mockup/v1/mockup.proto`.
Generated description: `../../openapi/mockup/v1/`.

REST paths are under `/mockup/v1` on the gRPC gateway. Except for templates, every
request names `tenant_id` and `store_id`.

| RPC | REST | Permission |
|---|---|---|
| `ListTemplates`, `GetTemplate` | `GET /templates`, `/templates/{id}` | signed in |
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
- A mockup of another photo of a side names it in `scene`, which is empty otherwise.
- There are no events. The client asks again while jobs run.
- `CheckRevision` keeps the images of a revision that passes, so it needs permission to
  change.

## Errors

| Code | When |
|---|---|
| `InvalidArgument` | not allowed values, placement outside the print area |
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
    Merchant->>D: CreateRevision(placements with design ids)
    D->>M: CreateRevision(placements with art)
    M->>S: copy the art
    Merchant->>M: RenderRevision(colors)
    W->>S: read layers and art, store images
    Merchant->>M: GetRevision until all are done
    Merchant->>BO: approveProductDesign(product, revision)
    BO->>M: CheckRevision(product, colors of active variants)
    M-->>BO: problems, or none
    BO-->>Merchant: product with the approved revision
```
