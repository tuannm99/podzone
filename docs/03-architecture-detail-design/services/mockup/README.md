# Component: Mockup Service

Parent index: [Services](../README.md). Decision:
[ADR-0009](../../../08-adr/ADR-0009-mockup-service-and-s3-object-storage.md). Proposal:
[PZEP-0026](../../../09-pzep/PZEP-0026-mockup-platform.md). Uploaded files belong to the
[Design Service](../design/README.md) since
[ADR-0010](../../../08-adr/ADR-0010-design-service-and-guest-sessions.md).

## Purpose

Keeps blank products with designs on them, and makes the mockup images and print files.

## Responsibilities

- Templates: sides of blank products that can be printed, their colors, and photos (views).
- Revisions: saved placements that never change, with their own copy of the art.
- Rendering, in a separate worker.

## Non-Responsibilities

- Does not know designs. The Design service hands over finished art, and nothing that
  happens to a design later changes a revision. Mockup never calls Design.
- Does not own products or orders. Backoffice decides which revision is approved and
  keeps its id.
- Does not send files to print partners.

## Processes

| Command | Work |
|---|---|
| `cmd/mockup` | gRPC API on port 50055. HTTP goes through the gRPC gateway. |
| `cmd/mockup-worker` | renders one image at a time, deletes old files every hour |
| `cmd/mockup-templates` | operator command, see below |

More workers can run at once. Each needs about 1 GB: a design of 100 million pixels
took 917 MB at most when measured on 2026-12-22.

## Code

- `domain`: rules for art, placements, revisions and jobs; ports
- `application`: usecases, the worker, template import
- `render`: all image processing, behind `domain.Renderer`
- `infrastructure/repository`: Postgres; `infrastructure/designfiles`: copies from the bucket
  of designs. S3 itself is `pkg/pds3`
- `controller/grpchandler`: transport. Permissions are checked by `pkg/pdstoreauth`

## Owned Data

See [DB Design](./db-design.md). Files are in one bucket:

| Key | Content |
|---|---|
| `templates/<key>/...` | layers of a template |
| `tenants/<tenant>/art/<sha256>/` | art of revisions, original and preview. Equal files are kept once |
| `tenants/<tenant>/designs/<design>/` | the same for revisions from before the Design service |
| `tenants/<tenant>/renders/...` | mockups and print files |

Images of revisions that
were never approved are deleted after 30 days and made again on request.

## Templates

An operator imports a template from a folder:

```bash
CONFIG_PATH=deployments/docker/config/mockup.yml go run ./cmd/mockup-templates import <folder>
```

`manifest.json` in the folder:

```json
{
  "key": "basic-t-shirt",
  "name": "Basic T-shirt",
  "productType": "t-shirt",
  "source": "who made the photos",
  "license": "why we may use them commercially",
  "sides": [
    { "name": "front", "widthMm": 304.8, "heightMm": 406.4, "view": "front" },
    { "name": "left-sleeve", "widthMm": 101.6, "heightMm": 101.6, "view": "left" }
  ],
  "views": [
    {
      "name": "front",
      "kind": "angle",
      "base": "front-base.png",
      "mask": "front-mask.png",
      "shading": "front-shading.png",
      "bases": { "Black": "front-dark.png" },
      "surfaces": [
        {
          "side": "front",
          "corners": [
            { "x": 700, "y": 480 }, { "x": 1300, "y": 480 },
            { "x": 1300, "y": 1280 }, { "x": 700, "y": 1280 }
          ],
          "mask": "front-front-area.png",
          "displacement": "front-front-displacement.png",
          "displacementPx": 6
        }
      ]
    },
    { "name": "left", "kind": "angle", "...": "shows front and left-sleeve" }
  ],
  "colors": [
    { "name": "White", "hex": "#ffffff" },
    { "name": "Black", "hex": "#1a1a1a" }
  ]
}
```

A **side** is a place for a print. `view` names its main view, which the editor shows and which
is made for every print there. `overlaps` lists sides that share a part of the product, such as
`left` and `around` of a mug; a revision cannot use both.

A **view** is one photo. `kind` is `angle`, `detail` or `scene`.

- All layers have 2000 x 2000 pixels.
- `base` is the product in a neutral color. A color tints it where `mask` is white, unless
  `bases` has a photo in that color.
- `shading` is gray: white leaves the design as it is, darker is shadow. It is the same for all
  surfaces, since the light falls on the photo as a whole.

A **surface** says where the view shows a side.

- `corners` are top left, top right, bottom right and bottom left of the print area. They are
  outside the photo when it shows only a part.
- `mask` is white where this side takes ink. A drawstring on the print is black.
- `displacement` moves the design along folds: red is left to right, green is top to
  bottom, 128 is no movement. `displacementPx` is at most 100.

The same content again changes nothing. Other content with the same key becomes a new
version, and revisions keep the version they were made with.

`import` takes several folders. `deployments/mockup-templates` has the six that Docker dev
uses: T-shirt, sweatshirt, hoodie, tote bag, mug and poster. They are 3D renders of our own,
made by `scripts/mockup-templates`, not photos. Clothes can also be printed on the sleeves,
the T-shirt inside the neck and the hoodie on the hood; the mug on two sides or all around.

## Setup

The bucket must allow `GET` from the origin of the web app (CORS): the browser reads the
pixels of art and template layers for the preview.
SeaweedFS in Docker dev allows every origin.

Docker dev creates the bucket and imports these templates with the one-time container
`mockup-setup`. Postgres creates databases only when its volume is new. With an older
volume, run this once:

```bash
docker compose -f deployments/docker/infras.yml exec postgres createdb -U postgres mockup
```

## Dependencies

| Dependency | Type | Reason |
|---|---|---|
| Postgres `mockup` | DB | everything but files |
| S3 storage | HTTP | files; the bucket of designs only to read |
| `auth` | gRPC | the session is still valid |
| `iam` | gRPC | membership and permission |

## Failure Modes

| Failure | Expected Behavior |
|---|---|
| Missing token, ended session | `Unauthenticated`; the browser signs in again |
| `auth` or `iam` away | `Unavailable` |
| No permission, other workspace | `PermissionDenied`, or `NotFound` for ids of another store |
| Worker dies | another one takes the job when its lease of 2 minutes ends |
| Rendering fails | 3 attempts, then `failed` with a reason and a retry by hand |
| One workspace asks for a lot | workspaces take turns; at most 200 of its jobs wait |
| Design away | everything here works but saving a new placement |
| Mockup away | the rest of Backoffice works; only approving fails |

## Security

- Guests can only read templates. Every other call is authorized for the store in the request, and
  every query is limited to that workspace and store.
- The bucket is private. Download URLs work for 15 minutes. Anybody who has a URL can use it until then.
- `CreateRevision` has no HTTP route, because it trusts the size that comes with the art. It
  only copies files from the folder of designs of the same workspace.
- The storage keys in `mockup.yml` are for development only.

## Config

`mockup.*`: `warn_dpi`, `min_dpi`, `max_waiting_jobs`, `auth`, `iam`, and `storage`
with `endpoint`, `public_endpoint` (the same storage as browsers reach it), `region`,
`bucket`, `access_key` and `secret_key`. `guest_secret` is that of the Design
service; without it, guests cannot read templates. `design_bucket` is the bucket of the Design service
in the same storage. In production the values come from the
environment.

## Frontend Surface

`frontend-v2/src/app/features/backoffice/design`: the tab "Design" of a product. The
order page downloads print files.

## Agent Rules

- A change to what an image looks like needs a new renderer version in the job hash.
  Otherwise old images are returned.
- A view with one print and the name of its side, alone or with `-` and more after it, keeps the
  hash from before views existed (`mockupParts` in `domain/job.go`). Keep that rule.
- `design/placement.ts` in the frontend and `domain/revision.go` have the same rules.
  Change both.
- Do not log signed URLs.
