import {
  Component,
  DestroyRef,
  ElementRef,
  effect,
  inject,
  input,
  resource,
  signal,
  viewChild,
} from '@angular/core';

import type { TemplateView } from '../mockup.types';
import { placeOf } from './core/document';
import { ProductPainter, loadPhoto } from './core/product';
import { EditorService, areaOf } from './editor.service';
import { loadImage } from './pictures';

const DRAW_AFTER_MS = 150;

// A small copy, since a page has many of these photos.
async function loadSmall(url: string, size: number): Promise<HTMLCanvasElement> {
  const image = await loadImage(url);
  const canvas = document.createElement('canvas');
  canvas.width = size;
  canvas.height = Math.round((size * image.naturalHeight) / image.naturalWidth);
  const context = canvas.getContext('2d')!;
  context.imageSmoothingQuality = 'high';
  context.drawImage(image, 0, 0, canvas.width, canvas.height);
  return canvas;
}

// Across the picture, so that it cannot be cut off.
function drawMark(canvas: HTMLCanvasElement, text: string) {
  const context = canvas.getContext('2d')!;
  context.resetTransform();
  context.translate(canvas.width / 2, canvas.height / 2);
  context.rotate(-Math.PI / 6);
  context.font = `700 ${canvas.width / 6}px sans-serif`;
  context.textAlign = 'center';
  context.textBaseline = 'middle';
  context.lineWidth = canvas.width / 300;
  context.fillStyle = 'rgb(255 255 255 / 0.22)';
  context.strokeStyle = 'rgb(0 0 0 / 0.16)';
  context.fillText(text, 0, 0);
  context.strokeText(text, 0, 0);
  context.resetTransform();
}

// One photo after the other, so that the large one of the editor is not slowed down.
let queue: Promise<unknown> = Promise.resolve();
function inTurn<T>(work: () => Promise<T>): Promise<T> {
  const result = queue.then(work);
  queue = result.catch(() => undefined);
  return result;
}

// Another photo of the product with the present design, made in the browser.
@Component({
  selector: 'app-view-thumb',
  template: `<canvas #canvas aria-hidden="true"></canvas>`,
  styles: `
    canvas {
      display: block;
      width: 100%;
      aspect-ratio: 1;
      border-radius: 6px;
      background-color: var(--mat-sys-surface-container-high);
    }
  `,
})
export class ViewThumb {
  readonly view = input.required<TemplateView>();
  // The width in pixels.
  readonly size = input(240);
  readonly mark = input('');
  private readonly editor = inject(EditorService);
  private readonly canvas = viewChild.required<ElementRef<HTMLCanvasElement>>('canvas');
  // Photos that are never scrolled into view are not loaded.
  private readonly seen = signal(false);

  private readonly photo = resource({
    params: () =>
      this.seen()
        ? { view: this.view(), color: this.editor.colorName(), size: this.size() }
        : undefined,
    loader: ({ params: { view, color, size }, abortSignal }) =>
      inTurn(async () => {
        abortSignal.throwIfAborted();
        return new ProductPainter(
          await loadPhoto(await this.editor.photoOf(view), color, (url) => loadSmall(url, size)),
        );
      }),
  });

  // What is shown, or null when there is nothing yet.
  picture(): Promise<Blob | null> {
    if (!this.photo.hasValue()) return Promise.resolve(null);
    const canvas = this.canvas().nativeElement;
    return new Promise((resolve) => canvas.toBlob(resolve, 'image/jpeg', 0.9));
  }

  constructor() {
    if (typeof IntersectionObserver !== 'undefined') {
      const element = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
      const observer = new IntersectionObserver((entries) => {
        if (!entries.some((entry) => entry.isIntersecting)) return;
        this.seen.set(true);
        observer.disconnect();
      });
      observer.observe(element);
      inject(DestroyRef).onDestroy(() => observer.disconnect());
    }
    effect((onCleanup) => {
      if (!this.photo.hasValue()) return;
      const painter = this.photo.value();
      const { imageWidth, imageHeight } = this.view();
      const [size, mark] = [this.size(), this.mark()];
      const { document } = this.editor.committed();
      const sides = this.editor.template()?.sides ?? [];
      const color = this.editor.color();
      const canvas = this.canvas().nativeElement;
      // Reads what has loaded, so that it is drawn again when more arrives.
      this.editor.sources.image('');
      this.editor.fonts.loaded();
      if (!color) return;
      const timer = setTimeout(() => {
        canvas.width = size;
        canvas.height = Math.round((size * imageHeight) / imageWidth);
        const camera = { scale: size / imageWidth, x: 0, y: 0 };
        const printOf = (name: string) => {
          const side = sides.find((item) => item.name === name);
          return side && { area: areaOf(side), layers: placeOf(document, name).layers };
        };
        painter.paint(canvas, camera, color, printOf, this.editor.sources);
        if (mark) drawMark(canvas, mark);
      }, DRAW_AFTER_MS);
      onCleanup(() => clearTimeout(timer));
    });
  }
}
