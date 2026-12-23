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
FRONT, BACK, SLEEVE, LONG_SLEEVE = (12, 16), (12, 16), (4, 4), (4, 14)
# product: name, type, colors, and its places for a print: the size in inches and the photo of the editor
PRODUCTS = {
    "t-shirt": (
        "T-shirt",
        "T-Shirt",
        APPAREL,
        {
            "front": (FRONT, "front"),
            "back": (BACK, "back"),
            "left-sleeve": (SLEEVE, "left-sleeve"),
            "right-sleeve": (SLEEVE, "right-sleeve"),
            "inside-neck": ((3, 1.5), "collar"),
        },
    ),
    "sweatshirt": (
        "Sweatshirt",
        "Sweatshirt",
        APPAREL,
        {
            "front": (FRONT, "front"),
            "back": (BACK, "back"),
            "left-sleeve": (LONG_SLEEVE, "left-sleeve"),
            "right-sleeve": (LONG_SLEEVE, "right-sleeve"),
        },
    ),
    "hoodie": (
        "Hoodie",
        "Hoodie",
        APPAREL,
        {
            "front": ((12, 12), "front"),
            "back": (BACK, "back"),
            "left-sleeve": (LONG_SLEEVE, "left-sleeve"),
            "right-sleeve": (LONG_SLEEVE, "right-sleeve"),
            "hood": ((4, 4), "hood"),
        },
    ),
    "tote-bag": (
        "Tote bag",
        "Tote bag",
        [{"name": "Natural", "hex": "#efe6d2"}, WHITE, BLACK, NAVY],
        {"front": ((10, 12), "front"), "back": ((10, 12), "back")},
    ),
    "mug": (
        "Mug 11 oz",
        "Mug",
        [WHITE, BLACK, NAVY, RED],
        {"left": ((3, 3), "left"), "right": ((3, 3), "right"), "around": ((8.5, 3), "front")},
    ),
    "poster": ("Poster 12 x 18 in", "Poster", [WHITE], {"front": ((12, 18), "front")}),
}
# Places that share a part of the product.
OVERLAPS = {"mug": {"left": ["around"], "right": ["around"], "around": ["left", "right"]}}
# The photos of a product by kind, in the order in which people see them.
TURNS = ["front", "back", "left", "right", "left-sleeve", "right-sleeve"]
WORN = ["front-worn", "back-worn"]
VIEWS = {
    "t-shirt": {"angle": TURNS, "detail": ["collar", "fabric"], "scene": WORN},
    "sweatshirt": {"angle": TURNS, "detail": ["collar", "cuff", "fabric"], "scene": WORN},
    "hoodie": {"angle": TURNS, "detail": ["hood", "pocket", "cuff", "fabric"], "scene": WORN},
    "tote-bag": {"angle": ["front", "back"], "detail": ["handle", "fabric"], "scene": ["front-hanging"]},
    "mug": {"angle": ["left", "right", "front", "above"], "scene": ["left-desk", "right-desk"]},
    "poster": {"angle": ["front", "side"], "detail": ["corner"], "scene": ["front-room"]},
}
# Colors with their own photo, where one was rendered; the others are a tint.
PHOTOS = {"Black": "dark", "Navy": "navy", "Red": "red"}
source, target = sys.argv[1:3]


def pack(product, view, kind, colors, sides):
    """writes one photo with its layers and returns its part of the manifest"""
    folder = os.path.join(target, product)
    start = os.path.join(source, product, view)
    kept = {}

    def save(n, mode, to, **how):
        to = f"{view}-{to}"
        Image.open(start + n + ".png").convert(mode).save(os.path.join(folder, to), optimize=True, **how)
        files.add(to)
        return to

    photo = {"quality": 90, "subsampling": 0}
    out = {
        "name": view,
        "kind": kind,
        "base": save("-white", "RGB", "base.jpg", **photo),
        "mask": save("-mask", "L", "mask.png"),
        "shading": save("-shading", "L", "shading.jpg", quality=88),
    }
    for color in colors:
        n = PHOTOS.get(color["name"])
        if n and os.path.exists(f"{start}-{n}.png"):
            kept[color["name"]] = save("-" + n, "RGB", n + ".jpg", **photo)
    if kept:
        out["bases"] = kept
    found = json.load(open(start + ".json"))
    out["surfaces"] = [
        {
            "side": side,
            "corners": [{"x": round(x, 1), "y": round(y, 1)} for x, y in found[side]["corners"]],
            "mask": save(f"--{side}-mask", "L", side + "-area.png"),
            "displacement": save(f"--{side}-displacement", "RGB", side + "-displacement.png"),
            "displacementPx": round(found[side]["px"], 2),
        }
        for side in sides
        if side in found
    ]
    return out


for product, (name, kind, colors, sides) in PRODUCTS.items():
    folder = os.path.join(target, product)
    os.makedirs(folder, exist_ok=True)
    files = {"manifest.json"}
    overlaps = OVERLAPS.get(product, {})
    manifest = {
        "key": "sample-" + product,
        "name": name,
        "productType": kind,
        "source": "Rendered by the Podzone project; see scripts/mockup-templates",
        "license": "Part of the Podzone project",
        "sides": [
            {
                "name": side,
                "widthMm": round(w * INCH, 1),
                "heightMm": round(h * INCH, 1),
                "view": view,
                **({"overlaps": overlaps[side]} if side in overlaps else {}),
            }
            for side, ((w, h), view) in sides.items()
        ],
        "views": [
            pack(product, view, kind, colors, sides) for kind, views in VIEWS[product].items() for view in views
        ],
        "colors": colors,
    }
    with open(os.path.join(folder, "manifest.json"), "w") as f:
        json.dump(manifest, f, indent=2)
        f.write("\n")
    for old in set(os.listdir(folder)) - files:
        os.remove(os.path.join(folder, old))
