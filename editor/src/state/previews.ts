import { signal } from "@preact/signals-react";
import { t } from "../texts";

export function loadImage(url: string): Promise<HTMLImageElement> {
  return new Promise((resolve, reject) => {
    const image = new Image();
    // The pixels are read again, which browsers only allow with this.
    image.crossOrigin = "anonymous";
    // Unpacked beside the page, or the first drawing would stop it.
    image.onload = () =>
      void image.decode().then(
        () => resolve(image),
        () => resolve(image),
      );
    image.onerror = () => reject(new Error(t("A picture could not be loaded. Reload the page.")));
    image.src = url;
  });
}

// The previews of the pictures in the document. Drawing asks for them again when one arrives.
export class Previews {
  private readonly loaded = signal<Record<string, HTMLImageElement>>({});
  private readonly started = new Map<string, Promise<HTMLImageElement>>();
  readonly failure = signal("");

  // `renew` asks for another address when this one has expired.
  load(pictureId: string, url: string, renew: (pictureId: string) => Promise<string>) {
    if (this.started.has(pictureId) || !url) return;
    const image = loadImage(url).catch(async () => loadImage(await renew(pictureId)));
    this.started.set(pictureId, image);
    image.then(
      (image) => {
        this.loaded.value = { ...this.loaded.peek(), [pictureId]: image };
      },
      (error: Error) => {
        this.failure.value = error.message;
      },
    );
  }

  // Waits for a preview, and fails when it did not arrive.
  async ready(pictureId: string): Promise<void> {
    await this.started.get(pictureId);
  }

  /** Another object whenever one has arrived. */
  get all(): object {
    return this.loaded.value;
  }

  readonly get = (pictureId: string): HTMLImageElement | undefined => this.loaded.value[pictureId];
}
