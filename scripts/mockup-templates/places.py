"""Where a product can be printed, and what a photo shows of it."""

from garment import *


class Panel:
    """a print on the front or the back of a garment, which is flat in the pattern"""

    def __init__(s, area, on):
        s.area, s.on = area, on

    def at(s, front, x, y):
        """for points of the pattern: how far right and down in the print, and whether it can be there"""
        l, t, r, b = s.area
        if s.on == "back":
            x = 1 - x  # as somebody behind it reads it
        return (x - l) / (r - l), (y - t) / (b - t), front == (s.on == "front")


class Label:
    """a print inside the back neck, read from the front"""

    def __init__(s, area):
        s.area = area

    def at(s, front, x, y):
        l, t, r, b = s.area
        return (x - l) / (r - l), (y - t) / (b - t), ~front


class Fold:
    """a print around an edge where the front goes over into the back, such as the top of a sleeve.
    side is 1 for the left of the wearer and -1 for the right. line is the edge on the left."""

    def __init__(s, line, side, start, length, width, back=0.0):
        s.line, s.side, s.start, s.length, s.width, s.back = np.asarray(line), side, start, length, width, back

    def at(s, front, x, y):
        a = s.line[0]
        d = s.line[-1] - a
        d = d / np.hypot(*d)
        n = np.array([-d[1], d[0]])  # into the garment
        along, inward = (s.line - a) @ d, (s.line - a) @ n
        order = np.argsort(along)
        x = x if s.side > 0 else 1 - x
        px, py = x - a[0], y - a[1]
        q = px * d[0] + py * d[1]
        deep = px * n[0] + py * n[1] - np.interp(q, along[order], inward[order])
        deep = np.where(front, -deep, deep) - s.back
        return 0.5 + s.side * deep / s.width, (q - s.start) / s.length, np.abs(deep) < s.width


class Wrap:
    """a print on a mug. middle is how far around from the handle it is, in degrees, as seen from above"""

    radius, middle_height, unit = 0.80, 0.96, 3.0  # as in mug.py; the pattern is a square of 3 units
    inch = 0.5

    def __init__(s, handle, middle, width, height=3.0):
        s.at_, s.width, s.height = handle + middle, width * s.inch, height * s.inch

    def at(s, front, x, y):
        around = np.degrees((x - 0.5) * s.unit / s.radius) - s.at_
        around = (around + 180) % 360 - 180
        return 0.5 + np.radians(around) * s.radius / s.width, 0.5 + (y - 0.5) * s.unit / s.height, front


def mug_places(handle):
    """two prints beside the handle, or one that goes around to it"""
    return {
        "left": Wrap(handle, 76, 3.0),
        "right": Wrap(handle, -76, 3.0),
        "around": Wrap(handle, 180, 8.5),
    }


def points(uvc, back=False):
    """what every pixel shows: whether it is the front of the wearer, and its point in the pattern.
    x counts to the left of the wearer; back is for garments that were made with the back on top."""
    u, v = uvc[..., 0], 1 - uvc[..., 1]
    under = u > 1.5
    x = np.where(under, u - 2, u)
    sure = (uvc[..., 2] > 0.999) & (x > 0.02) & (x < 0.98)
    return (under if back else ~under), (1 - x if back else x), v, sure


def flat_fit(places, pixels):
    """the flat picture of a print that is nearest to the bent one. When some points are far away, the
    largest distance counts instead of the mean, since a map with long ways has coarse steps"""
    fit = lambda w: np.linalg.lstsq(places * w, pixels * w, rcond=None)[0]
    X = fit(1)
    if np.abs(places @ X - pixels).max() < 0.02 * pixels.max():
        return X
    pick = np.random.default_rng(1).permutation(len(places))[:20000]
    places, pixels = places[pick], pixels[pick]
    w = np.ones(len(places))
    best = (np.inf, X)
    for _ in range(60):
        X = fit(np.sqrt(w)[:, None])
        away = np.hypot(*(places @ X - pixels).T)
        best = min(best, (away.max(), X), key=lambda q: q[0])
        w = w * away
        w /= w.mean()
    return best[1]


def surface(uvc, place, back=False, smooth=1 / 110, least=0.002):
    """corners, mask, displacement, reach and pixels of one print in a photo, or None if it does not show"""
    n = uvc.shape[0]
    front, x, y, sure = points(uvc, back)
    s, t, there = place.at(front, x, y)
    pad = 0.03
    near = sure & there & (s > -pad) & (s < 1 + pad) & (t > -pad) & (t < 1 + pad)
    near = ndimage.binary_opening(near, iterations=2)
    # A sliver of the other end of a print that goes around a mug would spoil the fit.
    parts, count = ndimage.label(near)
    if count > 1:
        sizes = np.bincount(parts.ravel())
        sizes[0] = 0
        near = (sizes > sizes.max() / 100)[parts]
    k = near & (s > 0) & (s < 1) & (t > 0) & (t < 1)
    if k.mean() < least:
        return None
    yy, xx = np.mgrid[0:n, 0:n] + 0.5
    X = flat_fit(np.c_[s[k], t[k], np.ones(k.sum())], np.c_[xx[k], yy[k]])
    if X[0, 0] * X[1, 1] < X[0, 1] * X[1, 0]:
        return None  # a mirror image: the other side of the fabric
    corners = np.array([(0, 0, 1), (1, 0, 1), (1, 1, 1), (0, 1, 1)]) @ X
    weight = np.maximum(ndimage.gaussian_filter(near.astype(float), n * smooth), 1e-4)
    moves = [
        ndimage.gaussian_filter(np.where(near, s * X[0, i] + t * X[1, i] + X[2, i] - at, 0), n * smooth) / weight
        for i, at in ((0, xx), (1, yy))
    ]
    # the seam between front and back is a line of pixels that show both
    seen = ndimage.binary_closing(near, iterations=3) & (uvc[..., 2] > 0)
    edge = ndimage.binary_dilation(seen, iterations=2) & (uvc[..., 2] > 0)
    moves = [np.where(edge, m, 0) for m in moves]
    px = max(1.0, *(np.abs(m[k]).max() for m in moves))
    moves = np.dstack([np.clip(np.round(128 + m / px * 127), 1, 255) for m in moves] + [np.full((n, n), 128)])
    mask = ndimage.gaussian_filter(seen.astype(float), 0.7) * uvc[..., 2].clip(0, 1)
    return corners, np.uint8(np.round(mask * 255)), np.uint8(moves), float(px), k


def save_surfaces(uvc, places, out, back=False, **how):
    """returns the pixels that any print can reach"""
    found, printed = {}, np.zeros(uvc.shape[:2], bool)
    for name, place in places.items():
        r = surface(uvc, place, back, **how)
        if r is None:
            continue
        corners, mask, moves, px, seen = r
        Image.fromarray(mask).save(f"{out}--{name}-mask.png")
        Image.fromarray(moves).save(f"{out}--{name}-displacement.png")
        found[name] = {"corners": corners.round(1).tolist(), "px": px}
        printed |= seen
        print(out, name, "shift %.1f" % px, corners.round().tolist())
    with open(out + ".json", "w") as f:
        json.dump(found, f)
    return printed
