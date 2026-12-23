# Component: Design Service

Parent index: [Services](../README.md). Decision:
[ADR-0010](../../../08-adr/ADR-0010-design-service-and-guest-sessions.md). Proposal:
[PZEP-0028](../../../09-pzep/PZEP-0028-mockup-views-and-design-editor.md).

## Purpose

Keeps what people draw and upload, before it is put on a product.

## Responsibilities

- Uploaded files: upload, check, preview, list.
- One draft for each product: a [document](./document.md) with layers for each print place.
- Publishing a draft: checking it and handing one picture for each side to the Mockup service.
- Guest sessions: a signed token for visitors without an account. It opens the two template calls of
  Mockup and nothing else. What a guest draws stays in the browser.

Text, shapes and masks follow in later slices of PZEP-0028.

## Non-Responsibilities

- Does not know products or how an image is rendered, and asks [Mockup](../mockup/README.md) for
  the size of the print places.
- Does not draw layers. The editor in the browser does, see [Document](./document.md#who-draws).
- Does not decide what is approved. Backoffice does.

## Processes

| Command | Work |
|---|---|
| `cmd/design` | gRPC API on port 50056. HTTP goes through the gRPC gateway. |
| `cmd/design-worker` | checks one upload at a time, deletes old uploads every hour |
| `cmd/design-admin` | operator command, see [Setup](#setup) |

A worker needs about as much memory as one of Mockup: a design may have 100 million pixels.

## Code

- `domain`: rules for designs; ports
- `application`: usecases and the worker
- `picture`: which PNG files we accept, and their previews
- `infrastructure/repository`: Postgres; `infrastructure/mockupservice`: gRPC client
- `controller/grpchandler`: transport. Permissions are checked by `pkg/pdstoreauth`
- `move`: brings designs from the Mockup service, for one time

## Owned Data

See [DB Design](./db-design.md). Files are in a bucket of their own:

| Key | Content |
|---|---|
| `tenants/<tenant>/uploads/<design>.png` | what the browser sent, deleted after one day |
| `tenants/<tenant>/designs/<design>/` | checked original and preview |

## Setup

```bash
CONFIG_PATH=deployments/docker/config/design.yml go run ./cmd/design-admin create-bucket
CONFIG_PATH=deployments/docker/config/design.yml go run ./cmd/design-admin move-designs
```

`move-designs` copies the designs that the Mockup service has from before ADR-0010, with
their files and ids. It can be repeated. Order for an existing environment:

1. Create the database `design` and the bucket.
2. Deploy Mockup. Its migration gives old revisions their own reference to the art.
3. Run `move-designs`, then deploy Design, the gateway and the web app.

Uploads that were not checked yet are lost in between and must be sent again.

Docker dev does all of this with the one-time container `design-setup`. Postgres creates
databases only when its volume is new. With an older volume, run this once:

```bash
docker compose -f deployments/docker/infras.yml exec postgres createdb -U postgres design
```

The bucket must allow `GET` and `PUT` from the origin of the web app (CORS). SeaweedFS in
Docker dev allows every origin.

## Dependencies

| Dependency | Type | Reason |
|---|---|---|
| Postgres `design` | DB | everything but files |
| S3 storage | HTTP | files |
| `auth`, `iam` | gRPC | session, membership and permission |
| `mockup` | gRPC | templates and new revisions, with the token of the user |

## Failure Modes

| Failure | Expected Behavior |
|---|---|
| Missing token, ended session | `Unauthenticated`; the browser signs in again |
| `auth`, `iam` or `mockup` away | `Unavailable`; without Mockup, uploads and drafts still work |
| No permission, other workspace | `PermissionDenied`, or `NotFound` for ids of another store |
| Worker dies | another one takes the check when its lease of 2 minutes ends |
| A file stops the worker | rejected after 3 attempts |
| One workspace uploads a lot | workspaces take turns; at most 200 of its files wait |
| Two people or windows change a draft | the second save is refused with `Aborted`; the editor asks which one stays |
| Design away | saved products can be opened, rendered, approved and ordered |

## Security

- Every call is authorized for the store in the request, and every query is limited to
  that workspace and store.
- The upload is never trusted: the size is read from the header before decoding, and only
  the checked copy is used.
- The bucket is private. Upload URLs work for 10 minutes, for one key and one size;
  download URLs for 15 minutes.

## Config

`design.guest_secret` signs guest sessions and must be the same in `mockup.guest_secret`. It needs 32
characters and must not be the secret of user tokens. Without it nobody can try the editor.
`design.guest_minutes` is the time of a session, 30 by default.

Other settings in `design.*`: `max_waiting_checks`, `auth`, `iam`, `mockup`, and `storage` as for
[Mockup](../mockup/README.md#config). `mockup_bucket` and `sql.mockup` are only for
`move-designs`.

## Guests

- The gateway allows 6 new sessions in an hour for one address (route `podzone-guest-sessions` of
  APISIX). The service has no limit of its own, so its other ways in must not be public.
- APISIX counts by `remote_addr`. Behind another proxy it must be told the real address of the client,
  or all visitors share one limit.

## Agent Rules

- Only `ListTemplates` and `GetTemplate` of Mockup may accept a guest. A test there covers every call.

- Do not import `internal/mockup`, and do not let Mockup call this service.
- Never change a checked file. Mockup copies it at any time.
- Do not log signed URLs.
