"""Turns the rendered layers into the folders that `mockup-templates import` takes."""

import json
import os
import sys
from PIL import Image

INCH = 25.4
WHITE, BLACK, GREY, NAVY, RED, GREEN = [
    {"name": n, "hex": h}
    for n, h in (
        ("White", "#ffffff"),
        ("Black", "#1e1e21"),
        ("Grey", "#a7a9ac"),
        ("Navy", "#27324f"),
        ("Red", "#b3202c"),
        ("Green", "#2f6b45"),
    )
]
APPAREL = [WHITE, BLACK, GREY, NAVY, RED, GREEN]
# product: name, type, colors, and the print area of each side in inches
PRODUCTS = {
    "t-shirt": ("T-shirt", "T-Shirt", APPAREL, {"front": (12, 16), "back": (12, 16)}),
    "sweatshirt": ("Sweatshirt", "Sweatshirt", APPAREL, {"front": (12, 16), "back": (12, 16)}),
    "hoodie": ("Hoodie", "Hoodie", APPAREL, {"front": (12, 12), "back": (12, 16)}),
    "tote-bag": (
        "Tote bag",
        "Tote bag",
        [{"name": "Natural", "hex": "#efe6d2"}, WHITE, BLACK, NAVY],
        {"front": (10, 12)},
    ),
    "mug": ("Mug 11 oz", "Mug", [WHITE, BLACK, NAVY, RED], {"left": (3, 3), "right": (3, 3)}),
    "poster": ("Poster 12 x 18 in", "Poster", [WHITE], {"front": (12, 18)}),
}
# Colors with their own photo, where one was rendered; the others are a tint.
PHOTOS = {"Black": "dark", "Navy": "navy", "Red": "red"}
source, target = sys.argv[1:3]
for product, (name, kind, colors, sides) in PRODUCTS.items():
    folder = os.path.join(target, product)
    os.makedirs(folder, exist_ok=True)
    photos = {
        c["name"]: PHOTOS[c["name"]]
        for c in colors
        if c["name"] in PHOTOS
        and all(
            os.path.exists(os.path.join(source, product, f"{s}-{PHOTOS[c['name']]}.png")) for s in sides
        )
    }
    manifest = {
        "key": "sample-" + product,
        "name": name,
        "productType": kind,
        "source": "Rendered by the Podzone project; see scripts/mockup-templates",
        "license": "Part of the Podzone project",
        "sides": [],
        "colors": [],
    }
    for side, (w, h) in sides.items():
        layer = lambda n: Image.open(os.path.join(source, product, f"{side}-{n}.png"))
        info = json.load(open(os.path.join(source, product, side + ".json")))
        layer("white").convert("RGB").save(
            os.path.join(folder, side + "-base.jpg"), quality=90, subsampling=0, optimize=True
        )
        for n in photos.values():
            layer(n).convert("RGB").save(
                os.path.join(folder, f"{side}-{n}.jpg"), quality=90, subsampling=0, optimize=True
            )
        layer("shading").convert("L").save(
            os.path.join(folder, side + "-shading.jpg"), quality=88, optimize=True
        )
        for n in ("mask", "displacement"):
            layer(n).convert("L" if n == "mask" else "RGB").save(
                os.path.join(folder, f"{side}-{n}.png"), optimize=True
            )
        manifest["sides"].append(
            {
                "name": side,
                "base": side + "-base.jpg",
                "mask": side + "-mask.png",
                "shading": side + "-shading.jpg",
                "displacement": side + "-displacement.png",
                "displacementPx": round(info["px"], 2),
                "printArea": {
                    "corners": [{"x": round(x), "y": round(y)} for x, y in info["corners"]],
                    "widthMm": round(w * INCH, 1),
                    "heightMm": round(h * INCH, 1),
                },
            }
        )
    for c in colors:
        photo = photos.get(c["name"])
        manifest["colors"].append({**c, "bases": {s: f"{s}-{photo}.jpg" for s in sides}} if photo else c)
    with open(os.path.join(folder, "manifest.json"), "w") as f:
        json.dump(manifest, f, indent=2)
        f.write("\n")
