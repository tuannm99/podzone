from studio import *

# a sheet of 12 x 18 inches held by two wooden strips, on a plaster wall beside a window
size = int(sys.argv[1])
bpy.ops.wm.read_factory_settings(use_empty=True)
sc = bpy.context.scene
rng = np.random.default_rng(4)
PW, PH = 2.0, 3.0
nx, ny = 60, 90
X = np.linspace(-1, 1, nx + 1)
Y = np.linspace(-1, 1, ny + 1)
V = [
    (
        x * PW / 2,
        y * PH / 2,
        0.055
        + 0.018 * math.cos(x * 2.2 + 0.6) * math.cos(y * 1.4)
        + 0.05 * max(0, -y - 0.35) ** 2 * (0.6 + 0.4 * x),
    )
    for y in Y
    for x in X
]
F = [
    (j * (nx + 1) + i, j * (nx + 1) + i + 1, (j + 1) * (nx + 1) + i + 1, (j + 1) * (nx + 1) + i)
    for j in range(ny)
    for i in range(nx)
]
me = bpy.data.meshes.new("g")
me.from_pydata(V, [], F)
ob = bpy.data.objects.new("g", me)
sc.collection.objects.link(ob)
me.polygons.foreach_set("use_smooth", np.ones(len(F), bool))
li = np.empty(len(me.loops), int)
me.loops.foreach_get("vertex_index", li)
co_ = np.array(V)[li]
me.uv_layers.new(name="pattern").data.foreach_set("uv", (co_[:, :2] / W + 0.5).ravel())
m = bpy.data.materials.new("paper")
m.use_nodes = True
b = m.node_tree.nodes["Principled BSDF"]
b.inputs["Base Color"].default_value = (0.84, 0.84, 0.83, 1)
b.inputs["Roughness"].default_value = 0.55
b.inputs["Specular IOR Level"].default_value = 0.3
ob.data.materials.append(m)
bpy.ops.mesh.primitive_plane_add(size=30)
fl = bpy.context.object
fl.name = "floor"
setup(size, int(os.environ.get("SAMPLES", "32")))
for o in list(sc.objects):
    if o.type == "LIGHT":
        bpy.data.objects.remove(o)
co = bpy.data.objects["c"]
co.data.ortho_scale = W
f = bpy.data.materials["floor"]
nt = f.node_tree
b = nt.nodes["Principled BSDF"]
b.inputs["Base Color"].default_value = (0.62, 0.60, 0.57, 1)
no = nt.nodes.new("ShaderNodeTexNoise")
no.inputs["Scale"].default_value = 5
no.inputs["Detail"].default_value = 12
no.inputs["Roughness"].default_value = 0.62
bu = nt.nodes.new("ShaderNodeBump")
bu.inputs["Distance"].default_value = 0.05
bu.inputs["Strength"].default_value = 0.45
nt.links.new(no.outputs[0], bu.inputs["Height"])
nt.links.new(bu.outputs[0], b.inputs["Normal"])
wood = bpy.data.materials.new("wood")
wood.use_nodes = True
nt = wood.node_tree
b = nt.nodes["Principled BSDF"]
b.inputs["Roughness"].default_value = 0.55
tc = nt.nodes.new("ShaderNodeTexCoord")
mp = nt.nodes.new("ShaderNodeMapping")
mp.inputs["Scale"].default_value = (1.2, 26, 26)
nz = nt.nodes.new("ShaderNodeTexNoise")
nz.inputs["Scale"].default_value = 2.2
nz.inputs["Detail"].default_value = 8
cr = nt.nodes.new("ShaderNodeValToRGB")
cr.color_ramp.elements[0].position = 0.3
cr.color_ramp.elements[0].color = (0.30, 0.165, 0.075, 1)
cr.color_ramp.elements[1].position = 0.72
cr.color_ramp.elements[1].color = (0.60, 0.39, 0.21, 1)
nt.links.new(tc.outputs["Object"], mp.inputs[0])
nt.links.new(mp.outputs[0], nz.inputs["Vector"])
nt.links.new(nz.outputs[0], cr.inputs[0])
nt.links.new(cr.outputs[0], b.inputs["Base Color"])
for y in (PH / 2 + 0.03, -PH / 2 - 0.03):
    bpy.ops.mesh.primitive_cube_add(size=1, location=(0, y, 0.075))
    q = bpy.context.object
    q.scale = (PW + 0.1, 0.105, 0.12)
    bpy.ops.object.transform_apply(scale=True, location=False)
    bv = q.modifiers.new("b", "BEVEL")
    bv.width = 0.012
    bv.segments = 3
    q.data.materials.append(wood)
cu = bpy.data.curves.new("cord", "CURVE")
cu.dimensions = "3D"
cu.bevel_depth = 0.009
sp = cu.splines.new("POLY")
sp.points.add(2)
for p, c in zip(
    sp.points, ((-0.72, PH / 2 + 0.07, 0.08), (0, PH / 2 + 0.31, 0.05), (0.72, PH / 2 + 0.07, 0.08))
):
    p.co = (*c, 1)
co2 = bpy.data.objects.new("cord", cu)
sc.collection.objects.link(co2)
cm = bpy.data.materials.new("cord")
cm.use_nodes = True
cm.node_tree.nodes["Principled BSDF"].inputs["Base Color"].default_value = (0.05, 0.045, 0.04, 1)
cu.materials.append(cm)
bpy.ops.mesh.primitive_uv_sphere_add(radius=0.026, location=(0, PH / 2 + 0.315, 0.06))
bpy.context.object.data.materials.append(cm)
bpy.ops.object.shade_smooth()


# the sun through a window with bars, far enough to blur
def sun(d, e, angle):
    l = bpy.data.lights.new("s", "SUN")
    l.energy = e
    l.angle = math.radians(angle)
    o = bpy.data.objects.new("s", l)
    o.rotation_euler = Vector(d).to_track_quat("Z", "Y").to_euler()
    sc.collection.objects.link(o)


D = Vector((-1.5, 0.75, 1.0)).normalized()
sun(D, 1.9, 3.0)
sun((0.4, 0.3, 1), 0.8, 60)
c = D * 7
ax = Vector((0, 1, 0))
wall = bpy.data.materials.new("w")


def slab(x0, x1, y0, y1):
    z = 4.0
    o = D * (z / D.z)
    bpy.ops.mesh.primitive_plane_add(size=1, location=(o.x + (x0 + x1) / 2, o.y + (y0 + y1) / 2, z))
    q = bpy.context.object
    q.scale = (x1 - x0, y1 - y0, 1)
    q.visible_camera = False


slab(-0.17, -0.05, -9, 9)
slab(-9, 9, -0.62, -0.5)
slab(-9, 9, 1.5, 1.62)
slab(-2.2, -2.08, -9, 9)
slab(2.0, 2.12, -9, 9)
sc.world.node_tree.nodes["Background"].inputs[1].default_value = 0.5
out = "out/poster/front"
os.makedirs("out/poster", exist_ok=True)
sc.render.image_settings.file_format = "PNG"
sc.cycles.max_bounces = 3
l, t = 0.5 - PW / W / 2, 0.5 - PH / W / 2
A = (l, t, 1 - l, 1 - t)
uvc = data_pass(sc, ob, out + ".exr", size)
c_, q, m = layers(uvc, A)
Image.fromarray(q).save(out + "-displacement.png")
Image.fromarray(np.uint8(np.round(uvc[..., 2].clip(0, 1) * 255))).save(out + "-mask.png")
json.dump({"corners": c_.round(1).tolist(), "px": m}, open(out + ".json", "w"))
print("shift", m)
shot(sc, out + "-white.png")
W_ = np.asarray(Image.open(out + "-white.png").convert("L")).astype(float)
_, _, k = quad(uvc, A)
ref = np.percentile(W_[k], 90)
print("ref", ref)
Image.fromarray(np.uint8((W_ / ref * 255).clip(0, 255))).save(out + "-shading.png")
Image.open(out + "-white.png").save(out + "-dark.png")
