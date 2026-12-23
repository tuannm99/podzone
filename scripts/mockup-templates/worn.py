"""Garments on a body that the camera does not see, as shops show them."""

from products import *
import bmesh  # only there once bpy is
from scipy.interpolate import PchipInterpolator

# Rows of the body from the neck down: height, half width and half depth, in units of the scene
TORSO = [
    (1.78, 0.23, 0.23),
    (1.56, 0.25, 0.25),
    (1.47, 0.36, 0.25),
    (1.38, 0.60, 0.25),
    (1.27, 0.75, 0.27),
    (1.10, 0.77, 0.31),
    (0.80, 0.74, 0.37),
    (0.40, 0.70, 0.38),
    (-0.30, 0.62, 0.32),
    (-0.90, 0.63, 0.33),
    (-1.50, 0.68, 0.37),
    (-2.20, 0.70, 0.38),
]


def solid(name, rings):
    """a closed tube through rings of points"""
    n, k = len(rings), len(rings[0])
    faces = [
        (i * k + j, i * k + (j + 1) % k, (i + 1) * k + (j + 1) % k, (i + 1) * k + j)
        for i in range(n - 1)
        for j in range(k)
    ]
    faces += [tuple(range(k))[::-1], tuple((n - 1) * k + j for j in range(k))]
    me = bpy.data.meshes.new(name)
    me.from_pydata(np.concatenate(rings).tolist(), [], faces)
    bm = bmesh.new()
    bm.from_mesh(me)
    bmesh.ops.recalc_face_normals(bm, faces=bm.faces)  # cloth passes a surface that looks inwards
    bm.to_mesh(me)
    bm.free()
    ob = bpy.data.objects.new(name, me)
    bpy.context.scene.collection.objects.link(ob)
    ob.modifiers.new("c", "COLLISION")
    ob.collision.thickness_outer = 0.02
    ob.collision.cloth_friction = 12
    ob.hide_render = True
    return ob


def ring(y, w, d, n=48):
    a = np.linspace(0, 2 * np.pi, n, endpoint=False)
    c, s = np.cos(a), np.sin(a)
    return np.c_[w * np.sign(c) * np.abs(c) ** 0.85, np.full(n, y), d * np.sign(s) * np.abs(s) ** 0.85]


def torso(shift):
    t = np.array(TORSO)[::-1]
    y = np.linspace(t[0, 0], t[-1, 0], 90)
    w, d = (PchipInterpolator(t[:, 0], t[:, i])(y) for i in (1, 2))
    solid("torso", [ring(a + shift, b, c) for a, b, c in zip(y, w, d)])


def head(y):
    """small, like the hood, which lies flat in the pattern"""
    a = np.linspace(-1.5, 1.5, 40)
    solid(
        "head",
        [ring(y + 0.33 * math.sin(b), 0.36 * math.cos(b), 0.30 * math.cos(b)) - [0, 0, 0.10] for b in a],
    )


def arm(g, sign, reach):
    """along the sleeve, with its origin in the shoulder"""
    end = world(g.cuff, 0).mean(axis=0)[:2]
    joint = np.array([0.76, world(g.arm, 0)[-1, 1] - 0.21])
    way = end - joint
    length = np.hypot(*way) * reach
    # the sleeve must close around it
    wrist = min(0.12, 0.78 * W * math.dist(*g.cuff) / math.pi)
    way = way / np.hypot(*way)
    turn = math.atan2(way[0], -way[1])
    rings = []
    cap = 0.17 / length
    for q in np.r_[np.linspace(-cap, 0, 10)[:-1], np.linspace(0, 1, 36)]:
        r = 0.165 + (wrist - 0.165) * min(1, max(q, 0) * reach)
        if q < 0:
            r *= math.sqrt(max(0.02, 1 - (q / cap) ** 2))
        if q > 0.93:
            r *= math.sqrt(max(0.05, 1 - ((q - 0.93) / 0.072) ** 2))
        a = ring(-q * length, r, r, 32)
        rings.append(a)
    ob = solid("arm", rings)
    ob.location = (sign * joint[0], joint[1], 0)
    return ob, sign * turn


def pieces(g):
    """the two panels in front of and behind the body, and for every point the one that a seam joins it to"""
    front, back, fh, bh = g.panels()
    fp, ft, fr = triangulate(front, STEP, fh)
    bp, bt, br = triangulate(back, STEP, bh)
    verts = np.vstack([world(fp, 0.56), world(bp, -0.56)])
    faces = np.vstack([ft, bt[:, ::-1] + len(fp)])
    side = np.r_[np.ones(len(ft)), np.zeros(len(bt))]
    sewn = np.arange(len(verts))
    d, j = cKDTree(fp[: fr[0]]).query(bp[: br[0]])
    for i in range(br[0]):
        if d[i] < STEP * 0.2 and not g.isopen(bp[i]):
            sewn[len(fp) + i] = j[i]
    fs, bs = np.cumsum([0] + fr), np.cumsum([0] + br) + len(fp)
    rims = [np.arange(a, b) for q in (fs, bs) for a, b in zip(q, q[1:])]
    return verts, faces, np.vstack([fp, bp]), side, sewn, rims


def cloth(name, verts, edges, faces, bend, frames, start, apart=0.008):
    me = bpy.data.meshes.new(name)
    me.from_pydata(verts.tolist(), edges.tolist(), faces.tolist())
    ob = bpy.data.objects.new(name, me)
    bpy.context.scene.collection.objects.link(ob)
    m = ob.modifiers.new("cloth", "CLOTH")
    s, cs = m.settings, m.collision_settings
    s.quality = 8
    s.mass = 0.25
    s.tension_stiffness = s.compression_stiffness = 30
    s.shear_stiffness = 12
    s.bending_stiffness = bend
    s.tension_damping = s.compression_damping = 10
    s.bending_damping = 0.5
    s.shrink_min = -0.02
    s.air_damping = 2
    cs.distance_min = 0.008
    cs.collision_quality = 4
    cs.use_self_collision = apart > 0
    cs.self_distance_min = max(apart, 0.001)
    m.point_cache.frame_start, m.point_cache.frame_end = start, start + frames - 1
    return ob, s


def run(ob, first, frames):
    sc = bpy.context.scene
    sc.frame_end = first + frames
    for i in range(first, first + frames):
        sc.frame_set(i)
    ev = ob.evaluated_get(bpy.context.evaluated_depsgraph_get())
    r = np.empty(len(ob.data.vertices) * 3)
    ev.data.vertices.foreach_get("co", r)
    return r.reshape(-1, 3)


def wear(g, sew=80, settle=60):
    bpy.ops.wm.read_factory_settings(use_empty=True)
    t = time.time()
    verts, faces, uv, side, sewn, rims = pieces(g)
    bpy.context.scene.gravity = (0, -12, 0)
    neck = world(np.array([g.collar]), 0)[0, 1]
    torso(neck - 1.63)
    if g.hood:
        head(neck + 0.16)
    long = g.cuff[0][1] > 0.6
    lower = 9 if long else 14
    for s in (1, -1):
        a, turn = arm(g, s, 1.12 if long else 1.5)
        for f, v in ((1, turn), (30, turn), (65, turn - s * math.radians(lower))):
            a.rotation_euler[2] = v
            a.keyframe_insert("rotation_euler", index=2, frame=f)
    bend = 0.22 * g.args["bend"]

    pairs = np.array([(a, b) for b, a in enumerate(sewn) if a != b])
    ob, s = cloth("pieces", verts, pairs, faces, bend, sew, 1, apart=0)
    s.use_sewing_springs = True
    s.sewing_force_max = 40
    for f, v in ((1, 0.0), (25, 0.0), (38, 1.0)):  # nothing carries the garment before it is sewn
        s.effector_weights.gravity = v
        s.effector_weights.keyframe_insert("gravity", frame=f)
    r = run(ob, 1, sew)
    gap = np.linalg.norm(r[pairs[:, 0]] - r[pairs[:, 1]], axis=1)
    print("open seams %.3f" % gap.max(), uv[pairs[gap.argmax(), 0]].round(2), "%.0fs" % (time.time() - t))
    r[pairs[:, 0]] = (r[pairs[:, 0]] + r[pairs[:, 1]]) / 2
    bpy.data.objects.remove(ob)

    # Again as one piece, which knows its flat pattern, so that the seams find their place
    used = np.unique(sewn)
    new = -np.ones(len(verts), int)
    new[used] = np.arange(len(used))
    faces, uv, rims = new[sewn[faces]], uv[used], [new[sewn[q]] for q in rims]
    flat = world(uv, 0)
    ob, s = cloth("g", r[used], np.empty((0, 2), int), faces, bend, settle, sew)
    ob.shape_key_add(name="Basis")
    k = ob.shape_key_add(name="rest")
    k.data.foreach_set("co", flat.ravel())
    k.value = 0
    s.rest_shape_key = k
    r = run(ob, sew, settle)
    smooth_seams(r, uv, rims)
    smooth_panels(r, faces, rims)
    ob.modifiers.clear()
    ob.shape_key_clear()
    me = ob.data
    me.vertices.foreach_set("co", r.ravel())
    li = np.empty(len(me.loops), int)
    me.loops.foreach_get("vertex_index", li)
    c = uv[li].copy()
    c[:, 1] = 1 - c[:, 1]
    c[:, 0] += 2 * np.repeat(1 - side, 3)
    me.uv_layers.new(name="pattern").data.foreach_set("uv", c.ravel())
    me.polygons.foreach_set("material_index", (1 - side).astype(int))
    me.update()
    print("sim %.0fs" % (time.time() - t), r.min(0).round(2), r.max(0).round(2))
    return ob
