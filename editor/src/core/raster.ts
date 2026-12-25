// Layers whose pixels change are drawn into a canvas of their own first. These are kept, because
// they stay the same while a layer is moved, and while the print is drawn strip by strip.
import { drawLine, newContext, readAll, type Canvas, type Context, type Line } from "./canvas";
import { fullSize, type Art, type ImageLayer, type Size } from "./document";
import {
  adjustPixels,
  alphaOf,
  blurPixels,
  channelsOf,
  grow,
  refineRegion,
  shade,
  wandRegion,
  type Pixels,
} from "./pixels";
import { healPixels } from "./heal";
import { subjectMask, findSubject, type Subject } from "./subject";
import { warpBounds, warpPixels } from "./warp";
import {
  noCrop,
  type Effects,
  type MaskBrush,
  type MaskStep,
  type RetouchStep,
  type Stroke,
  type SubjectStep,
  type WandStep,
  type Warp,
} from "./settings";

export type Picture = HTMLImageElement | ImageBitmap | Canvas;

// The longest side of a kept canvas in the editor. The print has every pixel that it needs.
const SCREEN_SIDE = 2000;
// While a slider moves.
const ROUGH_SIDE = 1000;
// The least for a picture whose pixels change.
const LEAST_SIDE = 500;
const KEPT_SIZES = 4;
const PRINT_SIDE = 12_000;
const SAMPLE_SIDE = 1000;

// What a step takes that looks at the picture, and the colors of the edge of what is left.
type FoundStep = WandStep | SubjectStep;
type Found = { mask: Canvas; patch: Canvas };

// A layer with what is around its box, and the size of all that in millimeters.
export type Raster = { canvas: Canvas; outer: Size };
const MAX_STRETCHED = 6;

// Keeps canvases until they have too many pixels together.
export class RasterCache {
  private readonly kept = new Map<string, Canvas>();
  private readonly ids = new WeakMap<object, number>();
  private readonly found = new WeakMap<FoundStep, { key: string; found: Found }[]>();
  private count = 0;
  private pixels = 0;

  private readonly maxPixels: number;
  // For the print: every size as asked for.
  readonly exact: boolean;
  // For fewer pixels while a setting changes all the time.
  rough = false;
  // Whether the pixels are read again and again, so that they should not go to a graphics card.
  reads = true;
  // The last canvas of a layer, for when it only changes its size.
  private readonly stretched = new Map<string, { size: Size; raster: Raster }>();

  constructor(maxPixels: number, exact: boolean) {
    this.maxPixels = maxPixels;
    this.exact = exact;
  }

  get side(): number {
    return this.exact ? PRINT_SIDE : this.rough ? ROUGH_SIDE : SCREEN_SIDE;
  }

  // Settings never change, a change makes new ones. So the object itself is the key.
  idOf(item: object | undefined): number {
    if (!item) return 0;
    let id = this.ids.get(item);
    if (!id) this.ids.set(item, (id = ++this.count));
    return id;
  }

  get(key: string, make: () => Canvas): Canvas {
    let canvas = this.kept.get(key);
    if (canvas) {
      // The last one used is the last one to go.
      this.kept.delete(key);
    } else {
      canvas = make();
      this.pixels += canvas.width * canvas.height;
    }
    this.kept.set(key, canvas);
    for (const [old, { width, height }] of this.kept) {
      if (this.pixels <= this.maxPixels || old === key) break;
      this.kept.delete(old);
      this.pixels -= width * height;
    }
    return canvas;
  }

  // Also keeps it longer, as it was used.
  peek(key: string): Canvas | undefined {
    const canvas = this.kept.get(key);
    if (canvas) {
      this.kept.delete(key);
      this.kept.set(key, canvas);
    }
    return canvas;
  }

  // While a layer changes its size, its last canvas is stretched. Its effects are drawn again at the end.
  stretch(key: string, size: Size): Raster | undefined {
    const last = this.rough ? this.stretched.get(key) : undefined;
    if (!last) return undefined;
    const { canvas, outer } = last.raster;
    const width = (outer.width * size.width) / last.size.width;
    const height = (outer.height * size.height) / last.size.height;
    return { canvas, outer: { width, height } };
  }

  keep(key: string, size: Size, raster: Raster): Raster {
    if (this.exact) return raster;
    this.stretched.delete(key);
    this.stretched.set(key, { size, raster });
    const [oldest] = this.stretched.keys();
    if (this.stretched.size > MAX_STRETCHED) this.stretched.delete(oldest);
    return raster;
  }

  // It is slow, and steps after it change often.
  find(step: FoundStep, key: string, make: () => Found): Found {
    const kept = this.found.get(step) ?? [];
    const known = kept.find((item) => item.key === key);
    if (known) return known.found;
    const found = make();
    this.found.set(step, [{ key, found }, ...kept.slice(0, KEPT_SIZES - 1)]);
    return found;
  }
}

export function drawStrokes(context: Context, strokes: Stroke[]) {
  for (const stroke of strokes) {
    context.globalCompositeOperation = stroke.erase ? "destination-out" : "source-over";
    context.strokeStyle = stroke.color;
    drawLine(context, stroke);
  }
  context.globalCompositeOperation = "source-over";
}

// All strokes in the given size, for the screen. Goes on from those before the last one, as they are added one by one.
export function paintedStrokes(
  { strokes, width, height }: { strokes: Stroke[] } & Size,
  wanted: number,
  cache: RasterCache,
): Canvas {
  const scale = limited(wanted, Math.max(width, height), SCREEN_SIDE, false);
  const keyOf = (count: number) =>
    ["paint", scale, ...strokes.slice(0, count).map((stroke) => cache.idOf(stroke))].join();
  return cache.get(keyOf(strokes.length), () => {
    const before = cache.peek(keyOf(strokes.length - 1));
    const context = newContext(width * scale, height * scale, cache.reads);
    if (before) context.drawImage(before, 0, 0);
    context.scale(context.canvas.width / width, context.canvas.height / height);
    drawStrokes(context, before ? strokes.slice(-1) : strokes);
    return context.canvas;
  });
}

// ---- Masks.

const operations = {
  only: "destination-in",
  add: "source-over",
  cut: "destination-out",
} as const;

function pathOfStep(context: Context, step: MaskStep, { width, height }: Size) {
  context.beginPath();
  if (step.kind === "rectangle" || step.kind === "ellipse") {
    const { area } = step;
    const [x, y] = [area.x * width, area.y * height];
    const [w, h] = [area.width * width, area.height * height];
    if (step.kind === "rectangle") context.rect(x, y, w, h);
    else context.ellipse(x + w / 2, y + h / 2, w / 2, h / 2, 0, 0, 2 * Math.PI);
  } else if (step.kind === "lasso") {
    for (let at = 0; at < step.points.length; at += 2) {
      context.lineTo(step.points[at] * width, step.points[at + 1] * height);
    }
    context.closePath();
  }
}

const strokeOf = (
  { points, brush }: { points: number[]; brush: MaskBrush },
  { width, height }: Size,
): Line => ({
  points: points.map((value, at) => value * (at % 2 ? height : width)),
  size: brush.size * width,
  hardness: brush.hardness,
  opacity: 1,
});

export function sampleOf(picture: Picture): Pixels {
  const scale = Math.min(1, SAMPLE_SIDE / Math.max(picture.width, picture.height));
  const context = newContext(picture.width * scale, picture.height * scale, true);
  context.drawImage(picture, 0, 0, context.canvas.width, context.canvas.height);
  return readAll(context);
}

// The same for the editor and the print, so it is looked for once.
const subjects = new WeakMap<SubjectStep, { from: Picture; subject: Subject }>();

export const knownSubject = (step: SubjectStep, from: Picture): Subject | undefined => {
  const kept = subjects.get(step);
  return kept?.from === from ? kept.subject : undefined;
};

export function keepSubject(step: SubjectStep, from: Picture, subject: Subject) {
  subjects.set(step, { from, subject });
}

function subjectOf(step: SubjectStep, from: Picture, sample: () => Pixels): Subject {
  const known = knownSubject(step, from);
  if (known) return known;
  const subject = findSubject(sample(), step.area);
  keepSubject(step, from, subject);
  return subject;
}

type Sample = { from: Picture; pixels: () => Pixels };

function find(content: Context, step: FoundStep, { from, pixels }: Sample): Found {
  const picture = readAll(content);
  const { width, height } = picture;
  const { taken, patch } =
    step.kind === "wand"
      ? refineRegion(picture, pixels(), wandRegion(pixels(), step.wand), step.wand.tolerance)
      : subjectMask(picture, subjectOf(step, from, pixels));
  const [mask, colors] = [newContext(width, height), newContext(width, height)];
  const image = mask.createImageData(width, height);
  for (let at = 0; at < taken.length; at++) image.data[at * 4 + 3] = taken[at];
  mask.putImageData(image, 0, 0);
  colors.putImageData(new ImageData(patch, width, height), 0, 0);
  return { mask: mask.canvas, patch: colors.canvas };
}

function sampler(from: Picture): Sample {
  let small: Pixels | undefined;
  return { from, pixels: () => (small ??= sampleOf(from)) };
}

function applyMask(
  content: Context,
  steps: MaskStep[],
  cache: RasterCache,
  key: string,
  from: Picture,
) {
  const size = { width: content.canvas.width, height: content.canvas.height };
  const keyOf = (count: number) =>
    ["mask", key, ...steps.slice(0, count).map((step) => cache.idOf(step))].join();
  const keep = (count: number, { canvas }: Context) =>
    cache.exact ? canvas : cache.get(keyOf(count), () => canvas);
  const sample = sampler(from);

  // Up to the lines at the end. The steps that look at the picture also change its colors.
  const start = steps.findLastIndex((step) => step.kind !== "brush") + 1;
  const known = cache.exact ? undefined : cache.peek(keyOf(start));
  const first = known ? undefined : newContext(size.width, size.height, cache.reads);
  first?.fillRect(0, 0, size.width, size.height);
  for (const step of steps.slice(0, start)) {
    if (first) first.globalCompositeOperation = operations[step.op];
    if (step.kind === "brush") {
      if (first) drawLine(first, strokeOf(step, size));
    } else if (step.kind === "wand" || step.kind === "subject") {
      const found = cache.find(step, key, () => find(content, step, sample));
      first?.drawImage(found.mask, 0, 0);
      // The edge that stays gets the color of what stays.
      if (step.op !== (step.kind === "wand" ? "cut" : "only")) continue;
      content.globalCompositeOperation = "source-atop";
      content.drawImage(found.patch, 0, 0);
    } else if (first) {
      pathOfStep(first, step, size);
      first.fill();
    }
  }
  let mask = known ?? keep(start, first!);

  // Lines are added one by one, so it goes on from the mask before the last one.
  let done = start;
  for (let count = steps.length; count > start && !cache.exact; count--) {
    const kept = cache.peek(keyOf(count));
    if (!kept) continue;
    [mask, done] = [kept, count];
    break;
  }
  for (; done < steps.length; done++) {
    const step = steps[done];
    if (step.kind !== "brush") continue;
    const next = newContext(size.width, size.height, cache.reads);
    next.drawImage(mask, 0, 0);
    next.globalCompositeOperation = operations[step.op];
    drawLine(next, strokeOf(step, size));
    mask = keep(done + 1, next);
  }
  content.globalCompositeOperation = "destination-in";
  content.drawImage(mask, 0, 0);
  content.globalCompositeOperation = "source-over";
}

// ---- Copying parts of a picture over others.

function retouch(content: Context, step: RetouchStep) {
  const { width, height } = content.canvas;
  const line = strokeOf(step, { width, height });
  // Healing looks at what is around the line.
  const reach = line.size / 2 + (step.kind === "heal" ? Math.max(3, line.size * 0.15) : 1);
  const at = (axis: 0 | 1) => line.points.filter((_, index) => index % 2 === axis);
  const [xs, ys] = [at(0), at(1)];
  const left = Math.max(0, Math.floor(Math.min(...xs) - reach));
  const top = Math.max(0, Math.floor(Math.min(...ys) - reach));
  const right = Math.min(width, Math.ceil(Math.max(...xs) + reach));
  const bottom = Math.min(height, Math.ceil(Math.max(...ys) + reach));
  if (right <= left || bottom <= top) return;
  // Whole pixels, so that the copy is as sharp as the picture.
  const shift = { x: Math.round(step.shiftX * width), y: Math.round(step.shiftY * height) };
  const part = () => newContext(right - left, bottom - top, true);
  const [source, mask] = [part(), part()];
  source.drawImage(content.canvas, -left - shift.x, -top - shift.y);
  mask.translate(-left, -top);
  drawLine(mask, line);
  if (step.kind === "clone") {
    source.globalCompositeOperation = "destination-in";
    source.drawImage(mask.canvas, 0, 0);
    content.drawImage(source.canvas, left, top);
    return;
  }
  const target = content.getImageData(left, top, right - left, bottom - top);
  healPixels(target, readAll(source), alphaOf(readAll(mask)));
  content.putImageData(target, left, top);
}

// Goes on from the picture before the last step, because steps are added one by one.
function retouched(
  picture: Picture,
  width: number,
  height: number,
  steps: RetouchStep[],
  cache: RasterCache,
): Canvas {
  const start = [cache.idOf(picture), Math.round(width), Math.round(height)].join();
  const keyOf = (count: number) =>
    [start, ...steps.slice(0, count).map((step) => cache.idOf(step))].join();
  return cache.get(keyOf(steps.length), () => {
    const before = cache.peek(keyOf(steps.length - 1));
    const content = newContext(width, height, true);
    content.drawImage(before ?? picture, 0, 0, content.canvas.width, content.canvas.height);
    for (const step of before ? steps.slice(-1) : steps) retouch(content, step);
    return content.canvas;
  });
}

// ---- Effects.

const BLUR_REACH = 3;

// How far the effects of a layer reach out of it, in millimeters.
export function reachOf(effects: Effects | undefined): number {
  if (!effects) return 0;
  const { blur, outline, shadow, glow } = effects;
  const line = outline?.width ?? 0;
  const soft = blur * BLUR_REACH;
  const cast = shadow
    ? Math.max(Math.abs(shadow.x), Math.abs(shadow.y)) + shadow.blur * BLUR_REACH
    : 0;
  return soft + line + Math.max(cast, (glow?.size ?? 0) * BLUR_REACH);
}

// The effects from bottom to top: shadow, glow, outline, and the layer. `scale` is pixels for a
// millimeter.
function drawEffects(content: Context, effects: Effects, scale: number): Canvas {
  const pixels = readAll(content);
  const { width, height } = pixels;
  if (effects.blur > 0) blurPixels(pixels, effects.blur * scale);
  const out = newContext(width, height, true);
  const part = newContext(width, height, true);
  const put = (color: string, opacity: number, blur = 0, strength = 1, x = 0, y = 0) => {
    const image = part.createImageData(width, height);
    shade(image, alpha, channelsOf(color), { blur: blur * scale, strength, opacity });
    part.putImageData(image, 0, 0);
    out.drawImage(part.canvas, x, y);
  };
  let alpha = alphaOf(pixels);
  if (effects.outline) alpha = grow(alpha, width, height, effects.outline.width * scale);
  const { shadow, glow, outline } = effects;
  if (shadow) {
    const { color, opacity, blur, x, y } = shadow;
    put(color, opacity, blur, 1, x * scale, y * scale);
  }
  // Stronger than a plain blur, or little of it would be seen beside the layer.
  if (glow) put(glow.color, glow.opacity, glow.size, 2);
  if (outline) put(outline.color, 1);
  part.putImageData(pixels, 0, 0);
  out.drawImage(part.canvas, 0, 0);
  return out.canvas;
}

// ---- Layers.

// Sizes in steps, so that zooming does not draw everything again each time.
function limited(scale: number, side: number, most: number, exact: boolean): number {
  const step = exact ? scale : 2 ** (Math.ceil(Math.log2(scale) * 2 - 1e-6) / 2);
  return Math.min(step, most / side);
}

function screenSide(needed: number): number {
  let side = LEAST_SIDE;
  while (side < needed && side < SCREEN_SIDE) side *= 2;
  return side;
}

// What a layer shows before its mask, colors and effects.
export type Content = {
  // Of a picture, before it is cropped.
  picture?: Picture;
  // The picture that the wand looks at.
  sample?: Picture;
  // Draws text, shapes and strokes with their middle at 0, 0. `scale` is pixels for a millimeter.
  draw(context: Context, scale: number): void;
};

// Kept, as each line of the eraser begins with it.
function sizedCopy(picture: Picture, size: Size, cache: RasterCache): Picture {
  const { width, height } = size;
  if (cache.exact || (picture.width === width && picture.height === height)) return picture;
  return cache.get(["sized", cache.idOf(picture), width, height].join(), () => {
    const copy = newContext(width, height, cache.reads);
    copy.drawImage(picture, 0, 0, width, height);
    return copy.canvas;
  });
}

// Half of a picture, or half of that. Drawing all pixels of a large one takes long for each frame.
function smallerCopy(picture: Picture, needed: number, cache: RasterCache): Picture {
  if (cache.exact || needed > 0.5 || needed <= 0) return picture;
  const part = Math.max(2 ** Math.ceil(Math.log2(needed)), 1 / 16);
  return cache.get(["small", cache.idOf(picture), part].join(), () => {
    const small = newContext(picture.width * part, picture.height * part, cache.reads);
    small.drawImage(picture, 0, 0, small.canvas.width, small.canvas.height);
    return small.canvas;
  });
}

// A picture with its mask and colors, before it is cropped. The screen gets one of a few sizes, so
// that a layer can become larger without a new one each time.
export function cookedPicture(
  layer: ImageLayer,
  { picture, sample }: Content,
  scale: number,
  cache: RasterCache,
): Picture | undefined {
  if (!picture) return undefined;
  const full = fullSize(layer);
  const needed = Math.max(
    (full.width * scale) / picture.width,
    (full.height * scale) / picture.height,
  );
  if (!layer.mask && !layer.adjust && !layer.retouch) return smallerCopy(picture, needed, cache);
  const side = Math.max(picture.width, picture.height);
  const sizeFor = (most: number) => {
    const factor = Math.min(1, cache.exact ? Math.min(needed, most / side) : most / side);
    return [picture.width * factor, picture.height * factor] as const;
  };
  // In one size, because all steps would be drawn again.
  const whole = cache.exact ? PRINT_SIDE : SCREEN_SIDE;
  const base = layer.retouch
    ? retouched(picture, ...sizeFor(whole), layer.retouch, cache)
    : picture;
  if (!layer.mask && !layer.adjust) return base;
  const sizeKey = ([width, height]: readonly [number, number]) =>
    [cache.idOf(base), Math.round(width), Math.round(height)].join();
  const keyOf = (size: string) => [size, cache.idOf(layer.mask), cache.idOf(layer.adjust)].join();
  const most = cache.exact ? PRINT_SIDE : screenSide(needed * side);
  const sharp = cache.peek(keyOf(sizeKey(sizeFor(most))));
  if (sharp) return sharp;
  const [width, height] = sizeFor(Math.min(most, cache.side));
  const size = sizeKey([width, height]);
  const key = keyOf(size);
  return cache.get(key, () => {
    const content = newContext(width, height, true);
    const { canvas } = content;
    content.drawImage(sizedCopy(base, canvas, cache), 0, 0, canvas.width, canvas.height);
    if (layer.mask) applyMask(content, layer.mask, cache, size, sample ?? picture);
    if (layer.adjust) adjust(content, layer.adjust);
    return content.canvas;
  });
}

function adjust(content: Context, settings: NonNullable<Art["adjust"]>) {
  const pixels = readAll(content);
  adjustPixels(pixels, settings);
  content.putImageData(pixels, 0, 0);
}

// Draws the part of a picture that is left, in the middle.
export function drawPicture(context: Context, layer: ImageLayer, picture: Picture) {
  const { left, top, right, bottom } = layer.crop ?? noCrop;
  const { width, height } = layer;
  context.drawImage(
    picture,
    left * picture.width,
    top * picture.height,
    (1 - left - right) * picture.width,
    (1 - top - bottom) * picture.height,
    -width / 2,
    -height / 2,
    width,
    height,
  );
}

function bend(from: Context, warp: Warp, into: Context, margin: number): Context {
  const { width, height } = into.canvas;
  const out = into.createImageData(width, height);
  warpPixels(readAll(from), warp, out, { left: margin, top: margin });
  into.putImageData(out, 0, 0);
  return into;
}

// The whole layer with everything that belongs to it, and how much is around its box.
export function rasterOf(
  layer: Art,
  content: Content,
  contentId: object,
  scale: number,
  cache: RasterCache,
): Raster {
  const { width, height, warp } = layer;
  let margin = reachOf(layer.effects);
  if (warp) {
    const { left, top, right, bottom } = warpBounds(warp);
    margin += Math.max(-left * width, (right - 1) * width, -top * height, (bottom - 1) * height);
  }
  const size = { width: width + 2 * margin, height: height + 2 * margin };
  const settings = [contentId, layer.mask, layer.adjust, layer.effects, layer.crop, warp];
  if (layer.type === "image") settings.push(layer.retouch);
  const ids = settings.map((item) => cache.idOf(item));
  const keyOf = (perMm: number) => [...ids, width, height, perMm].join();
  const longest = Math.max(size.width, size.height);
  const sharp = cache.peek(
    keyOf(limited(scale, longest, cache.exact ? PRINT_SIDE : SCREEN_SIDE, cache.exact)),
  );
  if (sharp) return { canvas: sharp, outer: size };
  const own = [layer.id, ...ids].join();
  const stretched = cache.stretch(own, layer);
  if (stretched) return stretched;
  const perMm = limited(scale, longest, cache.side, cache.exact);
  const key = keyOf(perMm);
  const canvas = cache.get(key, () => {
    // The scale of both directions, after the size was rounded to pixels.
    const draw = (extra: number) => {
      const context = newContext((width + 2 * extra) * perMm, (height + 2 * extra) * perMm, true);
      const { canvas } = context;
      context.scale(canvas.width / (width + 2 * extra), canvas.height / (height + 2 * extra));
      context.translate(width / 2 + extra, height / 2 + extra);
      return context;
    };
    let inner: Context;
    if (layer.type === "image") {
      inner = draw(warp ? 0 : margin);
      const picture = cookedPicture(layer, content, scale, cache);
      if (picture) drawPicture(inner, layer, picture);
      if (warp) inner = bend(inner, warp, draw(margin), margin * perMm);
    } else {
      // Without the margin, because the mask is measured by the layer.
      const own = draw(0);
      own.save();
      content.draw(own, perMm);
      own.restore();
      own.resetTransform();
      if (layer.mask) applyMask(own, layer.mask, cache, key, own.canvas);
      if (layer.adjust) adjust(own, layer.adjust);
      if (margin === 0 && !layer.effects) return own.canvas;
      inner = draw(margin);
      if (warp) bend(own, warp, inner, margin * perMm);
      else inner.drawImage(own.canvas, -width / 2, -height / 2, width, height);
    }
    return layer.effects ? drawEffects(inner, layer.effects, perMm) : inner.canvas;
  });
  return cache.keep(own, { width, height }, { canvas, outer: size });
}
