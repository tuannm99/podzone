"""Simple furniture and things to stand around a product."""

from studio import *


def material(name, color, rough=0.6, **inputs):
    m = bpy.data.materials.new(name)
    m.use_nodes = True
    b = m.node_tree.nodes["Principled BSDF"]
    b.inputs["Base Color"].default_value = (*color, 1)
    b.inputs["Roughness"].default_value = rough
    for key, value in inputs.items():
        b.inputs[key.replace("_", " ")].default_value = value
    return m


def wood(dark=(0.16, 0.075, 0.032), light=(0.42, 0.235, 0.115), stretch=(1.2, 16, 16), rough=0.42):
    m = material("wood", light, rough)
    nt = m.node_tree
    b = nt.nodes["Principled BSDF"]
    at = nt.nodes.new("ShaderNodeTexCoord")
    turn = nt.nodes.new("ShaderNodeMapping")
    turn.inputs["Scale"].default_value = stretch
    grain = nt.nodes.new("ShaderNodeTexNoise")
    grain.inputs["Scale"].default_value = 1.3
    grain.inputs["Detail"].default_value = 10
    grain.inputs["Distortion"].default_value = 0.6
    ramp = nt.nodes.new("ShaderNodeValToRGB")
    ramp.color_ramp.elements[0].position, ramp.color_ramp.elements[0].color = 0.32, (*dark, 1)
    ramp.color_ramp.elements[1].position, ramp.color_ramp.elements[1].color = 0.70, (*light, 1)
    bump = nt.nodes.new("ShaderNodeBump")
    bump.inputs["Distance"].default_value = 0.01
    bump.inputs["Strength"].default_value = 0.35
    nt.links.new(at.outputs["Object"], turn.inputs[0])
    nt.links.new(turn.outputs[0], grain.inputs["Vector"])
    nt.links.new(grain.outputs[0], ramp.inputs[0])
    nt.links.new(ramp.outputs[0], b.inputs["Base Color"])
    nt.links.new(grain.outputs[0], bump.inputs["Height"])
    nt.links.new(bump.outputs[0], b.inputs["Normal"])
    return m


def plaster(color):
    m = material("plaster", color, 1, Specular_IOR_Level=0)
    nt = m.node_tree
    n = nt.nodes.new("ShaderNodeTexNoise")
    n.inputs["Scale"].default_value = 4
    n.inputs["Detail"].default_value = 12
    u = nt.nodes.new("ShaderNodeBump")
    u.inputs["Distance"].default_value = 0.04
    u.inputs["Strength"].default_value = 0.35
    nt.links.new(n.outputs[0], u.inputs["Height"])
    nt.links.new(u.outputs[0], nt.nodes["Principled BSDF"].inputs["Normal"])
    return m


def box(center, size, mat, turn=0.0, bevel=0.015):
    """turn is around the vertical axis z, in degrees"""
    bpy.ops.mesh.primitive_cube_add(size=1, location=center, rotation=(0, 0, math.radians(turn)))
    o = bpy.context.object
    o.scale = size
    bpy.ops.object.transform_apply(scale=True, location=False, rotation=False)
    b = o.modifiers.new("b", "BEVEL")
    b.width = min(bevel, min(size) * 0.45)
    b.segments = 3
    o.data.materials.append(mat)
    return o


def turned(profile, at, mat, n=96):
    """a body of rotation around z; profile is pairs of radius and height"""
    v, f, k = [], [], len(profile)
    for i in range(n):
        a = 2 * math.pi * i / n
        v += [(r * math.cos(a), r * math.sin(a), z) for r, z in profile]
        j = (i + 1) % n
        f += [(i * k + q, j * k + q, j * k + q + 1, i * k + q + 1) for q in range(k - 1)]
    me = bpy.data.meshes.new("turned")
    me.from_pydata(v, [], f)
    me.polygons.foreach_set("use_smooth", np.ones(len(f), bool))
    o = bpy.data.objects.new("turned", me)
    o.location = at
    bpy.context.scene.collection.objects.link(o)
    me.materials.append(mat)
    return o


def book(center, size, cover, turn=0.0):
    x, y, z = size
    box(center, (x * 0.985, y * 0.97, z * 0.80), material("pages", (0.80, 0.76, 0.68), 0.9), turn, 0.004)
    for s in (-1, 1):
        box((center[0], center[1], center[2] + s * z * 0.45), (x, y, z * 0.10), cover, turn, 0.006)
    a = math.radians(turn)
    d = y / 2 - 0.01
    box(
        (center[0] + d * math.sin(a), center[1] - d * math.cos(a), center[2]),
        (x, 0.02, z),
        cover,
        turn,
        0.008,
    )


def plant(at, height, mat, stems=9, seed=3, leaf=0.17):
    """thin stems with leaves in pairs, like eucalyptus"""
    rng = np.random.default_rng(seed)
    stalk = material("stalk", (0.16, 0.12, 0.07), 0.8)
    for i in range(stems):
        a = rng.uniform(0, 2 * math.pi)
        lean = rng.uniform(0.10, 0.42) * height
        h = height * rng.uniform(0.72, 1.0)
        t = np.linspace(0, 1, 14)
        p = np.c_[
            at[0] + math.cos(a) * lean * t**1.7,
            at[1] + math.sin(a) * lean * t**1.7,
            at[2] + h * t - 0.12 * h * t**3,
        ]
        cu = bpy.data.curves.new("stem", "CURVE")
        cu.dimensions = "3D"
        cu.bevel_depth = 0.008
        s = cu.splines.new("POLY")
        s.points.add(len(p) - 1)
        s.points.foreach_set("co", np.c_[p, np.ones(len(p))].ravel())
        cu.materials.append(stalk)
        bpy.context.scene.collection.objects.link(bpy.data.objects.new("stem", cu))
        for q in range(5, 14):
            for side in (-1, 1):
                b = rng.uniform(0, 2 * math.pi)
                size = leaf * rng.uniform(0.65, 1.1) * (1.15 - 0.5 * q / 13)
                v, f = [], []
                for u in np.linspace(0, 1, 9):
                    w = 0.36 * size * math.sin(math.pi * min(1, u * 0.96 + 0.03)) ** 0.8
                    v += [
                        (u * size, -w, 0.12 * w),
                        (u * size, 0, -0.1 * size * u * u),
                        (u * size, w, 0.12 * w),
                    ]
                f = [
                    (3 * j + c, 3 * j + 3 + c, 3 * j + 4 + c, 3 * j + 1 + c) for j in range(8) for c in (0, 1)
                ]
                me = bpy.data.meshes.new("leaf")
                me.from_pydata(v, [], f)
                me.polygons.foreach_set("use_smooth", np.ones(len(f), bool))
                me.materials.append(mat)
                o = bpy.data.objects.new("leaf", me)
                o.location = p[q]
                o.rotation_euler = (rng.uniform(-0.6, 0.6), -rng.uniform(-0.3, 0.9), b)
                bpy.context.scene.collection.objects.link(o)


def light(at, to, size, energy, color=(1, 1, 1)):
    l = bpy.data.lights.new("a", "AREA")
    l.shape = "RECTANGLE"
    l.size, l.size_y = size
    l.energy = energy
    l.color = color
    o = bpy.data.objects.new("a", l)
    o.location = at
    o.rotation_euler = (Vector(at) - Vector(to)).to_track_quat("Z", "Y").to_euler()
    bpy.context.scene.collection.objects.link(o)


def camera(at, to, lens, focus=None, fstop=2.8):
    """replaces the camera and the lights of setup()"""
    sc = bpy.context.scene
    for o in list(sc.objects):
        if o.type in ("LIGHT", "CAMERA"):
            bpy.data.objects.remove(o)
    cam = bpy.data.cameras.new("c")
    cam.lens = lens
    if focus:
        cam.dof.use_dof = True
        cam.dof.focus_distance = focus
        cam.dof.aperture_fstop = fstop
    o = bpy.data.objects.new("c", cam)
    o.location = at
    o.rotation_euler = (Vector(at) - Vector(to)).to_track_quat("Z", "Y").to_euler()
    sc.collection.objects.link(o)
    sc.camera = o
    return cam
