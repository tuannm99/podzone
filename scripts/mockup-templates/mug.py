from studio import *

# mug.py left|right size : a cylinder seen a little from above, the print covers 3 x 3 inches of its front
side, size = sys.argv[1], int(sys.argv[2])
bpy.ops.wm.read_factory_settings(use_empty=True)
sc = bpy.context.scene
right = side == "right"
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
for i in range(N):
    j = (i + 1) % N
    for k in range(n - 1):
        F.append((i * n + k, j * n + k, j * n + k + 1, i * n + k + 1))
        UV += [
            ((i + d) / N if (i + d) / N <= 0.5 or i < N // 2 else (i + d) / N - 1, prof[q][1])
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
l.data.foreach_set("uv", np.c_[0.5 + arc / ONE, 0.5 + (uv[:, 1] - C) / ONE].ravel())
s = 1 if right else -1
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
    b.co = (s * p[0], 0, p[1])
    b.handle_right = (s * h2[0], 0, h2[1])
    b.handle_left = (s * h1[0], 0, h1[1])
sp.bezier_points[1].handle_left = (s * (R + 0.56), 0, 1.36)
ha = bpy.data.objects.new("h", cu)
ha.scale = (1, 0.82, 1)
ha.rotation_euler = (0, 0, s * math.radians(-14))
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
# a table that turns into the wall
P = [
    (-14, y, z)
    for y, z in [(-9, 0)]
    + [(3.2 + 1.8 * math.sin(a), 1.8 - 1.8 * math.cos(a)) for a in np.linspace(0, math.pi / 2, 16)]
    + [(5.0, 12)]
]
k = len(P)
fm = bpy.data.meshes.new("floor")
fm.from_pydata(P + [(14, y, z) for _, y, z in P], [], [(i, i + k, i + k + 1, i + 1) for i in range(k - 1)])
fm.polygons.foreach_set("use_smooth", np.ones(k - 1, bool))
fo = bpy.data.objects.new("floor", fm)
sc.collection.objects.link(fo)
setup(size, int(os.environ.get("SAMPLES", "32")))
for o in list(sc.objects):
    if o.type in ("LIGHT", "CAMERA"):
        bpy.data.objects.remove(o)
cam = bpy.data.cameras.new("c")
cam.lens = 98
co = bpy.data.objects.new("c", cam)
sc.collection.objects.link(co)
sc.camera = co
co.location = (0, -9.2, 2.55)
t = Vector((s * 0.17, 0, 0.93))
co.rotation_euler = (t - co.location).to_track_quat("-Z", "Y").to_euler()


def soft(loc, at, sx, sy, e):
    l = bpy.data.lights.new("a", "AREA")
    l.shape = "RECTANGLE"
    l.size, l.size_y = sx, sy
    l.energy = e
    o = bpy.data.objects.new("a", l)
    o.location = loc
    o.rotation_euler = (Vector(at) - Vector(loc)).to_track_quat("-Z", "Y").to_euler()
    sc.collection.objects.link(o)


soft((-5.2, -2.6, 3.6), (0, 0, 0.9), 1.9, 4.2, 270)
soft((5.0, -1.2, 2.8), (0, 0, 0.9), 1.0, 3.6, 60)
soft((0, -1, 6.5), (0, 0, 0), 4, 3, 85)
sc.world.node_tree.nodes["Background"].inputs[1].default_value = 0.27
from sys import argv

out = "out/mug/" + side
os.makedirs("out/mug", exist_ok=True)
sc.render.image_settings.file_format = "PNG"
w = 0.75
A = (0.5 - w / ONE, 0.5 - w / ONE, 0.5 + w / ONE, 0.5 + w / ONE)
bpy.context.view_layer.update()
uvc = data_pass(sc, ob, out + ".exr", size)
# the handle has no pattern: keep only the cylinder for the map, but both for the mask
c, q, m = layers(np.dstack([uvc[..., 0], uvc[..., 1], uvc[..., 2]]), A, smooth=1 / 700)
Image.fromarray(q).save(out + "-displacement.png")
Image.fromarray(np.uint8(np.round(uvc[..., 2].clip(0, 1) * 255))).save(out + "-mask.png")
json.dump({"corners": c.round(1).tolist(), "px": m}, open(out + ".json", "w"))
print("shift", m, c.round().tolist())
shot(sc, out + "-white.png")
W_ = np.asarray(Image.open(out + "-white.png").convert("L")).astype(float)
_, _, k = quad(uvc, A)
ref = np.percentile(W_[k], 80)
Image.fromarray(np.uint8((W_ / ref * 255).clip(0, 255))).save(out + "-shading.png")
# A tint would also darken the reflections, so every glaze has its own photo.
for name, glaze in (
    ("dark", (0.012, 0.012, 0.013)),
    ("navy", (0.016, 0.028, 0.085)),
    ("red", (0.42, 0.011, 0.021)),
):
    g.node_tree.nodes["Principled BSDF"].inputs["Base Color"].default_value = (*glaze, 1)
    shot(sc, f"{out}-{name}.png")
