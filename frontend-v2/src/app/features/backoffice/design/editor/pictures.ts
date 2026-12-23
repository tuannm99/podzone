import { Injectable, signal } from '@angular/core';

export function loadImage(url: string): Promise<HTMLImageElement> {
  return new Promise((resolve, reject) => {
    const image = new Image();
    // The pixels are read again, which browsers only allow with this.
    image.crossOrigin = 'anonymous';
    image.onload = () => resolve(image);
    image.onerror = () => reject(new Error('A picture could not be loaded. Reload the page.'));
    image.src = url;
  });
}

// The previews of the designs in the document. Drawing asks for them again when one arrives.
@Injectable()
export class Pictures {
  private readonly loaded = signal<Record<string, HTMLImageElement>>({});
  private readonly started = new Set<string>();
  readonly failure = signal('');

  // `renew` asks for another address when this one has expired.
  load(designId: string, url: string, renew: () => Promise<string>) {
    if (this.started.has(designId) || !url) return;
    this.started.add(designId);
    const image = loadImage(url).catch(async () => loadImage(await renew()));
    image.then(
      (image) => this.loaded.update((all) => ({ ...all, [designId]: image })),
      (error: Error) => this.failure.set(error.message),
    );
  }

  readonly get = (designId: string): HTMLImageElement | undefined => this.loaded()[designId];
}
