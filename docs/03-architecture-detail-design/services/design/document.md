# Design Document

Parent: [Design Service](./README.md). The type is in `internal/design/domain/document.go` and, for
the editor, in `frontend-v2/src/app/features/backoffice/design/editor/core/document.ts`; what a
layer shows is in `art.go` and `core/art.ts`, and what changes its pixels in `pixels.go` and
`core/settings.ts`. Both sides must change together.

One JSON document holds the design of a product. The API takes it as a string, so that it is
checked as a whole and stored as it was sent.

```json
{
  "version": 1,
  "places": {
    "front": {
      "guides": [{ "axis": "x", "at": 152.4 }],
      "layers": [
        {
          "id": "5c0e…", "type": "image", "name": "sun",
          "hidden": false, "locked": false, "opacity": 1, "blend": "multiply",
          "designId": "…", "x": 152.4, "y": 180, "width": 250, "height": 250,
          "rotation": 20, "flipX": false, "flipY": false
        }
      ]
    }
  }
}
```

- `places` are the sides of the template. Lengths are millimeters from the top left corner of
  the print area.
- `layers` go from bottom to top. `x` and `y` are the center of a layer, `width` and `height` its
  size before it is turned. `rotation` is clockwise in degrees.
- A `group` has `layers` in place of the fields of a picture.
- A `text`, `shape` or `paint` layer has the same position fields, and the object below in place of
  `designId`.
- `blend` is one of `normal`, `multiply`, `screen`, `overlay`, `darken`, `lighten`, `color-dodge`,
  `color-burn`, `hard-light`, `soft-light`, `difference`, `exclusion`, as in CSS.
- `locked` and `guides` matter only in the editor.

### Text

```json
"text": {
  "content": "Cà phê\nSài Gòn", "font": "lobster", "weight": 400, "italic": false,
  "align": "center", "letterSpacing": 0, "lineHeight": 1.2, "arc": 140,
  "fill": { "kind": "linear", "angle": 90,
            "stops": [{ "at": 0, "color": "#d62828" }, { "at": 1, "color": "#f77f00" }] },
  "outline": { "width": 0.05, "color": "#ffffff" }
}
```

- The text fills the box of its layer, so its size is not in the text. Spacing, line height and the
  outline are parts of the size of the font.
- `arc` is how many degrees of a circle the widest line covers, up to 350. A negative arc opens
  upwards.
- `font` is a folder in `frontend-v2/public/fonts`. The list is in `core/fonts.json` and in
  `art.go`; a test compares them. A font stays forever, since saved designs use it.
- 500 characters at most.

### Shape

```json
"shape": { "kind": "star", "corner": 0, "points": 5, "inner": 0.5,
           "fill": { "kind": "solid", "color": "#1a1a1a" }, "border": { "width": 2, "color": "#ffffff" } }
```

- `kind` is `rectangle`, `ellipse`, `line`, `polygon`, `star` or `path`. `corner` is the radius of the corners
  of a rectangle in millimeters, `points` the corners of a polygon or the tips of a star, `inner` the
  inner radius of a star as a part of the outer one.
- The border is inside of the shape. `fill` and `border` can be `null`.
- A `path` of the pen also has `"path": { "closed": false, "nodes": [0, 0.5, 0, 0.5, 0.3, 0, …] }`, and
  no other kind has it. Each of the 1 to 200 nodes has six numbers, as parts of the box: its position,
  the end of the handle before it, and the end of the handle after it. The border of an open path is on
  both sides of it, so the path is drawn half a border inside of the box.

A `fill` is `solid`, `linear` or `radial`, with 2 to 5 stops. Colors are `#rrggbb` in small letters.

### Paint

```json
"paint": { "width": 304.8, "height": 406.4,
           "strokes": [{ "points": [10, 10, 60, 22.5], "size": 10, "hardness": 0.8,
                         "opacity": 1, "color": "#ffd166", "erase": false }] }
```

Points are x, y, x, y in millimeters from the top left corner of the layer. `width` and `height` are
its size when it was made, so that strokes grow with it. A stroke with `erase` takes away what is
under it in the same layer. At most 1000 strokes with 2000 points each.

### Settings that change pixels

Every layer but a group can have these. A missing one changes nothing. The uploaded file stays as
it is.

| Field | Content |
|---|---|
| `crop` | pictures only: `left`, `top`, `right`, `bottom`, the parts that are cut from each side. The box of the layer is what is left |
| `retouch` | pictures only: 1 to 500 lines that copy a part of the picture over another one. `kind` is `clone` or `heal`, which keeps the light and color around the line. `points` and `brush` are like those of a mask, and `shiftX` and `shiftY` go from a point to the one that is copied |
| `mask` | 1 to 500 steps, done in order. `op` is `only` (keep what is in it), `add` (bring back) or `cut` |
| `adjust` | `brightness`, `contrast`, `saturation` from -100 to 100, `hue` in degrees, levels `black`, `white` and `gamma`, `invert`, and `overlay` with a color and an amount |
| `warp` | 32 numbers from -1 to 2: the 4 x 4 control points of a Bézier surface as x, y, x, y, row by row, as parts of the box |
| `effects` | `blur`, `outline`, `shadow` and `glow`, in millimeters. A shadow turns with its layer |
| `pattern` | repeats the layer over the print area, with `gapX`, `gapY` and a `shift` of every other row |
| `clip` | `true` shows the layer only where the next lower layer without `clip` is |

```json
"mask": [
  { "op": "only", "kind": "ellipse", "area": { "x": 0.1, "y": 0.1, "width": 0.8, "height": 0.8 } },
  { "op": "add", "kind": "lasso", "points": [0, 0, 0.5, 0, 0.5, 0.5] },
  { "op": "cut", "kind": "brush", "points": [0.2, 0.2], "brush": { "size": 0.05, "hardness": 0.8 } },
  { "op": "cut", "kind": "wand", "wand": { "x": 0.01, "y": 0.01, "tolerance": 12, "everywhere": false } },
  { "op": "only", "kind": "subject", "area": { "x": 0.02, "y": 0.02, "width": 0.96, "height": 0.96 } }
]
```

- Positions in a mask are parts of the layer before it is cropped, so they stay on the same spot
  of the picture. The other kind of `area` is `rectangle`.
- A `wand` takes what has the color of its point, and works only on pictures.
- A `subject` is what a photo shows inside of its `area`. It works only on pictures.
- The order is: retouch, crop and mask, colors, warp, blur, outline, glow, shadow, pattern, clip, opacity and blend
  mode.

Limits: 2 MB, 100 layers, groups 5 deep, 20 places, 100 guides for each place. Unknown fields and
types are refused.

## Drawing

- Layers blend with each other, not with the product, because the print file has a transparent
  background.
- The layers of a group with the blend mode `normal` blend with what is below the group, like "Pass
  Through" in Photoshop. A group with another mode is drawn alone first.
- What is outside of the print area is not printed.

## Who Draws

- A side with one visible picture that is only moved, resized and turned is not drawn. Mockup gets
  the original file, so the print has all its pixels. Any other setting, such as another opacity,
  or a crop, makes the side a drawn one.
- Any other side is drawn by the editor over the whole print area at 300 DPI, in strips, with the
  same code that draws the screen. The browser uploads the PNG, and it passes the checks of
  every upload.
- A drawn file always has 300 DPI. `PublishDraft` therefore checks the resolution of every visible
  picture in the document, and the size of the drawn file. What is cropped does not count.
  Text, shapes and strokes have no resolution. A warped picture counts as large as its control points
  reach.
- A wand and a subject find their region in the preview of the picture, reduced to 1000 pixels, for the screen and
  for the print. So both take the same. The pixels of the original then decide where the edge is.
- The server does not compare a drawn file with the document. The mockup and the print come from the
  same file, so what is approved is what is printed.
