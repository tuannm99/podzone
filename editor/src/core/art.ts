// What a layer can be besides a picture: text and shapes. internal/podzone/domain/design/art.go reads the
// same format.
import { t } from "../texts";
import list from "./fonts.json";

export type Font = { id: string; name: string; weights: number[]; italic: boolean };
export const FONTS: Font[] = list.fonts;
// The files of a font are split by letters. A browser takes the first one with a letter.
export const FONT_PARTS: { name: string; range: string }[] = Object.entries(list.ranges).map(
  ([name, range]) => ({ name, range }),
);
export const fontOf = (id: string): Font => FONTS.find((font) => font.id === id) ?? FONTS[0];

export type Stop = { at: number; color: string };
// Colors are `#rrggbb` in small letters. The angle is clockwise, 0 goes to the right.
export type Fill =
  { kind: "solid"; color: string } | { kind: "linear" | "radial"; angle: number; stops: Stop[] };
export type Line = { width: number; color: string };

export const ALIGNMENTS = ["left", "center", "right"] as const;
// The text fills the box of its layer. Lengths are parts of the size of the font.
export type Text = {
  content: string;
  font: string;
  weight: number;
  italic: boolean;
  align: (typeof ALIGNMENTS)[number];
  letterSpacing: number;
  lineHeight: number;
  // Degrees of a circle. It opens downwards when it is positive.
  arc: number;
  fill: Fill;
  outline: Line | null;
};

export const SHAPES = ["rectangle", "ellipse", "line", "polygon", "star"] as const;
// A path is drawn with the pen and cannot be made of the others.
export type ShapeKind = (typeof SHAPES)[number] | "path";
// Six numbers for each node, as parts of the box: its position and the ends of its two handles.
export type Path = { closed: boolean; nodes: number[] };
// Lengths are millimeters. The border is inside of the shape.
export type Shape = {
  kind: ShapeKind;
  corner: number;
  points: number;
  inner: number;
  fill: Fill | null;
  border: Line | null;
  path?: Path;
};

export const MAX_TEXT = 500;
export const MAX_ARC = 350;
export const MAX_STOPS = 5;

export const solid = (color: string): Fill => ({ kind: "solid", color });

export const newText = (color: string): Text => ({
  content: t("Your text"),
  font: FONTS[0].id,
  weight: 700,
  italic: false,
  align: "center",
  letterSpacing: 0,
  lineHeight: 1.2,
  arc: 0,
  fill: solid(color),
  outline: null,
});

export const newShape = (kind: ShapeKind, color: string): Shape => ({
  kind,
  corner: 0,
  points: kind === "star" ? 5 : 6,
  inner: 0.5,
  fill: solid(color),
  border: null,
});

// Another font may not have the weight or the italic letters.
export function withFont(text: Text, id: string): Text {
  const font = fontOf(id);
  const weight = font.weights.reduce((best, item) =>
    Math.abs(item - text.weight) < Math.abs(best - text.weight) ? item : best,
  );
  return { ...text, font: font.id, weight, italic: text.italic && font.italic };
}

export const colorsOfFill = (fill: Fill | null): string[] =>
  !fill ? [] : fill.kind === "solid" ? [fill.color] : fill.stops.map((stop) => stop.color);

// ---- Fills on a canvas. The middle of the layer is at 0, 0.

export function styleOf(
  context: CanvasRenderingContext2D,
  fill: Fill,
  width: number,
  height: number,
): string | CanvasGradient {
  if (fill.kind === "solid") return fill.color;
  let gradient: CanvasGradient;
  if (fill.kind === "radial") {
    gradient = context.createRadialGradient(0, 0, 0, 0, 0, Math.max(width, height) / 2);
  } else {
    const angle = (fill.angle * Math.PI) / 180;
    const [cos, sin] = [Math.cos(angle), Math.sin(angle)];
    // The corners get the first and the last color.
    const half = (Math.abs(width * cos) + Math.abs(height * sin)) / 2;
    gradient = context.createLinearGradient(-cos * half, -sin * half, cos * half, sin * half);
  }
  for (const { at, color } of fill.stops) gradient.addColorStop(at, color);
  return gradient;
}

// ---- Shapes.

// The corners of a regular polygon or a star that touch the edges of the box.
function cornersOf({ kind, points, inner }: Shape, width: number, height: number) {
  const count = kind === "star" ? points * 2 : points;
  const corners = Array.from({ length: count }, (_, index) => {
    const angle = (index / count) * 2 * Math.PI - Math.PI / 2;
    const reach = kind === "star" && index % 2 === 1 ? inner : 1;
    return { x: Math.cos(angle) * reach, y: Math.sin(angle) * reach };
  });
  const xs = corners.map(({ x }) => x);
  const ys = corners.map(({ y }) => y);
  const [left, right] = [Math.min(...xs), Math.max(...xs)];
  const [top, bottom] = [Math.min(...ys), Math.max(...ys)];
  return corners.map(({ x, y }) => ({
    x: ((x - left) / (right - left) - 0.5) * width,
    y: ((y - top) / (bottom - top) - 0.5) * height,
  }));
}

export function shapePath(
  context: CanvasRenderingContext2D,
  shape: Shape,
  width: number,
  height: number,
) {
  context.beginPath();
  if (shape.kind === "ellipse") {
    context.ellipse(0, 0, width / 2, height / 2, 0, 0, 2 * Math.PI);
  } else if (shape.kind === "polygon" || shape.kind === "star") {
    for (const { x, y } of cornersOf(shape, width, height)) context.lineTo(x, y);
    context.closePath();
  } else {
    const radius = Math.min(shape.corner, width / 2, height / 2);
    context.roundRect(-width / 2, -height / 2, width, height, radius);
  }
}
