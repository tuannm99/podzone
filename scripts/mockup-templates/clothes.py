from products import *
from studio import *

# make.py sim|map|shoot product side size
job, name, side, size = sys.argv[1], sys.argv[2], sys.argv[3], int(sys.argv[4])
g = PRODUCTS[name](side == "back")
d = "w/" + name + "-" + side
os.makedirs("w", exist_ok=True)
t = time.time()
if job == "sim":
    bpy.ops.wm.read_factory_settings(use_empty=True)
    f, b, fh, bh = g.panels()
    simulate(*build(f, b, g.isopen, STEP, fh=fh, bh=bh), g.thick, rest=g.rest, pins=g.pins, **g.args)
    bpy.ops.wm.save_as_mainfile(filepath=os.path.abspath(d + ".blend"))
if job == "map":
    up = side != "back"
    i = g.label(not up)
    i is not None and np.save(d + "-art.npy", i)
    np.save(d + "-top.npy", g.height(up).astype(np.float16))
    np.save(d + "-under.npy", g.height(not up).astype(np.float16))
    print("maps %.0fs" % (time.time() - t))
if job == "shoot":
    out = "out/" + name + "/" + side
    os.makedirs("out/" + name, exist_ok=True)
    bpy.ops.wm.open_mainfile(filepath=os.path.abspath(d + ".blend"))
    ob = bpy.data.objects["g"]
    ob.data.materials.clear()
    for n in ("top", "under"):
        ob.data.materials.append(
            fabric(
                n,
                np.load(d + "-" + n + ".npy").astype(np.float32),
                0.82,
                g.bump,
                np.load(d + "-art.npy") if n == "under" and g.label(side == "back") is not None else None,
            )
        )
    ys = [v.co.y for v in ob.data.vertices]
    ob.data.materials[1].node_tree.nodes["Principled BSDF"].inputs["Base Color"].default_value = (
        *([0.6 if getattr(g, "hood", 0) else 0.78] * 3),
        1,
    )
    side_of = np.empty(len(ob.data.loops) * 2)
    ob.data.uv_layers["pattern"].data.foreach_get("uv", side_of)
    ob.data.polygons.foreach_set(
        "material_index", (side_of[::6] > 1.5).astype(int)
    )  # clear() above reset them
    extra = cords(ob, g.cords(), g.thick)
    finish(ob, g.thick)
    sc = setup(size, int(os.environ.get("SAMPLES", "16")), (min(ys) + max(ys)) / 2 - 0.02)
    sc.render.image_settings.file_format = "PNG"
    uvc = data_pass(sc, ob, out + ".exr", size)
    c, q, m = layers(uvc, g.area, smooth=1 / 100)
    Image.fromarray(q).save(out + "-displacement.png")
    Image.fromarray(np.uint8(np.round(uvc[..., 2].clip(0, 1) * 255))).save(out + "-mask.png")
    json.dump({"corners": c.round(1).tolist(), "px": m}, open(out + ".json", "w"))
    shot(sc, out + "-white.png")
    w = np.asarray(Image.open(out + "-white.png").convert("L")).astype(float)
    _, _, k = quad(uvc, g.area)
    ref = np.percentile(w[k], 80)
    Image.fromarray(ink_light(w, uvc[..., 2], k)).save(out + "-shading.png")
    for x in [*ob.data.materials, *extra]:
        b = x.node_tree.nodes["Principled BSDF"]
        b.inputs["Base Color"].default_value = (0.017, 0.017, 0.019, 1)
        b.inputs["Sheen Weight"].default_value = 0.22
        "art" in x.node_tree.nodes and [
            setattr(x.node_tree.nodes["art"].inputs[q], "default_value", v)
            for q, v in ((6, (0.017, 0.017, 0.019, 1)), (7, (0.10, 0.10, 0.105, 1)))
        ]
    shot(sc, out + "-dark.png")
    D = np.asarray(Image.open(out + "-dark.png").convert("RGB")).astype(float)
    M = uvc[..., 2:].clip(0, 1)
    L = (w / ref)[..., None]
    Image.fromarray(np.uint8((D * (1 - M) + M * D * 1.12 * np.clip(L, 0, 1.12) ** 3.2).clip(0, 255))).save(
        out + "-dark.png"
    )
    print("shift %.1f ref %.0f" % (m, ref))
