# PZEP-0028: Views of a product, and a design editor with layers

## Status
Draft. Nothing of this is built.

## Date
2026-12-23

## Related Commit

## Requirement Sources
- Business: request of the project owner on 2026-12-23: see a product from all the sides
  and parts that it has, and edit designs mostly as in Photoshop
- Functional Requirements: [SRS-MOCKUP-001](../01-srs/mockup/SRS-MOCKUP-001-designs-mockups-and-print-files.md),
  which changes with the approval, see [Requirement changes](#requirement-changes)
- Builds on: [PZEP-0026](./PZEP-0026-mockup-platform.md)

## Summary
A product shows its design from more angles and close up, and can be printed in more places,
such as sleeves. The Design tab becomes an editor for the whole window with layers, text,
shapes, masks, adjustments and undo.

## Problem
- A side has two photos, both from straight ahead. Sleeves, neck and the side of a mug
  cannot be seen from another angle, and sleeves cannot be printed.
- A side takes one PNG that can only be moved, resized and turned. Any other change needs
  another program and a new upload.

## Goals
- Views that fit each product: angles, close-ups of parts, scenes.
- More places to print, each with its own print file.
- An editor with the everyday tools of Photoshop, on the real product.
- What the editor shows is what is printed.

## Non-Goals
- 3D that turns freely in the browser. Views are prepared photos.
- CMYK, spot colors, embroidery files, PSD export.
- Generated images, photos of people, video.
- Several people in one design at the same time.
- Connections to print partners.

## Part 1: Views And Print Places

| Product | Print places (new in bold) | Views (new in bold) |
|---|---|---|
| T-shirt | front, back, **left sleeve, right sleeve, inside neck** | flat front and back, worn front and back, **worn from the left and right, collar, sleeve hem, fabric** |
| Sweatshirt | front, back, **left sleeve, right sleeve** | as the T-shirt, **cuff** in place of the sleeve hem |
| Hoodie | front, back, **left sleeve, right sleeve, hood** | as the sweatshirt, **hood from the side, pocket** |
| Tote bag | front, **back** | flat, hanging, **back, handle, fabric** |
| Mug | left, right, **one print all around** | left, right, desk, **front with the handle hidden, from above** |
| Poster | front | wall, room, **corner and paper from the side** |

One photo can show several print places: a shirt from the left shows its front and its
left sleeve. Today a scene belongs to one side, so the model changes:

- A template has **views**. A view has a base photo, photos of colors, a kind (`angle`,
  `detail`, `scene`) and one or more **surfaces**.
- A surface is the part of a view that shows one print place: corners, mask, shading,
  displacement. The renderer runs its present steps once for each surface.
- The photo that the editor uses, and scenes, become views with one surface. Old template
  versions stay readable, so old revisions render as before.
- `print all around` of the mug is another place than `left` and `right`. Places name what
  they overlap, and a revision cannot use two that overlap.

A person chooses which views Generate makes. Main photos and one scene are chosen at first.
A T-shirt in six colors with every view would be about 60 images, too many to make each
time. Approval needs the main photo of each printed place in every color, the print files,
and nothing that is still running or failed. Today it needs every scene.

## Part 2: The Editor

### Screen
```text
+--------------------------------------------------------------------------+
| Back  Star Tee   Undo Redo   Zoom 100%   Saved        Generate   Approve |
+----+------------------------------------------------------+--------------+
| V  |  Front  Back  Left sleeve ...                        | Properties   |
| T  |                                                      |  of the      |
| U  |        product with the design, rulers, guides       |  selection   |
| C  |                                                      +--------------+
| B  |        Flat | On the product                         | Layers       |
| E  |                                                      |  text        |
| W  |                                                      |  star.png    |
+----+------------------------------------------------------+--------------+
| Views: flat, worn, left, right, collar, desk ...    colors: o o o o o    |
+--------------------------------------------------------------------------+
```

"Flat" shows the exact print area; "On the product" bends it as today. The strip below
shows the other views with the present design, made in the browser. On a phone the panels
are sheets, with move, resize, text and layers only.

### Tools

| Group | Tools | Slice |
|---|---|---|
| Canvas | zoom, pan, rulers, guides, grid, snapping, flat or on the product | 2 |
| Select, transform | click, box, several at once; move, scale with or without proportion, turn, flip, numbers in mm; align and distribute | 2 |
| Layers | image, order, rename, hide, lock, duplicate, group, opacity, 12 blend modes, copy to another side | 2 |
| History | undo and redo of every step, list of steps, drafts that save themselves | 2 |
| Text | fonts with Vietnamese letters, size, weight, spacing, line height, alignment, on an arc, outline | 3 |
| Shapes, color | rectangle, ellipse, line, polygon, star; fill, gradient, border; picker, eyedropper, colors of the store | 3 |
| Crop, mask | crop; mask by rectangle, ellipse, lasso and brush; clip to the layer below | 4 |
| Remove | magic wand with tolerance, remove a plain background, eraser | 4 |
| Adjust | brightness, contrast, levels, hue, saturation, invert, black and white, color overlay | 4 |
| Effects | shadow, outline, glow, blur; repeat as a pattern | 4 |
| Paint | brush with size, hardness and opacity | 4 |
| Not now | pen, clone and heal, free warp, PSD import, background removal for photos | later |

Tools change nothing in the uploaded file: a crop, mask or adjustment is a setting of the
layer and can be undone after a reload. Shortcuts are those of Photoshop where the browser
allows it: V, T, U, C, B, E, W, Ctrl+Z, Ctrl+J, Ctrl+G, `[` and `]`.

Every tool also works with the keyboard and number inputs, as the present editor does.

### Document
Each print place has a list of layers in one JSON document with a format version. A layer
has a type (`image`, `text`, `shape`, `paint`, `group`), its position in millimeters, and its
settings. Images are ids of designs of the store. Brush and lasso strokes are points, not
pixels. A document has at most 100 layers and 2 MB.

A draft belongs to a product and changes; a revision is a copy and never does. A draft has a
number that goes up with each save. A save with an old number is refused, so a second
browser tab cannot overwrite the first without a question.

### Who draws the print
The browser draws each place at 300 DPI, uploads the PNG through the present upload with its
checks, and the present renderer uses it. The document is stored beside it for later changes.

- Text, effects and blending exist once, so the editor and the print cannot differ.
- A place with one plain image skips this. The server uses the original file as today, so
  existing products do not change.
- A 12 x 16 inch print is 17.3 million pixels, more than some phones allow in one canvas.
  The export draws in strips.
- The drawn file always has 300 DPI, which would hide a small source. The server therefore
  computes the DPI of every image layer from the document and refuses as today.
- Fonts are files that we serve ourselves, with a license for commercial prints. The export
  waits for them; a font that does not load stops the export.

The core (document, commands, drawing) is TypeScript of our own without Angular, tested on
its own. No editor library is added.

## Affected Components
- Frontend: a full-window route for the editor in place of the present Design tab content
- Gateway: generated routes only
- Backend: `internal/mockup` (views, surfaces, drafts, documents)
- Worker: several surfaces for one photo
- Database: `mockup`
- Scripts: `scripts/mockup-templates` makes the new photos
- External Integration: none

## Runtime Flow

```mermaid
sequenceDiagram
  actor Merchant
  participant E as Editor
  participant M as Mockup API
  participant S as Object storage
  participant W as Mockup worker

  Merchant->>E: edits layers
  E->>M: SaveDraft(document, number)
  Merchant->>E: Generate
  E->>E: draw each place at 300 DPI
  E->>S: upload the PNG files
  W->>S: check them
  E->>M: CreateRevision(document, files)
  M->>M: check layers, places and DPI
  E->>M: RenderRevision(colors, views)
  W->>S: mockups and print files
```

## API Contract Changes
All additions, under `/mockup/v1`:

| Call | Change | Permission |
|---|---|---|
| `Template` | `views` with surfaces; places name what they overlap. `sides` stays | signed in |
| `GetDraft`, `SaveDraft` | new, one for each product | `store_config:read`, `store_config:update` |
| `CreateRevision` | optional `document` | `store_config:update` |
| `RenderRevision` | optional `views`; without it, the first choice above | `store_config:update` |
| `Render` | `view`; `scene` stays filled for scenes | |
| `ListDesigns` | leaves out files that the editor drew | `store_config:read` |

## DB Contract Changes
Database `mockup`:

| Table | Change |
|---|---|
| `mockup_template_views`, `mockup_view_surfaces` | new; existing sides and scenes are copied into them |
| `design_drafts` | new: tenant, store, product, template, document, number, time. Unique `(tenant_id, store_id, product_id)` |
| `design_revisions` | `document` |
| `designs` | `kind`: `uploaded` or `drawn` |
| `render_jobs` | `view` |

Designs that a draft or a kept revision uses are not deleted by the cleanup.

## Event Contract Changes
- None.

## Permission Changes
- None.

## Error Codes
- `InvalidArgument`: unknown layer type or font, too many layers, overlapping places,
  a design of another store.
- `FailedPrecondition`: DPI too low, a drawn file with another size than the print place.
- `Aborted`: the draft was changed elsewhere.

## Data Ownership
- Owner component: Mockup. Backoffice keeps only the approved revision id, as today.

## Security Considerations
- The document comes from a browser. The server reads it strictly, limits its size, and
  accepts only designs of the same tenant and store.
- Text of a merchant is drawn on a canvas or shown as text, never as HTML.
- A merchant could upload another picture than the document describes. It is their own
  product, and the mockup shows what is printed, since both come from the same file.

## Observability
- Logs: refused documents with the reason, without their text.

## Alternatives Considered

### The server draws the layers
- Pro: works without a browser, for example for a name on each order.
- Con: fonts, blending and effects would exist in Go and TypeScript and slowly differ.
- It can be added later for text only, since the document has everything it needs.

### An editor library (Fabric.js, Konva) or a paid editor
- Pro: selection and transforms are ready.
- Con: millimeters, bending on fabric, masks and undo would still be ours, and a new
  dependency needs its own decision. The present stage already moves, resizes and turns.

### A 3D model in the browser
- Pro: any angle.
- Con: large files, and cloth looks less real than the prepared photos.

## Slices
Each one can be used by itself and ends with tests, a browser run and pictures.

| Slice | Content | Done when |
|---|---|---|
| 1 Views | model, renderer with surfaces, sleeves, tote back, mug all around, angles and close-ups for six products, choice of views | a sleeve print is seen from the side and has its own print file |
| 2 Editor core | full-window screen, document, layers, transforms, history, drafts, export | three images with blend modes print exactly as shown |
| 3 Text and shapes | text, arcs, fonts, shapes, colors | a Vietnamese text on an arc prints as shown |
| 4 Pixels | crop, masks, wand, eraser, brush, adjustments, effects, patterns | a design with a white background is cleaned and printed without leaving the editor |
| 5 Later | the "Not now" row, by demand | |

Inside neck and hood come at the end of slice 1; they need new patterns in the scripts. Their
photos are rendered while slice 2 is written: ten photos took about 45 minutes for the scenes.

## Requirement Changes
SRS-MOCKUP-001 would say:

- "One side has at most one design" becomes: a print place has a document with layers, and
  two places that overlap cannot both be used.
- "All images are ready" becomes: the main photo of each printed place in every color and
  the print files are ready, and no chosen image is missing.
- New: every image layer must have the minimum resolution.

## Test Plan
- Unit: commands and undo, transforms, hit tests, adjustments and blend modes against known
  pixels; document checks in Go.
- Integration: migration of existing templates, old revisions with equal hashes, drafts with
  a conflict, several surfaces.
- E2E: each "Done when" above in Chromium; the exported file compared with the editor.
- Manual QA: Safari and Firefox, a phone, a document of 100 layers, frame time while dragging.

## Acceptance Criteria Mapping

| AC | Slice | Test |
|---|---|---|
| AC-1: a view shows two print places at once | 1 | Integration, E2E |
| AC-2: products made before render the same images | 1, 2 | Integration |
| AC-3: a chosen view is made and the others are not | 1 | E2E |
| AC-4: every step can be undone, and a draft survives a reload | 2 | Unit, E2E |
| AC-5: the print file equals the flat view of the editor | 2, 3, 4 | E2E |
| AC-6: a second tab does not overwrite a draft silently | 2 | Integration, E2E |
| AC-7: a small image is refused, also inside a drawn file | 2 | Integration |
| AC-8: a member of another workspace reaches no draft | 2 | Integration |

## Risks
- A sleeve seen from the side bends more than today's 100 pixels. Slice 1 measures this first;
  the limit may rise, or strongly curved places get more than one quad.
- The new photos may add about 35 MB to the 26 MB in `deployments/mockup-templates`.
- Large documents on weak computers. The editor works on previews and uses full files only
  for the export.

## Open Questions
- May the photos stay in the repository at about 60 MB, or move to storage?
