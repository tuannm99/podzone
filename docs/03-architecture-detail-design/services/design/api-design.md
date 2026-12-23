# Design API Design

Parent: [Design Service](./README.md). Contract: `api/proto/design/v1/design.proto`.
Generated description: `../../openapi/design/v1/`.

REST paths are under `/design/v1` on the gRPC gateway. Every request names `tenant_id` and
`store_id`.

| RPC | REST | Permission |
|---|---|---|
| `CreateDesignUpload` | `POST /designs` | `store_config:update` |
| `CompleteDesignUpload` | `POST /designs/{id}:complete` | `store_config:update` |
| `ListDesigns`, `GetDesign` | `GET /designs`, `/designs/{id}` | `store_config:read` |
| `CreateRevision` | `POST /revisions` | `store_config:update` |

- `ListDesigns` can search by name and sort by `name` or `createdAt`.
- The file goes to `upload_url` with `PUT` and `Content-Type: image/png`, without the
  token of the session.
- `CreateRevision` answers with the id of a revision in the Mockup service, where the client
  reads it and starts its images. `PublishDraft` replaces this call in slice 3 of PZEP-0028.
- There are no events. The client asks again while a file is checked.

## Errors

| Code | When |
|---|---|
| `InvalidArgument` | not allowed values; what Mockup refuses, such as a placement outside the print area |
| `FailedPrecondition` | file not uploaded, design not ready |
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
