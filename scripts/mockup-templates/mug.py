from places import mug_places
from props import *

# mug.py view size: a cylinder seen a little from above
# view: where the handle is, in degrees to the right of the front; what the camera looks at, from where, its lens
VIEWS = {
    "left": (-76, (-0.17, 0, 0.93), (0, -9.2, 2.55), 98),
    "right": (76, (0.17, 0, 0.93), (0, -9.2, 2.55), 98),
    "front": (180, (0, 0, 0.93), (0, -9.2, 2.55), 98),
    "above": (52, (0.12, 0, 0.98), (0, -6.6, 6.6), 104),
}
view, size = sys.argv[1], int(sys.argv[2])
desk = view.endswith("-desk")
handle, at, eye, lens = VIEWS[view.removesuffix("-desk")]
s = 1 if handle > 0 else -1
bpy.ops.wm.read_factory_settings(use_empty=True)
sc = bpy.context.scene
R, H, T = 0.80, 1.86, 0.065
N = 192
prof = (
    [(0, 0.05), (R * 0.72, 0.05), (R * 0.76, 0.0), (R * 0.90, 0.0), (R - 0.03, 0.035), (R, 0.10)]
    + [(R, z) for z in np.linspace(0.14, H - 0.05, 30)]
    + [
        (R - 0.004, H - 0.02),
        (R - 0.02, H - 0.003),
        (R - T / 2, H),
        (R - T + 0.02, H - 0.003),
        (R - T + 0.004, H - 0.02),
    ]
    + [(R - T, z) for z in np.linspace(H - 0.05, 0.22, 12)]
    + [(R - T - 0.05, 0.14), (R - T - 0.16, 0.11), (0, 0.11)]
)
V = []
F = []
UV = []
for i in range(N):
    a = 2 * math.pi * i / N
    for r, z in prof:
        V.append((r * math.sin(a), -r * math.cos(a), z))
n = len(prof)
RIM = 38  # from here on the profile is the inside, which has no print
for i in range(N):
    j = (i + 1) % N
    for k in range(n - 1):
        F.append((i * n + k, j * n + k, j * n + k + 1, i * n + k + 1))
        UV += [
            ((i + d) / N if (i + d) / N <= 0.5 or i < N // 2 else (i + d) / N - 1, prof[q][1], k >= RIM)
            for d, q in ((0, k), (1, k), (1, k + 1), (0, k + 1))
        ]
me = bpy.data.meshes.new("g")
me.from_pydata(V, [], F)
ob = bpy.data.objects.new("g", me)
sc.collection.objects.link(ob)
me.polygons.foreach_set("use_smooth", np.ones(len(F), bool))
# length around the mug and height, as fractions of a square of L units
L = 2 * math.pi * R
uv = np.array(UV)
arc = uv[:, 0] * L
C = 0.96
ONE = 3.0  # 3 units = the picture of the pattern
l = me.uv_layers.new(name="pattern")
l.data.foreach_set("uv", np.c_[0.5 + arc / ONE + 2 * uv[:, 2], 0.5 + (uv[:, 1] - C) / ONE].ravel())
cu = bpy.data.curves.new("h", "CURVE")
cu.dimensions = "3D"
cu.bevel_depth = 0.105
cu.bevel_resolution = 10
cu.resolution_u = 24
sp = cu.splines.new("BEZIER")
pts = [
    ((R - 0.03, 1.52), (R + 0.22, 1.57)),
    ((R + 0.56, 1.05), (R + 0.57, 0.80)),
    ((R - 0.03, 0.42), (R - 0.24, 0.36)),
]
sp.bezier_points.add(2)
for b, (p, h2) in zip(sp.bezier_points, pts):
    p, h2 = np.array(p), np.array(h2)
    h1 = 2 * p - h2
    b.co = (p[0], 0, p[1])
    b.handle_right = (h2[0], 0, h2[1])
    b.handle_left = (h1[0], 0, h1[1])
sp.bezier_points[1].handle_left = (R + 0.56, 0, 1.36)
ha = bpy.data.objects.new("h", cu)
ha.scale = (1, 0.82, 1)
ha.rotation_euler = (0, 0, math.radians(handle - 90))
sc.collection.objects.link(ha)
ha["garment"] = 1


def glaze(c):
    m = bpy.data.materials.new("glaze")
    m.use_nodes = True
    b = m.node_tree.nodes["Principled BSDF"]
    b.inputs["Base Color"].default_value = (*c, 1)
    b.inputs["Roughness"].default_value = 0.16
    b.inputs["Coat Weight"].default_value = 0.4
    b.inputs["Coat Roughness"].default_value = 0.05
    return m


g = glaze((0.83,) * 3)
ob.data.materials.append(g)
cu.materials.append(g)


def table():
    """a table that turns into the wall"""
    P = [
        (-14, y, z)
        for y, z in [(-9, 0)]
        + [(3.2 + 1.8 * math.sin(a), 1.8 - 1.8 * math.cos(a)) for a in np.linspace(0, math.pi / 2, 16)]
        + [(5.0, 12)]
    ]
    k = len(P)
    fm = bpy.data.meshes.new("floor")
    fm.from_pydata(
        P + [(14, y, z) for _, y, z in P], [], [(i, i + k, i + k + 1, i + 1) for i in range(k - 1)]
    )
    fm.polygons.foreach_set("use_smooth", np.ones(k - 1, bool))
    sc.collection.objects.link(bpy.data.objects.new("floor", fm))
    setup(size, int(os.environ.get("SAMPLES", "32")))
    camera(eye, at, lens)
    light((-5.2, -2.6, 3.6), (0, 0, 0.9), (1.9, 4.2), 270)
    light((5.0, -1.2, 2.8), (0, 0, 0.9), (1.0, 3.6), 60)
    light((0, -1, 6.5), (0, 0, 0), (4, 3), 85)
    sc.world.node_tree.nodes["Background"].inputs[1].default_value = 0.27


def desk_by_a_window():
    boards = wood((0.17, 0.085, 0.04), (0.40, 0.235, 0.125), (0.9, 9, 9), 0.38)
    for i in range(7):
        box((0.6 * (i % 2), -3.3 + i * 1.32, -0.06), (16, 1.312, 0.12), boards, bevel=0.012)
    bpy.ops.mesh.primitive_plane_add(size=40, location=(0, 7.5, 0), rotation=(math.radians(90), 0, 0))
    bpy.context.object.data.materials.append(plaster((0.58, 0.54, 0.48)))
    # what stands behind it is out of focus
    z = 0
    for size_, color, turn in (
        ((1.9, 1.35, 0.24), (0.13, 0.20, 0.23), 8),
        ((1.75, 1.25, 0.19), (0.66, 0.58, 0.46), -5),
        ((1.5, 1.1, 0.25), (0.48, 0.21, 0.12), 12),
    ):
        book((s * 2.15, 3.0, z + size_[2] / 2), size_, material("cover", color, 0.7), turn)
        z += size_[2]
    pot = [(0, 0), (0.34, 0), (0.44, 0.12), (0.50, 0.75), (0.51, 0.86), (0.45, 0.86), (0.43, 0.70), (0, 0.70)]
    turned(pot, (-s * 1.95, 3.1, 0), material("pot", (0.72, 0.68, 0.62), 0.6))
    plant((-s * 1.95, 3.1, 0.7), 2.3, material("leaf", (0.11, 0.21, 0.09), 0.5), stems=13, seed=5, leaf=0.42)
    setup(size, int(os.environ.get("SAMPLES", "32")))
    at = Vector((0, -9.2, 2.75))
    camera(at, (s * 0.12, 0, 1.12), 84, focus=(at - Vector((0, -R, 0.96))).length, fstop=0.55)
    # the window is on the left, and its light is warm
    light((-5.4, -1.6, 4.0), (0, 0.4, 0.7), (2.6, 3.4), 400, (1.0, 0.93, 0.84))
    light((5.0, -3.0, 3.0), (0, 0, 0.9), (2, 3.6), 60, (0.90, 0.95, 1.0))
    light((-3.0, 4.0, 6.0), (1.0, 7.5, 2.2), (2, 2), 170, (1.0, 0.92, 0.82))
    sc.world.node_tree.nodes["Background"].inputs[1].default_value = 0.24


(desk_by_a_window if desk else table)()
out = "out/mug/" + view
os.makedirs("out/mug", exist_ok=True)
bpy.context.view_layer.update()
product_layers(sc, ob, out, size, mug_places(handle), smooth=1 / 700, bright=80)
# A tint would also darken the reflections, so every glaze has its own photo.
for name, glaze in (
    ("dark", (0.012, 0.012, 0.013)),
    ("navy", (0.016, 0.028, 0.085)),
    ("red", (0.42, 0.011, 0.021)),
):
    g.node_tree.nodes["Principled BSDF"].inputs["Base Color"].default_value = (*glaze, 1)
    shot(sc, f"{out}-{name}.png")
