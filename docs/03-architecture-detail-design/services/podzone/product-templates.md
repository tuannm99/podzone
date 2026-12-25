# Product templates

Parent: [The podzone service](./README.md#product-templates). A template is a blank product: its photos, the places for a
print, and its colors. Each is a folder in `deployments/mockup-templates`, and `catalog import <folder>...` publishes
them. Docker dev and the setup job in Kubernetes do that.

A product can also be made on the page at `platform.<base domain>`, without a folder. The rules below are the same there, but the
page cuts a photo to its size, makes `shading` and `displacement` from it, and needs no masks. See
[PZEP-0071](../../../09-pzep/PZEP-0071-page-for-blank-products.md).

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

The six in the repository are a T-shirt, sweatshirt, hoodie, tote bag, mug and poster. They are 3D renders of our own, made
by [`scripts/mockup-templates`](../../../../scripts/mockup-templates/README.md), not photos. Clothes can also be printed on the
sleeves, the T-shirt inside the neck and the hoodie on the hood; the mug on two sides or all around.
