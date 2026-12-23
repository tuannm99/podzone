from garment import *
from scipy.spatial import cKDTree


def build(front, back, isopen, step, h=0.03, fh=(), bh=()):
    fp, ft, fr = triangulate(front, step, fh)
    bp_, bt, br = triangulate(back, step, bh)
    fe, be = fr[0], br[0]
    verts = np.vstack([world(fp, h), world(bp_, -h)])
    uv = np.vstack([fp, bp_])
    tree = cKDTree(fp[:fe])
    remap = np.arange(len(verts))
    for i in range(be):
        if isopen(bp_[i]):
            continue
        d, j = tree.query(bp_[i])
        if d < step * 0.2:
            remap[len(fp) + i] = j
            verts[j, 2] = 0
    faces = np.vstack([ft, remap[bt[:, ::-1] + len(fp)]])
    side = np.r_[np.ones(len(ft)), np.zeros(len(bt))]
    ok = (faces[:, 0] != faces[:, 1]) & (faces[:, 1] != faces[:, 2]) & (faces[:, 0] != faces[:, 2])
    faces, side = faces[ok], side[ok]
    used = np.unique(faces)
    new = -np.ones(len(verts), int)
    new[used] = range(len(used))
    global LOOPS
    fs, bs = np.cumsum([0] + fr), np.cumsum([0] + br)
    LOOPS = [new[np.arange(a, b)] for a, b in zip(fs, fs[1:])] + [
        new[remap[len(fp) + np.arange(a, b)]] for a, b in zip(bs, bs[1:])
    ]
    return verts[used], new[faces], uv[used], side


def smooth_seams(r, uv, loops):
    for loop in loops:  # seams pucker at the size of the mesh: smooth along them
        loop = loop[loop >= 0]
        q = uv[loop]
        a, b = q - np.roll(q, 3, 0), np.roll(q, -3, 0) - q
        turn = np.abs(a[:, 0] * b[:, 1] - a[:, 1] * b[:, 0]) / (np.hypot(*a.T) * np.hypot(*b.T) + 1e-9)
        soft = np.where((turn < 0.35)[:, None], 0.5, [0, 0, 0.5])
        for _ in range(30):
            r[loop] = r[loop] * (1 - soft) + (np.roll(r[loop], 1, 0) + np.roll(r[loop], -1, 0)) * 0.5 * soft


def smooth_panels(r, faces, loops):
    """returns the edges, and how many of them each point has"""
    e = np.vstack([faces[:, [0, 1]], faces[:, [1, 2]], faces[:, [2, 0]]])
    n = np.zeros(len(r))
    np.add.at(n, e[:, 0], 1)
    np.add.at(n, e[:, 1], 1)
    edge = np.zeros(len(r), bool)
    for loop in loops:
        edge[loop[loop >= 0]] = True
    for _ in range(3):
        a = np.zeros_like(r)
        np.add.at(a, e[:, 0], r[e[:, 1]])
        np.add.at(a, e[:, 1], r[e[:, 0]])
        a /= np.maximum(n, 1)[:, None]
        r[~edge] = r[~edge] * 0.6 + a[~edge] * 0.4
    return e, n


def simulate(
    verts,
    faces,
    uv,
    side,
    thick,
    rest=None,
    pins=None,
    p=1.0,
    shrink=-0.02,
    bend=0.25,
    frames=75,
    seed=0,
    press=(8, 20, 30),
):
    sc = bpy.context.scene
    me = bpy.data.meshes.new("g")
    me.from_pydata(verts.tolist(), [], faces.tolist())
    ob = bpy.data.objects.new("g", me)
    sc.collection.objects.link(ob)
    l = me.uv_layers.new(name="pattern")
    li = np.empty(len(me.loops), int)
    me.loops.foreach_get("vertex_index", li)
    c = uv[li].copy()
    c[:, 1] = 1 - c[:, 1]
    c[:, 0] += 2 * np.repeat(1 - side, 3)  # the lower panel is an island of its own, and textures repeat
    l.data.foreach_set("uv", c.ravel())
    me.polygons.foreach_set("material_index", (1 - side).astype(int))
    ob.shape_key_add(name="Basis")
    if rest is not None:
        k = ob.shape_key_add(name="rest")
        r = world(rest(uv), 0)
        r[:, 2] = verts[:, 2]
        k.data.foreach_set("co", r.ravel())
        k.value = 0
    m = ob.modifiers.new("cloth", "CLOTH")
    s = m.settings
    cs = m.collision_settings
    if rest is not None:
        s.rest_shape_key = k
    if pins is not None:
        g = ob.vertex_groups.new(name="pin")
        w = pins(uv)
        for i in np.nonzero(w > 0.01)[0]:
            g.add([int(i)], float(w[i]), "REPLACE")
        s.vertex_group_mass = "pin"
        s.pin_stiffness = 0.6
    bpy.ops.mesh.primitive_plane_add(size=30, location=(0, 0, -0.05))
    fl = bpy.context.object
    fl.name = "floor"
    fl.modifiers.new("c", "COLLISION")
    fl.collision.thickness_outer = 0.01
    fl.collision.cloth_friction = 25
    s.quality = 7
    s.mass = 0.25
    s.tension_stiffness = s.compression_stiffness = 30
    s.shear_stiffness = 14
    s.bending_stiffness = bend
    s.tension_damping = s.compression_damping = 10
    s.bending_damping = 0.5
    s.air_damping = 2
    s.use_pressure = True
    s.shrink_min = shrink
    cs.distance_min = 0.006
    cs.use_self_collision = True
    cs.self_distance_min = 0.006
    cs.collision_quality = 3
    cs.self_friction = 5
    for f, v in [(1, 0.0), (press[0], p), (press[1], p), (press[2], 0.0)]:
        s.uniform_pressure_force = v
        s.keyframe_insert("uniform_pressure_force", frame=f)
    m.point_cache.frame_start = 1
    m.point_cache.frame_end = frames
    sc.frame_end = frames
    t = time.time()
    for f in range(1, frames + 1):
        sc.frame_set(f)
    ev = ob.evaluated_get(bpy.context.evaluated_depsgraph_get())
    res = np.empty(len(verts) * 3)
    ev.data.vertices.foreach_get("co", res)
    r = res.reshape(-1, 3)
    smooth_seams(r, uv, LOOPS)
    e, n = smooth_panels(r, faces, LOOPS)
    # the upper panel stays above the lower one, or the lower one shows through at the hem
    up, low = np.unique(faces[side == 1]), np.unique(faces[side == 0])
    sewn = np.intersect1d(up, low)
    up, low = np.setdiff1d(up, sewn), np.setdiff1d(low, sewn)
    d, j = cKDTree(uv[low]).query(uv[up], k=3)
    gap = 2.2 * thick * np.clip(cKDTree(uv[sewn]).query(uv[up])[0] / 0.02, 0, 1)
    under = np.where(d < 0.02, r[low][j][..., 2], -1).max(axis=1)
    lift = np.zeros(len(r))
    lift[up] = np.maximum(0, under + gap - r[up, 2])
    need = lift.copy()
    for _ in range(25):  # and rises softly, so that no dents show
        a = np.zeros(len(r))
        np.add.at(a, e[:, 0], lift[e[:, 1]])
        np.add.at(a, e[:, 1], lift[e[:, 0]])
        lift = np.maximum(need, a / np.maximum(n, 1))
        lift[low] = lift[sewn] = 0
    a = lift.copy()
    for _ in range(4):
        b = np.zeros(len(r))
        np.add.at(b, e[:, 0], a[e[:, 1]])
        np.add.at(b, e[:, 1], a[e[:, 0]])
        a = b / np.maximum(n, 1)
        a[low] = a[sewn] = 0
    r[:, 2] += a
    res = r.ravel()
    ob.modifiers.remove(m)
    ob.shape_key_clear()
    me.vertices.foreach_set("co", res)
    me.update()
    r = res.reshape(-1, 3)
    print(
        "verts",
        len(verts),
        "sim %.0fs" % (time.time() - t),
        "z",
        r[:, 2].min().round(3),
        r[:, 2].max().round(3),
    )
    return ob
