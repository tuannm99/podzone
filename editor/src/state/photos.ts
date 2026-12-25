import { signal, type Signal } from "@preact/signals-react";
import { ProductPainter, loadPhoto, type Photo } from "../core/product";
import type { TemplateView } from "../core/template";
import { loadImage } from "./previews";
import { asError } from "./signals";

/** The width of a thumbnail in the row of photos, in pixels. */
export const THUMB = 240;
// The stage shows the same small photo while the large one is on its way, so the product has more pixels.
const PRODUCT = 720;
// The large photos that stay: the shown one, the one before, and one that somebody points at.
const KEEP = 3;

/** The same for all colors that only tint the photo. */
export const photoKey = (blankId: string, view: TemplateView, color: string) =>
  [blankId, view.name, view.bases?.[color] ? color : ""].join("/");

async function loadSmall(url: string, size: number): Promise<HTMLCanvasElement> {
  const image = await loadImage(url);
  const canvas = document.createElement("canvas");
  canvas.width = size;
  canvas.height = Math.round((size * image.naturalHeight) / image.naturalWidth);
  const context = canvas.getContext("2d")!;
  context.imageSmoothingQuality = "high";
  context.drawImage(image, 0, 0, canvas.width, canvas.height);
  return canvas;
}

// One photo after the other, so that the large one of the editor is not slowed down.
let queue: Promise<unknown> = Promise.resolve();
function inTurn<T>(work: () => Promise<T>): Promise<T> {
  const result = queue.then(work);
  queue = result.catch(() => undefined);
  return result;
}

type Fresh = (view: TemplateView) => Promise<TemplateView>;

/** Small copies of the photos of one product, since a page has many of them. */
export class SmallPhotos {
  private readonly fresh: Fresh;
  private blankId = "";
  private readonly started = new Map<string, Promise<Photo>>();
  private readonly loaded = signal<Record<string, Photo>>({});

  /** `fresh` gives a photo links that still work. */
  constructor(fresh: Fresh) {
    this.fresh = fresh;
  }

  get(blankId: string, view: TemplateView, color: string): Photo | undefined {
    return this.loaded.value[photoKey(blankId, view, color)];
  }

  load(blankId: string, view: TemplateView, color: string, size: number): Promise<Photo> {
    const make = () =>
      inTurn(async () => {
        const now = await this.fresh(view);
        const product = [now.base, now.bases?.[color], now.mask];
        const widthOf = (url: string) => (product.includes(url) ? Math.max(size, PRODUCT) : size);
        return loadPhoto(now, color, (url) => loadSmall(url, widthOf(url)));
      });
    if (size !== THUMB) return make();
    if (this.blankId !== blankId) {
      this.blankId = blankId;
      this.started.clear();
      this.loaded.value = {};
    }
    const key = photoKey(blankId, view, color);
    const known = this.started.get(key);
    if (known) return known;
    const photo = make();
    this.started.set(key, photo);
    photo.then(
      (photo) => {
        if (this.started.has(key)) this.loaded.value = { ...this.loaded.peek(), [key]: photo };
      },
      // The next one who asks tries again.
      () => this.started.delete(key),
    );
    return photo;
  }
}

export type LargePhoto = {
  key: string;
  painter: Signal<ProductPainter | undefined>;
  error: Signal<Error | undefined>;
};

type Kept = LargePhoto & { stop: AbortController };

/** The last few photos in full size. Coming back to one of them takes no time. */
export class LargePhotos {
  private readonly load: (view: TemplateView, color: string, stop: AbortSignal) => Promise<Photo>;
  private readonly onDrop: (photo: Photo) => void;
  // The one that was shown last comes last.
  private kept: Kept[] = [];
  private shown = "";

  constructor(load: LargePhotos["load"], onDrop: (photo: Photo) => void) {
    this.load = load;
    this.onDrop = onDrop;
  }

  /** The photo that is shown from now on. */
  show(blankId: string, view: TemplateView, color: string): LargePhoto {
    this.shown = photoKey(blankId, view, color);
    return this.want(blankId, view, color);
  }

  /** Loads a photo that is likely to be shown next. */
  want(blankId: string, view: TemplateView, color: string): LargePhoto {
    const key = photoKey(blankId, view, color);
    const known = this.kept.find((item) => item.key === key && !item.error.peek());
    const photo = known ?? this.start(key, view, color);
    this.kept = [...this.kept.filter((item) => item.key !== key), photo];
    while (this.kept.length > KEEP) {
      this.drop(this.kept.find((item) => item.key !== this.shown)!);
    }
    return photo;
  }

  clear() {
    [...this.kept].forEach((item) => this.drop(item));
  }

  private drop(item: Kept) {
    this.kept = this.kept.filter((other) => other !== item);
    item.stop.abort();
    const painter = item.painter.peek();
    if (painter) this.onDrop(painter.photo);
  }

  private start(key: string, view: TemplateView, color: string): Kept {
    const stop = new AbortController();
    const painter = signal<ProductPainter | undefined>(undefined);
    const error = signal<Error | undefined>(undefined);
    this.load(view, color, stop.signal).then(
      (photo) => {
        if (stop.signal.aborted) this.onDrop(photo);
        else painter.value = new ProductPainter(photo);
      },
      (reason: unknown) => {
        if (!stop.signal.aborted) error.value = asError(reason);
      },
    );
    return { key, painter, error, stop };
  }
}

/**
 * For a graphics card. It would unpack an `<img>` once more, and stop the page for each. This is unpacked
 * beside the page.
 */
export async function loadBitmap(url: string, stop: AbortSignal): Promise<CanvasImageSource> {
  try {
    const response = await fetch(url, { signal: stop });
    if (!response.ok) throw new Error(response.statusText);
    return await createImageBitmap(await response.blob());
  } catch (error) {
    if (stop.aborted) throw error;
    return loadImage(url);
  }
}
