"""More photos of a garment: from an angle, and close up. views.py product view size"""

from products import *
from places import *
from studio import *
from mathutils import Matrix

# view: is it worn, degrees to the left of the wearer, degrees from above, what is in the middle,
# and how wide the photo is. A garment as a whole decides on its own width.
WORN, FLAT = True, False
SLEEVE = {"left-sleeve": (WORN, 76, 6, "left-sleeve"), "right-sleeve": (WORN, -76, 6, "right-sleeve")}
AROUND = {"left": (WORN, 44, 4, None, None), "right": (WORN, -44, 4, None, None)}
SHORT = {k: (*v, 1.25) for k, v in SLEEVE.items()}
LONG = {k: (*v, 2.3) for k, v in SLEEVE.items()}
VIEWS = {
    "t-shirt": {**SHORT, **AROUND, "collar": (FLAT, 0, 12, (0.5, 0.165), 1.15), "fabric": (FLAT, 24, 38, (0.56, 0.40), 0.75)},
    "sweatshirt": {
        **LONG,
        **AROUND,
        "collar": (FLAT, 0, 12, (0.5, 0.21), 1.25),
        "cuff": (WORN, 60, 8, (0.905, 0.70), 1.05),
        "fabric": (FLAT, 24, 38, (0.56, 0.40), 0.8),
    },
    "hoodie": {
        **LONG,
        **AROUND,
        "hood": (WORN, 88, 6, "hood", 1.3),
        "pocket": (FLAT, -14, 20, (0.55, 0.68), 1.7),
        "cuff": (WORN, 60, 8, (0.91, 0.73), 1.05),
        "fabric": (FLAT, 24, 38, (0.58, 0.42), 0.8),
    },
    "tote-bag": {"handle": (FLAT, 18, 30, (0.60, 0.40), 1.3), "fabric": (FLAT, 24, 38, (0.56, 0.62), 0.8)},
}


def middle_of(ob, target, places):
    """the point of the garment in the middle of the photo"""
    me = ob.data
    n = len(me.loops)
    li, uv = np.empty(n, int), np.empty(n * 2)
    me.loops.foreach_get("vertex_index", li)
    me.uv_layers["pattern"].data.foreach_get("uv", uv)
    co = np.array([v.co for v in me.vertices])
    if target is None:
        return (co.min(0) + co.max(0)) / 2
    q = np.c_[uv.reshape(-1, 2), np.ones(n)]
    front, x, y, _ = points(q)
    if isinstance(target, str):
        s, t, there = places[target].at(front, x, y)
        near = there & (np.abs(s - 0.5) < 0.1) & (np.abs(t - 0.5) < 0.1)
    else:
        near = front & (np.hypot(x - target[0], y - target[1]) < 0.03)
    return co[li[near]].mean(0)


if __name__ == "__main__":
    name, view, size = sys.argv[1], sys.argv[2], int(sys.argv[3])
    worn, angle, above, target, width = VIEWS[name][view]
    g = PRODUCTS[name](False)
    places = g.places()
    d = "w/" + name + "-front"
    bpy.ops.wm.open_mainfile(filepath=os.path.abspath(d + ("-worn" if worn else "") + ".blend"))
    ob = bpy.data.objects["g"]
    dress(ob, g, d)
    middle = middle_of(ob, target, places)
    before = set(bpy.data.objects)
    extra = cords(ob, g.cords(), g.thick)
    made = set(bpy.data.objects) - before
    finish(ob, g.thick)
    samples = int(os.environ.get("SAMPLES", "16"))
    if worn:
        co = np.array([v.co for v in ob.data.vertices])
        width = width or 1.16 * max(np.ptp(co[:, 1]), np.ptp(co[:, 0]))
        sc = setup(size, samples, 0, key=2.1, fill=0.36, elev=27)
        backdrop(sc)
        # the garment turns and the light stays, as in a studio
        turn = bpy.data.objects.new("turn", None)
        sc.collection.objects.link(turn)
        for o in (ob, *made):
            o.parent = turn
        turn.matrix_world = Matrix.Rotation(math.radians(-angle), 4, "Y") @ Matrix.Translation(-Vector(middle))
        middle, angle = (0, 0, 0), 0
    else:
        sc = setup(size, samples)
    sc.camera.data.ortho_scale = width
    a, b = math.radians(angle), math.radians(above)
    way = Vector((math.sin(a) * math.cos(b), -math.sin(b), math.cos(a) * math.cos(b)))
    if worn:
        way = Vector((0, math.sin(b), math.cos(b)))
    sc.camera.location = Vector(middle) + 10 * way
    # upright in the photo is upright on the garment
    z = way.normalized()
    x = Vector((0, 1, 0)).cross(z).normalized()
    sc.camera.rotation_euler = Matrix((x, z.cross(x), z)).transposed().to_euler()
    out = "out/" + name + "/" + view
    os.makedirs("out/" + name, exist_ok=True)
    sc.render.image_settings.file_format = "PNG"
    uvc = data_pass(sc, ob, out + ".exr", size)
    photograph(sc, ob, extra, uvc, places, out)
