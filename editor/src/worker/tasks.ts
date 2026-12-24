import { newContext, pngOf, type Canvas } from "../core/canvas";
import { allLayers, type Place, type Size } from "../core/document";
import { printFile } from "../core/print";
import { readPsd, type Psd, type PsdGroup, type PsdLayer, type PsdNode } from "../core/psd";
import { RasterCache } from "../core/raster";
import { findSubject } from "../core/subject";
import { Fonts } from "../state/fonts";
import { asError } from "../state/signals";
import { t } from "../texts";

/** What a Photoshop file has, without its pixels. `index` asks for those of a layer. */
export type PsdPart = (Omit<PsdLayer, "pixels"> & { index: number }) | PsdFolder;
type PsdFolder = Omit<PsdGroup, "layers"> & { layers: PsdPart[] };
export type PsdFile = Omit<Psd, "layers"> & { layers: PsdPart[] };

export type PrintJob = {
  place: Place;
  area: Size;
  /** The files of the pictures, by their id. */
  originals: Record<string, Blob>;
  /** The small copies that the editor shows. */
  samples: Record<string, ImageBitmap>;
};

export type PhotoLimits = { side: number; bytes: number };

const CACHE_PIXELS = 150_000_000;

async function read(file: Blob): Promise<ImageBitmap> {
  try {
    return await createImageBitmap(file);
  } catch (error) {
    throw new Error(t("This picture could not be read."), { cause: error });
  }
}

async function toPng(canvas: Canvas): Promise<Blob> {
  const png = await pngOf(canvas);
  if (!png) throw new Error(t("This picture is too large."));
  return png;
}

function resized(picture: ImageBitmap, scale: number): Promise<Blob> {
  const context = newContext(picture.width * scale, picture.height * scale);
  context.drawImage(picture, 0, 0, context.canvas.width, context.canvas.height);
  return toPng(context.canvas);
}

// The layers of the last file. A worker only reads one.
let psdLayers: PsdLayer[] = [];

const withoutPixels = (nodes: PsdNode[]): PsdPart[] =>
  nodes.map((node) => {
    if (node.kind === "group") return { ...node, layers: withoutPixels(node.layers) };
    const { pixels: _, ...layer } = node;
    return { ...layer, index: psdLayers.push(node) - 1 };
  });

/** The work that would stop the page. Everything that goes in and out can be sent to a worker. */
export const tasks = {
  /** A copy whose longest side has at most this many pixels. */
  async smaller({ file, side }: { file: Blob; side: number }): Promise<Blob> {
    const picture = await read(file);
    try {
      const scale = side / Math.max(picture.width, picture.height);
      return scale >= 1 ? file : await resized(picture, scale);
    } finally {
      picture.close();
    }
  },

  async photoToPng({ file, side, bytes }: { file: Blob } & PhotoLimits): Promise<Blob> {
    const photo = await read(file);
    try {
      const scale = Math.min(1, side / Math.max(photo.width, photo.height));
      const png = await resized(photo, scale);
      if (png.size <= bytes) return png;
      return await resized(photo, scale * Math.sqrt(bytes / png.size) * 0.95);
    } finally {
      photo.close();
    }
  },

  async subject({ pixels, area }: { pixels: ImageData; area: Parameters<typeof findSubject>[1] }) {
    return findSubject(pixels, area);
  },

  async print({ place, area, originals, samples }: PrintJob): Promise<Blob> {
    const fonts = new Fonts();
    for (const layer of allLayers(place.layers)) {
      if (layer.type === "text" && !layer.hidden) await fonts.load(layer.text);
    }
    const pictures: Record<string, ImageBitmap> = {};
    for (const [id, file] of Object.entries(originals)) pictures[id] = await read(file);
    return printFile(place, area, {
      image: (id) => pictures[id],
      // The wand looks at the same small copy as in the editor.
      sample: (id) => samples[id],
      text: fonts.get,
      cache: new RasterCache(CACHE_PIXELS, true),
    });
  },

  async openPsd({ file }: { file: Blob }): Promise<PsdFile> {
    psdLayers = [];
    const { layers, ...psd } = readPsd(await file.arrayBuffer());
    return { ...psd, layers: withoutPixels(layers) };
  },

  /** Undefined when there is nothing to see. */
  async psdLayer({ index }: { index: number }): Promise<Blob | undefined> {
    const pixels = psdLayers[index].pixels();
    if (!pixels) return undefined;
    const context = newContext(pixels.width, pixels.height);
    context.putImageData(new ImageData(pixels.data, pixels.width, pixels.height), 0, 0);
    return toPng(context.canvas);
  },
};

type Tasks = typeof tasks;
export type TaskName = keyof Tasks;
export type Input<N extends TaskName> = Parameters<Tasks[N]>[0];
export type Output<N extends TaskName> = Awaited<ReturnType<Tasks[N]>>;

export type Request = { id: number; name: TaskName; input: unknown; language: string };
export type Answer = { id: number; output?: unknown; error?: string };

export async function answer({ id, name, input }: Request): Promise<Answer> {
  try {
    return { id, output: await (tasks[name] as (input: unknown) => Promise<unknown>)(input) };
  } catch (error) {
    return { id, error: asError(error).message };
  }
}
