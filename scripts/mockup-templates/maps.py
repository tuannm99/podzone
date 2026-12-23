"""Height of the fabric in pattern coordinates: weave, ribs, seams and stitches."""

from garment import *

MAP = int(os.environ.get("MAP", "4096"))


def dist_to(line, size=MAP):
    im = Image.new("L", (size, size), 255)
    ImageDraw.Draw(im).line([tuple(q) for q in np.asarray(line) * size], fill=0, width=1)
    return ndimage.distance_transform_edt(np.asarray(im) > 0) / size


def inside(poly, size=MAP):
    return raster(poly, size)


def groove(d, w=0.0011):
    return -np.exp(-((d / w) ** 2))


def stitch(d, line, off, mask=None, size=MAP):
    """a row of stitches at a distance from a line"""
    near = np.abs(d - off)
    yy, xx = np.mgrid[0:size, 0:size] / size
    seg = np.asarray(line)
    k = ndimage.gaussian_filter(d, 3)
    gy, gx = np.gradient(k)
    n = np.hypot(gx, gy) + 1e-9
    tx, ty = -gy / n, gx / n
    along = xx * tx + yy * ty
    dash = np.sin(along * 2 * np.pi / 0.0042) * 0.5 + 0.5
    return np.exp(-((near / 0.0007) ** 2)) * (dash * 0.9 - 0.55)


def knit(size=MAP, pitch=0.0021):
    yy, xx = np.mgrid[0:size, 0:size].astype(np.float32) / size
    a = np.sin(xx * 2 * np.pi / pitch)
    b = np.sin(yy * 2 * np.pi / pitch * 1.3 + a * 1.2)
    rng = np.random.default_rng(3)
    no = ndimage.gaussian_filter(rng.normal(size=(size, size)).astype(np.float32), (3, 1.2))
    no /= no.std()
    slub = ndimage.gaussian_filter(rng.normal(size=(size, size)).astype(np.float32), (1.2, 14))
    slub /= slub.std()
    return a * 0.35 + b * 0.35 + no * 0.25 + slub * 0.15
