// Lines of the pen. Each node has a handle on both sides, and between two nodes is a cubic curve.
import type { Context } from "./canvas";
import { type Path, type Shape } from "./art";
import { contentMatrix, type Art, type Box, type ShapeLayer } from "./document";
import { apply, applyInverse, type Point } from "./geometry";

// `before` and `after` are the ends of the handles. A corner has them where it is.
export type Node = { at: Point; before: Point; after: Point };
export type NodePart = keyof Node;

const NUMBERS = 6;
export const MAX_NODES = 200;
// The server takes positions up to this many sizes of the box away.
const MAX_UNITS = 10;

export const corner = (at: Point): Node => ({ at, before: at, after: at });

export const nodesOf = ({ nodes }: Path): Node[] =>
  Array.from({ length: nodes.length / NUMBERS }, (_, index) => {
    const [x, y, bx, by, ax, ay] = nodes.slice(index * NUMBERS, (index + 1) * NUMBERS);
    return { at: { x, y }, before: { x: bx, y: by }, after: { x: ax, y: ay } };
  });

export const mapNode = ({ at, before, after }: Node, change: (point: Point) => Point): Node => ({
  at: change(at),
  before: change(before),
  after: change(after),
});

type Curve = [Point, Point, Point, Point];

function curvesOf(nodes: Node[], closed: boolean): Curve[] {
  const count = closed && nodes.length > 1 ? nodes.length : nodes.length - 1;
  return Array.from({ length: count }, (_, index) => {
    const [from, to] = [nodes[index], nodes[(index + 1) % nodes.length]];
    return [from.at, from.after, to.before, to.at];
  });
}

const pointAt = ([a, b, c, d]: Curve, t: number): Point => {
  const s = 1 - t;
  const [wa, wb, wc, wd] = [s * s * s, 3 * s * s * t, 3 * s * t * t, t * t * t];
  return {
    x: a.x * wa + b.x * wb + c.x * wc + d.x * wd,
    y: a.y * wa + b.y * wb + c.y * wc + d.y * wd,
  };
};

// Where a curve turns around in one direction.
function turns(a: number, b: number, c: number, d: number): number[] {
  const square = -a + 3 * b - 3 * c + d;
  const linear = 2 * (a - 2 * b + c);
  const rest = b - a;
  if (Math.abs(square) < 1e-9) return Math.abs(linear) < 1e-9 ? [] : [-rest / linear];
  const root = linear * linear - 4 * square * rest;
  if (root < 0) return [];
  return [1, -1].map((sign) => (-linear + sign * Math.sqrt(root)) / (2 * square));
}

export function boundsOfNodes(nodes: Node[], closed: boolean) {
  const points = nodes.map((node) => node.at);
  for (const curve of curvesOf(nodes, closed)) {
    const [a, b, c, d] = curve;
    for (const t of [...turns(a.x, b.x, c.x, d.x), ...turns(a.y, b.y, c.y, d.y)]) {
      if (t > 0 && t < 1) points.push(pointAt(curve, t));
    }
  }
  const [xs, ys] = [points.map(({ x }) => x), points.map(({ y }) => y)];
  return {
    left: Math.min(...xs),
    right: Math.max(...xs),
    top: Math.min(...ys),
    bottom: Math.max(...ys),
  };
}

// Points along the line: x, y, x, y.
export function flatten(nodes: Node[], closed: boolean): number[] {
  const steps = 24;
  const straight = ([a, b, c, d]: Curve) =>
    a.x === b.x && a.y === b.y && c.x === d.x && c.y === d.y;
  const out = nodes.length > 0 ? [nodes[0].at] : [];
  for (const curve of curvesOf(nodes, closed)) {
    const count = straight(curve) ? 1 : steps;
    for (let step = 1; step <= count; step++) out.push(pointAt(curve, step / count));
  }
  return out.flatMap(({ x, y }) => [x, y]);
}

// The line of an open path is on both sides of it, so the path is that much smaller than the box.
export const insetOf = ({ path, border }: Shape, { width, height }: Omit<Box, "x" | "y">) =>
  path?.closed || !border ? 0 : Math.min(border.width, width, height) / 2;

// Puts the path on a canvas. The middle of the box is at 0, 0.
export function tracePath(context: Context, shape: Shape, width: number, height: number) {
  if (!shape.path) return;
  const inset = insetOf(shape, { width, height, rotation: 0 });
  const place = ({ x, y }: Point) => ({
    x: (x - 0.5) * (width - 2 * inset),
    y: (y - 0.5) * (height - 2 * inset),
  });
  const nodes = nodesOf(shape.path).map((node) => mapNode(node, place));
  context.moveTo(nodes[0].at.x, nodes[0].at.y);
  for (const [, b, c, d] of curvesOf(nodes, shape.path.closed)) {
    context.bezierCurveTo(b.x, b.y, c.x, c.y, d.x, d.y);
  }
  if (shape.path.closed) context.closePath();
}

// ---- A layer and its nodes in millimeters of the place.

export function nodesInPlace(layer: ShapeLayer): Node[] {
  const { shape, width, height } = layer;
  if (!shape.path) return [];
  const inset = insetOf(shape, layer);
  const matrix = contentMatrix(layer as Art);
  const place = ({ x, y }: Point) =>
    apply(matrix, {
      x: (inset + x * (width - 2 * inset)) / width,
      y: (inset + y * (height - 2 * inset)) / height,
    });
  return nodesOf(shape.path).map((node) => mapNode(node, place));
}

const fine = (value: number) =>
  Math.round(Math.min(Math.max(value, -MAX_UNITS), MAX_UNITS) * 1e5) / 1e5 || 0;

// The layer with other nodes. Its box fits around them, with the same rotation.
export function withNodes(layer: ShapeLayer, nodes: Node[], closed: boolean): ShapeLayer {
  const matrix = contentMatrix(layer as Art);
  // Millimeters from the top left corner of the box, along its edges.
  const own = nodes.map((node) =>
    mapNode(node, (point) => {
      const { x, y } = applyInverse(matrix, point);
      return { x: x * layer.width, y: y * layer.height };
    }),
  );
  const { left, right, top, bottom } = boundsOfNodes(own, closed);
  const border = closed ? 0 : (layer.shape.border?.width ?? 0);
  // The server takes no layer that is smaller than a millimeter.
  const width = Math.max(right - left + border, 1);
  const height = Math.max(bottom - top + border, 1);
  const inner = { width: width - border, height: height - border };
  const middle = { x: (left + right) / 2, y: (top + bottom) / 2 };
  const at = apply(matrix, { x: middle.x / layer.width, y: middle.y / layer.height });
  const part = (value: number, center: number, length: number) =>
    fine(length > 1e-6 ? (value - center) / length + 0.5 : 0.5);
  const numbers = own.flatMap((node) =>
    [node.at, node.before, node.after].flatMap(({ x, y }) => [
      part(x, middle.x, inner.width),
      part(y, middle.y, inner.height),
    ]),
  );
  const shape: Shape = { ...layer.shape, kind: "path", path: { closed, nodes: numbers } };
  return { ...layer, ...at, width, height, shape };
}

// ---- Changing nodes.

// Whether the handles of a node are one straight line.
export function isSmooth({ at, before, after }: Node): boolean {
  const [ax, ay, bx, by] = [before.x - at.x, before.y - at.y, after.x - at.x, after.y - at.y];
  const lengths = Math.hypot(ax, ay) * Math.hypot(bx, by);
  return lengths > 1e-9 && (ax * bx + ay * by) / lengths < -0.999;
}

// Moves a node with its handles, or one handle. The other one stays opposite when it was, unless
// `alone` says no.
export function moveNode(node: Node, part: NodePart, to: Point, alone: boolean): Node {
  if (part === "at") {
    const by = { x: to.x - node.at.x, y: to.y - node.at.y };
    return mapNode(node, ({ x, y }) => ({ x: x + by.x, y: y + by.y }));
  }
  const other = part === "before" ? "after" : "before";
  const moved = { ...node, [part]: to };
  if (alone || !isSmooth(node)) return moved;
  const { at } = node;
  const length = Math.hypot(node[other].x - at.x, node[other].y - at.y);
  const reach = Math.hypot(to.x - at.x, to.y - at.y);
  if (reach < 1e-9) return moved;
  const factor = -length / reach;
  return {
    ...moved,
    [other]: { x: at.x + (to.x - at.x) * factor, y: at.y + (to.y - at.y) * factor },
  };
}

// A node as it is while its handle is pulled out of it.
export const pulled = (at: Point, to: Point): Node => ({
  at,
  before: { x: 2 * at.x - to.x, y: 2 * at.y - to.y },
  after: to,
});

// Makes a corner of a node with handles, and the other way around.
export function toggleNode(nodes: Node[], index: number, closed: boolean): Node {
  const { at, before, after } = nodes[index];
  const plain = [before, after].every((point) => Math.hypot(point.x - at.x, point.y - at.y) < 1e-6);
  if (!plain) return corner(at);
  const neighbor = (step: number) => {
    const next = index + step;
    if (closed) return nodes[(next + nodes.length) % nodes.length].at;
    return nodes[next]?.at ?? at;
  };
  const [from, to] = [neighbor(-1), neighbor(1)];
  return pulled(at, { x: at.x + (to.x - from.x) / 6, y: at.y + (to.y - from.y) / 6 });
}

const between = (a: Point, b: Point, t: number): Point => ({
  x: a.x + (b.x - a.x) * t,
  y: a.y + (b.y - a.y) * t,
});

// The nodes with one more where the line is not farther than `near`. The line stays as it is.
export function splitAt(
  nodes: Node[],
  closed: boolean,
  to: Point,
  near: number,
): Node[] | undefined {
  let [index, best, least] = [-1, 0, near];
  curvesOf(nodes, closed).forEach((curve, at) => {
    for (let step = 1; step < 100; step++) {
      const { x, y } = pointAt(curve, step / 100);
      const distance = Math.hypot(x - to.x, y - to.y);
      if (distance <= least) [index, best, least] = [at, step / 100, distance];
    }
  });
  if (index < 0) return undefined;
  const [a, b, c, d] = curvesOf(nodes, closed)[index];
  const [ab, bc, cd] = [between(a, b, best), between(b, c, best), between(c, d, best)];
  const [before, after] = [between(ab, bc, best), between(bc, cd, best)];
  const at = between(before, after, best);
  const out = [...nodes];
  const next = (index + 1) % nodes.length;
  // A straight line stays one, with a corner in it.
  const same = (one: Point, other: Point) => Math.hypot(one.x - other.x, one.y - other.y) < 1e-6;
  const straight = same(a, b) && same(c, d);
  if (!straight) {
    out[index] = { ...out[index], after: ab };
    out[next] = { ...out[next], before: cd };
  }
  out.splice(index + 1, 0, straight ? corner(at) : { at, before, after });
  return out;
}
