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

const SIZE = 240;
const DRAW_AFTER_MS = 150;

// A small copy, since a page has many of these photos.
async function loadSmall(url: string): Promise<HTMLCanvasElement> {
  const image = await loadImage(url);
  const canvas = document.createElement('canvas');
  canvas.width = SIZE;
  canvas.height = Math.round((SIZE * image.naturalHeight) / image.naturalWidth);
  const context = canvas.getContext('2d')!;
  context.imageSmoothingQuality = 'high';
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
  private readonly editor = inject(EditorService);
  private readonly canvas = viewChild.required<ElementRef<HTMLCanvasElement>>('canvas');
  // Photos that are never scrolled into view are not loaded.
  private readonly seen = signal(false);

  private readonly photo = resource({
    params: () => (this.seen() ? { view: this.view(), color: this.editor.colorName() } : undefined),
    loader: ({ params: { view, color }, abortSignal }) =>
      inTurn(async () => {
        abortSignal.throwIfAborted();
        return new ProductPainter(
          await loadPhoto(await this.editor.photoOf(view), color, loadSmall),
        );
      }),
  });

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
      const { document } = this.editor.committed();
      const sides = this.editor.template()?.sides ?? [];
      const color = this.editor.color();
      const canvas = this.canvas().nativeElement;
      // Reads the pictures, so that a loaded one is drawn.
      this.editor.pictures.get('');
      if (!color) return;
      const timer = setTimeout(() => {
        canvas.width = SIZE;
        canvas.height = Math.round((SIZE * imageHeight) / imageWidth);
        const camera = { scale: SIZE / imageWidth, x: 0, y: 0 };
        const printOf = (name: string) => {
          const side = sides.find((item) => item.name === name);
          return side && { area: areaOf(side), layers: placeOf(document, name).layers };
        };
        painter.paint(canvas, camera, color, printOf, this.editor.pictures.get);
      }, DRAW_AFTER_MS);
      onCleanup(() => clearTimeout(timer));
    });
  }
}
