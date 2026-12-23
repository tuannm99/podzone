# PZEP-0028: Views of a product, and a design editor that guests can try

## Status
Implemented on 2026-12-23, slices 1 to 7. Approved by the project owner on the same day.

The manual checks in Safari, in Firefox and on a phone are still open.

## Date
2026-12-23

## Related Commit

## Requirement Sources
- Business: request of the project owner on 2026-12-23: see a product from all the sides
  and parts that it has, edit designs mostly as in Photoshop, keep designing in a service of
  its own, and let the public try it for about 30 minutes
- Functional Requirements: [SRS-MOCKUP-001](../01-srs/mockup/SRS-MOCKUP-001-designs-mockups-and-print-files.md),
  which changes with the approval, see [Requirement changes](#requirement-changes)
- Architecture: [ADR-0010](../08-adr/ADR-0010-design-service-and-guest-sessions.md), accepted
- Builds on: [PZEP-0026](./PZEP-0026-mockup-platform.md)

## Summary
A product shows its design from more angles and close up, and can be printed in more places,
such as sleeves. The Design tab becomes an editor for the whole window with layers, text,
shapes, masks, adjustments and undo. Designing moves to a service of its own, and visitors
without an account can try the editor for 30 minutes.

## Problem
- A side has two photos, both from straight ahead. Sleeves, neck and the side of a mug
  cannot be seen from another angle, and sleeves cannot be printed.
- A side takes one PNG that can only be moved, resized and turned. Any other change needs
  another program and a new upload.
- Nobody can see the editor before they have an account, a workspace and a store.

## Goals
- Views that fit each product: angles, close-ups of parts, scenes.
- More places to print, each with its own print file.
- An editor with the everyday tools of Photoshop, on the real product.
- What the editor shows is what is printed.
- Visitors try the editor without an account, and without a cost for the stores.

## Non-Goals
- 3D that turns freely in the browser. Views are prepared photos.
- CMYK, spot colors, embroidery files, PSD export.
- Generated images, photos of people, video.
- Several people in one design at the same time.
- Orders, print files or stored files for guests.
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
- A surface is the part of a view that shows one print place: corners, mask,
  displacement. The renderer tints the photo once and puts ink on each surface. Shading belongs
  to the view, since the light falls on the photo as a whole.
- The photo that the editor uses, and scenes, become views with one surface. Old template
  versions stay readable, so old revisions render as before.
- `print all around` of the mug is another place than `left` and `right`. Places name what
  they overlap, and a revision cannot use two that overlap.

### As Built
- The sleeve hem of the T-shirt is seen in the photo of the sleeve and has none of its own.
- A close-up enlarges the print area far beyond the photo. The renderer draws only the part that
  shows, so memory stays the same.
- The largest shift of the new photos is below the limit of 100 pixels, so the limit stays and no
  place needs more than one quad.

### Which Views Are Made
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
| Canvas | zoom, pan, rulers, guides, grid, snapping, flat or on the product | 3 |
| Select, transform | click, box, several at once; move, scale with or without proportion, turn, flip, numbers in mm; align and distribute | 3 |
| Layers | image, order, rename, hide, lock, duplicate, group, opacity, 12 blend modes, copy to another side | 3 |
| History | undo and redo of every step, list of steps, drafts that save themselves | 3 |
| Text | fonts with Vietnamese letters, size, weight, spacing, line height, alignment, on an arc, outline | 5 |
| Shapes, color | rectangle, ellipse, line, polygon, star; fill, gradient, border; picker, eyedropper, colors of the store | 5 |
| Crop, mask | crop; mask by rectangle, ellipse, lasso and brush; clip to the layer below | 6 |
| Remove | magic wand with tolerance, remove a plain background, eraser | 6 |
| Adjust | brightness, contrast, levels, hue, saturation, invert, black and white, color overlay | 6 |
| Effects | shadow, outline, glow, blur; repeat as a pattern | 6 |
| Paint | brush with size, hardness and opacity | 6 |
| More | pen, clone and heal, free warp, PSD import, background removal for photos | 7 |

Tools change nothing in the uploaded file: a crop, mask or adjustment is a setting of the
layer and can be undone after a reload. Shortcuts are those of Photoshop where the browser
allows it: V, T, U, P, C, B, E, W, J, S, Ctrl+Z, Ctrl+J, Ctrl+G, `[` and `]`.

Every tool also works with the keyboard and number inputs, as the present editor does.

### As Built In Slice 3
- The route is `/t/{tenant}/backoffice/products/{product}/design`. The Design tab of a product shows
  its images, the print files and the approval.
- A place with one image that is not only moved, resized and turned is drawn as well, for example
  with another opacity.
- A group with the blend mode Normal passes the modes of its layers through, as Photoshop does by
  default.
- The browser starts the images with `RenderRevision` after `PublishDraft`, as before. Design does not
  need to know colors and views.
- A document with a small image can be saved. Generate refuses it.
- Drawn files are deleted after a day, since the revision has its own copy.
- A product that was designed before opens with its last revision as layers.
- Text and pixel tools (T, U, C, B, E, W) come with slices 5 and 6.

### As Built In Slice 5
- 16 font families with Vietnamese letters, 2.3 MB in `frontend-v2/public/fonts`. A browser loads only
  those of a design. Their licenses are next to them.
- Text is typed in the panel on the right, not on the product. A handle on the stage scales it, also
  without its proportions.
- Each letter of a curved or spaced text is placed alone. Letters made of several characters, as in
  Vietnamese, stay whole.
- Colors offered again are those used in this design. A list of colors of the store is not built.
- The eyedropper appears only in browsers that have one (Chrome, Edge).
- Generate waits for the fonts and stops with a message if one does not load.

### As Built In Slice 6
- The magic wand and "Remove background" are steps of the mask, like the shapes, the lasso and the
  eraser. Each step can be changed or removed later in the panel.
- "Remove background" takes away what has the color of a corner and touches it. It is for plain
  backgrounds, not for photos.
- Pixels at the edge that are mixed with the background become partly transparent and get the color
  of the object, so no light line is left on a dark shirt.
- The eraser writes into the mask of a picture, text or shape, and into the strokes of a paint
  layer. With Alt it brings back.
- The brush makes a layer of its own, or goes on in the selected paint layer.
- A shadow turns with its layer. There is no common light for all layers.
- Changed layers are drawn once and kept until a setting changes. The print does the same, so an
  effect does not make every strip slow.
- The bar below the tools is always there, so that the design does not jump when a tool is chosen.

### As Built In Slice 7
- Everything runs in the browser, for guests too. No service from outside and no new library is
  used, and the server only checks the new settings.
- The pen makes a shape with a fill or a line, or a mask of the selected layer. Points and handles of
  a selected path can be moved, added, removed, bent and straightened. A path has at most 200 points.
- Clone copies another part of the same picture. Heal does too, but keeps the light and color around
  the line. Without a source, heal looks for a part whose surroundings are alike. It cannot invent
  what is nowhere in the picture.
- A warp moves the 16 points of a net, with seven ready-made forms. It works on every layer that is
  not a group. The eraser, masks and the pointer follow the bent layer. The resolution that is
  checked before a print counts the size that the net reaches.
- "Cut out the subject" separates colors in a box from those around it (GrabCut), and then decides
  about hair and soft edges from the full picture. It takes one to two seconds. It is good when the
  subject has other colors than the background. Where they are alike, parts go missing, and the
  eraser with "Bring back" repairs them. It does not know what a person or an animal is.
- A PSD becomes a group with one picture for each layer. Kept are names, order, groups, opacity,
  hidden layers, clipping, 12 blend modes and masks of pixels. Texts become pictures. Layer styles,
  adjustment layers and shapes without pixels are left out, and the editor says so. Only RGB and gray
  with 8 bits are read, at most 300 MB; CMYK, 16 bits and PSB are refused with a reason.
- Photos can be uploaded as JPEG or WebP. The browser makes a PNG of them, with at most 4500 pixels
  on the longer side.

## Part 3: A Service For Designs
| | Design (new) | Mockup |
|---|---|---|
| Owns | uploaded files and their check, documents, drafts, guest sessions, fonts | templates, views, revisions, mockups, print files |
| Load | many small requests, public | few heavy jobs, stores only |
| Processes | `cmd/design`, `cmd/design-worker` | as today |

Generate goes to Design. It checks the document, then hands the finished art to Mockup over
gRPC with the token of the user. Mockup copies the files, makes the revision and renders.
Approval stays between Backoffice and Mockup.

## Part 4: Guests
1. A visitor opens `/design`, chooses a product and starts. No form comes first.
2. Design answers with a token for 30 minutes. The time runs from the start and is not
   extended by activity; it is a setting. The editor shows the time that is left and warns
   5 minutes before the end.
3. All tools work. Pictures of the guest stay in the browser and are not uploaded.
4. Previews in all views and colors are drawn in the browser, at most 1000 pixels, with a
   Podzone mark. Files for print, approval and orders are for stores.
5. At the end the editor becomes read-only and offers an account. The work stays in the
   browser for 24 hours. After signing up and choosing a store, one step uploads it as a draft.

| Limit for guests | Value (settings) |
|---|---|
| Time of a session | 30 minutes |
| New sessions from one address | 6 in an hour, enforced at the gateway |
| Size of a picture | 20 MB, 25 million pixels |

A guest can start again after the end, or remove the mark with effort, since both happen in
their browser. This costs us only template photos, whose URLs end with the session. The mark is
an invitation and not a protection.

### As Built In Slice 4
- The visitor presses Start and then chooses the product, because the token that starts the time is
  also what opens the list of products.
- `/design` begins a session through APISIX, where the limit is. The other calls go to the gRPC
  gateway like those of the rest of the web app.
- A reload goes on with the session. After the end a reload shows only what is kept and until
  when, since the token no longer opens the photos.
- Starting again deletes the design of the last trial, after saying so.
- Photo addresses may work up to 15 minutes longer than the session, like every signed address.
- The store screens offer to take the design over. That makes a draft product without variants.
  A second try goes on where a failed one stopped, and does not make a second product.
- `design` logs started sessions. Ended sessions and new accounts are not counted: nothing tells the
  server about them.

## Part 5: Drawing And Data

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
- Frontend: the editor as a part that loads by itself, used by the store route and by the
  public route `/design`; the Design tab of a product opens it
- Gateway: generated routes, limit for new guest sessions
- Backend: `internal/design` (new), `internal/mockup` (views, surfaces, art of revisions)
- Worker: `design-worker` checks files; `mockup-worker` draws several surfaces on a photo
- Database: `design` (new), `mockup`
- Scripts: `scripts/mockup-templates` makes the new photos
- External Integration: none

## Runtime Flow

```mermaid
sequenceDiagram
  actor Merchant
  participant E as Editor
  participant D as Design API
  participant S as Object storage
  participant M as Mockup API
  participant W as Mockup worker

  Merchant->>E: edits layers
  E->>D: SaveDraft(document, number)
  Merchant->>E: Generate
  E->>E: draw each place at 300 DPI
  E->>S: upload the PNG files, which Design checks
  E->>D: PublishDraft(files)
  D->>D: check layers, places and DPI
  D->>M: CreateRevision(art)
  M->>S: copy the art
  E->>M: RenderRevision(colors, views)
  W->>S: mockups and print files
  E->>M: GetRevision until all images are ready
```

## API Contract Changes
`DesignService`, new, under `/design/v1`:

| Call | Permission |
|---|---|
| `CreateGuestSession` | none; limited at the gateway |
| `CreateDesignUpload`, `CompleteDesignUpload`, `ListDesigns`, `GetDesign` | as today in Mockup, from where they move |
| `GetDraft`, `SaveDraft` | `store_config:read`, `store_config:update` |
| `PublishDraft` | `store_config:update` |

`MockupService`:

| Call | Change |
|---|---|
| `ListTemplates`, `GetTemplate` | `views` with surfaces; places name what they overlap. A guest token is enough |
| the four design calls | removed after the editor uses `DesignService` |
| `CreateRevision` | gRPC only; takes art. A placement in answers has a link to the preview of its copy |
| `RenderRevision` | optional `views`; without it, the first choice above |
| `Render` | `view` in place of `scene` |

`CheckRevision` and the GraphQL of Backoffice stay as they are.

## DB Contract Changes
Database `design`, new:

| Table | Content |
|---|---|
| `designs` | moved from `mockup`, with the state of their check. `drawn` marks files that the editor made |
| `design_drafts` | tenant, store, product, template, document, number, time. Unique `(tenant_id, store_id, product_id)` |
| `design_versions` | the document of each revision, by revision id |

Database `mockup`:

| Table | Change |
|---|---|
| `mockup_template_views`, `mockup_view_surfaces` | new; existing sides and scenes are copied into them |
| `design_placements` | keys, size and SHA-256 of the copied art. The design id stays as a plain text, since it is a part of the hash by which old images are found |
| `render_jobs` | `view` |
| `designs` | not used any more. A later migration drops it: an environment may skip slice 1, and `design-admin move-designs` must still read it |

Guest sessions need no table: the token is signed and carries its end. Files that a draft
uses are not deleted by the cleanup.

## Event Contract Changes
- None.

## Permission Changes
- None.

## Error Codes
- `InvalidArgument`: unknown layer type or font, too many layers, overlapping places,
  a design of another store.
- `FailedPrecondition`: DPI too low, a drawn file with another size than the print place.
- `Aborted`: the draft was changed elsewhere.
- `Unauthenticated`: the guest session has ended.
- `ResourceExhausted`: too many guest sessions from one address.

## Data Ownership
- Owner component: Design for files, documents and drafts; Mockup for templates, revisions and
  images. Backoffice keeps only the approved revision id, as today.

## Security Considerations
- A guest token has an issuer and audience of its own. Every other service refuses it, and
  Mockup accepts it for the two template calls only. A test covers every other call.
- Guests upload nothing, so we neither host nor check strange files for them.
- A draft of a guest is checked like any other input when a store takes it over.
- The document comes from a browser. The server reads it strictly, limits its size, and
  accepts only designs of the same tenant and store.
- Text of a merchant is drawn on a canvas or shown as text, never as HTML.
- A merchant could upload another picture than the document describes. It is their own
  product, and the mockup shows what is printed, since both come from the same file.

## Observability
- Logs: refused documents with the reason, without their text.
- Metrics: guest sessions started, ended, and turned into accounts.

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
| 1 Service | `internal/design`, its worker and database; files move out of Mockup; no change on the screen | today's browser scenarios pass, and old products keep their images |
| 2 Views | surfaces, sleeves, tote back, mug all around, angles and close-ups for six products, choice of views | a sleeve print is seen from the side and has its own print file |
| 3 Editor core | full-window screen, document, layers, transforms, history, drafts, export | three images with blend modes print exactly as shown |
| 4 Guests | public route, session, limits, browser previews, take-over by a store | a visitor designs a mug, signs up, and finds it as a draft in the store |
| 5 Text and shapes | text, arcs, fonts, shapes, colors | a Vietnamese text on an arc prints as shown |
| 6 Pixels | crop, masks, wand, eraser, brush, adjustments, effects, patterns | a design with a white background is cleaned and printed without leaving the editor |
| 7 More tools | the row "More" | a photo and a Photoshop file are edited with each tool and print as shown |

Inside neck and hood come at the end of slice 2; they need new patterns in the scripts. Its
photos are rendered while slice 3 is written: ten photos took about 45 minutes for the scenes.

## Requirement Changes
SRS-MOCKUP-001 would say:

- "One side has at most one design" becomes: a print place has a document with layers, and
  two places that overlap cannot both be used.
- "All images are ready" becomes: the main photo of each printed place in every color and
  the print files are ready, and no chosen image is missing.
- New: every image layer must have the minimum resolution.
- New: a visitor without an account can use the editor for a limited time, with previews but
  without print files, and can take the work into a store after signing up.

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
| AC-1: a view shows two print places at once | 2 | Integration, E2E |
| AC-2: products made before render the same images | 1, 2, 3 | Integration |
| AC-3: a chosen view is made and the others are not | 2 | E2E |
| AC-4: every step can be undone, and a draft survives a reload | 3 | Unit, E2E |
| AC-5: the print file equals the flat view of the editor | 3, 5, 6 | E2E |
| AC-6: a second tab does not overwrite a draft silently | 3 | Integration, E2E |
| AC-7: a small image is refused, also inside a drawn file | 3 | Integration |
| AC-8: a member of another workspace reaches no draft | 3 | Integration |
| AC-9: a guest designs without an account and is stopped after 30 minutes | 4 | E2E |
| AC-10: a guest token opens templates and nothing else | 4 | Integration |
| AC-11: the work of a guest becomes a draft after signing up | 4 | E2E |
| AC-12: Mockup away: drafts still save; Design away: approval still works | 1, 3 | E2E |
| AC-13: a Photoshop file looks the same as in Photoshop, as far as a design has its settings | 7 | Unit; E2E, compared with another reader |

## Risks
- Large documents on weak computers. The editor works on previews and uses full files only
  for the export.

## Decisions
Answered by the project owner on 2026-12-23:

- Guests get previews from the browser only, small and with a mark, and no print files.
- The photos stay in the repository, at about 70 MB after slice 2.
