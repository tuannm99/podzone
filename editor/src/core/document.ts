// What a person draws for a product (PZEP-0028): layers for every print place. Lengths are
// millimeters from the top left corner of the place, angles are degrees clockwise.
// internal/podzone/domain/design/document.go reads the same format.
import { t } from "../texts";
import type { Shape, Text } from "./art";
import {
  hasPixels,
  noCrop,
  type Crop,
  type Paint,
  type PixelSettings,
  type RetouchStep,
} from "./settings";

export const BLENDS = [
  "normal",
  "multiply",
  "screen",
  "overlay",
  "darken",
  "lighten",
  "color-dodge",
  "color-burn",
  "hard-light",
  "soft-light",
  "difference",
  "exclusion",
] as const;
export type Blend = (typeof BLENDS)[number];

// The center, the size before turning, and the rotation.
export type Box = { x: number; y: number; width: number; height: number; rotation: number };

type LayerSettings = {
  id: string;
  name: string;
  hidden: boolean;
  locked: boolean;
  // From 0 to 1.
  opacity: number;
  blend: Blend;
};
type ArtSettings = LayerSettings &
  Box &
  Omit<PixelSettings, "crop" | "retouch"> & {
    flipX: boolean;
    flipY: boolean;
    // Shows the layer only where the next lower layer without this is.
    clip?: boolean;
  };
export type ImageLayer = ArtSettings & {
  type: "image";
  pictureId: string;
  crop?: Crop;
  retouch?: RetouchStep[];
};
export type TextLayer = ArtSettings & { type: "text"; text: Text };
export type ShapeLayer = ArtSettings & { type: "shape"; shape: Shape };
export type PaintLayer = ArtSettings & { type: "paint"; paint: Paint };
// What is seen and has a place of its own.
export type Art = (ImageLayer | TextLayer | ShapeLayer | PaintLayer) & PixelSettings;
export type GroupLayer = LayerSettings & { type: "group"; layers: Layer[] };
export type Layer = Art | GroupLayer;

// A line across the place. An x guide is vertical.
export type Guide = { axis: "x" | "y"; at: number };
// The first layer is at the bottom.
export type Place = { layers: Layer[]; guides: Guide[] };
export type DesignDocument = { version: 1; places: Record<string, Place> };

export type Size = { width: number; height: number };

// The limits of the server.
export const MAX_LAYERS = 100;
export const MAX_NAME = 200;
const MAX_DEPTH = 5;
// A little less than the 2 MB of the server, which counts bytes and not characters.
const MAX_CHARACTERS = 1_900_000;

export const emptyPlace: Place = { layers: [], guides: [] };
export const emptyDocument: DesignDocument = { version: 1, places: {} };

export const placeOf = (document: DesignDocument, side: string): Place =>
  document.places[side] ?? emptyPlace;

export function withPlace(document: DesignDocument, side: string, place: Place): DesignDocument {
  return { ...document, places: { ...document.places, [side]: place } };
}

function newArt(name: string, box: Box): ArtSettings {
  return {
    id: crypto.randomUUID(),
    name: name.slice(0, MAX_NAME),
    hidden: false,
    locked: false,
    opacity: 1,
    blend: "normal",
    flipX: false,
    flipY: false,
    ...box,
  };
}

export const imageLayer = (pictureId: string, name: string, box: Box): ImageLayer => ({
  ...newArt(name, box),
  type: "image",
  pictureId,
});
export const textLayer = (text: Text, name: string, box: Box): TextLayer => ({
  ...newArt(name, box),
  type: "text",
  text,
});
export const shapeLayer = (shape: Shape, name: string, box: Box): ShapeLayer => ({
  ...newArt(name, box),
  type: "shape",
  shape,
});

export const paintLayer = (paint: Paint, name: string, box: Box): PaintLayer => ({
  ...newArt(name, box),
  type: "paint",
  paint,
});

// ---- What a layer shows, before it is cropped.

export function fullSize(layer: Art): Size {
  const { left, top, right, bottom } = layer.crop ?? noCrop;
  return { width: layer.width / (1 - left - right), height: layer.height / (1 - top - bottom) };
}

// From parts of the full size, so that 0, 0 is the top left corner and 1, 1 the bottom right one,
// to the millimeters of the place.
export function contentMatrix(layer: Art) {
  const { left, top } = layer.crop ?? noCrop;
  const { width, height } = fullSize(layer);
  const angle = (layer.rotation * Math.PI) / 180;
  const [sin, cos] = [Math.sin(angle), Math.cos(angle)];
  const [flipX, flipY] = [layer.flipX ? -1 : 1, layer.flipY ? -1 : 1];
  const [a, b] = [cos * flipX * width, sin * flipX * width];
  const [c, d] = [-sin * flipY * height, cos * flipY * height];
  // The middle of the layer in parts of the full size.
  const x = left + layer.width / width / 2;
  const y = top + layer.height / height / 2;
  return { a, b, c, d, e: layer.x - a * x - c * y, f: layer.y - b * x - d * y };
}

// ---- The tree of layers.

// The layer and everything in it.
export function subtree(layer: Layer): Layer[] {
  return layer.type === "group" ? [layer, ...layer.layers.flatMap(subtree)] : [layer];
}

export const allLayers = (layers: Layer[]) => layers.flatMap(subtree);

export const isImage = (layer: Layer): layer is ImageLayer => layer.type === "image";
export const isArt = (layer: Layer): layer is Art => layer.type !== "group";

// The layer after the groups that it is in.
export function pathTo(layers: Layer[], id: string): Layer[] {
  for (const layer of layers) {
    if (layer.id === id) return [layer];
    const rest = layer.type === "group" ? pathTo(layer.layers, id) : [];
    if (rest.length > 0) return [layer, ...rest];
  }
  return [];
}

export const findLayer = (layers: Layer[], id: string): Layer | undefined =>
  pathTo(layers, id).at(-1);

// The selected layers without those whose group is selected too, from bottom to top.
export function selectedRoots(layers: Layer[], ids: readonly string[]): Layer[] {
  return layers.flatMap((layer) => {
    if (ids.includes(layer.id)) return [layer];
    return layer.type === "group" ? selectedRoots(layer.layers, ids) : [];
  });
}

// The layers that a change of the selection moves.
export const selectedArt = (layers: Layer[], ids: readonly string[]): Art[] =>
  allLayers(selectedRoots(layers, ids)).filter(isArt);

// A layer is also locked by its group, and a group by what is in it.
export function isLocked(layers: Layer[], id: string): boolean {
  const path = pathTo(layers, id);
  const layer = path.at(-1);
  return path.some((item) => item.locked) || (!!layer && subtree(layer).some((l) => l.locked));
}

// What is seen and printed, without groups.
export function visibleArt(layers: Layer[]): Art[] {
  return withClips(layers).flatMap(({ base, clips }) => [
    ...(base.type === "group" ? visibleArt(base.layers) : [base]),
    ...clips,
  ]);
}

const seen = (layer: Layer) => !layer.hidden && layer.opacity > 0;

// The visible layers of a list with those that are clipped to them. A clipped layer is hidden with
// its base, and one at the bottom has none.
export function withClips(layers: Layer[]): { base: Layer; clips: Art[] }[] {
  const out: { base: Layer; clips: Art[] }[] = [];
  let base: { base: Layer; clips: Art[] } | "none" | "hidden" = "none";
  for (const layer of layers) {
    if (layer.type !== "group" && layer.clip && base !== "none") {
      if (base !== "hidden" && seen(layer)) base.clips.push(layer);
      continue;
    }
    if (!seen(layer)) {
      if (layer.type === "group" || !layer.clip) base = "hidden";
      continue;
    }
    const item: { base: Layer; clips: Art[] } = { base: layer, clips: [] };
    out.push(item);
    if (layer.type === "group" || !layer.clip) base = item;
  }
  return out;
}

// Calls `change` for every list of layers, the inner ones first.
export function changeLists(layers: Layer[], change: (list: Layer[]) => Layer[]): Layer[] {
  return change(
    layers.map((layer) =>
      layer.type === "group" ? { ...layer, layers: changeLists(layer.layers, change) } : layer,
    ),
  );
}

export function changeLayers(layers: Layer[], change: (layer: Layer) => Layer): Layer[] {
  return changeLists(layers, (list) => list.map(change));
}

function depth(layers: Layer[]): number {
  return Math.max(0, ...layers.map((l) => (l.type === "group" ? 1 + depth(l.layers) : 1)));
}

// Why the server would refuse the document, or an empty text.
export function tooLarge(document: DesignDocument): string {
  const places = Object.values(document.places);
  const count = places.reduce((sum, place) => sum + allLayers(place.layers).length, 0);
  if (count > MAX_LAYERS) return t("A design has at most {count} layers.", { count: MAX_LAYERS });
  if (places.some((place) => depth(place.layers) > MAX_DEPTH)) {
    return t("Groups cannot be nested any deeper.");
  }
  if (JSON.stringify(document).length > MAX_CHARACTERS) {
    return t("The design has too many strokes. Undo some of them.");
  }
  return "";
}

// One unchanged picture: the server prints it from the original file. Its corners may differ by
// rounding. internal/podzone/domain/design/document.go has the same rule.
export function plainImage(
  place: Place,
  sizeOf: (pictureId: string) => Size | undefined,
): ImageLayer | undefined {
  const [layer, another] = place.layers.filter((item) => !item.hidden && item.opacity > 0);
  if (!layer || another || layer.type !== "image") return undefined;
  const size = sizeOf(layer.pictureId);
  if (
    !size ||
    layer.opacity < 1 ||
    layer.blend !== "normal" ||
    layer.flipX ||
    layer.flipY ||
    layer.clip ||
    hasPixels(layer)
  ) {
    return undefined;
  }
  const height = (layer.width * size.height) / size.width;
  return Math.abs(height - layer.height) <= 0.05 ? layer : undefined;
}
