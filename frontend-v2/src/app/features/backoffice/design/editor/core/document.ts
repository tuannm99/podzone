// What a person draws for a product (PZEP-0028): layers for every print place. Lengths are
// millimeters from the top left corner of the place, angles are degrees clockwise.
// internal/design/domain/document.go reads the same format.
import type { Shape, Text } from './art';

export const BLENDS = [
  'normal',
  'multiply',
  'screen',
  'overlay',
  'darken',
  'lighten',
  'color-dodge',
  'color-burn',
  'hard-light',
  'soft-light',
  'difference',
  'exclusion',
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
type ArtSettings = LayerSettings & Box & { flipX: boolean; flipY: boolean };
export type ImageLayer = ArtSettings & { type: 'image'; designId: string };
export type TextLayer = ArtSettings & { type: 'text'; text: Text };
export type ShapeLayer = ArtSettings & { type: 'shape'; shape: Shape };
// What is seen and has a place of its own.
export type Art = ImageLayer | TextLayer | ShapeLayer;
export type GroupLayer = LayerSettings & { type: 'group'; layers: Layer[] };
export type Layer = Art | GroupLayer;

// A line across the place. An x guide is vertical.
export type Guide = { axis: 'x' | 'y'; at: number };
// The first layer is at the bottom.
export type Place = { layers: Layer[]; guides: Guide[] };
export type DesignDocument = { version: 1; places: Record<string, Place> };

export type Size = { width: number; height: number };

// The limits of the server.
export const MAX_LAYERS = 100;
export const MAX_NAME = 200;
const MAX_DEPTH = 5;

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
    blend: 'normal',
    flipX: false,
    flipY: false,
    ...box,
  };
}

export const imageLayer = (designId: string, name: string, box: Box): ImageLayer => ({
  ...newArt(name, box),
  type: 'image',
  designId,
});
export const textLayer = (text: Text, name: string, box: Box): TextLayer => ({
  ...newArt(name, box),
  type: 'text',
  text,
});
export const shapeLayer = (shape: Shape, name: string, box: Box): ShapeLayer => ({
  ...newArt(name, box),
  type: 'shape',
  shape,
});

// ---- The tree of layers.

// The layer and everything in it.
export function subtree(layer: Layer): Layer[] {
  return layer.type === 'group' ? [layer, ...layer.layers.flatMap(subtree)] : [layer];
}

export const allLayers = (layers: Layer[]) => layers.flatMap(subtree);

export const isImage = (layer: Layer): layer is ImageLayer => layer.type === 'image';
export const isArt = (layer: Layer): layer is Art => layer.type !== 'group';

// The layer after the groups that it is in.
export function pathTo(layers: Layer[], id: string): Layer[] {
  for (const layer of layers) {
    if (layer.id === id) return [layer];
    const rest = layer.type === 'group' ? pathTo(layer.layers, id) : [];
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
    return layer.type === 'group' ? selectedRoots(layer.layers, ids) : [];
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
  return layers
    .filter((layer) => !layer.hidden && layer.opacity > 0)
    .flatMap((layer) => (layer.type === 'group' ? visibleArt(layer.layers) : [layer]));
}

// Calls `change` for every list of layers, the inner ones first.
export function changeLists(layers: Layer[], change: (list: Layer[]) => Layer[]): Layer[] {
  return change(
    layers.map((layer) =>
      layer.type === 'group' ? { ...layer, layers: changeLists(layer.layers, change) } : layer,
    ),
  );
}

export function changeLayers(layers: Layer[], change: (layer: Layer) => Layer): Layer[] {
  return changeLists(layers, (list) => list.map(change));
}

function depth(layers: Layer[]): number {
  return Math.max(0, ...layers.map((l) => (l.type === 'group' ? 1 + depth(l.layers) : 1)));
}

// Why the server would refuse the document, or an empty text.
export function tooLarge(document: DesignDocument): string {
  const places = Object.values(document.places);
  const count = places.reduce((sum, place) => sum + allLayers(place.layers).length, 0);
  if (count > MAX_LAYERS) return `A design has at most ${MAX_LAYERS} layers.`;
  if (places.some((place) => depth(place.layers) > MAX_DEPTH)) {
    return 'Groups cannot be nested any deeper.';
  }
  return '';
}

// One unchanged picture: the server prints it from the original file. Its corners may differ by
// rounding. internal/design/domain/document.go has the same rule.
export function plainImage(
  place: Place,
  sizeOf: (designId: string) => Size | undefined,
): ImageLayer | undefined {
  const [layer, another] = place.layers.filter((item) => !item.hidden && item.opacity > 0);
  if (!layer || another || layer.type !== 'image') return undefined;
  const size = sizeOf(layer.designId);
  if (!size || layer.opacity < 1 || layer.blend !== 'normal' || layer.flipX || layer.flipY) {
    return undefined;
  }
  const height = (layer.width * size.height) / size.width;
  return Math.abs(height - layer.height) <= 0.05 ? layer : undefined;
}
