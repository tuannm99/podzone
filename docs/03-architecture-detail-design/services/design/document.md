# Design Document

Parent: [Design Service](./README.md). The type is in `internal/design/domain/document.go` and, for
the editor, in `frontend-v2/src/app/features/backoffice/design/editor/core/document.ts`; what a
layer shows is in `art.go` and `core/art.ts`. Both sides must change together.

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
- A `text` or `shape` layer has the same position fields, and the object below in place of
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

- `kind` is `rectangle`, `ellipse`, `line`, `polygon` or `star`. `corner` is the radius of the corners
  of a rectangle in millimeters, `points` the corners of a polygon or the tips of a star, `inner` the
  inner radius of a star as a part of the outer one.
- The border is inside of the shape. `fill` and `border` can be `null`.

A `fill` is `solid`, `linear` or `radial`, with 2 to 5 stops. Colors are `#rrggbb` in small letters.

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
  makes the side a drawn one.
- Any other side is drawn by the editor over the whole print area at 300 DPI, in strips, with the
  same code that draws the screen. The browser uploads the PNG, and it passes the checks of
  every upload.
- A drawn file always has 300 DPI. `PublishDraft` therefore checks the resolution of every visible
  picture in the document, and the size of the drawn file. Text and shapes have no resolution.
- The server does not compare a drawn file with the document. The mockup and the print come from the
  same file, so what is approved is what is printed.
