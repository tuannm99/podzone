// Bends a layer with the 4 x 4 control points of a Bezier surface. Points are parts of the box of
// the layer: 0, 0 is its top left corner and 1, 1 the bottom right one.
import { contentMatrix, fullSize, type Art } from "./document";
import { apply, applyInverse, type Point } from "./geometry";
import type { Pixels } from "./pixels";
import { noCrop, type Warp } from "./settings";

export const MIN_WARP = -1;
export const MAX_WARP = 2;
const CELLS = 32;

const weights = (t: number) => {
  const s = 1 - t;
  return [s * s * s, 3 * s * s * t, 3 * s * t * t, t * t * t];
};
const slopes = (t: number) => {
  const s = 1 - t;
  return [-3 * s * s, 3 * s * (s - 2 * t), 3 * t * (2 * s - t), 3 * t * t];
};

function sum(warp: Warp, across: number[], down: number[]): Point {
  let [x, y] = [0, 0];
  for (let at = 0; at < 16; at++) {
    const weight = across[at % 4] * down[at >> 2];
    x += warp[at * 2] * weight;
    y += warp[at * 2 + 1] * weight;
  }
  return { x, y };
}

export const warpPoint = (warp: Warp, { x, y }: Point): Point => sum(warp, weights(x), weights(y));

// Where a point of the bent layer comes from. Outside of the layer it is about right.
export function unwarpPoint(warp: Warp, to: Point): Point {
  let best = { x: 0.5, y: 0.5 };
  let least = Infinity;
  for (let row = 0; row <= 12; row++) {
    for (let column = 0; column <= 12; column++) {
      const from = { x: column / 12, y: row / 12 };
      const at = warpPoint(warp, from);
      const distance = Math.hypot(at.x - to.x, at.y - to.y);
      if (distance < least) [best, least] = [from, distance];
    }
  }
  // Newton's method.
  for (let step = 0; step < 8; step++) {
    const at = warpPoint(warp, best);
    const [dx, dy] = [to.x - at.x, to.y - at.y];
    const across = sum(warp, slopes(best.x), weights(best.y));
    const down = sum(warp, weights(best.x), slopes(best.y));
    const determinant = across.x * down.y - across.y * down.x;
    if (Math.abs(determinant) < 1e-9) break;
    const x = best.x + (dx * down.y - dy * down.x) / determinant;
    const y = best.y + (dy * across.x - dx * across.y) / determinant;
    best = { x: Math.min(Math.max(x, -0.5), 1.5), y: Math.min(Math.max(y, -0.5), 1.5) };
  }
  return best;
}

// The surface never leaves its control points.
export function warpBounds(warp: Warp) {
  const xs = warp.filter((_, at) => at % 2 === 0);
  const ys = warp.filter((_, at) => at % 2 === 1);
  return {
    left: Math.min(0, ...xs),
    top: Math.min(0, ...ys),
    right: Math.max(1, ...xs),
    bottom: Math.max(1, ...ys),
  };
}

// How much wider and higher than its box the layer can become. The server has the same rule.
export function stretchOf(warp: Warp | undefined) {
  if (!warp) return { x: 1, y: 1 };
  const length = (axis: number) => {
    const values = warp.filter((_, at) => at % 2 === axis);
    return Math.max(1, Math.max(...values) - Math.min(...values));
  };
  return { x: length(0), y: length(1) };
}

// ---- Parts of the full size of a layer, as `contentMatrix` has them, and the millimeters of the
// place where they are seen.

function boxPart(layer: Art, { x, y }: Point, change: (point: Point) => Point): Point {
  const { left, top } = layer.crop ?? noCrop;
  const full = fullSize(layer);
  const [width, height] = [layer.width / full.width, layer.height / full.height];
  const to = change({ x: (x - left) / width, y: (y - top) / height });
  return { x: left + to.x * width, y: top + to.y * height };
}

export function toPart(layer: Art, at: Point): Point {
  const part = applyInverse(contentMatrix(layer), at);
  const { warp } = layer;
  return warp ? boxPart(layer, part, (point) => unwarpPoint(warp, point)) : part;
}

export function fromPart(layer: Art, part: Point): Point {
  const { warp } = layer;
  const to = warp ? boxPart(layer, part, (point) => warpPoint(warp, point)) : part;
  return apply(contentMatrix(layer), to);
}

// The same for parts of the box, without the warp: where a control point is.
export const boxMatrix = (layer: Art) => contentMatrix({ ...layer, crop: undefined } as Art);

// ---- Ready-made ones. `bend` is from -1 to 1.

export const WARPS = ["arc", "arch", "bulge", "flag", "rise", "fish", "squeeze"] as const;
export type WarpKind = (typeof WARPS)[number];

const moves: Record<WarpKind, (x: number, y: number, bend: number) => [number, number]> = {
  // Along a circle.
  arc: (x, y, bend) => {
    if (Math.abs(bend) < 1e-3) return [x, y];
    const radius = 1 / (bend * 2);
    const angle = (x - 0.5) / radius;
    const reach = radius + 0.5 - y;
    // Half of the height that the bend adds, so that it stays in the middle.
    const middle = (radius * (1 - Math.cos(0.5 / radius))) / 2;
    return [0.5 + reach * Math.sin(angle), 0.5 + radius - reach * Math.cos(angle) - middle];
  },
  arch: (x, y, bend) => [x, y - bend * (0.5 - 2 * (x - 0.5) ** 2 - 0.25)],
  bulge: (x, y, bend) => [
    x + (x - 0.5) * bend * 0.6 * (1 - (2 * y - 1) ** 2),
    y + (y - 0.5) * bend * 0.6 * (1 - (2 * x - 1) ** 2),
  ],
  flag: (x, y, bend) => [x, y + bend * 1.6 * x * (x - 0.5) * (x - 1) * 4],
  rise: (x, y, bend) => [x, y + bend * 0.5 * (0.5 - x * x * (3 - 2 * x))],
  fish: (x, y, bend) => [x, y + (y - 0.5) * bend * (x - 0.6) * -1.2],
  squeeze: (x, y, bend) => [x + (x - 0.5) * bend * -0.8 * (1 - (2 * y - 1) ** 2), y],
};

// The control points for which the surface goes through the wanted ones.
export function readyWarp(kind: WarpKind, bend: number): Warp {
  const through = Array.from({ length: 16 }, (_, at) =>
    moves[kind]((at % 4) / 3, Math.floor(at / 4) / 3, bend),
  );
  // The second and third control point of a cubic curve through points at 0, 1/3, 2/3 and 1.
  const solve = ([a, b, c, d]: number[]) => [
    a,
    (-5 * a + 18 * b - 9 * c + 2 * d) / 6,
    (2 * a - 9 * b + 18 * c - 5 * d) / 6,
    d,
  ];
  const out = Array.from({ length: 32 }, () => 0);
  for (const axis of [0, 1]) {
    const rows = [0, 1, 2, 3].map((row) =>
      solve([0, 1, 2, 3].map((column) => through[row * 4 + column][axis])),
    );
    for (let column = 0; column < 4; column++) {
      solve(rows.map((row) => row[column])).forEach((value, row) => {
        out[(row * 4 + column) * 2 + axis] = value;
      });
    }
  }
  return tidyWarp(out);
}

export const tidyWarp = (warp: Warp): Warp =>
  warp.map((value) => Math.round(Math.min(Math.max(value, MIN_WARP), MAX_WARP) * 1e4) / 1e4 || 0);

// Moves one control point. A corner takes its neighbors along, as they are its handles.
export function moveControl(warp: Warp, index: number, to: Point): Warp {
  const [x, y] = [to.x - warp[index * 2], to.y - warp[index * 2 + 1]];
  const [column, row] = [index % 4, index >> 2];
  const corner = column % 3 === 0 && row % 3 === 0;
  return tidyWarp(
    warp.map((value, at) => {
      const other = at >> 1;
      const near = Math.abs((other % 4) - column) <= 1 && Math.abs((other >> 2) - row) <= 1;
      if (other !== index && !(corner && near)) return value;
      return value + (at % 2 ? y : x);
    }),
  );
}

// ---- Pixels.

// Draws `from`, which fills the box, into a picture with `left` and `top` pixels around the box.
export function warpPixels(
  from: Pixels,
  warp: Warp,
  into: Pixels,
  { left, top }: { left: number; top: number },
) {
  const { width, height } = from;
  const [boxWidth, boxHeight] = [into.width - 2 * left, into.height - 2 * top];
  // A little more than the layer, so that its edges become smooth.
  const [edgeX, edgeY] = [1.5 / width, 1.5 / height];
  const size = CELLS + 1;
  const nodes = new Float64Array(size * size * 4);
  for (let row = 0; row < size; row++) {
    for (let column = 0; column < size; column++) {
      const x = -edgeX + (column / CELLS) * (1 + 2 * edgeX);
      const y = -edgeY + (row / CELLS) * (1 + 2 * edgeY);
      const to = warpPoint(warp, { x, y });
      nodes.set(
        [left + to.x * boxWidth, top + to.y * boxHeight, x * width, y * height],
        (row * size + column) * 4,
      );
    }
  }
  for (let row = 0; row < CELLS; row++) {
    for (let column = 0; column < CELLS; column++) {
      const at = row * size + column;
      triangle(from, into, nodes, at, at + 1, at + size);
      triangle(from, into, nodes, at + 1, at + size + 1, at + size);
    }
  }
}

function triangle(
  from: Pixels,
  into: Pixels,
  nodes: Float64Array,
  first: number,
  second: number,
  third: number,
) {
  const at = [first * 4, second * 4, third * 4];
  const [ax, bx, cx] = at.map((index) => nodes[index]);
  const [ay, by, cy] = at.map((index) => nodes[index + 1]);
  const [au, bu, cu] = at.map((index) => nodes[index + 2]);
  const [av, bv, cv] = at.map((index) => nodes[index + 3]);
  const area = (bx - ax) * (cy - ay) - (cx - ax) * (by - ay);
  if (Math.abs(area) < 1e-9) return;
  const uAcross = ((bu - au) * (cy - ay) - (cu - au) * (by - ay)) / area;
  const uDown = ((cu - au) * (bx - ax) - (bu - au) * (cx - ax)) / area;
  const vAcross = ((bv - av) * (cy - ay) - (cv - av) * (by - ay)) / area;
  const vDown = ((cv - av) * (bx - ax) - (bv - av) * (cx - ax)) / area;
  const xs = [ax, bx, cx];
  const ys = [ay, by, cy];
  const bottom = Math.min(into.height - 1, Math.ceil(Math.max(ay, by, cy) - 0.5));
  // The middle of a pixel is half a pixel from its corner.
  for (let y = Math.max(0, Math.ceil(Math.min(ay, by, cy) - 0.5)); y <= bottom; y++) {
    const line = y + 0.5;
    let start = Infinity;
    let end = -Infinity;
    for (let side = 0; side < 3; side++) {
      const other = (side + 1) % 3;
      const [y1, y2] = [ys[side], ys[other]];
      if (y1 === y2 || line < Math.min(y1, y2) || line > Math.max(y1, y2)) continue;
      const x = xs[side] + ((line - y1) / (y2 - y1)) * (xs[other] - xs[side]);
      start = Math.min(start, x);
      end = Math.max(end, x);
    }
    const lastX = Math.min(into.width - 1, Math.floor(end - 0.5 + 1e-6));
    for (let x = Math.max(0, Math.ceil(start - 0.5 - 1e-6)); x <= lastX; x++) {
      const [dx, dy] = [x + 0.5 - ax, line - ay];
      const u = au + uAcross * dx + uDown * dy;
      const v = av + vAcross * dx + vDown * dy;
      sample(from, u - 0.5, v - 0.5, into.data, (y * into.width + x) * 4);
    }
  }
}

// Between four pixels. There is nothing around the picture.
function sample(
  { data, width, height }: Pixels,
  u: number,
  v: number,
  out: Uint8ClampedArray,
  to: number,
) {
  const [x, y] = [Math.floor(u), Math.floor(v)];
  let [red, green, blue, alpha] = [0, 0, 0, 0];
  for (let corner = 0; corner < 4; corner++) {
    const column = x + (corner & 1);
    const row = y + (corner >> 1);
    if (column < 0 || row < 0 || column >= width || row >= height) continue;
    const at = (row * width + column) * 4;
    const share =
      (corner & 1 ? u - x : 1 - u + x) * (corner >> 1 ? v - y : 1 - v + y) * data[at + 3];
    red += data[at] * share;
    green += data[at + 1] * share;
    blue += data[at + 2] * share;
    alpha += share;
  }
  if (alpha <= 0) {
    out[to + 3] = 0;
    return;
  }
  out[to] = red / alpha;
  out[to + 1] = green / alpha;
  out[to + 2] = blue / alpha;
  out[to + 3] = alpha;
}
