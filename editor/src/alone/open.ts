import { getBlank, listBlanks } from "../api";
import { imageLayer, isImage, placeOf, visibleArt } from "../core/document";
import { loadPhoto, ProductPainter } from "../core/product";
import { RasterCache } from "../core/raster";
import type { TemplateSide } from "../core/template";
import { areaOf } from "../state/editor";
import type { Blank } from "../state/home";
import { smaller } from "../state/importPicture";
import { loadImage } from "../state/previews";
import { pngSize } from "../state/pngSize";
import { help } from "../worker/client";
import { openFiles, type Files } from "./files";
import { Shop, type Image, type MadeRevision } from "./shop";

const PHOTO_SIZE = 1000;

/** Puts the store of `shop.ts` in the place of the server, for this page. */
export async function openShop() {
  const files = await openFiles();
  const server = window.fetch.bind(window);
  const shop = new Shop({
    files,
    blanks: listBlanks,
    blank: getBlank,
    small: async (file) => smaller(file, (await pngSize(file))!),
    draw: (image, revision, blank) => draw(files, image, revision, blank),
    link: (file) => URL.createObjectURL(file),
    alone: (work) => navigator.locks.request("podzone-alone", work) as ReturnType<typeof work>,
  });
  window.fetch = async (input, init) => {
    const url = new URL(input instanceof Request ? input.url : input, window.location.href);
    const here = url.origin === window.location.origin;
    const answer = here ? await shop.answer(init?.method ?? "GET", url, init?.body) : undefined;
    return answer ?? server(input, init);
  };
  // The links of the storage save a file under its name. Those of a browser open it in place of the editor.
  document.addEventListener("click", ({ target }) => {
    const link = target instanceof Element && target.closest<HTMLAnchorElement>("a[href^='blob:']");
    if (link) link.download ||= "podzone";
  });
}

async function draw(files: Files, image: Image, revision: MadeRevision, blank: Blank) {
  const print = (side: TemplateSide) => printOf(files, revision, side);
  if (image.kind === "print") {
    return print(blank.sides.find((side) => side.name === image.side)!);
  }
  const view = blank.views.find(({ name }) => name === image.view)!;
  const color = blank.colors.find(({ name }) => name === image.color)!;
  const prints: Record<string, ImageBitmap> = {};
  for (const side of blank.sides) {
    const shown = view.surfaces.some((surface) => surface.side === side.name);
    if (!shown || visibleArt(placeOf(revision.document, side.name).layers).length === 0) continue;
    prints[side.name] = await createImageBitmap(await print(side));
  }
  const canvas = document.createElement("canvas");
  canvas.width = PHOTO_SIZE;
  canvas.height = Math.round((PHOTO_SIZE * view.height) / view.width);
  const camera = { scale: PHOTO_SIZE / view.width, x: 0, y: 0 };
  new ProductPainter(await loadPhoto(view, color.name, loadImage)).paint(
    canvas,
    camera,
    color,
    (name) => {
      const side = blank.sides.find((one) => one.name === name);
      if (!side || !prints[name]) return undefined;
      const area = areaOf(side);
      const box = { x: area.width / 2, y: area.height / 2, ...area, rotation: 0 };
      return { area, layers: [imageLayer(name, name, box)] };
    },
    {
      image: (name) => prints[name],
      sample: (name) => prints[name],
      text: () => undefined,
      cache: new RasterCache(20_000_000, false),
    },
  );
  return new Promise<Blob>((resolve, reject) =>
    canvas.toBlob(
      (made) => (made ? resolve(made) : reject(new Error("The photo could not be drawn."))),
      "image/jpeg",
      0.9,
    ),
  );
}

/** The file that the editor drew, or one of a side with a single plain picture. */
async function printOf(files: Files, { document, drawn }: MadeRevision, side: TemplateSide) {
  const place = placeOf(document, side.name);
  const file = async (id: string) => {
    const found = await files.get<Blob>(id);
    if (!found) throw new Error("A picture of this design is gone.");
    return found;
  };
  if (drawn[side.name]) return file(drawn[side.name]);
  const originals: Record<string, Blob> = {};
  const samples: Record<string, ImageBitmap> = {};
  for (const { pictureId: id } of visibleArt(place.layers).filter(isImage)) {
    originals[id] = await file(id);
    samples[id] = await createImageBitmap(await file(`${id}-small`));
  }
  return help("print", { place, area: areaOf(side), originals, samples }, Object.values(samples));
}
