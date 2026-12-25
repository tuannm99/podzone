// The only place that draws layers: for the editor, for the previews and for the print.
import { shapePath, styleOf, type Text } from "./art";
import { newContext, type Canvas, type Context } from "./canvas";
import { tracePath } from "./path";
import {
  withClips,
  type Art,
  type ImageLayer,
  type Layer,
  type ShapeLayer,
  type Size,
  type TextLayer,
} from "./document";
import {
  RasterCache,
  cookedPicture,
  drawPicture,
  drawStrokes,
  paintedStrokes,
  rasterOf,
  type Content,
  type Picture,
} from "./raster";
import type { TextLayout } from "./text";

// What layers need from outside. Undefined while it is loading, and then the layer is left out.
export type Sources = {
  image(pictureId: string): Picture | undefined;
  // A small copy of the picture. It is the same for the editor and the print.
  sample(pictureId: string): Picture | undefined;
  text(text: Text): { font: string; layout: TextLayout } | undefined;
  // Whether something about the layer is still being worked out.
  waits?(layer: ImageLayer): boolean;
  cache: RasterCache;
};
// The size of the letters in `font` above.
export const FONT_PX = 100;
// The least distance of the tiles of a pattern.
const MIN_STEP_MM = 3;

// An empty canvas with the same size and transform.
function another(context: Context): Context {
  const out = newContext(context.canvas.width, context.canvas.height);
  out.setTransform(context.getTransform());
  return out;
}

// Pixel by pixel, without the transform.
function put(
  context: Context,
  layer: Context,
  opacity: number,
  operation: GlobalCompositeOperation,
) {
  context.save();
  context.resetTransform();
  context.globalAlpha = opacity;
  context.globalCompositeOperation = operation;
  context.drawImage(layer.canvas, 0, 0);
  context.restore();
}

// The layers below and above those that change from one drawing to the next, each as one picture. So a
// drag among many layers costs as much as one among a few.
export class StillLayers {
  private last: { layers: Layer[]; key: string; looks: unknown } | undefined;
  private below: Together | undefined;
  private above: Together | undefined;

  /** Like drawLayers. `looks` changes when the same layers look different. */
  draw(context: Context, layers: Layer[], sources: Sources, looks: unknown) {
    const { a, b, c, d, e, f } = context.getTransform();
    const key = [a, b, c, d, e, f, context.canvas.width, context.canvas.height].join();
    const { last } = this;
    this.last = { layers, key, looks };
    if (last?.key !== key || last.looks !== looks) this.below = this.above = undefined;
    const still =
      last?.key === key && last.looks === looks ? stillParts(last.layers, layers) : undefined;
    if (!still) {
      drawLayers(context, layers, sources);
      return;
    }
    const under = layers.slice(0, still.from);
    const over = layers.slice(still.to);
    this.below = under.length > 1 ? together(this.below, context, under, sources) : undefined;
    // Only what is drawn normally looks the same when it is put together first.
    const plain = over.length > 1 && over.every(({ blend }) => blend === "normal");
    this.above = plain ? together(this.above, context, over, sources) : undefined;
    if (this.below) put(context, this.below.context, 1, "source-over");
    else drawLayers(context, under, sources);
    drawLayers(context, layers.slice(still.from, still.to), sources);
    if (this.above) put(context, this.above.context, 1, "source-over");
    else drawLayers(context, over, sources);
  }
}

type Together = { context: Context; layers: Layer[] };

const isClipped = (layer: Layer | undefined) => !!layer && layer.type !== "group" && !!layer.clip;

/** Which layers are not the same as before. Clipped ones stay with the layer below them. */
export function stillParts(
  before: Layer[],
  now: Layer[],
): { from: number; to: number } | undefined {
  let from = 0;
  while (from < now.length && now[from] === before[from]) from++;
  let same = 0;
  while (same < now.length - from && now.at(-1 - same) === before.at(-1 - same)) same++;
  let to = now.length - same;
  while (from > 0 && isClipped(now[from])) from--;
  while (to < now.length && isClipped(now[to])) to++;
  return from === now.length || from >= to ? undefined : { from, to };
}

function together(
  kept: Together | undefined,
  like: Context,
  layers: Layer[],
  sources: Sources,
): Together {
  const same =
    kept?.layers.length === layers.length && kept.layers.every((l, at) => l === layers[at]);
  if (kept && same) return kept;
  const { width, height } = like.canvas;
  const context = newContext(width, height, sources.cache.reads);
  context.setTransform(like.getTransform());
  drawLayers(context, layers, sources);
  return { context, layers };
}

const operationOf = (layer: Layer): GlobalCompositeOperation =>
  layer.blend === "normal" ? "source-over" : layer.blend;

// Draws from bottom to top. The transform of the context takes millimeters.
export function drawLayers(context: Context, layers: Layer[], sources: Sources) {
  for (const { base, clips } of withClips(layers)) {
    if (clips.length === 0) {
      drawLayer(context, base, sources);
      continue;
    }
    // The base alone, then the clipped layers in it, and then all of that like the base.
    const inner = another(context);
    drawLayer(inner, { ...base, opacity: 1, blend: "normal" }, sources);
    const shape = another(context);
    put(shape, inner, 1, "source-over");
    for (const clip of clips) {
      const alone = another(context);
      drawArt(alone, { ...clip, opacity: 1, blend: "normal" }, sources);
      if (clip.blend !== "normal") put(alone, shape, 1, "destination-in");
      const operation = clip.blend === "normal" ? "source-atop" : operationOf(clip);
      put(inner, alone, clip.opacity, operation);
    }
    put(context, inner, base.opacity, operationOf(base));
  }
}

function drawLayer(context: Context, layer: Layer, sources: Sources) {
  if (layer.type !== "group") {
    drawArt(context, layer, sources);
  } else if (layer.blend !== "normal") {
    const inner = another(context);
    drawLayers(inner, layer.layers, sources);
    put(context, inner, layer.opacity, operationOf(layer));
  } else if (layer.opacity === 1) {
    drawLayers(context, layer.layers, sources);
  } else {
    // The layers in the group blend with what is below it, and the result fades.
    const inner = another(context);
    put(inner, context, 1, "source-over");
    drawLayers(inner, layer.layers, sources);
    context.save();
    context.resetTransform();
    context.globalCompositeOperation = "destination-in";
    context.globalAlpha = 1 - layer.opacity;
    context.fillRect(0, 0, context.canvas.width, context.canvas.height);
    context.restore();
    put(context, inner, layer.opacity, "lighter");
  }
}

// Whether a part of the layer covers another part of it. These must become one before the layer
// blends or fades.
const hasParts = (layer: Art) =>
  !!layer.pattern ||
  (layer.type === "text" && !!layer.text.outline) ||
  (layer.type === "shape" && !!layer.shape.border && !!layer.shape.fill);

// Pixels for a millimeter.
function scaleOf(context: Context): number {
  const { a, b, c, d } = context.getTransform();
  return Math.sqrt(Math.abs(a * d - b * c)) || 1;
}

function drawArt(context: Context, layer: Art, sources: Sources) {
  const simple = layer.opacity === 1 && layer.blend === "normal";
  const target = hasParts(layer) && !simple ? another(context) : context;
  target.save();
  if (target === context) {
    target.globalAlpha = layer.opacity;
    target.globalCompositeOperation = operationOf(layer);
  }
  const scale = scaleOf(target);
  target.translate(layer.x, layer.y);
  target.rotate((layer.rotation * Math.PI) / 180);
  target.scale(layer.flipX ? -1 : 1, layer.flipY ? -1 : 1);
  drawInPlace(target, layer, sources, scale);
  target.restore();
  if (target !== context) put(context, target, layer.opacity, operationOf(layer));
}

// The middle of the layer is at 0, 0.
function drawInPlace(context: Context, layer: Art, sources: Sources, scale: number) {
  const found = contentOf(layer, sources);
  if (!found) return;
  const { content, id } = found;
  const { cache } = sources;
  if (!layer.pattern && !layer.effects && !layer.warp) {
    if (layer.type === "image") {
      const picture = cookedPicture(layer, content, scale, cache);
      if (picture) drawPicture(context, layer, picture);
      return;
    }
    // On the screen the strokes come as one picture. In a print the eraser would reach the layers below.
    const plain = layer.type !== "paint" || !cache.exact;
    if (plain && !layer.mask && !layer.adjust) {
      content.draw(context, scale);
      return;
    }
  }
  const { canvas, outer } = rasterOf(layer, content, id, scale, cache);
  if (layer.pattern) drawPattern(context, layer, canvas, outer);
  else context.drawImage(canvas, -outer.width / 2, -outer.height / 2, outer.width, outer.height);
}

// How to draw what is in the layer, and the object that changes with it.
function contentOf(layer: Art, sources: Sources): { content: Content; id: object } | undefined {
  switch (layer.type) {
    case "image": {
      const picture = sources.image(layer.pictureId);
      const sample = sources.sample(layer.pictureId);
      if (sources.waits?.(layer)) return undefined;
      return picture && { id: picture, content: { picture, sample, draw: () => undefined } };
    }
    case "text":
      return sources.text(layer.text)
        ? { id: layer.text, content: { draw: (context) => drawText(context, layer, sources) } }
        : undefined;
    case "shape":
      return { id: layer.shape, content: { draw: (context) => drawShape(context, layer) } };
    case "paint": {
      const { paint, width, height } = layer;
      const draw = (context: Context, scale: number) => {
        if (sources.cache.exact) {
          context.scale(width / paint.width, height / paint.height);
          context.translate(-paint.width / 2, -paint.height / 2);
          drawStrokes(context, paint.strokes);
          return;
        }
        const fine = (scale * width) / paint.width;
        const canvas = paintedStrokes(paint, fine, sources.cache);
        context.drawImage(canvas, -width / 2, -height / 2, width, height);
      };
      return { id: paint, content: { draw } };
    }
  }
}

// Tiles over everything that can be seen.
function drawPattern(context: Context, layer: Art, tile: Canvas, { width, height }: Size) {
  const { gapX, gapY, shift } = layer.pattern!;
  const [stepX, stepY] = [
    Math.max(layer.width + gapX, MIN_STEP_MM),
    Math.max(layer.height + gapY, MIN_STEP_MM),
  ];
  const matrix = context.getTransform();
  const back = matrix.inverse();
  const { width: right, height: bottom } = context.canvas;
  const corners = [
    [0, 0],
    [right, 0],
    [0, bottom],
    [right, bottom],
  ].map(([x, y]) => back.transformPoint({ x, y }));
  const xs = corners.map(({ x }) => x);
  const ys = corners.map(({ y }) => y);
  const [firstRow, lastRow] = [
    Math.floor((Math.min(...ys) - height / 2) / stepY),
    Math.ceil((Math.max(...ys) + height / 2) / stepY),
  ];
  // On whole pixels when nothing is turned, or thin lines would show between the tiles.
  const straight =
    width === layer.width && height === layer.height && matrix.b === 0 && matrix.c === 0;
  if (straight) context.resetTransform();
  for (let row = firstRow; row <= lastRow; row++) {
    const offset = row % 2 === 0 ? 0 : shift * stepX;
    const first = Math.floor((Math.min(...xs) - width / 2 - offset) / stepX);
    const last = Math.ceil((Math.max(...xs) + width / 2 - offset) / stepX);
    for (let column = first; column <= last; column++) {
      const x = column * stepX + offset - width / 2;
      const y = row * stepY - height / 2;
      if (straight) {
        const [x1, x2] = [x, x + width].map((at) => Math.round(at * matrix.a + matrix.e));
        const [y1, y2] = [y, y + height].map((at) => Math.round(at * matrix.d + matrix.f));
        drawTile(context, tile, x1, y1, x2, y2);
      } else {
        context.drawImage(tile, x, y, width, height);
      }
    }
  }
}

function drawTile(context: Context, tile: Canvas, x1: number, y1: number, x2: number, y2: number) {
  if (x1 === x2 || y1 === y2) return;
  // A mirrored tile goes from right to left.
  if (x2 > x1 && y2 > y1) {
    context.drawImage(tile, x1, y1, x2 - x1, y2 - y1);
    return;
  }
  context.save();
  context.translate(x1, y1);
  context.scale(x2 > x1 ? 1 : -1, y2 > y1 ? 1 : -1);
  context.drawImage(tile, 0, 0, Math.abs(x2 - x1), Math.abs(y2 - y1));
  context.restore();
}

function drawShape(context: Context, { shape, width, height }: ShapeLayer) {
  if (shape.kind === "path") {
    context.beginPath();
    tracePath(context, shape, width, height);
  } else {
    shapePath(context, shape, width, height);
  }
  if (shape.fill) {
    context.fillStyle = styleOf(context, shape.fill, width, height);
    context.fill();
  }
  if (shape.border && shape.path && !shape.path.closed) {
    context.strokeStyle = shape.border.color;
    context.lineWidth = shape.border.width;
    context.lineCap = "round";
    context.lineJoin = "round";
    context.stroke();
  } else if (shape.border) {
    // Half of a line is outside of its path, so twice the width ends at the edge.
    context.save();
    context.clip();
    context.strokeStyle = shape.border.color;
    context.lineWidth = shape.border.width * 2;
    context.stroke();
    context.restore();
  }
}

function drawText(context: Context, layer: TextLayer, sources: Sources) {
  const source = sources.text(layer.text);
  if (!source) return;
  const { layout, font } = source;
  const { fill, outline, arc } = layer.text;
  const [width, height] = [layout.width * FONT_PX, layout.height * FONT_PX];
  const letters = (target: Context, how: "fillText" | "strokeText") => {
    target.font = font;
    for (const { text, x, y, width, angle } of layout.glyphs) {
      if (angle === 0) {
        target[how](text, x * FONT_PX, y * FONT_PX);
        continue;
      }
      target.save();
      target.translate((x + width / 2) * FONT_PX, y * FONT_PX);
      target.rotate(angle);
      target[how](text, (-width / 2) * FONT_PX, 0);
      target.restore();
    }
  };
  context.scale(layer.width / width, layer.height / height);
  if (outline) {
    context.strokeStyle = outline.color;
    context.lineWidth = outline.width * 2 * FONT_PX;
    context.lineJoin = "round";
    letters(context, "strokeText");
  }
  if (arc === 0 || fill.kind === "solid") {
    context.fillStyle = styleOf(context, fill, width, height);
    letters(context, "fillText");
    return;
  }
  // A gradient would turn with each letter, so it is poured into all of them at once.
  const inner = another(context);
  letters(inner, "fillText");
  inner.globalCompositeOperation = "source-in";
  inner.fillStyle = styleOf(inner, fill, width, height);
  inner.fillRect(-width, -height, 2 * width, 2 * height);
  put(context, inner, context.globalAlpha, context.globalCompositeOperation);
}
