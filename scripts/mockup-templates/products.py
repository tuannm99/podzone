from sew import *
from maps import *
from places import *
import maps

S = maps.MAP


def flip(L):
    L = np.asarray(L, float)
    return np.c_[1 - L[:, 0], L[:, 1]]


def both(L):
    return np.vstack([flip(L)[::-1], L])


def seg(p, a, b):
    a, b = np.array(a, float), np.array(b, float)
    t = np.clip(((p - a) @ (b - a)) / ((b - a) @ (b - a)), 0, 1)
    return np.hypot(*(p - (a + t[:, None] * (b - a))).T)


def grid():
    return np.mgrid[0:S, 0:S].astype(np.float32) / S


def rows(d, *offs):
    return sum(stitch(d, None, o) * 1.3 for o in offs)


K = 0.86


def short(a):
    a = np.array(a, float)
    y = a[..., 1]
    a[..., 1] = np.where(y > 0.4, 0.4 + (y - 0.4) * K, y)
    return a


class Top:
    """a garment with a neck, two sleeves and an open hem"""

    weave = 0.12
    wider, longer, turn = 0.08, 0.02, -13
    pocket = False
    hood = False
    rib = None
    vnotch = False
    bump = 0.0028
    thick = 0.01
    args = dict(shrink=-0.042, p=4.0, bend=1.0)
    backarea = (0.35, 0.24, 0.65, 0.64)
    sleeve = (0.115, 0.10, 0.10)  # where a print starts below the shoulder, its length and its width

    def __init__(s, back):
        s.isback = back
        s.neck = s.backneck if back else s.frontneck
        s.under = s.frontneck if back else s.backneck
        s.cuff = short(s.cuff)
        s.arm = short(s.arm)
        s.hem = 0.4 + (s.hem - 0.4) * K

    def necks(s, n):
        return path((0.5, n), ("C", (0.552, n), (0.590, s.collar[1] + 0.053), s.collar))

    def outline(s, n):
        return mirror(
            np.vstack(
                [even(np.vstack([s.necks(n), s.collar])), even(np.vstack([short(s.side()), (0.5, s.hem)]))]
            )
        )

    def panels(s):
        return s.outline(s.neck), s.outline(s.under), (), ()

    def isopen(s, p):
        x = abs(p[0] - 0.5) + 0.5
        q = np.array([[x, p[1]]])
        return (
            p[1] > s.hem - 0.012
            and x < s.hemx - 0.002
            or (x < s.collar[0] - 0.002 and p[1] < 0.3)
            or (seg(q, *s.cuff)[0] < 0.004 and s.cuff[1][0] + 0.003 < x < s.cuff[0][0] - 0.003)
        )

    def rest(s, uv):
        r = uv[:, 0] > 0.5
        x = np.where(r, uv[:, 0], 1 - uv[:, 0])
        y = uv[:, 1]
        a = np.radians(s.turn) * np.clip((x - s.pivot[0] + 0.035) / 0.09, 0, 1)
        cx, cy = s.pivot
        dx, dy = x - cx, y - cy
        x2 = cx + dx * np.cos(a) - dy * np.sin(a)
        y2 = cy + dx * np.sin(a) + dy * np.cos(a)
        body = np.clip((s.pivot[0] + 0.06 - x) / 0.05, 0, 1)
        x2 = 0.5 + (x2 - 0.5) * (1 + s.wider * np.clip((y - 0.30) / 0.3, 0, 1) * body)
        y2 = y2 + s.longer * (y2 - 0.1) * body
        return np.c_[np.where(r, x2, 1 - x2), y2]

    def pins(s, uv):
        q = np.c_[abs(uv[:, 0] - 0.5) + 0.5, uv[:, 1]]
        w = np.clip(1 - seg(q, *s.cuff) / 0.03, 0, 1)
        return (
            np.maximum(
                w,
                np.clip(1 - np.hypot(q[:, 0] - s.hemx, q[:, 1] - s.hem) / 0.05, 0, 1)
                + np.clip(1 - np.hypot(q[:, 0] - s.collar[0], q[:, 1] - s.collar[1]) / 0.05, 0, 1),
            )
            * 0.9
        )

    def height(s, front):
        yy, xx = grid()
        h = knit() * s.weave
        n = s.under if front == s.isback else s.neck
        if not s.hood:
            nl = both(s.necks(n))
            d = dist_to(nl)
            ang = np.arctan2(yy - 0.03, xx - 0.5)
            h = np.where(d < 0.021, np.sin(ang * 330) * 0.55 + 0.9, h)
            h += groove(np.abs(d - 0.021)) * 2.2 + rows(d, 0.0255, 0.0295)
        for L, g in ((s.arm, 1), (flip(s.arm), -1)):
            d = dist_to(L)
            body = (xx - 0.5) * g < np.interp(yy, s.arm[::-1, 1], s.arm[::-1, 0]) - 0.5
            h += (
                groove(d) * 2.4
                + rows(np.where(body, d, 1), 0.0045, 0.0085)
                + np.where(body & (d < 0.0105), 0.25, 0)
            )
        up = short(s.side())
        up = up[:40]  # shoulder seam, a little to the front
        if front:
            for L in (up + [0, 0.013], flip(up + [0, 0.013])):
                d = dist_to(L)
                h += groove(d) * 2.4 + rows(d, 0.0045)
        if s.vnotch and front:
            V = np.array([(0.466, n + 0.0195), (0.5, n + 0.066), (0.534, n + 0.0195)])
            i = raster(V, S)
            d = dist_to(V)
            h = (
                np.where(i & (yy > n + 0.022), np.sin(xx * 2 * np.pi / 0.0052) * 0.6 + 0.5, h)
                + groove(d) * 2.6
                + rows(np.where(i, 1, d), 0.0045)
            )
        if s.hood:
            d = dist_to(both(s.hoodseam(front)))
            h += groove(d) * 2.4 + rows(d, 0.004)
            if front:
                d = dist_to(s.opening())
                h += np.where(d < 0.022, 0.5, 0) + rows(d, 0.0215)
            else:
                d = dist_to(np.array([(0.5, 0.0), (0.5, s.hoodseam(False)[0][1])]))
                h += groove(d) * 2.2
        for L in (s.cuff, s.cuff[::-1] * [-1, 1] + [1, 0]):
            d = dist_to(L)
            c = L[1] - L[0]
            c = c / np.hypot(*c)
            t = xx * c[0] + yy * c[1]
            if s.rib:
                b = d < s.rib
                h = (
                    np.where(b, np.sin(t * 2 * np.pi / 0.0052) * 0.6 + 0.5, h)
                    + groove(np.abs(d - s.rib)) * 2.6
                )
            else:
                h += np.where(d < 0.021, 0.35, 0) + rows(d, 0.0195, 0.022)
        d = np.abs(s.hem - yy)
        if s.rib:
            h = (
                np.where(d < s.rib, np.sin(xx * 2 * np.pi / 0.0052) * 0.6 + 0.5, h)
                + groove(np.abs(d - s.rib)) * 2.6
            )
        else:
            h += np.where(d < 0.024, 0.35, 0) + rows(d, 0.022, 0.0245)
        if s.pocket and front:
            P = short(
                [(0.385, 0.675), (0.615, 0.675), (0.685, 0.785), (0.685, 0.90), (0.315, 0.90), (0.315, 0.785)]
            )
            d = dist_to(np.vstack([P, P[:1]]))
            i = raster(P, S)
            h += ndimage.gaussian_filter(i.astype(np.float32), 4) * 2.2 + rows(
                d * i + (~i) * 1, 0.004, 0.0075
            )
            for a, b in ((1, 2), (0, 5)):
                d = dist_to(P[[a, b]])
                h += groove(d, 0.0028) * 3.5 + rows(d * i + (~i) * 1, 0.014)
            for q in P[[0, 1, 2, 5]]:  # bartacks
                e = np.array([-1 if q[0] > 0.5 else 1, 0])
                d = dist_to(np.array([q + e * 0.004 + [0, 0.004], q + e * 0.019 + [0, 0.004]]))
                h += np.where(d < 0.0022, np.sin(xx * 2 * np.pi / 0.0016) * 0.5 + 1.3, 0)
        return h

    def places(s):
        """every place to print, for a garment that was made with its front on top"""
        return {
            "front": Panel(s.area, "front"),
            "back": Panel(s.backarea, "back"),
            **{n: Fold(short(s.side())[40:80], side, *s.sleeve) for n, side in (("left-sleeve", 1), ("right-sleeve", -1))},
        }

    def cords(s):
        return []


class TShirt(Top):
    frontneck, backneck = 0.186, 0.110
    collar = (0.603, 0.092)
    hem = 0.934
    hemx = 0.752
    pivot = (0.735, 0.16)
    area = (0.35, 0.24, 0.65, 0.64)
    cuff = np.array([(0.935, 0.405), (0.805, 0.462)])
    arm = bezier((0.742, 0.365), (0.722, 0.29), (0.722, 0.20), (0.748, 0.142))

    def places(s):
        y = s.backneck + 0.027
        return {**super().places(), "inside-neck": Label((0.4625, y, 0.5375, y + 0.0375))}

    def side(s):
        return path(
            (0.603, 0.092),
            ("C", (0.66, 0.108), (0.71, 0.122), (0.75, 0.142)),
            ("C", (0.82, 0.18), (0.895, 0.31), (0.935, 0.405)),
            ("L", (0.805, 0.462)),
            ("C", (0.787, 0.42), (0.768, 0.39), (0.742, 0.365)),
            ("C", (0.748, 0.55), (0.747, 0.75), (0.752, 0.925)),
            ("C", (0.67, 0.931), (0.58, 0.934), (0.5, 0.934)),
        )


class Sweatshirt(Top):
    vnotch = True
    frontneck, backneck = 0.168, 0.110
    collar = (0.60, 0.092)
    hem = 0.93
    hemx = 0.742
    pivot = (0.74, 0.17)
    area = (0.35, 0.24, 0.65, 0.64)
    rib = 0.045
    sleeve = (0.12, 0.35, 0.10)
    turn = -7
    weave = 0.16
    thick = 0.016
    bump = 0.004
    args = dict(shrink=-0.045, p=4.6, bend=1.8)
    cuff = np.array([(0.955, 0.80), (0.866, 0.824)])
    arm = bezier((0.752, 0.40), (0.727, 0.30), (0.727, 0.21), (0.757, 0.145))

    def side(s):
        return path(
            (0.60, 0.092),
            ("C", (0.66, 0.108), (0.715, 0.124), (0.757, 0.145)),
            ("C", (0.85, 0.195), (0.90, 0.45), (0.948, 0.755)),
            ("L", (0.955, 0.80)),
            ("L", (0.866, 0.824)),
            ("L", (0.853, 0.777)),
            ("C", (0.822, 0.66), (0.785, 0.50), (0.752, 0.40)),
            ("C", (0.758, 0.55), (0.762, 0.75), (0.758, 0.885)),
            ("L", (0.742, 0.925)),
            ("C", (0.67, 0.929), (0.58, 0.93), (0.5, 0.93)),
        )


class Hoodie(Sweatshirt):
    hood = pocket = True
    vnotch = False
    collar = (0.628, 0.182)
    hem = 0.955
    pivot = (0.745, 0.245)
    area = (0.35, 0.325, 0.65, 0.625)
    backarea = (0.35, 0.31, 0.65, 0.71)
    backneck = frontneck = 0
    cuff = np.array([(0.96, 0.84), (0.871, 0.864)])
    arm = bezier((0.757, 0.47), (0.732, 0.37), (0.732, 0.28), (0.762, 0.215))
    args = dict(shrink=-0.045, p=4.6, bend=1.8)

    def places(s):
        edge = s.necks(0)
        edge = edge[(edge[:, 1] > 0.065) & (edge[:, 1] < 0.18)]
        return {**super().places(), "hood": Fold(edge, 1, 0.006, 0.10, 0.10, 0.02)}

    def cords(s):
        """from the eyelets down, in pattern coordinates"""
        if s.isback:
            return []
        return [
            path(
                (0.468, 0.262),
                ("C", (0.462, 0.30), (0.455, 0.335), (0.462, 0.372)),
                ("C", (0.466, 0.395), (0.468, 0.41), (0.463, 0.432)),
            ),
            path(
                (0.532, 0.262),
                ("C", (0.540, 0.295), (0.549, 0.33), (0.541, 0.365)),
                ("C", (0.536, 0.39), (0.533, 0.42), (0.540, 0.452)),
            ),
        ]

    def side(s):
        return path(
            (0.628, 0.182),
            ("C", (0.67, 0.188), (0.72, 0.196), (0.762, 0.215)),
            ("C", (0.855, 0.265), (0.905, 0.50), (0.953, 0.795)),
            ("L", (0.96, 0.84)),
            ("L", (0.871, 0.864)),
            ("L", (0.858, 0.817)),
            ("C", (0.827, 0.71), (0.79, 0.56), (0.757, 0.47)),
            ("C", (0.763, 0.60), (0.767, 0.78), (0.763, 0.91)),
            ("L", (0.742, 0.95)),
            ("C", (0.67, 0.954), (0.58, 0.955), (0.5, 0.955)),
        )

    def necks(s, n):
        return path((0.5, 0.035), ("C", (0.585, 0.035), (0.655, 0.075), (0.628, 0.182)))

    def hoodseam(s, front):
        y = 0.295 if front else 0.235
        return path((0.5, y), ("C", (0.555, y), (0.60, y - 0.045), (0.628, 0.182)))

    def opening(s):
        h = path(
            (0.5, 0.072),
            ("C", (0.562, 0.072), (0.60, 0.115), (0.578, 0.178)),
            ("C", (0.56, 0.222), (0.525, 0.25), (0.5, 0.27)),
        )
        return mirror(h)

    def panels(s):
        o = [s.opening()]
        return (s.outline(0), s.outline(0), (), o) if s.isback else (s.outline(0), s.outline(0), o, ())

    def isopen(s, p):
        return p[1] > 0.3 and super().isopen(p)


class Tote:
    area = (0.325, 0.445, 0.675, 0.865)
    thick = 0.006
    bump = 0.0035
    args = dict(shrink=-0.012, p=1.6, bend=3.0)

    def __init__(s, back):
        if back:  # the same bag, with folds of its own
            s.args = dict(shrink=-0.014, p=1.9, bend=2.6)

    def places(s):
        return {"front": Panel(s.area, "front"), "back": Panel(s.area, "back")}

    def cords(s):
        return []

    def arch(s, top, w=0):
        o = path((0.655, 0.37), ("C", (0.648, top - 0.02), (0.56, top), (0.5, top)))
        i = path((0.5, top + 0.045), ("C", (0.545, top + 0.045), (0.61, top + 0.06), (0.612, 0.37)))
        return o, i

    def panel(s, top):
        o, i = s.arch(top)
        R = np.vstack(
            [
                even(np.vstack([(0.5, top), o[::-1]])),
                even(
                    np.vstack(
                        [
                            path(
                                (0.655, 0.37), ("L", (0.765, 0.37)), ("L", (0.772, 0.94)), ("L", (0.5, 0.943))
                            ),
                            (0.5, 0.943),
                        ]
                    )
                ),
            ]
        )
        hole = np.vstack([i, [(0.612, 0.37)], flip(i)[::-1]])
        return mirror(R), [hole]

    def panels(s):
        f, fh = s.panel(0.06)
        b, bh = s.panel(0.045)
        return f, b, fh, bh

    def isopen(s, p):
        return p[1] < 0.372 and abs(p[0] - 0.5) < 0.262

    def rest(s, uv):
        q = uv.copy()
        k = np.clip((q[:, 1] - 0.4) / 0.3, 0, 1)
        q[:, 0] = 0.5 + (q[:, 0] - 0.5) * (1 + 0.05 * k)
        return q

    def pins(s, uv):
        x = abs(uv[:, 0] - 0.5) + 0.5
        return (
            np.maximum(
                np.clip(1 - np.hypot(x - 0.772, uv[:, 1] - 0.94) / 0.05, 0, 1),
                np.clip(1 - np.hypot(x - 0.765, uv[:, 1] - 0.37) / 0.04, 0, 1),
            )
            * 0.9
        )

    def height(s, front):
        yy, xx = grid()
        p = 0.0036
        a, b = np.sin(xx * 2 * np.pi / p), np.sin(yy * 2 * np.pi / p)
        rng = np.random.default_rng(5)
        g = rng.normal(size=(S, S)).astype(np.float32)
        warp = ndimage.gaussian_filter(g, (40, 1.2))
        weft = ndimage.gaussian_filter(g[::-1], (1.2, 40))
        h = np.where(a * b > 0, np.abs(a), np.abs(b)) * 0.5 + (warp / warp.std() + weft / weft.std()) * 0.12
        d = np.abs(yy - 0.37)
        body = yy > 0.37
        h += np.where(body & (d < 0.035), 0.5, 0) + rows(np.where(body, d, 1), 0.0335)
        for x in (0.3665, 0.6335):
            q = np.array(
                [
                    (x - 0.0215, 0.37),
                    (x + 0.0215, 0.37),
                    (x + 0.0215, 0.404),
                    (x - 0.0215, 0.404),
                    (x - 0.0215, 0.37),
                    (x + 0.0215, 0.404),
                ]
            )
            h += rows(dist_to(q), 0.0018)
        o, i = s.arch(0.06 if front else 0.045)
        for L in (o, i):
            d = dist_to(both(L) if L is i else np.vstack([L, flip(L)[::-1]]))
            h += rows(np.where(yy < 0.37, d, 1), 0.005)
        return h


PRODUCTS = {"t-shirt": TShirt, "sweatshirt": Sweatshirt, "hoodie": Hoodie, "tote-bag": Tote}
