// Settings of a layer that change its pixels, while the uploaded file stays as it is.
// internal/podzone/domain/design/pixels.go reads the same format.
import type { Line } from "./art";

// Parts of the picture that are cut from each side. The box of the layer is what is left.
export type Crop = { left: number; top: number; right: number; bottom: number };

// `only` keeps what is in the shape, `add` brings it back and `cut` takes it away.
export type MaskOp = "only" | "add" | "cut";
// Positions are parts of the size of the layer before it is cropped. Points are x, y, x, y.
export type AreaStep = {
  op: MaskOp;
  kind: "rectangle" | "ellipse";
  area: { x: number; y: number; width: number; height: number };
};
export type LassoStep = { op: MaskOp; kind: "lasso"; points: number[] };
export type BrushStep = {
  op: "add" | "cut";
  kind: "brush";
  points: number[];
  brush: MaskBrush;
};
// The size is a part of the width of the layer.
export type MaskBrush = { size: number; hardness: number };
export type WandStep = {
  op: MaskOp;
  kind: "wand";
  // Takes what looks like this point: only what touches it, or everywhere.
  wand: { x: number; y: number; tolerance: number; everywhere: boolean };
};
// Finds what a photo shows in a box around it.
export type SubjectStep = { op: MaskOp; kind: "subject"; area: AreaStep["area"] };
export type MaskStep = AreaStep | LassoStep | BrushStep | WandStep | SubjectStep;

// Paints a part of a picture with another part of it. Healing keeps the light and color around it.
// The shift goes from a point to the one that is copied.
export type RetouchStep = {
  kind: "clone" | "heal";
  points: number[];
  brush: MaskBrush;
  shiftX: number;
  shiftY: number;
};

// The 4 x 4 control points of a surface: x, y, x, y, row by row, as parts of the box.
export type Warp = number[];

export type Adjust = {
  // From -100 to 100.
  brightness: number;
  contrast: number;
  saturation: number;
  // Degrees.
  hue: number;
  // The levels that become black and white, from 0 to 255.
  black: number;
  white: number;
  gamma: number;
  invert: boolean;
  overlay: { color: string; amount: number } | null;
};

// Lengths are millimeters.
export type Shadow = { x: number; y: number; blur: number; color: string; opacity: number };
export type Glow = { size: number; color: string; opacity: number };
export type Effects = {
  blur: number;
  outline: Line | null;
  shadow: Shadow | null;
  glow: Glow | null;
};

// Repeats the layer over the whole print area. Every other row is moved by a part of a step.
export type Pattern = { gapX: number; gapY: number; shift: number };

export type PixelSettings = {
  crop?: Crop;
  retouch?: RetouchStep[];
  mask?: MaskStep[];
  adjust?: Adjust;
  warp?: Warp;
  effects?: Effects;
  pattern?: Pattern;
};

// Points are millimeters from the top left corner. The size of the layer when it was made is kept,
// so that the strokes grow with it.
export type Stroke = {
  points: number[];
  size: number;
  hardness: number;
  opacity: number;
  color: string;
  erase: boolean;
};
export type Paint = { width: number; height: number; strokes: Stroke[] };

export const MAX_MASK_STEPS = 500;
export const MAX_RETOUCHES = 500;
export const MAX_STROKES = 1000;
export const MAX_POINTS = 2000;
export const MAX_CROP = 0.99;
export const MAX_EFFECT_MM = 100;

export const noCrop: Crop = { left: 0, top: 0, right: 0, bottom: 0 };
export const noAdjust: Adjust = {
  brightness: 0,
  contrast: 0,
  saturation: 0,
  hue: 0,
  black: 0,
  white: 255,
  gamma: 1,
  invert: false,
  overlay: null,
};
export const noEffects: Effects = { blur: 0, outline: null, shadow: null, glow: null };

// Every point where it is without a warp.
export const flatWarp: Warp = Array.from({ length: 16 }, (_, at) => [
  (at % 4) / 3,
  Math.floor(at / 4) / 3,
]).flat();
export const isFlat = (warp: Warp) =>
  warp.every((value, at) => Math.abs(value - flatWarp[at]) < 1e-4);

const same = (a: object, b: object) => JSON.stringify(a) === JSON.stringify(b);

// Leaves out what changes nothing, so that the layer is plain again.
export function withPixels<T extends PixelSettings>(layer: T, settings: PixelSettings): T {
  const { crop, retouch, mask, adjust, warp, effects, pattern, ...rest } = {
    ...layer,
    ...settings,
  };
  return {
    ...rest,
    ...(crop && !same(crop, noCrop) ? { crop } : {}),
    ...(retouch && retouch.length > 0 ? { retouch } : {}),
    ...(mask && mask.length > 0 ? { mask } : {}),
    ...(adjust && !same(adjust, noAdjust) ? { adjust } : {}),
    ...(warp && !isFlat(warp) ? { warp } : {}),
    ...(effects && !same(effects, noEffects) ? { effects } : {}),
    ...(pattern ? { pattern } : {}),
  } as T;
}

export const hasPixels = (layer: PixelSettings) =>
  !!(
    layer.crop ||
    layer.retouch ||
    layer.mask ||
    layer.adjust ||
    layer.warp ||
    layer.effects ||
    layer.pattern
  );
