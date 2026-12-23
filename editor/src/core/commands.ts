// Changes of the layers of one print place. Each returns a new place and leaves the old one as
// it is, so that every step can be undone. Locked layers are for the caller to refuse.
import {
  changeLayers,
  changeLists,
  findLayer,
  fullSize,
  contentMatrix,
  isArt,
  selectedArt,
  selectedRoots,
  subtree,
  type Art,
  type Box,
  type GroupLayer,
  type Layer,
  type Place,
  type Size,
} from "./document";
import { t } from "../texts";
import { apply, boundsOf, rotate, tidy, type Bounds, type Point } from "./geometry";
import { withPixels, type Crop } from "./settings";

type Ids = readonly string[];

const withLayers = (place: Place, layers: Layer[]): Place => ({ ...place, layers });

// ---- Transforms.

function changeArt(place: Place, ids: Ids, area: Size, change: (layer: Art) => Art): Place {
  const wanted = new Set(selectedArt(place.layers, ids).map((layer) => layer.id));
  return withLayers(
    place,
    changeLayers(place.layers, (layer) =>
      isArt(layer) && wanted.has(layer.id) ? tidy(change(layer), area) : layer,
    ),
  );
}

export function moveBy(place: Place, ids: Ids, by: Point, area: Size): Place {
  return changeArt(place, ids, area, (l) => ({ ...l, x: l.x + by.x, y: l.y + by.y }));
}

export function setBox(place: Place, id: string, box: Partial<Box>, area: Size): Place {
  return changeArt(place, [id], area, (layer) => ({ ...layer, ...box }));
}

// Changes what one layer is, not where it is.
export function setArt(place: Place, id: string, change: (layer: Art) => Art, area: Size): Place {
  return changeArt(place, [id], area, change);
}

// Cuts a picture. What is left of it stays where it is.
export function cropTo(place: Place, id: string, crop: Crop, area: Size): Place {
  return setArt(
    place,
    id,
    (layer) => {
      const full = fullSize(layer);
      const middle = { x: (crop.left + 1 - crop.right) / 2, y: (crop.top + 1 - crop.bottom) / 2 };
      const width = full.width * (1 - crop.left - crop.right);
      const height = full.height * (1 - crop.top - crop.bottom);
      const at = apply(contentMatrix(layer), middle);
      return withPixels({ ...layer, ...at, width, height }, { crop });
    },
    area,
  );
}

export function scaleBy(place: Place, ids: Ids, origin: Point, factor: number, area: Size): Place {
  return changeArt(place, ids, area, (layer) => ({
    ...layer,
    x: origin.x + (layer.x - origin.x) * factor,
    y: origin.y + (layer.y - origin.y) * factor,
    width: layer.width * factor,
    height: layer.height * factor,
  }));
}

export function turnBy(place: Place, ids: Ids, around: Point, degrees: number, area: Size): Place {
  return changeArt(place, ids, area, (layer) => {
    const to = rotate({ x: layer.x - around.x, y: layer.y - around.y }, degrees);
    return {
      ...layer,
      x: around.x + to.x,
      y: around.y + to.y,
      rotation: layer.rotation + degrees,
    };
  });
}

// Mirrors the selection as a whole.
export function flip(place: Place, ids: Ids, axis: "x" | "y", area: Size): Place {
  const bounds = boundsOf(selectedArt(place.layers, ids));
  if (!bounds) return place;
  return changeArt(place, ids, area, (layer) =>
    axis === "x"
      ? {
          ...layer,
          x: bounds.left + bounds.right - layer.x,
          rotation: -layer.rotation,
          flipX: !layer.flipX,
        }
      : {
          ...layer,
          y: bounds.top + bounds.bottom - layer.y,
          rotation: -layer.rotation,
          flipY: !layer.flipY,
        },
  );
}

export type Edge = "left" | "center" | "right" | "top" | "middle" | "bottom";

const shiftTo = (edge: Edge, from: Bounds, to: Bounds): Point => {
  switch (edge) {
    case "left":
    case "right":
      return { x: to[edge] - from[edge], y: 0 };
    case "top":
    case "bottom":
      return { x: 0, y: to[edge] - from[edge] };
    case "center":
      return { x: (to.left + to.right - from.left - from.right) / 2, y: 0 };
    case "middle":
      return { x: 0, y: (to.top + to.bottom - from.top - from.bottom) / 2 };
  }
};

// Several layers are aligned with each other, a single one with the print area.
export function align(place: Place, ids: Ids, edge: Edge, area: Size): Place {
  const roots = selectedRoots(place.layers, ids);
  const target =
    roots.length > 1
      ? boundsOf(selectedArt(place.layers, ids))
      : { left: 0, top: 0, right: area.width, bottom: area.height };
  if (!target) return place;
  return roots.reduce((changed, root) => {
    const bounds = boundsOf(selectedArt(place.layers, [root.id]));
    return bounds ? moveBy(changed, [root.id], shiftTo(edge, bounds, target), area) : changed;
  }, place);
}

// Equal gaps between the layers. The outer two stay.
export function distribute(place: Place, ids: Ids, axis: "x" | "y", area: Size): Place {
  const [start, end] = axis === "x" ? (["left", "right"] as const) : (["top", "bottom"] as const);
  const items = selectedRoots(place.layers, ids)
    .map(({ id }) => ({ id, bounds: boundsOf(selectedArt(place.layers, [id])) }))
    .filter((item): item is { id: string; bounds: Bounds } => !!item.bounds)
    .sort((a, b) => a.bounds[start] + a.bounds[end] - b.bounds[start] - b.bounds[end]);
  if (items.length < 3) return place;
  const length = (bounds: Bounds) => bounds[end] - bounds[start];
  const space = items.at(-1)!.bounds[end] - items[0].bounds[start];
  const gap =
    (space - items.reduce((sum, item) => sum + length(item.bounds), 0)) / (items.length - 1);
  let at = items[0].bounds[start];
  return items.reduce((changed, { id, bounds }) => {
    const by = at - bounds[start];
    at += length(bounds) + gap;
    return moveBy(changed, [id], axis === "x" ? { x: by, y: 0 } : { x: 0, y: by }, area);
  }, place);
}

// ---- The list of layers.

export type Settings = Partial<Pick<Layer, "name" | "hidden" | "locked" | "opacity" | "blend">>;

export function change(place: Place, ids: Ids, settings: Settings): Place {
  return withLayers(
    place,
    changeLayers(place.layers, (layer) =>
      ids.includes(layer.id) ? { ...layer, ...settings } : layer,
    ),
  );
}

// On top of everything.
export const add = (place: Place, layers: Layer[]): Place =>
  withLayers(place, [...place.layers, ...layers]);

export function remove(place: Place, ids: Ids): Place {
  return withLayers(
    place,
    changeLists(place.layers, (list) => list.filter((layer) => !ids.includes(layer.id))),
  );
}

function copyOf(layer: Layer): Layer {
  const id = crypto.randomUUID();
  return layer.type === "group"
    ? { ...layer, id, layers: layer.layers.map(copyOf) }
    : { ...layer, id };
}

// Copies for another place, where they keep their distance from its center.
export function copies(place: Place, ids: Ids, from: Size, to: Size): Layer[] {
  const moved = { x: (to.width - from.width) / 2, y: (to.height - from.height) / 2 };
  const layers = selectedRoots(place.layers, ids).map(copyOf);
  return changeLayers(layers, (layer) =>
    isArt(layer) ? tidy({ ...layer, x: layer.x + moved.x, y: layer.y + moved.y }, to) : layer,
  );
}

// Everything of one place on another one, smaller if it must be.
export function refit(place: Place, from: Size, to: Size): Place {
  const factor = Math.min(1, to.width / from.width, to.height / from.height);
  const layers = changeLayers(place.layers, (layer) =>
    isArt(layer)
      ? tidy(
          {
            ...layer,
            x: to.width / 2 + (layer.x - from.width / 2) * factor,
            y: to.height / 2 + (layer.y - from.height / 2) * factor,
            width: layer.width * factor,
            height: layer.height * factor,
          },
          to,
        )
      : layer,
  );
  return { layers, guides: [] };
}

// Each copy is directly above its original.
export function duplicate(place: Place, ids: Ids): { place: Place; ids: string[] } {
  const made = new Map(
    selectedRoots(place.layers, ids).map((layer) => [layer.id, copyOf(layer)] as const),
  );
  const layers = changeLists(place.layers, (list) =>
    list.flatMap((layer) => {
      const copy = made.get(layer.id);
      return copy ? [layer, copy] : [layer];
    }),
  );
  return { place: withLayers(place, layers), ids: [...made.values()].map((layer) => layer.id) };
}

// The group takes the place of the topmost layer in it.
export function group(place: Place, ids: Ids): { place: Place; id: string } | undefined {
  const members = selectedRoots(place.layers, ids);
  const top = members.at(-1);
  if (!top) return undefined;
  const made: GroupLayer = {
    id: crypto.randomUUID(),
    type: "group",
    name: t("Group"),
    hidden: false,
    locked: false,
    opacity: 1,
    blend: "normal",
    layers: members,
  };
  const others = new Set(members.map((layer) => layer.id));
  const layers = changeLists(place.layers, (list) =>
    list.flatMap((layer) => {
      if (layer.id === top.id) return [made];
      return others.has(layer.id) ? [] : [layer];
    }),
  );
  return { place: withLayers(place, layers), id: made.id };
}

export function ungroup(place: Place, ids: Ids): { place: Place; ids: string[] } {
  const freed: string[] = [];
  const layers = changeLists(place.layers, (list) =>
    list.flatMap((layer) => {
      if (!ids.includes(layer.id)) return [layer];
      if (layer.type !== "group") {
        freed.push(layer.id);
        return [layer];
      }
      freed.push(...layer.layers.map((item) => item.id));
      return layer.layers;
    }),
  );
  return { place: withLayers(place, layers), ids: freed };
}

// One step up (1) or down (-1) among the layers of the same group, or to an end.
export function reorder(place: Place, ids: Ids, by: 1 | -1 | "front" | "back"): Place {
  return withLayers(
    place,
    changeLists(place.layers, (list) => {
      const chosen = (layer: Layer) => ids.includes(layer.id);
      if (!list.some(chosen)) return list;
      const rest = list.filter((layer) => !chosen(layer));
      if (by === "front") return [...rest, ...list.filter(chosen)];
      if (by === "back") return [...list.filter(chosen), ...rest];
      const out = [...list];
      const order = by === 1 ? [...out.keys()].reverse() : [...out.keys()];
      for (const index of order) {
        const next = out[index + by];
        if (chosen(out[index]) && next && !chosen(next)) {
          [out[index], out[index + by]] = [next, out[index]];
        }
      }
      return out;
    }),
  );
}

// Puts a layer below another one, or at the top of an open group, or on top of everything.
export function drop(
  place: Place,
  id: string,
  target: { below: string } | { into: string } | "top",
): Place {
  const layer = findLayer(place.layers, id);
  if (!layer) return place;
  const inside = subtree(layer).map((item) => item.id);
  if (target !== "top" && inside.includes("below" in target ? target.below : target.into)) {
    return place;
  }
  const without = remove(place, [id]);
  if (target === "top") return add(without, [layer]);
  if ("into" in target) {
    return withLayers(
      place,
      changeLayers(without.layers, (item) =>
        item.id === target.into && item.type === "group"
          ? { ...item, layers: [...item.layers, layer] }
          : item,
      ),
    );
  }
  return withLayers(
    place,
    changeLists(without.layers, (list) =>
      list.flatMap((item) => (item.id === target.below ? [layer, item] : [item])),
    ),
  );
}
