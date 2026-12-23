// The numbers behind the editor. internal/mockup/domain/revision.go has the same rules.
import type { Design, Placement, Point, TemplateSide } from './mockup.types';

const MM_PER_INCH = 25.4;
const MIN_WIDTH_MM = 1;
const MAX_WIDTH_FACTOR = 4;
// Turning by hand stops at right angles when it is this close.
const SNAP_DEGREES = 3;

type Size = Pick<Design, 'width' | 'height'>;

// Canvas order: x' = a*x + c*y + e, y' = b*x + d*y + f.
export type Matrix = { a: number; b: number; c: number; d: number; e: number; f: number };

const round = (value: number) => Math.round(value * 10) / 10;

export function heightMm(placement: Placement, design: Size): number {
  return (placement.widthMm * design.height) / design.width;
}

export function dpi(placement: Placement, design: Size): number {
  return design.width / (placement.widthMm / MM_PER_INCH);
}

function clampWidth(width: number, side: TemplateSide): number {
  return round(Math.min(Math.max(width, MIN_WIDTH_MM), MAX_WIDTH_FACTOR * side.printWidthMm));
}

export function center(placement: Placement, side: TemplateSide): Placement {
  return {
    ...placement,
    centerXMm: round(side.printWidthMm / 2),
    centerYMm: round(side.printHeightMm / 2),
  };
}

// As large as the print area allows, upright and centered.
export function fit(designId: string, design: Size, side: TemplateSide): Placement {
  const width = Math.min(side.printWidthMm, (side.printHeightMm * design.width) / design.height);
  // Rounded down, so that the edge does not end up outside.
  const widthMm = Math.max(MIN_WIDTH_MM, Math.floor(width * 10) / 10);
  return center(
    { side: side.name, designId, centerXMm: 0, centerYMm: 0, widthMm, rotationDegrees: 0 },
    side,
  );
}

export function corners(placement: Placement, design: Size): Point[] {
  const x = placement.widthMm / 2;
  const y = heightMm(placement, design) / 2;
  const angle = (placement.rotationDegrees * Math.PI) / 180;
  const [sin, cos] = [Math.sin(angle), Math.cos(angle)];
  return [
    [-x, -y],
    [x, -y],
    [x, y],
    [-x, y],
  ].map(([dx, dy]) => ({
    x: placement.centerXMm + dx * cos - dy * sin,
    y: placement.centerYMm + dx * sin + dy * cos,
  }));
}

// Where the design is compared with the print area.
export function coverage(
  placement: Placement,
  design: Size,
  side: TemplateSide,
): 'inside' | 'cut' | 'outside' {
  const points = corners(placement, design);
  const xs = points.map((point) => point.x);
  const ys = points.map((point) => point.y);
  const [left, right] = [Math.min(...xs), Math.max(...xs)];
  const [top, bottom] = [Math.min(...ys), Math.max(...ys)];
  if (right <= 0 || bottom <= 0 || left >= side.printWidthMm || top >= side.printHeightMm) {
    return 'outside';
  }
  // Positions have one decimal, so up to 0.1 mm is not worth a warning.
  const slack = 0.1;
  const inside =
    left >= -slack &&
    top >= -slack &&
    right <= side.printWidthMm + slack &&
    bottom <= side.printHeightMm + slack;
  return inside ? 'inside' : 'cut';
}

// Moves the design, but keeps its center on the print area so that it stays visible.
export function moveTo(placement: Placement, to: Point, side: TemplateSide): Placement {
  return {
    ...placement,
    centerXMm: round(Math.min(Math.max(to.x, 0), side.printWidthMm)),
    centerYMm: round(Math.min(Math.max(to.y, 0), side.printHeightMm)),
  };
}

// The corner of the design follows the pointer; the center stays.
export function resizeTo(
  placement: Placement,
  pointer: Point,
  design: Size,
  side: TemplateSide,
): Placement {
  const distance = Math.hypot(pointer.x - placement.centerXMm, pointer.y - placement.centerYMm);
  const diagonal = Math.hypot(design.width, design.height);
  return { ...placement, widthMm: clampWidth((2 * distance * design.width) / diagonal, side) };
}

export function withWidth(placement: Placement, width: number, side: TemplateSide): Placement {
  return { ...placement, widthMm: clampWidth(width, side) };
}

// The top of the design points at the pointer.
export function turnTo(placement: Placement, pointer: Point): Placement {
  const angle = Math.atan2(pointer.y - placement.centerYMm, pointer.x - placement.centerXMm);
  const degrees = (angle * 180) / Math.PI + 90;
  const right = Math.round(degrees / 90) * 90;
  return withRotation(placement, Math.abs(degrees - right) <= SNAP_DEGREES ? right : degrees);
}

// Between -180 (not included) and 180.
export function withRotation(placement: Placement, degrees: number): Placement {
  const turned = ((((round(degrees) + 180) % 360) + 360) % 360) - 180;
  return { ...placement, rotationDegrees: turned === -180 ? 180 : round(turned) };
}

// Millimeters on the print area to pixels in the photo. It ignores perspective, which
// only the generated mockup shows.
export function toPhoto(side: TemplateSide): Matrix {
  const [topLeft, topRight, , bottomLeft] = side.printCorners;
  return {
    a: (topRight.x - topLeft.x) / side.printWidthMm,
    b: (topRight.y - topLeft.y) / side.printWidthMm,
    c: (bottomLeft.x - topLeft.x) / side.printHeightMm,
    d: (bottomLeft.y - topLeft.y) / side.printHeightMm,
    e: topLeft.x,
    f: topLeft.y,
  };
}

export type View = { x: number; y: number; width: number; height: number };

// The part of the photo to edit in: the print area with some garment around it.
export function viewOf(side: TemplateSide): View {
  const xs = side.printCorners.map((point) => point.x);
  const ys = side.printCorners.map((point) => point.y);
  const [left, right] = [Math.min(...xs), Math.max(...xs)];
  const [top, bottom] = [Math.min(...ys), Math.max(...ys)];
  const size = Math.max(right - left, bottom - top) * 1.4;
  const width = Math.min(size, side.imageWidth);
  const height = Math.min(size, side.imageHeight);
  const within = (start: number, room: number) => Math.min(Math.max(start, 0), room);
  return {
    x: within((left + right - width) / 2, side.imageWidth - width),
    y: within((top + bottom - height) / 2, side.imageHeight - height),
    width,
    height,
  };
}

export function apply(matrix: Matrix, { x, y }: Point): Point {
  return {
    x: matrix.a * x + matrix.c * y + matrix.e,
    y: matrix.b * x + matrix.d * y + matrix.f,
  };
}

export function applyInverse(matrix: Matrix, point: Point): Point {
  const [x, y] = [point.x - matrix.e, point.y - matrix.f];
  const determinant = matrix.a * matrix.d - matrix.b * matrix.c;
  return {
    x: (matrix.d * x - matrix.c * y) / determinant,
    y: (matrix.a * y - matrix.b * x) / determinant,
  };
}

export function samePlacements(a: Placement[], b: Placement[]): boolean {
  const key = (placements: Placement[]) =>
    placements
      .map(({ side, designId, centerXMm, centerYMm, widthMm, rotationDegrees }) =>
        [side, designId, centerXMm, centerYMm, widthMm, rotationDegrees].join('|'),
      )
      .sort()
      .join('\n');
  return key(a) === key(b);
}
