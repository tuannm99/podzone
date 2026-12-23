# Mockup template renders

These scripts make the template folders in `deployments/mockup-templates`. The products are
3D models of our own, so nobody else has rights in the pictures. Nothing here runs in a
service or in Docker dev: run it only to change how a product looks.

```bash
python3.11 -m venv /tmp/render-venv
/tmp/render-venv/bin/pip install bpy==4.5.18 numpy scipy pillow
PYTHON=/tmp/render-venv/bin/python scripts/mockup-templates/make.sh /tmp/render-work
```

`bpy` is Blender as a Python package.

| File | Work |
| --- | --- |
| `products.py` | Patterns, seams and print areas of the T-shirt, sweatshirt, hoodie and tote bag |
| `garment.py`, `sew.py` | Sew the panels together, fill them with air and let them fall on a table |
| `worn.py` | Sew the same panels around a body that the photo does not show |
| `maps.py` | Height of knit, ribs, seams and stitches |
| `places.py` | The places for a print, and the layers that show each of them in a photo |
| `studio.py` | Camera, light, and the layers of the mockup engine |
| `clothes.py` | One side of a garment: `sim`, `map`, then `shoot`; `worn` or `hanging` makes the scene |
| `views.py` | Clothes from other angles and close up |
| `mug.py`, `poster.py`, `room.py` | The two products without cloth |
| `props.py` | Furniture, books and plants for the scenes |
| `pack.py` | Compress the layers and write `manifest.json` |

## Views and places

A photo shows several places: a shirt from the left shows its front and its left sleeve. Every
place knows its points on the pattern (`places.py`), so any new photo of a product finds the
print areas in it by itself. Left and right are those of the wearer. A sleeve is printed over the
fold at its top, and the hood on its left.

Scenes show clothes as they are worn, the tote bag on a peg, the mug on a desk and the poster in
a room. Clothes are sewn around a body of simple shapes, which is then left out. No person is
shown: a rendered one looks false, and a real one needs a photo with a license.

## Why the print looks printed

- **It bends.** One extra render stores for every pixel which point of the flat pattern it
  shows. The displacement layer comes from it, so a design follows the folds and wraps around
  the mug. A white-to-black copy of the photo, the usual source, only guesses the shape.
- **It is lit.** The shading layer is stronger than the shades on a white fabric, which ink
  hides (`ink_light` in `studio.py`). Its middle is 90% gray, so ridges can be lighter.
- **It is covered.** The mask leaves out the drawstrings of the hoodie, so they lie on the
  print. They keep their own color.
