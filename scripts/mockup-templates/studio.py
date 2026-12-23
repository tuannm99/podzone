from garment import *


def image(name, a):
    a = np.flipud(a.astype(np.float32))
    im = bpy.data.images.new(name, a.shape[1], a.shape[0], float_buffer=True, is_data=True)
    px = np.ones(a.shape + (4,), np.float32)
    px[..., :3] = a[..., None]
    im.pixels.foreach_set(px.ravel())
    im.pack()
    return im


def fabric(name, h, c, scale, art=None, rough=0.95, sheen=0.3):
    m = bpy.data.materials.new(name)
    m.use_nodes = True
    nt = m.node_tree
    b = nt.nodes["Principled BSDF"]
    b.inputs["Base Color"].default_value = (*([c] * 3), 1)
    b.inputs["Roughness"].default_value = rough
    b.inputs["Specular IOR Level"].default_value = 0.15
    b.inputs["Sheen Weight"].default_value = sheen
    b.inputs["Sheen Roughness"].default_value = 0.4
    t = nt.nodes.new("ShaderNodeTexImage")
    t.image = image(name, h)
    t.interpolation = "Cubic"
    bu = nt.nodes.new("ShaderNodeBump")
    bu.inputs["Distance"].default_value = scale
    bu.inputs["Strength"].default_value = 1
    nt.links.new(t.outputs["Color"], bu.inputs["Height"])
    nt.links.new(bu.outputs["Normal"], b.inputs["Normal"])
    if art is not None:  # a label in a color of its own
        q = nt.nodes.new("ShaderNodeTexImage")
        q.image = image(name + "-art", art)
        x = nt.nodes.new("ShaderNodeMix")
        x.data_type = "RGBA"
        x.name = "art"
        x.inputs[6].default_value = (*([c] * 3), 1)
        x.inputs[7].default_value = (0.42, 0.42, 0.43, 1)
        nt.links.new(q.outputs["Color"], x.inputs[0])
        nt.links.new(x.outputs[2], b.inputs["Base Color"])
    return m


def setup(size, samples, cy=0.0, key=3.1, fill=0.42, elev=24):
    sc = bpy.context.scene
    cam = bpy.data.cameras.new("c")
    cam.type = "ORTHO"
    cam.ortho_scale = W
    co = bpy.data.objects.new("c", cam)
    co.location = (0, cy, 10)
    sc.collection.objects.link(co)
    sc.camera = co

    def sun(az, el, e, angle):
        l = bpy.data.lights.new("s", "SUN")
        l.energy = e
        l.angle = math.radians(angle)
        o = bpy.data.objects.new("s", l)
        a, b = math.radians(az), math.radians(el)
        d = Vector((math.cos(a) * math.cos(b), math.sin(a) * math.cos(b), math.sin(b)))
        o.rotation_euler = d.to_track_quat("Z", "Y").to_euler()
        sc.collection.objects.link(o)

    sun(128, elev, key, 16)
    sun(-40, 50, 0.35, 40)
    w = bpy.data.worlds.new("w")
    sc.world = w
    w.use_nodes = True
    w.node_tree.nodes["Background"].inputs[0].default_value = (1, 1, 1, 1)
    w.node_tree.nodes["Background"].inputs[1].default_value = fill
    m = bpy.data.materials.new("floor")
    m.use_nodes = True
    b = m.node_tree.nodes["Principled BSDF"]
    b.inputs["Base Color"].default_value = (0.70, 0.71, 0.73, 1)
    b.inputs["Roughness"].default_value = 1
    b.inputs["Specular IOR Level"].default_value = 0
    f = bpy.data.objects.get("floor")
    if f:
        f.data.materials.clear()
        f.data.materials.append(m)
    sc.render.engine = "CYCLES"
    sc.cycles.samples = samples
    sc.cycles.use_denoising = True
    sc.cycles.max_bounces = 4
    sc.render.resolution_x = sc.render.resolution_y = size
    sc.render.resolution_percentage = 100
    sc.view_settings.view_transform = "Standard"
    sc.render.use_persistent_data = True
    return sc


def backdrop(sc, color=(0.56, 0.50, 0.44), far=-3.2):
    """a wall well behind a worn garment, with a pool of light"""
    m = bpy.data.materials.new("wall")
    m.use_nodes = True
    b = m.node_tree.nodes["Principled BSDF"]
    b.inputs["Base Color"].default_value = (*color, 1)
    b.inputs["Roughness"].default_value = 1
    b.inputs["Specular IOR Level"].default_value = 0
    bpy.ops.mesh.primitive_plane_add(size=40, location=(0, 0, far))
    bpy.context.object.data.materials.append(m)
    l = bpy.data.lights.new("pool", "SPOT")
    l.energy = 130
    l.spot_size = math.radians(75)
    l.spot_blend = 1
    l.shadow_soft_size = 1
    o = bpy.data.objects.new("pool", l)
    o.location = (-0.4, 0.9, far + 2.4)
    sc.collection.objects.link(o)


def finish(ob, thick=0.01, levels=2):
    ob.data.polygons.foreach_set("use_smooth", np.ones(len(ob.data.polygons), bool))
    t = ob.modifiers.new("t", "SOLIDIFY")
    t.thickness = thick
    t.offset = 0
    a = ob.modifiers.new("s", "SUBSURF")
    a.levels = a.render_levels = levels
    a.uv_smooth = "PRESERVE_BOUNDARIES"  # after the thickness, so that edges get round


def shot(sc, out):
    sc.render.filepath = os.path.abspath(out)
    t = time.time()
    bpy.ops.render.render(write_still=True)
    print(out, "render %.0fs" % (time.time() - t))


def data_pass(sc, ob, out, size):
    """pattern coordinates in red and green, coverage in blue"""
    old = [m for m in ob.data.materials]
    m = bpy.data.materials.new("uv")
    m.use_nodes = True
    nt = m.node_tree
    nt.nodes.clear()
    a = nt.nodes.new("ShaderNodeUVMap")
    a.uv_map = "pattern"
    x = nt.nodes.new("ShaderNodeSeparateXYZ")
    c = nt.nodes.new("ShaderNodeCombineXYZ")
    e = nt.nodes.new("ShaderNodeEmission")
    o = nt.nodes.new("ShaderNodeOutputMaterial")
    nt.links.new(a.outputs[0], x.inputs[0])
    nt.links.new(x.outputs[0], c.inputs[0])
    nt.links.new(x.outputs[1], c.inputs[1])
    c.inputs[2].default_value = 1
    nt.links.new(c.outputs[0], e.inputs[0])
    nt.links.new(e.outputs[0], o.inputs[0])
    k = bpy.data.materials.new("none")
    k.use_nodes = True
    k.node_tree.nodes.clear()
    o = k.node_tree.nodes.new("ShaderNodeOutputMaterial")
    e = k.node_tree.nodes.new("ShaderNodeEmission")
    e.inputs[0].default_value = (0, 0, 0, 1)
    k.node_tree.links.new(e.outputs[0], o.inputs[0])
    g = bpy.data.materials.new("part")
    g.use_nodes = True
    g.node_tree.nodes.clear()
    o = g.node_tree.nodes.new("ShaderNodeOutputMaterial")
    e = g.node_tree.nodes.new("ShaderNodeEmission")
    e.inputs[0].default_value = (0, 0, 1, 1)
    g.node_tree.links.new(e.outputs[0], o.inputs[0])
    keep = []
    for x in bpy.data.objects:
        if x.type in ("MESH", "CURVE"):
            keep.append((x, list(x.data.materials)))
            for i in range(max(1, len(x.data.materials))):
                if len(x.data.materials) == 0:
                    x.data.materials.append(None)
                x.data.materials[i] = m if x == ob else g if x.get("garment") else k
    st = sc.world.node_tree.nodes["Background"].inputs[1]
    w = st.default_value
    st.default_value = 0
    r = sc.render
    f = r.image_settings.file_format
    sc.view_settings.view_transform = "Raw"
    r.image_settings.file_format = "OPEN_EXR"
    r.image_settings.color_depth = "32"
    sc.cycles.use_denoising = False
    s = sc.cycles.samples
    sc.cycles.samples = 16
    # A blurred point would be a mix of coordinates from different places.
    lens = sc.camera.data.dof
    blur, lens.use_dof = lens.use_dof, False
    r.filepath = os.path.abspath(out)
    bpy.ops.render.render(write_still=True)
    im = bpy.data.images.load(r.filepath)
    px = np.empty(size * size * 4, np.float32)
    im.pixels.foreach_get(px)
    px = np.flipud(px.reshape(size, size, 4))[..., :3]
    r.image_settings.file_format = f
    r.image_settings.color_depth = "8"
    sc.view_settings.view_transform = "Standard"
    sc.cycles.use_denoising = True
    sc.cycles.samples = s
    st.default_value = w
    lens.use_dof = blur
    for x, ms in keep:
        for i, q in enumerate(ms):
            x.data.materials[i] = q
    return px


def quad(uvc, area):
    """corners of the picture that show the corners of the print area best"""
    n = uvc.shape[0]
    yy, xx = np.mgrid[0:n, 0:n] + 0.5
    cov = uvc[..., 2] > 0.999
    u, v = uvc[..., 0], 1 - uvc[..., 1]
    l, t, r, b = area
    k = cov & (u > l) & (u < r) & (v > t) & (v < b)
    A = np.c_[u[k], v[k], np.ones(k.sum())]
    X = np.linalg.lstsq(A, np.c_[xx[k], yy[k]], rcond=None)[0]
    c = np.array([(l, t, 1), (r, t, 1), (r, b, 1), (l, b, 1)]) @ X
    return c, X, k


def layers(uvc, area, pad=0.03, smooth=1 / 110):
    n = uvc.shape[0]
    c, X, _ = quad(uvc, area)
    yy, xx = np.mgrid[0:n, 0:n] + 0.5
    u, v = uvc[..., 0], 1 - uvc[..., 1]
    l, t, r, b = area
    inarea = (u > l - 0.01) & (u < r + 0.01) & (v > t - 0.01) & (v < b + 0.01)
    u, v = u.clip(l - 0.01, r + 0.01), v.clip(t - 0.01, b + 0.01)  # nothing is printed further out
    # where a pixel would be if the cloth were flat, minus where it is
    dx = u * X[0, 0] + v * X[1, 0] + X[2, 0] - xx
    dy = u * X[0, 1] + v * X[1, 1] + X[2, 1] - yy
    near = (
        ndimage.binary_erosion((uvc[..., 2] > 0.999) & (uvc[..., 0] > 0.01), iterations=2)
        & (xx > c[:, 0].min() - pad * n)
        & (xx < c[:, 0].max() + pad * n)
        & (yy > c[:, 1].min() - pad * n)
        & (yy < c[:, 1].max() + pad * n)
    )
    dx, dy = [
        ndimage.gaussian_filter(np.where(near, d, 0), n * smooth)
        / np.maximum(ndimage.gaussian_filter(near.astype(float), n * smooth), 1e-3)
        * near
        for d in (dx, dy)
    ]
    inarea &= near
    m = max(1.0, np.abs(dx[inarea]).max(), np.abs(dy[inarea]).max())
    d = np.dstack(
        [np.clip(np.round(128 + q / m * 127), 1, 255) for q in (dx, dy)] + [np.full((n, n), 128)]
    ).astype(np.uint8)
    return c, d, float(m)


def product_layers(sc, ob, out, size, area, smooth, bright):
    """all layers of a product without folds, where the light on the product is the light on the ink"""
    sc.render.image_settings.file_format = "PNG"
    uvc = data_pass(sc, ob, out + ".exr", size)
    corners, moves, px = layers(uvc, area, smooth=smooth)
    Image.fromarray(moves).save(out + "-displacement.png")
    Image.fromarray(np.uint8(np.round(uvc[..., 2].clip(0, 1) * 255))).save(out + "-mask.png")
    json.dump({"corners": corners.round(1).tolist(), "px": px}, open(out + ".json", "w"))
    print("shift", px, corners.round().tolist())
    shot(sc, out + "-white.png")
    white = np.asarray(Image.open(out + "-white.png").convert("L")).astype(float)
    ref = np.percentile(white[quad(uvc, area)[2]], bright)
    Image.fromarray(np.uint8((white / ref * 255).clip(0, 255))).save(out + "-shading.png")


def ink_light(white, cover, area, fold=2.2, thread=1.3, middle=0.90):
    """Light on the ink. Ink hides the soft shades that a white fabric shows, so folds count more than on the
    fabric, and the middle is below white, so that ridges are lighter than the rest."""
    n = white.shape[0]
    cover = cover > 0.99
    s = n / 400
    low = ndimage.gaussian_filter(np.where(cover, white, 0), s) / np.maximum(
        ndimage.gaussian_filter(cover.astype(float), s), 1e-3
    )
    ref = np.median(low[area])
    light = middle * (np.maximum(low, 1) / ref) ** fold * (white / np.maximum(low, 1)) ** thread
    return np.uint8(np.where(cover, light, middle).clip(0.25, 1) * 255)


def cords(ob, lines, thick, radius=0.017):
    """drawstrings that lie on the fabric, with eyelets and metal ends; they cover the print"""
    if not lines:
        return []
    me = ob.data
    n = len(me.vertices)
    co = np.empty(n * 3)
    me.vertices.foreach_get("co", co)
    co = co.reshape(-1, 3)
    li = np.empty(len(me.loops), int)
    me.loops.foreach_get("vertex_index", li)
    q = np.empty(len(me.loops) * 2)
    me.uv_layers["pattern"].data.foreach_get("uv", q)
    q = q.reshape(-1, 2)
    up = q[:, 0] < 1
    uv = np.full((n, 2), 9.0)
    uv[li[up]] = q[up]
    from scipy.spatial import cKDTree

    tree = cKDTree(uv)
    c = bpy.data.materials.new("cord")
    c.use_nodes = True
    b = c.node_tree.nodes["Principled BSDF"]
    b.inputs["Base Color"].default_value = (0.80, 0.80, 0.80, 1)
    b.inputs["Roughness"].default_value = 0.9
    b.inputs["Sheen Weight"].default_value = 0.3
    w = c.node_tree.nodes.new("ShaderNodeTexWave")
    w.wave_type = "BANDS"
    w.bands_direction = "DIAGONAL"
    w.inputs["Scale"].default_value = 26
    t = c.node_tree.nodes.new("ShaderNodeTexCoord")
    u = c.node_tree.nodes.new("ShaderNodeBump")
    u.inputs["Distance"].default_value = 0.006
    c.node_tree.links.new(t.outputs["Object"], w.inputs[0])
    c.node_tree.links.new(w.outputs["Color"], u.inputs["Height"])
    c.node_tree.links.new(u.outputs[0], b.inputs["Normal"])
    m = bpy.data.materials.new("metal")
    m.use_nodes = True
    b = m.node_tree.nodes["Principled BSDF"]
    b.inputs["Base Color"].default_value = (0.62, 0.62, 0.64, 1)
    b.inputs["Metallic"].default_value = 1
    b.inputs["Roughness"].default_value = 0.28

    def tube(p, r, mat):
        cu = bpy.data.curves.new("cord", "CURVE")
        cu.dimensions = "3D"
        cu.bevel_depth = r
        cu.bevel_resolution = 5
        cu.use_fill_caps = True
        s = cu.splines.new("POLY")
        s.points.add(len(p) - 1)
        s.points.foreach_set("co", np.c_[p, np.ones(len(p))].ravel())
        cu.materials.append(mat)
        bpy.context.scene.collection.objects.link(bpy.data.objects.new("cord", cu))

    for line in lines:
        line = np.asarray(line)
        d, j = tree.query(np.c_[line[:, 0], 1 - line[:, 1]], k=6)
        f = 1 / (d + 1e-4)
        f /= f.sum(1)[:, None]
        p = (co[j] * f[..., None]).sum(1)
        p = ndimage.gaussian_filter1d(p, 3, axis=0, mode="nearest")
        p[:, 2] = np.maximum(p[:, 2], ndimage.maximum_filter1d(p[:, 2], 9)) + thick / 2 + radius * 0.8
        p[:3, 2] -= np.array([radius * 2.5, radius * 1.2, 0])
        tube(p, radius, c)
        tube(p[-7:], radius * 1.22, m)
        bpy.ops.mesh.primitive_torus_add(
            location=(p[0, 0], p[0, 1], p[2, 2] - radius * 0.8),
            major_radius=0.034,
            minor_radius=0.010,
            major_segments=48,
            minor_segments=16,
        )
        bpy.context.object.data.materials.append(m)
        bpy.ops.object.shade_smooth()
    return [c]
