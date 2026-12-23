# PZEP-0026: Our own mockup platform

## Status
Implemented — approved on 2026-12-22. Run on the Docker dev stack on
2026-12-23. The six templates are 3D renders of our own, not photos. Scenes were
approved and added on 2026-12-23.

Decided with the approval: SeaweedFS is the object storage of Docker dev.

## Date
2026-12-22

## Related Commit

## Requirement Sources
- Business: Flow 2 "Product setup and publishing" in
  [POD operating model](../00-project-vision/04-dropship-operating-model.md); the
  decision on 2026-12-22 that Podzone builds mockups itself
- Functional Requirements: [SRS-MOCKUP-001](../01-srs/mockup/SRS-MOCKUP-001-designs-mockups-and-print-files.md)
- Acceptance Criteria: see mapping below
- UI Specs: none yet; one editor described below

## Summary
A merchant uploads a design and places it on a product. Podzone renders the mockup
images and the print files itself. The first version has one T-shirt, front and
back, laid flat, and works without any third party.

## Problem
Product setup has a checkbox "mockup ready" and nothing behind it. There is no
upload, no file storage and no image. A partner cannot be given anything to print.

## Goals
- Upload, place, preview, render and approve in the browser.
- The mockup and the print file come from the same placement.
- An order always points at the design that was approved when it was placed.
- Another application could use the API later.

## Non-Goals
- Connections to print partners or sales channels. Files are downloaded and sent
  by hand.
- Photos of people, video, AI backgrounds.
- Several designs or text on one side.
- Templates uploaded by merchants, or a screen to manage templates.
- CMYK, embroidery, other print methods.
- Checking designs for copyright or forbidden content.
- Selling the API to others.

## Proposed Solution

### Parts

| Part | Work |
|---|---|
| Mockup API (`cmd/mockup`) | uploads, templates, placements, render requests |
| Mockup worker (`cmd/mockup-worker`) | checks uploads and renders |
| Object storage | designs, template layers, results |
| Editor in `frontend-v2` | placing and approving |

This is a new service, `internal/mockup`, with its own database. Rendering needs
much more memory and CPU than Backoffice and must not slow it down, and the API is
meant to stand alone later. Approving this PZEP approves the service; TASK-0001
records it as ADR-0009.

### Template
A template is a product type, its sides and the colors it can show. It belongs to
the platform. For each side:

| Layer | Use |
|---|---|
| Base photo | the blank garment, neutral color |
| Garment mask | where the color goes |
| Shading | folds and light, multiplied over the design |
| Displacement | how far the fabric moves the design, so it follows folds |
| Print area | four corners in the photo, and the real size in millimeters |

A color is a tint of the base photo. Black and other dark colors may bring their
own base photo, since tinting a white shirt black looks wrong.

Templates are imported with a command from a folder with a manifest. The manifest
must name the source and license of the photos; without them the import fails. A
changed template is a new version, and old versions stay usable.

### Scenes
> Replaced by views in [PZEP-0028](./PZEP-0028-mockup-views-and-design-editor.md): a photo may show
> several sides, and a person chooses the photos.

A side can have more photos, called scenes: a shirt as it is worn, a mug on a desk. A
scene has its own layers and corners, and its own photos of dark colors. The size of the
print area stays that of the side, so one placement fits every photo.

Generate makes the mockups of all scenes, and approval needs all of them. The editor and
the print file use the side only. The samples show clothes worn by an invisible body;
photos of people remain a non-goal.

### Design
PNG with sRGB color, at most 50 MB and 100 million pixels. The browser uploads
straight to storage with a short-lived URL. The worker then reads the size from the
header before decoding, decodes it, and copies it to its final key. Only that copy
is ever used, so a second upload to the old URL changes nothing.

A PNG with another color profile is refused with an explanation; rendering it would
give wrong colors.

### Placement
Position, width and rotation in millimeters inside the print area, one design for
each side. The editor, mockup and print file all use these numbers.

Resolution is computed from pixels and printed width. Below 150 DPI the editor
warns; below 100 DPI approval is refused. Both limits are configuration. A design
that extends past the print area is cut there, and the editor shows this.

Saving creates a **revision**, which never changes. A revision covers all sides and
the template version.

### Rendering
1. Tint the garment.
2. Scale and rotate the design, then fit it to the four corners.
3. Move its pixels by the displacement map.
4. Multiply by the shading and cut at the mask.
5. Save a 2000 × 2000 image.

The print file skips all fabric steps: the design at its place, on a transparent
background, at the exact size of the print area at 300 DPI. A design is not
sharpened or enlarged with AI.

The renderer is written in Go with `golang.org/x/image`, the one new library for
rendering. It needs no C library in the containers. It sits behind an interface, in
case speed requires libvips later.

The browser preview uses canvas with steps 1 to 4, in at most 1000 pixels and without
perspective. It is close, not equal, so approval shows the server's images.

### Jobs
Requests are rows in Postgres that workers claim with `FOR UPDATE SKIP LOCKED` and
a lease. No Kafka is needed.

- The key of a job is a hash of everything that affects the image, including the
  renderer version. The same request in one workspace returns the existing result.
- A lost worker's job is taken over when the lease ends. After three failures the
  job is `failed` with a reason and can be retried by hand.
- Workspaces take turns, and one workspace may have 200 jobs waiting. A large batch
  does not block others.
- A worker renders one image at a time by default, to keep memory predictable.

### Approval and orders
Backoffice owns approval. `approveProductDesign(productId, revisionId)` asks Mockup
whether the revision belongs to this workspace, store and product, whether every
active variant's color exists in the template, and whether all mockups and print
files are ready. Only then does it store the revision on the product.

Colors are compared by name without regard to case. Missing colors are listed.

An order line copies the approved revision. A new design later does not change what
a placed order prints. A product without an approved design can still be ordered;
its line shows "no print file".

### Editor
A "Design" tab on the product:

- Upload or choose an earlier design of the store.
- Drag, resize and rotate, or type numbers; center and fit buttons; front and back;
  choose the shirt color.
- Generate, see progress for each image, retry a failed one, approve.
- Download mockups and print files.

The order screen from PZEP-0025 gets a download link for each line's print files.

## Affected Components
- Frontend: product and order screens in `frontend-v2`
- Gateway: generated routes for `MockupService`
- Backend: `internal/mockup` (new), `internal/backoffice` (approval, order line)
- Worker: `cmd/mockup-worker` (new)
- Database: `mockup` (new), Backoffice tenant schemas
- Infrastructure: object storage with an S3 API
- External Integration: none

### Object storage
The code uses the S3 API through one Go client, so production can use any provider.
Docker dev needs a server. Proposed: SeaweedFS. MinIO, the usual choice, stopped
publishing community images in October 2025 and is
[no longer developed](https://linuxiac.com/minio-ends-active-development/).

## Runtime Flow

```mermaid
sequenceDiagram
  actor Merchant
  participant M as Mockup API
  participant S as Object storage
  participant W as Mockup worker
  participant BO as Backoffice

  Merchant->>M: create upload
  M-->>Merchant: upload URL
  Merchant->>S: PNG
  Merchant->>M: complete upload
  W->>S: check, copy to final key
  Merchant->>M: save placement
  M-->>Merchant: revision
  Merchant->>M: render(revision)
  W->>S: read layers and design, write images
  Merchant->>M: status and image URLs
  Merchant->>BO: approveProductDesign(product, revision)
  BO->>M: check revision and colors
  BO-->>Merchant: approved
```

## API Contract Changes
`MockupService`, gRPC and REST under `/mockup/v1`. Every call except the template
ones names a tenant and store.

| RPC | Permission | Note |
|---|---|---|
| `ListTemplates`, `GetTemplate` | signed in | |
| `CreateDesignUpload`, `CompleteDesignUpload` | `store_config:update` | returns upload URL; then starts the check |
| `ListDesigns`, `GetDesign` | `store_config:read` | |
| `CreateRevision` | `store_config:update` | product, template version, placements |
| `ListRevisions`, `GetRevision` | `store_config:read` | with render status and image URLs |
| `RenderRevision` | `store_config:update` | colors; repeats are harmless. A mockup of a scene names it in `Render.scene` |
| `GetPrintFiles` | `store:read` | download URLs |
| `CheckRevision` | `store_config:update` | gRPC only, called by Backoffice with the user's token. It changes something: images of a revision that passes are kept |

Backoffice GraphQL adds `approveProductDesign`, `Product.approvedDesignRevisionId`
and `OrderLine.designRevisionId`.

## DB Contract Changes
New database `mockup`. Every table except the template ones has `tenant_id` and
`store_id`, as in the Partner service.

| Table | Content |
|---|---|
| `mockup_templates`, `mockup_template_sides`, `mockup_template_colors` | versions, layers, print area, source and license |
| `designs` | name, storage key, SHA-256, size, status |
| `design_revisions`, `design_placements` | immutable |
| `render_jobs` | kind, input hash, status, attempts, lease, result key, error. Unique `(tenant_id, input_hash)` |
| `revision_renders`, `render_turns` | added while building: the jobs of a revision, and which workspace is next |

Scenes add `mockup_template_sides.scenes` (JSON) and `render_jobs.scene`.

Backoffice adds `approved_design_revision_id` to `products` and
`design_revision_id` to `customer_order_lines`.

## Event Contract Changes
- None. The editor polls while jobs are running.

## Permission Changes
- None. Importing templates is an operator command on the server.

## Error Codes
- `InvalidArgument`: not a PNG, too large, wrong color profile, placement outside
  the print area.
- `FailedPrecondition`: resolution too low, colors missing, images not ready.
- `ResourceExhausted`: too many jobs waiting.
- `NotFound`: also for objects of another workspace or store.

## Data Ownership
- Mockup owns templates, designs, revisions and images. Backoffice owns products,
  approval and orders. Neither reads the other's database.

## Security Considerations
- Tenant isolation: IAM decides on each call; storage keys start with the workspace
  id and never come from the client.
- Files are private. Download URLs last 15 minutes, upload URLs 10.
- Uploads are untrusted: type, pixel count and memory are limited before decoding,
  and the worker has no credentials except its database and storage.
- Original files are not re-encoded, but only images made by Podzone are shown to
  other users.

## Observability
- Logs: job id, kind, duration, image size, error. No file names or URLs.
- Jobs waiting and age of the oldest are visible with a query; the services have no
  metrics library.

## Rollout
Storage and database first, then Mockup, worker and template import, then Backoffice
and `frontend-v2`. Nothing depends on Mockup until Backoffice is deployed.

Uploads never completed are deleted after one day. Images of revisions that were
never approved are deleted after 30 days and rendered again on request. Print files
of approved revisions stay.

## Alternatives Considered

### Option A: mockups from a print partner's API
Pros:
- No photos or renderer to make.

Cons:
- Tied to that partner, with its limits and its look. Not the product we want.

### Option B: a module inside Backoffice
Pros:
- One service less to run.

Cons:
- Rendering competes with requests, and separating it later means moving data out
  of every tenant schema.

### Option C: render only in the browser
Pros:
- No worker.

Cons:
- Results depend on the device, print files are too large for many of them, and the
  server cannot trust what it receives.

### Option D: 3D models
Pros:
- Any angle from one model.

Cons:
- Models of good quality cost more than photos and look less real for clothing.

## Test Plan
- Unit (Go): geometry, resolution, color matching, job hash.
- Image comparison: rendered test template against stored images, within a small
  tolerance. A test pattern checks that the mockup, with folds switched off, and the
  print file place the design within 1% of the print area's width.
- Uploads: wrong type, huge dimensions in a small file, cut-off file, wrong profile,
  second upload to a used URL.
- Integration (Postgres and storage): two workers and one job, a worker that dies,
  taking turns, repeated requests, another workspace's ids.
- Unit (Angular): editor math, each state, read-only.
- E2E on local services: upload to approved product, order, downloaded print file
  with the expected pixels; then a new design, and the old order keeps the old file.
- Measured, not assumed: time and memory for one mockup and one print file. Target:
  mockup under 3 seconds, worker under 1 GB. Measured on 2026-12-22: 0.3 seconds for a
  mockup, 1 second for a print file, 5 seconds with a design of 100 million pixels, and
  917 MB at most.

## Agent Implementation Plan
- TASK-0001: SRS-MOCKUP-001, ADR-0009, DB and API design docs; storage in Docker dev;
  service, database, template import, uploads.
- TASK-0002: renderer, print files, job queue, worker. Depends on TASK-0001.
- TASK-0003: approval in Backoffice and revision on order lines. Depends on TASK-0002
  and PZEP-0025.
- TASK-0004: editor and downloads. Depends on TASK-0003.

Work starts with a template made by ourselves, which is also the test template and
may be in the public repository. Photos with a license that forbids this stay in
storage only.

The next versions: more products and photos with people, batches over many products,
a template screen; then templates by merchants and AI backgrounds.

## Acceptance Criteria Mapping

| AC | Task | Test |
|---|---|---|
| AC-1: upload, place, render and approve in the browser | TASK-0001, 0002, 0003, 0004 | E2E |
| AC-2: mockup and print file show the same placement | TASK-0002 | image comparison |
| AC-3: print file has the exact size and a transparent background | TASK-0002 | Go |
| AC-4: a harmful or unsuitable file is refused and the worker survives | TASK-0001, 0002 | Go + integration |
| AC-5: a large batch of one workspace does not block another | TASK-0002 | Postgres |
| AC-6: a placed order keeps its design | TASK-0003 | Postgres + E2E |
| AC-7: a workspace cannot reach another's files | TASK-0001, 0002 | integration |
| AC-8: a template without source and license cannot be imported | TASK-0001 | Go |

## Open Questions
- Who provides the photos of the T-shirt? Needed before merchants use this: front and
  back, flat, evenly lit, with the right to use them commercially. Development does
  not wait for them.
- Production storage is chosen when there is a production environment.
