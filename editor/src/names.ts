import type { ShapeKind } from "./core/art";
import type { Blend } from "./core/document";
import { words } from "./core/template";
import type { WarpKind } from "./core/warp";
import { t, type Text } from "./texts";

/** Names for what the server and the documents keep as short words. */

const PLACES: Record<string, Text> = {
  front: "front",
  back: "back",
  left: "left side",
  right: "right side",
  around: "whole way around",
  hood: "hood",
  "inside-neck": "inside of the neck",
  "left-sleeve": "left sleeve",
  "right-sleeve": "right sleeve",
};

const VIEWS: Record<string, Text> = {
  ...PLACES,
  above: "from above",
  "back-worn": "back, worn",
  collar: "collar",
  corner: "corner",
  cuff: "cuff",
  fabric: "fabric",
  "front-hanging": "front, hanging",
  "front-room": "front, in a room",
  "front-worn": "front, worn",
  handle: "handle",
  "left-desk": "left side, on a desk",
  pocket: "pocket",
  "right-desk": "right side, on a desk",
  side: "side",
};

const COLORS: Record<string, Text> = {
  Black: "Black",
  Green: "Green",
  Grey: "Grey",
  Natural: "Natural",
  Navy: "Navy",
  Red: "Red",
  White: "White",
};

const SHAPES: Record<ShapeKind, Text> = {
  rectangle: "Rectangle",
  ellipse: "Ellipse",
  line: "Line",
  polygon: "Polygon",
  star: "Star",
  path: "Path",
};

const WARPS: Record<WarpKind, Text> = {
  arc: "Arc",
  arch: "Arch",
  bulge: "Bulge",
  flag: "Flag",
  rise: "Rise",
  fish: "Fish",
  squeeze: "Squeeze",
};

const BLENDS: Record<Blend, Text> = {
  normal: "Normal",
  multiply: "Multiply",
  screen: "Screen",
  overlay: "Overlay",
  darken: "Darken",
  lighten: "Lighten",
  "color-dodge": "Color dodge",
  "color-burn": "Color burn",
  "hard-light": "Hard light",
  "soft-light": "Soft light",
  difference: "Difference",
  exclusion: "Exclusion",
};

const known = (names: Record<string, Text>, name: string) =>
  names[name] ? t(names[name]) : words(name);

/** Such as `left sleeve`, for the middle of a sentence. */
export const nameOfPlace = (side: string) => known(PLACES, side);
export const nameOfView = (view: string) => known(VIEWS, view);
/** A template may have colors that nobody translated. */
export const nameOfColor = (color: string) => (COLORS[color] ? t(COLORS[color]) : color);
export const nameOfShape = (kind: ShapeKind) => t(SHAPES[kind]);
export const nameOfWarp = (kind: WarpKind) => t(WARPS[kind]);
export const nameOfBlend = (blend: Blend) => t(BLENDS[blend]);

export const capital = (text: string) => text.charAt(0).toUpperCase() + text.slice(1);
