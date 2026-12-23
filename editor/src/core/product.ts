// Puts prints on a photo of the product, like Mockup in internal/mockup/render/render.go.
import type { TemplateColor, TemplateView } from '../../mockup.types';
import { bend, readShifts, type Pixels, type Shifts } from './bend';
import type { Layer, Size } from './document';
import { drawLayers, type Sources } from './draw';
import { toPhoto } from './geometry';

type Picture = CanvasImageSource;
type Context = CanvasRenderingContext2D;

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
  const own = view.colorUrls[color];
  const [base, mask, shading, ...layers] = await Promise.all(
    [
      own || view.baseUrl,
      view.maskUrl,
      view.shadingUrl,
      ...view.surfaces.flatMap((surface) => [surface.maskUrl, surface.displacementUrl]),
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

function newLayer(size: Size, camera: Camera, margin = 0): Context {
  const canvas = document.createElement('canvas');
  canvas.width = size.width + 2 * margin;
  canvas.height = size.height + 2 * margin;
  // Most layers are read back or put on one that is.
  const context = canvas.getContext('2d', { willReadFrequently: true })!;
  context.setTransform(camera.scale, 0, 0, camera.scale, camera.x + margin, camera.y + margin);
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

// Draws one photo again and again. What depends only on the camera is kept.
export class ProductPainter {
  private folds: { key: string; shading: Pixels; shifts: Map<number, Shifts> } | undefined;

  constructor(private readonly photo: Photo) {}

  paint(
    canvas: HTMLCanvasElement,
    camera: Camera,
    color: TemplateColor,
    printOf: (side: string) => Print | undefined,
    sources: Sources,
  ) {
    const { view, base, mask, colored } = this.photo;
    const size = { width: canvas.width, height: canvas.height };
    const context = canvas.getContext('2d')!;
    context.resetTransform();
    context.clearRect(0, 0, size.width, size.height);
    context.setTransform(camera.scale, 0, 0, camera.scale, camera.x, camera.y);
    context.drawImage(base, 0, 0, view.imageWidth, view.imageHeight);
    if (!colored) {
      const tint = newLayer(size, camera);
      tint.drawImage(mask, 0, 0, view.imageWidth, view.imageHeight);
      tint.globalCompositeOperation = 'source-in';
      tint.fillStyle = color.hex;
      tint.fillRect(0, 0, view.imageWidth, view.imageHeight);
      combine(context, tint, 'multiply');
    }
    view.surfaces.forEach((surface, index) => {
      const print = printOf(surface.side);
      if (print && print.layers.length > 0) this.ink(context, camera, index, print, sources);
    });
  }

  private ink(context: Context, camera: Camera, index: number, print: Print, sources: Sources) {
    const { view, surfaces } = this.photo;
    const surface = view.surfaces[index];
    const size = { width: context.canvas.width, height: context.canvas.height };
    const reach = surface.displacementPx * camera.scale;
    const margin = Math.ceil(reach);
    const ink = newLayer(size, camera, margin);
    const { a, b, c, d, e, f } = toPhoto(surface.printCorners, print.area);
    ink.transform(a, b, c, d, e, f);
    ink.beginPath();
    ink.rect(0, 0, print.area.width, print.area.height);
    ink.clip();
    drawLayers(ink, print.layers, sources);
    const flat = ink.getImageData(0, 0, ink.canvas.width, ink.canvas.height);
    const { shading, shifts } = this.foldsFor(camera, size, index, reach);
    const printed = bend(flat, shifts, shading, margin);
    const layer = newLayer(size, camera);
    layer.putImageData(new ImageData(printed, size.width, size.height), 0, 0);
    layer.globalCompositeOperation = 'destination-in';
    layer.drawImage(surfaces[index].mask, 0, 0, view.imageWidth, view.imageHeight);
    combine(context, layer, 'source-over');
  }

  private foldsFor(camera: Camera, size: Size, index: number, reach: number) {
    const { view, shading, surfaces } = this.photo;
    const pixels = (image: Picture) => {
      const layer = newLayer(size, camera);
      layer.drawImage(image, 0, 0, view.imageWidth, view.imageHeight);
      return layer.getImageData(0, 0, size.width, size.height);
    };
    const key = [camera.scale, camera.x, camera.y, size.width, size.height].join();
    if (this.folds?.key !== key) this.folds = { key, shading: pixels(shading), shifts: new Map() };
    let shifts = this.folds.shifts.get(index);
    if (!shifts) {
      shifts = readShifts(pixels(surfaces[index].displacement), reach);
      this.folds.shifts.set(index, shifts);
    }
    return { shading: this.folds.shading, shifts };
  }
}
