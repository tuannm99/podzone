# Component: Mockup Service

Parent index: [Services](../README.md). Decision:
[ADR-0009](../../../08-adr/ADR-0009-mockup-service-and-s3-object-storage.md). Proposal:
[PZEP-0026](../../../09-pzep/PZEP-0026-mockup-platform.md). Uploaded files belong to the
[Design Service](../design/README.md) since
[ADR-0010](../../../08-adr/ADR-0010-design-service-and-guest-sessions.md).

## Purpose

Keeps blank products with designs on them, and makes the mockup images and print files.

## Responsibilities

- Templates: photos of blank products with their print areas and colors.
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
    {
      "name": "front",
      "base": "front-base.png",
      "mask": "front-mask.png",
      "shading": "front-shading.png",
      "displacement": "front-displacement.png",
      "displacementPx": 6,
      "printArea": {
        "corners": [
          { "x": 700, "y": 480 }, { "x": 1300, "y": 480 },
          { "x": 1300, "y": 1280 }, { "x": 700, "y": 1280 }
        ],
        "widthMm": 304.8,
        "heightMm": 406.4
      },
      "scenes": [
        {
          "name": "worn",
          "base": "front-worn-base.png",
          "mask": "front-worn-mask.png",
          "shading": "front-worn-shading.png",
          "displacement": "front-worn-displacement.png",
          "displacementPx": 12,
          "corners": [
            { "x": 760, "y": 560 }, { "x": 1240, "y": 560 },
            { "x": 1240, "y": 1200 }, { "x": 760, "y": 1200 }
          ],
          "bases": { "Black": "front-worn-dark.png" }
        }
      ]
    }
  ],
  "colors": [
    { "name": "White", "hex": "#ffffff" },
    { "name": "Black", "hex": "#1a1a1a", "bases": { "front": "front-dark.png" } }
  ]
}
```

- All layers have 2000 x 2000 pixels.
- `base` is the garment in a neutral color. A color tints it, unless it brings its own
  photo in `bases`.
- `mask` is opaque where the garment is.
- `shading` is gray: white leaves the design as it is, darker is shadow.
- `displacement` moves the design along folds: red is left to right, green is top to
  bottom, 128 is no movement.
- `corners` are top left, top right, bottom right and bottom left.
- `scenes` are optional: more photos of the side. Each gives one more mockup in every color.
  `corners` show the same print area in that photo, and `bases` name photos by color.

The same content again changes nothing. Other content with the same key becomes a new
version, and revisions keep the version they were made with.

`import` takes several folders. `deployments/mockup-templates` has the six that Docker dev
uses: T-shirt, sweatshirt, hoodie, tote bag, mug and poster. They are 3D renders of our own,
made by `scripts/mockup-templates`, not photos. The print on the mug wraps around it.
Each side has one scene: clothes worn by an invisible body, the bag on a peg, the mug on a
desk, the poster in a room.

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

- Every call but the template ones is authorized for the store in the request, and
  every query is limited to that workspace and store.
- The bucket is private. Download URLs work for 15 minutes. Anybody who has a URL can use it until then.
- `CreateRevision` has no HTTP route, because it trusts the size that comes with the art. It
  only copies files from the folder of designs of the same workspace.
- The storage keys in `mockup.yml` are for development only.

## Config

`mockup.*`: `warn_dpi`, `min_dpi`, `max_waiting_jobs`, `auth`, `iam`, and `storage`
with `endpoint`, `public_endpoint` (the same storage as browsers reach it), `region`,
`bucket`, `access_key` and `secret_key`. `design_bucket` is the bucket of the Design service
in the same storage. In production the values come from the
environment.

## Frontend Surface

`frontend-v2/src/app/features/backoffice/design`: the tab "Design" of a product. The
order page downloads print files.

## Agent Rules

- A change to what an image looks like needs a new renderer version in the job hash.
  Otherwise old images are returned.
- `design/placement.ts` in the frontend and `domain/revision.go` have the same rules.
  Change both.
- Do not log signed URLs.
