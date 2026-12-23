# Mockup API Design

Parent: [Mockup Service](./README.md). Contract: `api/proto/mockup/v1/mockup.proto`.
Generated description: `../../openapi/mockup/v1/`.

REST paths are under `/mockup/v1` on the gRPC gateway. Except for templates, every
request names `tenant_id` and `store_id`.

| RPC | REST | Permission |
|---|---|---|
| `ListTemplates`, `GetTemplate` | `GET /templates`, `/templates/{id}` | signed in |
| `CreateDesignUpload` | `POST /designs` | `store_config:update` |
| `CompleteDesignUpload` | `POST /designs/{id}:complete` | `store_config:update` |
| `ListDesigns`, `GetDesign` | `GET /designs`, `/designs/{id}` | `store_config:read` |
| `CreateRevision` | `POST /revisions` | `store_config:update` |
| `ListRevisions`, `GetRevision` | `GET /revisions`, `/revisions/{id}` | `store_config:read` |
| `RenderRevision` | `POST /revisions/{id}:render` | `store_config:update` |
| `GetPrintFiles` | `GET /revisions/{id}/print-files` | `store:read` |
| `CheckRevision` | none, gRPC only | `store_config:update` |

- `ListDesigns` can search by name and sort by `name` or `createdAt`.
- The file goes to `upload_url` with `PUT` and `Content-Type: image/png`, without the
  token of the session.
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
| `FailedPrecondition` | design not ready, color not in the template |
| `ResourceExhausted` | 200 jobs of the workspace wait already |
| `NotFound` | also for ids of another workspace or store |
| `Unauthenticated`, `PermissionDenied`, `Unavailable` | see [Failure Modes](./README.md#failure-modes) |

A file that is refused is not an error of the request: the design becomes `rejected`
with the reason in `error`.

## From Upload To Approval

```mermaid
sequenceDiagram
    actor Merchant
    participant M as Mockup API
    participant S as Object storage
    participant W as Mockup worker
    participant BO as Backoffice

    Merchant->>M: CreateDesignUpload
    M-->>Merchant: upload URL
    Merchant->>S: PUT the PNG
    Merchant->>M: CompleteDesignUpload
    W->>S: check, store the copy and a preview
    Merchant->>M: CreateRevision(placements)
    Merchant->>M: RenderRevision(colors)
    W->>S: read layers and design, store images
    Merchant->>M: GetRevision until all are done
    Merchant->>BO: approveProductDesign(product, revision)
    BO->>M: CheckRevision(product, colors of active variants)
    M-->>BO: problems, or none
    BO-->>Merchant: product with the approved revision
```
