from products import *
from places import *
from props import plaster, wood, box, turned
from worn import wear
from studio import *

# clothes.py sim|map|shoot product side size [worn|hanging]
job, name, side, size = sys.argv[1], sys.argv[2], sys.argv[3], int(sys.argv[4])
g = PRODUCTS[name](side == "back")
d = "w/" + name + "-" + side
worn = "-worn" if "worn" in sys.argv[5:] else ""
hanging = "-hanging" if "hanging" in sys.argv[5:] else ""  # the flat product on a peg
os.makedirs("w", exist_ok=True)
t = time.time()
if job == "sim" and worn:
    wear(g)
    bpy.ops.wm.save_as_mainfile(filepath=os.path.abspath(d + worn + ".blend"))
elif job == "sim":
    bpy.ops.wm.read_factory_settings(use_empty=True)
    f, b, fh, bh = g.panels()
    simulate(*build(f, b, g.isopen, STEP, fh=fh, bh=bh), g.thick, rest=g.rest, pins=g.pins, **g.args)
    bpy.ops.wm.save_as_mainfile(filepath=os.path.abspath(d + ".blend"))
if job == "map":
    up = side != "back"
    np.save(d + "-top.npy", g.height(up).astype(np.float16))
    np.save(d + "-under.npy", g.height(not up).astype(np.float16))
    print("maps %.0fs" % (time.time() - t))
if job == "shoot":
    out = "out/" + name + "/" + side + worn + hanging
    os.makedirs("out/" + name, exist_ok=True)
    bpy.ops.wm.open_mainfile(filepath=os.path.abspath(d + worn + ".blend"))
    ob = bpy.data.objects["g"]
    dress(ob, g, d)
    ys = [v.co.y for v in ob.data.vertices]
    extra = cords(ob, g.cords(), g.thick)
    finish(ob, g.thick)
    samples, middle = int(os.environ.get("SAMPLES", "16")), (min(ys) + max(ys)) / 2 - 0.02
    if worn:
        sc = setup(size, samples, middle, key=2.1, fill=0.36, elev=27)
        sc.camera.data.ortho_scale = 1.16 * max(max(ys) - min(ys), 2 * max(v.co.x for v in ob.data.vertices))
        backdrop(sc)
    elif hanging:
        sc = setup(size, samples, middle + 0.12, key=2.6, fill=0.40, elev=33)
        sc.camera.data.ortho_scale = 4.9
        co = np.array([v.co for v in ob.data.vertices])
        handle = co[(np.abs(co[:, 0]) < 0.03) & (co[:, 1] > middle + 0.9)]
        y = handle[:, 1].min() - 0.085
        bpy.data.objects.remove(bpy.data.objects["floor"])
        bpy.ops.mesh.primitive_plane_add(size=40, location=(0, 0, -0.45))
        bpy.context.object.data.materials.append(plaster((0.55, 0.50, 0.44)))
        oak = wood((0.24, 0.13, 0.06), (0.50, 0.32, 0.17), (1.0, 13, 13))
        box((0, y, -0.32), (9, 0.36, 0.22), oak, bevel=0.03)
        for x in (-1.75, 0, 1.75):
            peg = [
                (0, -0.3),
                (0.06, -0.3),
                (0.06, 0.22),
                (0.10, 0.24),
                (0.105, 0.30),
                (0.08, 0.33),
                (0, 0.335),
            ]
            turned(peg, (x, y, 0), oak)
    else:
        sc = setup(size, samples, middle)
    sc.render.image_settings.file_format = "PNG"
    uvc = data_pass(sc, ob, out + ".exr", size)
    photograph(sc, ob, extra, uvc, g.places(), out, back=side == "back")
