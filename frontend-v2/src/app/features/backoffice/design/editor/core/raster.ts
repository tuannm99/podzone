// Layers whose pixels change are drawn into a canvas of their own first. These are kept, because
// they stay the same while a layer is moved, and while the print is drawn strip by strip.
import { fullSize, type Art, type ImageLayer, type Size } from './document';
import {
  adjustPixels,
  alphaOf,
  blurPixels,
  blurPlane,
  channelsOf,
  grow,
  refineRegion,
  tint,
  wandRegion,
  type Pixels,
} from './pixels';
import {
  noCrop,
  type BrushStep,
  type Effects,
  type MaskStep,
  type Stroke,
  type WandStep,
} from './settings';

type Context = CanvasRenderingContext2D;
export type Picture = HTMLImageElement | HTMLCanvasElement;

// The longest side of a kept canvas in the editor. The print has every pixel that it needs.
const SCREEN_SIDE = 2000;
const PRINT_SIDE = 12_000;
const SAMPLE_SIDE = 1000;
const LEVELS = 24;

// What a wand takes, and the colors of the edge of what it leaves.
type Wanded = { mask: HTMLCanvasElement; patch: HTMLCanvasElement };

// Keeps canvases until they have too many pixels together.
export class RasterCache {
  private readonly kept = new Map<string, HTMLCanvasElement>();
  private readonly ids = new WeakMap<object, number>();
  private readonly wands = new WeakMap<WandStep, { key: string; found: Wanded }>();
  private count = 0;
  private pixels = 0;

  // `exact` is for the print: every size as asked for.
  constructor(
    private readonly maxPixels: number,
    readonly exact: boolean,
  ) {}

  // Settings never change, a change makes new ones. So the object itself is the key.
  idOf(item: object | undefined): number {
    if (!item) return 0;
    let id = this.ids.get(item);
    if (!id) this.ids.set(item, (id = ++this.count));
    return id;
  }

  get(key: string, make: () => HTMLCanvasElement): HTMLCanvasElement {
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

  // The part of a picture that a wand takes. It is slow, and steps after it change often.
  wand(step: WandStep, key: string, make: () => Wanded): Wanded {
    const kept = this.wands.get(step);
    if (kept?.key === key) return kept.found;
    const found = make();
    this.wands.set(step, { key, found });
    return found;
  }
}

export function newContext(width: number, height: number, read = false): Context {
  const canvas = document.createElement('canvas');
  canvas.width = Math.max(1, Math.round(width));
  canvas.height = Math.max(1, Math.round(height));
  const context = canvas.getContext('2d', { willReadFrequently: read })!;
  context.imageSmoothingQuality = 'high';
  return context;
}

const readAll = (context: Context) =>
  context.getImageData(0, 0, context.canvas.width, context.canvas.height);

// ---- Lines with soft edges.

type Line = { points: number[]; size: number; hardness: number; opacity: number };

// Many lines in each other, from wide to narrow, that together become as opaque as they should.
export function drawLine(context: Context, { points, size, hardness, opacity }: Line) {
  context.lineCap = 'round';
  context.lineJoin = 'round';
  context.beginPath();
  context.moveTo(points[0], points[1]);
  // A line without length would not be seen.
  if (points.length === 2) context.lineTo(points[0] + size / 1000, points[1]);
  for (let at = 2; at < points.length; at += 2) context.lineTo(points[at], points[at + 1]);
  const levels = hardness >= 1 ? 1 : LEVELS;
  let clear = 1;
  for (let level = 1; level <= levels; level++) {
    const at = level / levels;
    const next = 1 - opacity * at * at * (3 - 2 * at);
    context.globalAlpha = clear > 0 ? 1 - next / clear : 0;
    context.lineWidth = size * (levels === 1 ? 1 : 1 - (1 - hardness) * ((level - 1) / levels));
    context.stroke();
    clear = next;
  }
  context.globalAlpha = 1;
}

export function drawStrokes(context: Context, strokes: Stroke[]) {
  for (const stroke of strokes) {
    context.globalCompositeOperation = stroke.erase ? 'destination-out' : 'source-over';
    context.strokeStyle = stroke.color;
    drawLine(context, stroke);
  }
  context.globalCompositeOperation = 'source-over';
}

// ---- Masks.

const operations = {
  only: 'destination-in',
  add: 'source-over',
  cut: 'destination-out',
} as const;

function pathOfStep(context: Context, step: MaskStep, { width, height }: Size) {
  context.beginPath();
  if (step.kind === 'rectangle' || step.kind === 'ellipse') {
    const { area } = step;
    const [x, y] = [area.x * width, area.y * height];
    const [w, h] = [area.width * width, area.height * height];
    if (step.kind === 'rectangle') context.rect(x, y, w, h);
    else context.ellipse(x + w / 2, y + h / 2, w / 2, h / 2, 0, 0, 2 * Math.PI);
  } else if (step.kind === 'lasso') {
    for (let at = 0; at < step.points.length; at += 2) {
      context.lineTo(step.points[at] * width, step.points[at + 1] * height);
    }
    context.closePath();
  }
}

const strokeOf = ({ points, brush }: BrushStep, { width, height }: Size): Line => ({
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

function wandMask(content: Context, step: WandStep, sample: Pixels): Wanded {
  const pixels = readAll(content);
  const { width, height } = pixels;
  const found = wandRegion(sample, step.wand);
  const { taken, patch } = refineRegion(pixels, sample, found, step.wand.tolerance);
  const [mask, colors] = [newContext(width, height), newContext(width, height)];
  const image = mask.createImageData(width, height);
  for (let at = 0; at < taken.length; at++) image.data[at * 4 + 3] = taken[at];
  mask.putImageData(image, 0, 0);
  colors.putImageData(new ImageData(patch, width, height), 0, 0);
  return { mask: mask.canvas, patch: colors.canvas };
}

function applyMask(
  content: Context,
  steps: MaskStep[],
  cache: RasterCache,
  key: string,
  sample: () => Pixels,
) {
  const size = { width: content.canvas.width, height: content.canvas.height };
  const mask = newContext(size.width, size.height);
  mask.fillRect(0, 0, size.width, size.height);
  let small: Pixels | undefined;
  for (const step of steps) {
    mask.globalCompositeOperation = operations[step.op];
    if (step.kind === 'brush') {
      drawLine(mask, strokeOf(step, size));
    } else if (step.kind === 'wand') {
      const found = cache.wand(step, key, () => wandMask(content, step, (small ??= sample())));
      mask.drawImage(found.mask, 0, 0);
      if (step.op !== 'cut') continue;
      content.globalCompositeOperation = 'source-atop';
      content.drawImage(found.patch, 0, 0);
    } else {
      pathOfStep(mask, step, size);
      mask.fill();
    }
  }
  content.globalCompositeOperation = 'destination-in';
  content.drawImage(mask.canvas, 0, 0);
  content.globalCompositeOperation = 'source-over';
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
function drawEffects(content: Context, effects: Effects, scale: number): HTMLCanvasElement {
  const pixels = readAll(content);
  const { width, height } = pixels;
  if (effects.blur > 0) blurPixels(pixels, effects.blur * scale);
  const out = newContext(width, height, true);
  const part = newContext(width, height, true);
  const put = (alpha: Float32Array, color: string, opacity: number, x = 0, y = 0) => {
    const image = part.createImageData(width, height);
    tint(image, alpha, channelsOf(color), opacity);
    part.putImageData(image, 0, 0);
    out.drawImage(part.canvas, x, y);
  };
  let alpha = alphaOf(pixels);
  if (effects.outline) alpha = grow(alpha, width, height, effects.outline.width * scale);
  const soft = (sigma: number) => {
    const plane = alpha.slice();
    blurPlane(plane, width, height, sigma * scale);
    return plane;
  };
  const { shadow, glow, outline } = effects;
  if (shadow) {
    put(soft(shadow.blur), shadow.color, shadow.opacity, shadow.x * scale, shadow.y * scale);
  }
  if (glow) {
    // Stronger than a plain blur, or little of it would be seen beside the layer.
    const plane = soft(glow.size).map((value) => Math.min(255, value * 2));
    put(plane, glow.color, glow.opacity);
  }
  if (outline) put(alpha, outline.color, 1);
  part.putImageData(pixels, 0, 0);
  out.drawImage(part.canvas, 0, 0);
  return out.canvas;
}

// ---- Layers.

// Sizes in steps, so that zooming does not draw everything again each time.
function limited(scale: number, side: number, exact: boolean): number {
  const step = exact ? scale : 2 ** (Math.ceil(Math.log2(scale) * 2 - 1e-6) / 2);
  return Math.min(step, (exact ? PRINT_SIDE : SCREEN_SIDE) / side);
}

// What a layer shows before its mask, colors and effects.
export type Content = {
  // Of a picture, before it is cropped.
  picture?: Picture;
  // The picture that the wand looks at.
  sample?: Picture;
  // Draws text, shapes and strokes with their middle at 0, 0.
  draw(context: Context): void;
};

// A picture with its mask and colors, before it is cropped. Its size does not depend on that of
// the layer, except that the print does not need more pixels than it has.
export function cookedPicture(
  layer: ImageLayer,
  { picture, sample }: Content,
  scale: number,
  cache: RasterCache,
): Picture | undefined {
  if (!picture || (!layer.mask && !layer.adjust)) return picture;
  const full = fullSize(layer);
  const needed = Math.max(
    (full.width * scale) / picture.width,
    (full.height * scale) / picture.height,
  );
  const side = Math.max(picture.width, picture.height);
  const most = cache.exact ? Math.min(needed, PRINT_SIDE / side) : SCREEN_SIDE / side;
  const factor = Math.min(1, most);
  const [width, height] = [picture.width * factor, picture.height * factor];
  const size = [cache.idOf(picture), Math.round(width), Math.round(height)].join();
  const key = [size, cache.idOf(layer.mask), cache.idOf(layer.adjust)].join();
  return cache.get(key, () => {
    const content = newContext(width, height, true);
    content.drawImage(picture, 0, 0, content.canvas.width, content.canvas.height);
    if (layer.mask) {
      applyMask(content, layer.mask, cache, size, () => sampleOf(sample ?? picture));
    }
    if (layer.adjust) adjust(content, layer.adjust);
    return content.canvas;
  });
}

function adjust(content: Context, settings: NonNullable<Art['adjust']>) {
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

// The whole layer with everything that belongs to it, and how much is around its box.
export function rasterOf(
  layer: Art,
  content: Content,
  contentId: object,
  scale: number,
  cache: RasterCache,
): { canvas: HTMLCanvasElement; margin: number } {
  const margin = reachOf(layer.effects);
  const { width, height } = layer;
  const size = { width: width + 2 * margin, height: height + 2 * margin };
  const perMm = limited(scale, Math.max(size.width, size.height), cache.exact);
  const settings = [contentId, layer.mask, layer.adjust, layer.effects, layer.crop];
  const key = [...settings.map((item) => cache.idOf(item)), width, height, perMm].join();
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
    if (layer.type === 'image') {
      inner = draw(margin);
      const picture = cookedPicture(layer, content, scale, cache);
      if (picture) drawPicture(inner, layer, picture);
    } else {
      // Without the margin, because the mask is measured by the layer.
      const own = draw(0);
      own.save();
      content.draw(own);
      own.restore();
      own.resetTransform();
      if (layer.mask) applyMask(own, layer.mask, cache, key, () => readAll(own));
      if (layer.adjust) adjust(own, layer.adjust);
      if (margin === 0 && !layer.effects) return own.canvas;
      inner = draw(margin);
      inner.drawImage(own.canvas, -width / 2, -height / 2, width, height);
    }
    return layer.effects ? drawEffects(inner, layer.effects, perMm) : inner.canvas;
  });
  return { canvas, margin };
}
