"""Garments as flat lays: sewn panels, simulated as cloth, photographed from above."""

import bpy
import sys
import math
import time
import json
import os
import numpy as np
from mathutils import Vector
from scipy.spatial import Delaunay
from scipy import ndimage
from PIL import Image, ImageDraw

W = 4.0  # the picture shows W by W units
PX = 2048  # pixels of the pattern maps


def bezier(p0, p1, p2, p3, n=40):
    t = np.linspace(0, 1, n, endpoint=False)[:, None]
    p0, p1, p2, p3 = map(np.array, (p0, p1, p2, p3))
    return (1 - t) ** 3 * p0 + 3 * (1 - t) ** 2 * t * p1 + 3 * (1 - t) * t * t * p2 + t**3 * p3


def path(start, *parts):
    """parts: ('L', p) or ('C', a, b, p), in picture coordinates 0..1, y down"""
    out, at = [], start
    for q in parts:
        if q[0] == "L":
            out.append(
                bezier(
                    at, np.add(at, np.subtract(q[1], at) / 3), np.add(at, np.subtract(q[1], at) * 2 / 3), q[1]
                )
            )
            at = q[1]
        else:
            out.append(bezier(at, *q[1:]))
            at = q[3]
    return np.concatenate(out)


def mirror(half):
    """half goes from the middle of the neck to the middle of the hem, on the right"""
    left = half[::-1].copy()
    left[:, 0] = 1 - left[:, 0]
    return np.concatenate([half, left[:-1]])


STEP = float(os.environ.get("STEP", "0.0105"))


def even(line, step=STEP):
    """points at even distances from corner to corner, without the last; the same line always gives the same points"""
    p = np.asarray(line, float)
    d = np.diff(p, axis=0)
    a = np.arctan2(d[:, 1], d[:, 0])
    turn = np.abs((np.diff(a) + np.pi) % (2 * np.pi) - np.pi)
    cuts = [0, *(np.nonzero(turn > 0.5)[0] + 1), len(p) - 1]
    out = []
    for i, j in zip(cuts, cuts[1:]):
        q = p[i : j + 1]
        s = np.r_[0, np.cumsum(np.hypot(*np.diff(q, axis=0).T))]
        t = np.linspace(0, s[-1], max(1, round(s[-1] / step)), endpoint=False)
        out.append(np.c_[np.interp(t, s, q[:, 0]), np.interp(t, s, q[:, 1])])
    return np.concatenate(out)


def raster(poly, size=PX, holes=()):
    im = Image.new("L", (size, size))
    d = ImageDraw.Draw(im)
    d.polygon([tuple(q) for q in np.asarray(poly) * size], fill=255)
    for h in holes:
        d.polygon([tuple(q) for q in np.asarray(h) * size], fill=0)
    return np.asarray(im) > 127


def triangulate(poly, step, holes=()):
    """poly has even points already"""
    edge = poly
    rims = [even(np.vstack([h, h[:1]]), step) for h in holes]
    mask = raster(poly, holes=holes)
    depth = ndimage.distance_transform_edt(mask) / PX
    ys = np.arange(0, 1, step * math.sqrt(3) / 2)
    grid = np.array(
        [(x + (step / 2 if i % 2 else 0), y) for i, y in enumerate(ys) for x in np.arange(0, 1, step)]
    )
    rng = np.random.default_rng(1)
    grid = grid + rng.normal(0, step * 0.08, grid.shape)
    ij = np.clip((grid * PX).astype(int), 0, PX - 1)
    grid = grid[depth[ij[:, 1], ij[:, 0]] > step * 0.6]
    pts = np.vstack([edge, *rims, grid])
    tri = Delaunay(pts).simplices
    mid = pts[tri].mean(axis=1)
    ij = np.clip((mid * PX).astype(int), 0, PX - 1)
    tri = tri[mask[ij[:, 1], ij[:, 0]]]
    a, b, c = (pts[tri[:, k]] for k in range(3))
    long = np.max([((q - p) ** 2).sum(1) for p, q in ((a, b), (b, c), (c, a))], axis=0)
    tri = tri[np.abs(np.cross(b - a, c - a)) > 0.05 * long]  # no slivers along straight edges
    a, b, c = (pts[tri[:, k]] for k in range(3))
    area = np.cross(b - a, c - a)
    tri[area > 0] = tri[area > 0][:, ::-1]
    return pts, tri, [len(edge)] + [len(q) for q in rims]


def world(p, z):
    return np.c_[(p[:, 0] - 0.5) * W, (0.5 - p[:, 1]) * W, np.full(len(p), z)]
