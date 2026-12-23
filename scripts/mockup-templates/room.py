"""The poster in a frame above a sideboard. room.py size"""

from props import *
from places import Panel

size = int(sys.argv[1])
bpy.ops.wm.read_factory_settings(use_empty=True)
sc = bpy.context.scene
PW, PH, UP = 2.0, 3.0, 3.35  # the sheet, and the height of its middle; the floor is at z = 0
me = bpy.data.meshes.new("g")
c = [(-PW / 2, -PH / 2), (PW / 2, -PH / 2), (PW / 2, PH / 2), (-PW / 2, PH / 2)]
me.from_pydata([(x, -0.05, UP + y) for x, y in c], [], [(0, 1, 2, 3)])
sheet = bpy.data.objects.new("g", me)
sc.collection.objects.link(sheet)
me.uv_layers.new(name="pattern").data.foreach_set("uv", (np.array(c) / W + 0.5).ravel())
me.materials.append(material("paper", (0.82, 0.82, 0.81), 0.55, Specular_IOR_Level=0.25))
oak = wood((0.30, 0.17, 0.08), (0.56, 0.37, 0.20), (14, 14, 1.2))
flat = wood((0.30, 0.17, 0.08), (0.56, 0.37, 0.20), (1.2, 14, 14))
for s in (-1, 1):
    box((s * (PW / 2 + 0.035), -0.075, UP), (0.09, 0.149, PH - 0.02), oak, bevel=0.008)
    box((0, -0.075, UP + s * (PH / 2 + 0.035)), (PW + 0.16, 0.15, 0.09), flat, bevel=0.008)

bpy.ops.mesh.primitive_plane_add(size=40, location=(0, 0, 0), rotation=(math.radians(90), 0, 0))
bpy.context.object.data.materials.append(plaster((0.50, 0.52, 0.47)))
bpy.ops.mesh.primitive_plane_add(size=40, location=(0, 0, 0))
bpy.context.object.data.materials.append(wood((0.20, 0.11, 0.055), (0.36, 0.22, 0.12)))
# the sideboard
TOP = 1.32
board = wood((0.22, 0.105, 0.045), (0.40, 0.22, 0.11), (1.0, 13, 13))
box((0, -0.62, TOP - 0.04), (5.4, 1.12, 0.08), board)
box((0, -0.62, TOP - 0.50), (5.3, 1.04, 0.84), board)
gap = material("gap", (0.03, 0.02, 0.015))
for x in (-0.885, 0.885):
    box((x, -1.139, TOP - 0.50), (0.014, 0.01, 0.80), gap, bevel=0.001)
black = material("metal", (0.03, 0.03, 0.03), 0.4, Metallic=0.6)
for x in (-0.99, -0.78, 0.99):
    box((x, -1.165, TOP - 0.36), (0.02, 0.05, 0.24), black, bevel=0.008)
for x in (-2.4, 2.4):
    box((x, -0.98, 0.20), (0.06, 0.06, 0.42), black)
# on it
clay = material("clay", (0.60, 0.50, 0.40), 0.75)
pot = [(0, 0), (0.17, 0), (0.24, 0.10), (0.27, 0.26), (0.23, 0.46), (0.12, 0.60), (0.10, 0.70), (0.125, 0.76)]
turned(pot + [(0.105, 0.75), (0.085, 0.68)], (-1.72, -0.62, TOP), clay)
plant((-1.72, -0.62, TOP + 0.60), 1.35, material("leaf", (0.13, 0.20, 0.125), 0.6), stems=10, leaf=0.21)
z = TOP
for size_, color, turn in (
    ((0.86, 0.62, 0.11), (0.42, 0.20, 0.12), 4),
    ((0.80, 0.58, 0.09), (0.70, 0.65, 0.55), -3),
    ((0.70, 0.52, 0.12), (0.10, 0.15, 0.19), 7),
):
    book((1.62, -0.62, z + size_[2] / 2), size_, material("cover", color, 0.7), turn)
    z += size_[2]
bowl = [(0, 0), (0.10, 0), (0.12, 0.02), (0.22, 0.12), (0.245, 0.20), (0.232, 0.20), (0.20, 0.12), (0, 0.04)]
turned(bowl, (1.60, -0.62, z), material("bowl", (0.78, 0.76, 0.72), 0.35))

setup(size, int(os.environ.get("SAMPLES", "32")))
camera((0.0, -13.5, 2.95), (0.0, 0, 2.95), 82)
light((-5.5, -4.6, 5.2), (0.2, 0, 2.4), (2.4, 3.2), 430, (1.0, 0.95, 0.88))
light((4, -8, 5), (0, 0, 2.5), (5, 5), 150, (0.92, 0.96, 1.0))
sc.world.node_tree.nodes["Background"].inputs[1].default_value = 0.42
out = "out/poster/front-room"
os.makedirs("out/poster", exist_ok=True)
l, t = 0.5 - PW / W / 2, 0.5 - PH / W / 2
product_layers(sc, sheet, out, size, {"front": Panel((l, t, 1 - l, 1 - t), "front")}, smooth=1 / 110, bright=90)
