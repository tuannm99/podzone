// Turns the files that people have into the PNG files that the server takes.
import { t } from "../texts";
import type { Picture } from "./home";
import { newContext } from "../core/canvas";
import { MAX_LAYERS, imageLayer, type GroupLayer, type Layer, type Size } from "../core/document";
import { tidy } from "../core/geometry";
import { isPsd, readPsd, type PsdLayer, type PsdNode } from "../core/psd";

export const PICTURE_TYPES = "image/png,image/jpeg,image/webp,.psd";
const MAX_PSD_BYTES = 300 * 1024 * 1024;
// A photo needs no more for the largest print, and it has to fit into the trial.
const PHOTO_SIDE = 4500;
const PHOTO_BYTES = 19 * 1024 * 1024;
// Groups in groups that a design takes, besides the one of the file.
const MAX_GROUPS = 3;
// Files that are uploaded at the same time.
const AT_ONCE = 3;

const pngOf = (canvas: HTMLCanvasElement): Promise<Blob> =>
  new Promise((resolve, reject) =>
    canvas.toBlob(
      (blob) => (blob ? resolve(blob) : reject(new Error(t("This picture is too large.")))),
      "image/png",
    ),
  );

const pngName = (name: string) => name.replace(/\.[a-z]+$/i, "") + ".png";

export const looksLikePsd = async (file: File) =>
  isPsd(new Uint8Array(await file.slice(0, 4).arrayBuffer()));

// A PNG stays as it is.
export async function asPng(file: File): Promise<File> {
  if (file.type === "image/png") return file;
  if (file.type !== "image/jpeg" && file.type !== "image/webp") {
    throw new Error(t("Choose a PNG, JPEG, WebP or PSD file."));
  }
  let photo: ImageBitmap;
  try {
    photo = await createImageBitmap(file);
  } catch (error) {
    throw new Error(t("This picture could not be read."), { cause: error });
  }
  const draw = (scale: number) => {
    const context = newContext(photo.width * scale, photo.height * scale);
    context.drawImage(photo, 0, 0, context.canvas.width, context.canvas.height);
    return pngOf(context.canvas);
  };
  try {
    const scale = Math.min(1, PHOTO_SIDE / Math.max(photo.width, photo.height));
    let png = await draw(scale);
    if (png.size > PHOTO_BYTES) png = await draw(scale * Math.sqrt(PHOTO_BYTES / png.size) * 0.95);
    return new File([png], pngName(file.name), { type: "image/png" });
  } finally {
    photo.close();
  }
}

export type Imported = { layer: Layer; pictures: Picture[]; notes: string[] };

// Uploads each layer of a Photoshop file as a picture. Together they fit into the area.
export async function importPsd(
  file: File,
  area: Size,
  room: number,
  upload: (file: File) => Promise<Picture>,
  progress: (text: string) => void,
): Promise<Imported> {
  if (file.size > MAX_PSD_BYTES) throw new Error(t("A Photoshop file may have at most 300 MB."));
  const psd = readPsd(await file.arrayBuffer());
  const notes = [...psd.notes];
  const wanted: PsdLayer[] = [];
  const collect = (nodes: PsdNode[]) => {
    for (const node of nodes) {
      if (node.kind === "group") collect(node.layers);
      else wanted.push(node);
    }
  };
  collect(psd.layers);
  if (wanted.length === 0) throw new Error(t("This Photoshop file has no layers with a picture."));
  // The layers, their groups and the group of the file.
  const groups = countGroups(psd.layers) + 1;
  if (wanted.length + groups > room) {
    throw new Error(
      t(
        "This Photoshop file has {count} layers, and a design has at most {most} with its groups. Merge some of them first.",
        { count: wanted.length, most: MAX_LAYERS },
      ),
    );
  }

  const pictures = new Map<PsdLayer, Picture>();
  let next = 0;
  let done = 0;
  const tell = () =>
    progress(t("Uploading layer {at} of {count}…", { at: done + 1, count: wanted.length }));
  const work = async () => {
    while (next < wanted.length) {
      const layer = wanted[next++];
      const pixels = layer.pixels();
      if (pixels) {
        const context = newContext(pixels.width, pixels.height);
        context.putImageData(new ImageData(pixels.data, pixels.width, pixels.height), 0, 0);
        const png = await pngOf(context.canvas);
        const name = `${pngName(file.name).slice(0, -4)} - ${layer.name}`.slice(0, 150) + ".png";
        pictures.set(layer, await upload(new File([png], name, { type: "image/png" })));
      }
      done++;
      if (done < wanted.length) tell();
    }
  };
  tell();
  try {
    await Promise.all(Array.from({ length: AT_ONCE }, work));
  } catch (error) {
    // The others stop after the file that they are at.
    next = wanted.length;
    throw error;
  }
  if (pictures.size === 0) throw new Error(t("This Photoshop file has no layers with a picture."));

  const scale = Math.min(area.width / psd.width, area.height / psd.height);
  const [left, top] = [
    (area.width - psd.width * scale) / 2,
    (area.height - psd.height * scale) / 2,
  ];
  const settingsOf = ({ name, hidden, opacity, blend }: PsdNode) => ({
    name,
    hidden,
    opacity,
    blend,
  });
  const layersOf = (nodes: PsdNode[], depth: number): Layer[] =>
    nodes.flatMap((node): Layer[] => {
      if (node.kind === "group") {
        const layers = layersOf(node.layers, depth + 1);
        if (layers.length === 0) return [];
        if (depth < MAX_GROUPS) return [{ ...newGroup(layers), ...settingsOf(node) }];
        notes.push(t("Groups that were too deep in others are gone, and their layers are there."));
        return node.hidden ? layers.map((layer) => ({ ...layer, hidden: true })) : layers;
      }
      const picture = pictures.get(node);
      if (!picture) return [];
      const box = {
        x: left + (node.left + node.width / 2) * scale,
        y: top + (node.top + node.height / 2) * scale,
        width: node.width * scale,
        height: node.height * scale,
        rotation: 0,
      };
      const layer = { ...imageLayer(picture.id, node.name, box), ...settingsOf(node) };
      return [tidy(node.clip ? { ...layer, clip: true } : layer, area)];
    });
  const layers = layersOf(psd.layers, 0);
  const name = pngName(file.name).slice(0, -4).slice(0, 100) || t("Photoshop file");
  const layer = layers.length === 1 ? layers[0] : { ...newGroup(layers), name };
  return { layer, pictures: [...pictures.values()], notes: [...new Set(notes)] };
}

const countGroups = (nodes: PsdNode[]): number =>
  nodes.reduce((sum, node) => sum + (node.kind === "group" ? 1 + countGroups(node.layers) : 0), 0);

const newGroup = (layers: Layer[]): GroupLayer => ({
  id: crypto.randomUUID(),
  type: "group",
  name: t("Group"),
  hidden: false,
  locked: false,
  opacity: 1,
  blend: "normal",
  layers,
});
