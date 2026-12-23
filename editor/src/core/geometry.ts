import type { Box, Size } from './document';

export type Point = { x: number; y: number };
export type Bounds = { left: number; top: number; right: number; bottom: number };
// -1, 0 or 1: which edges of a box follow the pointer.
export type Handle = { x: -1 | 0 | 1; y: -1 | 0 | 1 };

const MIN_MM = 1;
// Turning by hand stops at right angles when it is this close.
const SNAP_DEGREES = 3;

export const round = (value: number) => Math.round(value * 100) / 100 || 0;

export function rotate({ x, y }: Point, degrees: number): Point {
  const angle = (degrees * Math.PI) / 180;
  const [sin, cos] = [Math.sin(angle), Math.cos(angle)];
  return { x: x * cos - y * sin, y: x * sin + y * cos };
}

// Between -180 (not included) and 180.
export function normalDegrees(degrees: number): number {
  const turned = round(((((degrees + 180) % 360) + 360) % 360) - 180);
  return turned === -180 ? 180 : turned;
}

// A point of the box: -1 is its left or top edge, 1 its right or bottom edge.
export function pointOf(box: Box, x: number, y: number): Point {
  const turned = rotate({ x: (x * box.width) / 2, y: (y * box.height) / 2 }, box.rotation);
  return { x: box.x + turned.x, y: box.y + turned.y };
}

export const corners = (box: Box): Point[] => [
  pointOf(box, -1, -1),
  pointOf(box, 1, -1),
  pointOf(box, 1, 1),
  pointOf(box, -1, 1),
];

export function boundsOf(boxes: Box[]): Bounds | undefined {
  if (boxes.length === 0) return undefined;
  const points = boxes.flatMap(corners);
  const xs = points.map((point) => point.x);
  const ys = points.map((point) => point.y);
  return {
    left: Math.min(...xs),
    top: Math.min(...ys),
    right: Math.max(...xs),
    bottom: Math.max(...ys),
  };
}

export const boxOf = ({ left, top, right, bottom }: Bounds): Box => ({
  x: (left + right) / 2,
  y: (top + bottom) / 2,
  width: right - left,
  height: bottom - top,
  rotation: 0,
});

export function contains(box: Box, point: Point): boolean {
  const { x, y } = rotate({ x: point.x - box.x, y: point.y - box.y }, -box.rotation);
  return Math.abs(x) <= box.width / 2 && Math.abs(y) <= box.height / 2;
}

export const overlap = (a: Bounds, b: Bounds) =>
  a.left < b.right && b.left < a.right && a.top < b.bottom && b.top < a.bottom;

// Where a box is compared with the print area. Up to 0.1 mm is not worth a warning.
export function coverage(box: Box, area: Size): 'inside' | 'cut' | 'outside' {
  const bounds = boundsOf([box])!;
  const all = { left: 0, top: 0, right: area.width, bottom: area.height };
  if (!overlap(bounds, all)) return 'outside';
  const slack = 0.1;
  const inside =
    bounds.left >= -slack &&
    bounds.top >= -slack &&
    bounds.right <= area.width + slack &&
    bounds.bottom <= area.height + slack;
  return inside ? 'inside' : 'cut';
}

// As large as the area allows, upright and centered.
export function fitBox(size: Size, area: Size): Box {
  const width = Math.min(area.width, (area.height * size.width) / size.height);
  // Rounded down, so that the edge does not end up outside.
  const rounded = Math.max(MIN_MM, Math.floor(width * 10) / 10);
  return {
    x: round(area.width / 2),
    y: round(area.height / 2),
    width: rounded,
    height: round((rounded * size.height) / size.width),
    rotation: 0,
  };
}

// The lower of both directions, for a picture that is stretched.
export const dpiOf = (box: Size, size: Size) =>
  Math.min(size.width / box.width, size.height / box.height) * 25.4;

// Keeps numbers that the server accepts. A box that is too large or small keeps its shape.
export function tidy<T extends Box>(box: T, area: Size): T {
  const smaller = Math.min(1, (4 * area.width) / box.width, (4 * area.height) / box.height);
  const larger = Math.max(1, MIN_MM / Math.min(box.width, box.height));
  const factor = smaller < 1 ? smaller : larger;
  const near = (value: number, length: number) =>
    round(Math.min(Math.max(value, -length), 2 * length));
  return {
    ...box,
    x: near(box.x, area.width),
    y: near(box.y, area.height),
    width: Math.max(MIN_MM, round(box.width * factor)),
    height: Math.max(MIN_MM, round(box.height * factor)),
    rotation: normalDegrees(box.rotation),
  };
}

export type ResizeOptions = { free: boolean; centered: boolean };

// The handle follows the pointer. The opposite edge stays, or the center.
export function resizeBox(
  box: Box,
  handle: Handle,
  pointer: Point,
  { free, centered }: ResizeOptions,
): Box {
  const anchor = centered ? { x: box.x, y: box.y } : pointOf(box, -handle.x, -handle.y);
  const reach = rotate({ x: pointer.x - anchor.x, y: pointer.y - anchor.y }, -box.rotation);
  const whole = centered ? 2 : 1;
  let width = handle.x ? Math.max(MIN_MM, reach.x * handle.x * whole) : box.width;
  let height = handle.y ? Math.max(MIN_MM, reach.y * handle.y * whole) : box.height;
  if (handle.x && handle.y && !free) {
    const diagonal = box.width ** 2 + box.height ** 2;
    const factor = Math.max(
      (width * box.width + height * box.height) / diagonal,
      MIN_MM / Math.min(box.width, box.height),
    );
    width = box.width * factor;
    height = box.height * factor;
  }
  if (centered) return { ...box, width, height };
  const middle = rotate({ x: (handle.x * width) / 2, y: (handle.y * height) / 2 }, box.rotation);
  return { ...box, width, height, x: anchor.x + middle.x, y: anchor.y + middle.y };
}

// The rotation for which the top of a box points at the pointer.
export function turnTowards(center: Point, pointer: Point): number {
  const degrees = (Math.atan2(pointer.y - center.y, pointer.x - center.x) * 180) / Math.PI + 90;
  const right = Math.round(degrees / 90) * 90;
  return Math.abs(degrees - right) <= SNAP_DEGREES ? right : degrees;
}

// Canvas order: x' = a*x + c*y + e, y' = b*x + d*y + f.
export type Matrix = { a: number; b: number; c: number; d: number; e: number; f: number };

export const apply = (m: Matrix, { x, y }: Point): Point => ({
  x: m.a * x + m.c * y + m.e,
  y: m.b * x + m.d * y + m.f,
});

export function applyInverse(m: Matrix, point: Point): Point {
  const [x, y] = [point.x - m.e, point.y - m.f];
  const determinant = m.a * m.d - m.b * m.c;
  return { x: (m.d * x - m.c * y) / determinant, y: (m.a * y - m.b * x) / determinant };
}

// Millimeters of the area to pixels of a photo. It ignores perspective, which only the
// generated mockup shows.
export function toPhoto(printCorners: Point[], area: Size): Matrix {
  const [topLeft, topRight, , bottomLeft] = printCorners;
  return {
    a: (topRight.x - topLeft.x) / area.width,
    b: (topRight.y - topLeft.y) / area.width,
    c: (bottomLeft.x - topLeft.x) / area.height,
    d: (bottomLeft.y - topLeft.y) / area.height,
    e: topLeft.x,
    f: topLeft.y,
  };
}
