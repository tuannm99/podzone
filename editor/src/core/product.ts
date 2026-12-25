// Puts prints on a photo of the product, like internal/podzone/media/render.
import type { Point, TemplateColor, TemplateView } from "./template";
import { bend, fabricOf, type Fabric } from "./bend";
import { newContext, readAll, type Canvas, type Context } from "./canvas";
import type { Layer, Size } from "./document";
import { StillLayers, type Sources } from "./draw";
import { toPhoto } from "./geometry";

type Picture = CanvasImageSource;

export type Photo = {
  view: TemplateView;
  base: Picture;
  // Whether the base is a photo in the color, so that nothing is tinted.
  colored: boolean;
  mask: Picture;
  shading: Picture;
  surfaces: { mask: Picture; displacement: Picture }[];
};

export async function loadPhoto(
  view: TemplateView,
  color: string,
  load: (url: string) => Promise<Picture>,
): Promise<Photo> {
  const own = view.bases?.[color];
  const [base, mask, shading, ...layers] = await Promise.all(
    [
      own || view.base,
      view.mask,
      view.shading,
      ...view.surfaces.flatMap((surface) => [surface.mask, surface.displacement]),
    ].map(load),
  );
  const surfaces = view.surfaces.map((_, index) => ({
    mask: layers[index * 2],
    displacement: layers[index * 2 + 1],
  }));
  return { view, base, colored: !!own, mask, shading, surfaces };
}

// What is printed on a side of the given size.
export type Print = { area: Size; layers: Layer[] };

// Pixels of the canvas for a pixel of the photo, and where the photo begins.
export type Camera = { scale: number; x: number; y: number };

// `read` is for a layer whose pixels are read back, or that is put on such a one.
function newLayer(size: Size, camera: Camera, read = true): Context {
  const context = newContext(size.width, size.height, read);
  context.setTransform(camera.scale, 0, 0, camera.scale, camera.x, camera.y);
  return context;
}

// Puts one layer on another, pixel by pixel.
function combine(context: Context, layer: Context, mode: GlobalCompositeOperation) {
  context.save();
  context.resetTransform();
  context.globalCompositeOperation = mode;
  context.drawImage(layer.canvas, 0, 0);
  context.restore();
}

/**
 * `stamp` changes when the same layers look different, such as when a picture has arrived. Before the camera
 * `rests`, what was drawn for another place of it is good enough.
 */
export type Moment = { stamp: unknown; rests: boolean };

// What the canvas shows.
type Shown = { camera: Camera; size: Size; color: string; prints: unknown[]; glides: boolean };

const sameList = (one: unknown[], other: unknown[]) =>
  one.length === other.length && one.every((item, index) => item === other[index]);

// The longest side of the product that is seen beside the last picture while the camera moves.
const BACKDROP = 700;

// Whole pixels of the canvas.
type Part = { x: number; y: number; width: number; height: number };

// What a print meets on its part of the photo.
type Folds = { part: Part; fabric: Fabric };

// The part of the canvas where a print can be. It moves by `reach` at most.
export function partOf(corners: Point[], size: Size, camera: Camera, reach: number): Part {
  const [topLeft, topRight, , bottomLeft] = corners;
  // Where toPhoto puts it, which knows three of the corners.
  const last = {
    x: topRight.x + bottomLeft.x - topLeft.x,
    y: topRight.y + bottomLeft.y - topLeft.y,
  };
  const all = [topLeft, topRight, bottomLeft, last];
  const xs = all.map(({ x }) => x * camera.scale + camera.x);
  const ys = all.map(({ y }) => y * camera.scale + camera.y);
  // One more pixel, because colors are read between pixels.
  const from = (values: number[]) => Math.max(0, Math.floor(Math.min(...values) - reach) - 1);
  const to = (values: number[], most: number) =>
    Math.min(most, Math.ceil(Math.max(...values) + reach) + 1);
  const [x, y] = [from(xs), from(ys)];
  return {
    x,
    y,
    width: Math.max(0, to(xs, size.width) - x),
    height: Math.max(0, to(ys, size.height) - y),
  };
}

// Draws one photo again and again. What depends only on the camera and the color is kept, so that a
// frame costs by the size of the prints and not by that of the photo.
export class ProductPainter {
  private product: { key: string; canvas: Canvas } | undefined;
  private folds: { key: string; bySurface: Map<number, Folds> } | undefined;

  private last: { camera: Camera; size: Size } | undefined;
  private shown: Shown | undefined;
  private readonly stills = new Map<number, StillLayers>();
  // The last picture that was drawn for its camera.
  private readonly still = newContext(1, 1, false);
  private backdrop: { color: string; canvas: Canvas } | undefined;

  readonly photo: Photo;

  constructor(photo: Photo) {
    this.photo = photo;
  }

  get sides(): string[] {
    return this.photo.view.surfaces.map((surface) => surface.side);
  }

  paint(
    canvas: Canvas,
    camera: Camera,
    color: TemplateColor,
    printOf: (side: string) => Print | undefined,
    sources: Sources,
    { stamp, rests }: Moment = { stamp: undefined, rests: true },
  ) {
    const { view } = this.photo;
    const size = { width: canvas.width, height: canvas.height };
    const context = canvas.getContext("2d") as Context;
    const prints = view.surfaces.map((surface) => printOf(surface.side)?.layers);
    const now = { camera, size, color: color.hex, prints: [...prints, stamp], glides: false };
    const { shown } = this;
    const same =
      stamp !== undefined &&
      shown?.color === now.color &&
      sameList(shown.prints, now.prints) &&
      shown.size.width === size.width &&
      shown.size.height === size.height;
    if (same) {
      const { scale, x, y } = shown.camera;
      if (scale === camera.scale && x === camera.x && y === camera.y) {
        if (!shown.glides) return;
      } else if (!rests) {
        this.glide(context, camera, color, shown);
        return;
      }
    }
    this.shown = now;
    context.resetTransform();
    context.clearRect(0, 0, size.width, size.height);
    const key = [camera.scale, camera.x, camera.y, size.width, size.height].join();
    context.drawImage(this.productFor(key, size, camera, color), 0, 0);
    this.last = { camera, size };
    if (this.folds?.key !== key) this.folds = { key, bySurface: new Map() };
    view.surfaces.forEach((surface, index) => {
      const print = printOf(surface.side);
      if (print && print.layers.length > 0) this.ink(context, camera, index, print, sources, stamp);
    });
  }

  /** Something else was drawn into the canvas. */
  forget() {
    this.shown = undefined;
  }

  // The last picture where the camera is now. It is a little soft, and the product beside it has no print,
  // until the camera rests.
  private glide(context: Context, camera: Camera, color: TemplateColor, shown: Shown) {
    const { still } = this;
    const { width, height } = shown.size;
    if (!shown.glides) {
      if (still.canvas.width !== width) still.canvas.width = width;
      if (still.canvas.height !== height) still.canvas.height = height;
      still.globalCompositeOperation = "copy";
      still.drawImage(context.canvas, 0, 0);
      this.last = { camera: shown.camera, size: shown.size };
    }
    const from = this.last!.camera;
    this.shown = { ...shown, camera, glides: true };
    context.resetTransform();
    context.clearRect(0, 0, width, height);
    context.imageSmoothingQuality = "low";
    context.setTransform(camera.scale, 0, 0, camera.scale, camera.x, camera.y);
    const { view } = this.photo;
    context.drawImage(this.backdropFor(color), 0, 0, view.width, view.height);
    const zoom = camera.scale / from.scale;
    context.setTransform(zoom, 0, 0, zoom, camera.x - from.x * zoom, camera.y - from.y * zoom);
    // Where the picture is clear, there is no product.
    context.drawImage(still.canvas, 0, 0);
    context.resetTransform();
  }

  private backdropFor(color: TemplateColor): Canvas {
    if (this.backdrop?.color === color.hex) return this.backdrop.canvas;
    const { view } = this.photo;
    const scale = Math.min(1, BACKDROP / Math.max(view.width, view.height));
    const size = { width: view.width * scale, height: view.height * scale };
    const canvas = this.tinted(size, { scale, x: 0, y: 0 }, color);
    this.backdrop = { color: color.hex, canvas };
    return canvas;
  }

  // Computes what the first print on a side needs, for the last camera. Without it that print would stop
  // the page for longer.
  prepare(side: string) {
    const { last } = this;
    if (!last || !this.folds) return;
    this.photo.view.surfaces.forEach((surface, index) => {
      if (surface.side === side) this.foldsFor(last.camera, last.size, index);
    });
  }

  // The product in its color, without a print.
  private productFor(at: string, size: Size, camera: Camera, color: TemplateColor) {
    const key = [at, this.photo.colored ? "" : color.hex].join();
    if (this.product?.key !== key) {
      this.product = { key, canvas: this.tinted(size, camera, color) };
    }
    return this.product.canvas;
  }

  private tinted(size: Size, camera: Camera, color: TemplateColor): Canvas {
    const { view, base, mask, colored } = this.photo;
    const context = newLayer(size, camera, false);
    context.drawImage(base, 0, 0, view.width, view.height);
    if (!colored) {
      const tint = newLayer(size, camera, false);
      tint.drawImage(mask, 0, 0, view.width, view.height);
      tint.globalCompositeOperation = "source-in";
      tint.fillStyle = color.hex;
      tint.fillRect(0, 0, view.width, view.height);
      combine(context, tint, "multiply");
    }
    return context.canvas;
  }

  private stillOf(index: number): StillLayers {
    let still = this.stills.get(index);
    if (!still) this.stills.set(index, (still = new StillLayers()));
    return still;
  }

  private ink(
    context: Context,
    camera: Camera,
    index: number,
    print: Print,
    sources: Sources,
    looks: unknown,
  ) {
    const surface = this.photo.view.surfaces[index];
    const reach = surface.displacementPx * camera.scale;
    const { part, fabric } = this.foldsFor(camera, context.canvas, index);
    if (part.width === 0 || part.height === 0) return;
    const margin = Math.ceil(reach);
    const ink = newLayer(
      { width: part.width + 2 * margin, height: part.height + 2 * margin },
      { scale: camera.scale, x: camera.x - part.x + margin, y: camera.y - part.y + margin },
    );
    const { a, b, c, d, e, f } = toPhoto(surface.corners, print.area);
    ink.transform(a, b, c, d, e, f);
    ink.beginPath();
    ink.rect(0, 0, print.area.width, print.area.height);
    ink.clip();
    this.stillOf(index).draw(ink, print.layers, sources, looks);
    const flat = ink.getImageData(0, 0, ink.canvas.width, ink.canvas.height);
    const printed = bend(flat, fabric, reach, margin);
    const layer = newContext(part.width, part.height, true);
    layer.putImageData(new ImageData(printed, part.width, part.height), 0, 0);
    context.drawImage(layer.canvas, part.x, part.y);
  }

  private foldsFor(camera: Camera, size: Size, index: number): Folds {
    const kept = this.folds!.bySurface.get(index);
    if (kept) return kept;
    const { view, shading, surfaces } = this.photo;
    const { corners, displacementPx } = view.surfaces[index];
    const reach = displacementPx * camera.scale;
    const part = partOf(corners, size, camera, reach);
    const own = { scale: camera.scale, x: camera.x - part.x, y: camera.y - part.y };
    const draw = (image: Picture) => {
      const layer = newLayer(part, own);
      layer.drawImage(image, 0, 0, view.width, view.height);
      return readAll(layer);
    };
    const { displacement, mask } = surfaces[index];
    const folds = { part, fabric: fabricOf(draw(displacement), draw(shading), draw(mask)) };
    this.folds!.bySurface.set(index, folds);
    return folds;
  }
}
