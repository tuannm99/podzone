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
# One more photo of every side: its name, and how its files end.
SCENES = {
    "t-shirt": ("worn", "-worn"),
    "sweatshirt": ("worn", "-worn"),
    "hoodie": ("worn", "-worn"),
    "tote-bag": ("hanging", "-hung"),
    "mug": ("desk", "-desk"),
    "poster": ("room", "-room"),
}
# Colors with their own photo, where one was rendered; the others are a tint.
PHOTOS = {"Black": "dark", "Navy": "navy", "Red": "red"}
source, target = sys.argv[1:3]


def pack(product, shot, name, colors):
    """writes one photo with its layers; returns them, its corners, and the photos of colors"""
    folder = os.path.join(target, product)
    start = os.path.join(source, product, shot)
    save = lambda n, mode, to, **how: (
        Image.open(f"{start}-{n}.png").convert(mode).save(os.path.join(folder, to), optimize=True, **how)
    )
    info = json.load(open(start + ".json"))
    photo = {"quality": 90, "subsampling": 0}
    save("white", "RGB", name + "-base.jpg", **photo)
    save("shading", "L", name + "-shading.jpg", quality=88)
    save("mask", "L", name + "-mask.png")
    save("displacement", "RGB", name + "-displacement.png")
    bases = {}
    for color in colors:
        n = PHOTOS.get(color["name"])
        if n and os.path.exists(f"{start}-{n}.png"):
            bases[color["name"]] = f"{name}-{n}.jpg"
            save(n, "RGB", bases[color["name"]], **photo)
    layers = {
        "base": name + "-base.jpg",
        "mask": name + "-mask.png",
        "shading": name + "-shading.jpg",
        "displacement": name + "-displacement.png",
        "displacementPx": round(info["px"], 2),
    }
    return layers, [{"x": round(x), "y": round(y)} for x, y in info["corners"]], bases


for product, (name, kind, colors, sides) in PRODUCTS.items():
    folder = os.path.join(target, product)
    os.makedirs(folder, exist_ok=True)
    manifest = {
        "key": "sample-" + product,
        "name": name,
        "productType": kind,
        "source": "Rendered by the Podzone project; see scripts/mockup-templates",
        "license": "Part of the Podzone project",
        "sides": [],
        "colors": [],
    }
    photos = {}
    for side, (w, h) in sides.items():
        layers, corners, photos[side] = pack(product, side, side, colors)
        scene, end = SCENES[product]
        more, where, bases = pack(product, side + end, f"{side}-{scene}", colors)
        manifest["sides"].append(
            {
                "name": side,
                **layers,
                "printArea": {
                    "corners": corners,
                    "widthMm": round(w * INCH, 1),
                    "heightMm": round(h * INCH, 1),
                },
                "scenes": [{"name": scene, **more, "corners": where, "bases": bases}],
            }
        )
    for c in colors:
        bases = {side: files[c["name"]] for side, files in photos.items() if c["name"] in files}
        manifest["colors"].append({**c, "bases": bases} if bases else c)
    with open(os.path.join(folder, "manifest.json"), "w") as f:
        json.dump(manifest, f, indent=2)
        f.write("\n")
