import {
  Component,
  ElementRef,
  computed,
  effect,
  input,
  output,
  resource,
  signal,
  viewChild,
} from '@angular/core';

import { ErrorAlert } from '../../../shared/ui/error-alert/error-alert.component';
import { bend, readShifts } from './bend';
import type { Art, Placement, Point, TemplateColor, TemplateSide } from './mockup.types';
import {
  apply,
  applyInverse,
  corners,
  heightMm,
  moveTo,
  resizeTo,
  toPhoto,
  turnTo,
  viewOf,
  type View,
} from './placement';

// The preview does not need all pixels of the photo.
const MAX_CANVAS = 1000;

function loadImage(url: string): Promise<HTMLImageElement> {
  return new Promise((resolve, reject) => {
    const image = new Image();
    // The pixels are read again, which browsers only allow with this.
    image.crossOrigin = 'anonymous';
    image.onload = () => resolve(image);
    image.onerror = () => reject(new Error('A picture could not be loaded. Reload the page.'));
    image.src = url;
  });
}

type Size = { width: number; height: number };

// An empty layer that draws in pixels of the photo.
function newLayer(size: Size, scale: number, view: View): CanvasRenderingContext2D {
  const canvas = document.createElement('canvas');
  canvas.width = size.width;
  canvas.height = size.height;
  // Most layers are read back or put on one that is.
  const context = canvas.getContext('2d', { willReadFrequently: true })!;
  context.setTransform(scale, 0, 0, scale, -view.x * scale, -view.y * scale);
  return context;
}

// Puts one layer on another, pixel by pixel.
function combine(
  context: CanvasRenderingContext2D,
  layer: CanvasRenderingContext2D,
  mode: GlobalCompositeOperation,
) {
  context.save();
  context.setTransform(1, 0, 0, 1, 0, 0);
  context.globalCompositeOperation = mode;
  context.drawImage(layer.canvas, 0, 0);
  context.restore();
}

// `offset` is from the pointer to the point that it moves: the center or the corner.
type Drag = { kind: 'move' | 'resize' | 'turn'; pointerId: number; offset: Point };

// Shows the design on the photo and lets the pointer place it. The number inputs of
// the panel do the same for the keyboard.
@Component({
  selector: 'app-design-stage',
  imports: [ErrorAlert],
  templateUrl: './design-stage.component.html',
  styleUrl: './design-stage.component.scss',
})
export class DesignStage {
  readonly side = input.required<TemplateSide>();
  readonly color = input.required<TemplateColor>();
  readonly design = input<Art>();
  readonly placement = input<Placement>();
  readonly disabled = input(false);
  readonly placementChange = output<Placement>();

  private readonly canvas = viewChild.required<ElementRef<HTMLCanvasElement>>('canvas');
  private readonly drag = signal<Drag | null>(null);

  protected readonly photo = resource({
    params: () => {
      const { baseUrl, productMaskUrl, maskUrl, shadingUrl, displacementUrl, name } = this.side();
      const base = this.color().baseUrls[name] || baseUrl;
      return { urls: [base, productMaskUrl, maskUrl, shadingUrl, displacementUrl] };
    },
    loader: async ({ params }) => {
      const [base, product, mask, shading, displacement] = await Promise.all(
        params.urls.map(loadImage),
      );
      return { base, product, mask, shading, displacement };
    },
  });
  private readonly artUrl = computed(() => this.design()?.previewUrl);
  protected readonly art = resource({
    params: () => this.artUrl() || undefined,
    loader: ({ params }) => loadImage(params),
  });
  protected readonly failure = computed(() => (this.photo.error() ?? this.art.error())?.message);

  protected readonly view = computed(() => viewOf(this.side()));
  private readonly scale = computed(() => {
    const { width, height } = this.view();
    return Math.min(1, MAX_CANVAS / Math.max(width, height));
  });
  private readonly size = computed(() => ({
    width: Math.round(this.view().width * this.scale()),
    height: Math.round(this.view().height * this.scale()),
  }));
  private readonly fabric = computed(() => {
    if (!this.photo.hasValue()) return null;
    const { displacement, shading } = this.photo.value();
    const { width, height } = this.size();
    const pixels = (image: HTMLImageElement) => {
      const layer = newLayer(this.size(), this.scale(), this.view());
      layer.drawImage(image, 0, 0);
      return layer.getImageData(0, 0, width, height);
    };
    const reach = this.side().displacementPx * this.scale();
    return { shifts: readShifts(pixels(displacement), reach), shading: pixels(shading) };
  });

  // What can be grabbed, in pixels of the photo.
  protected readonly frame = computed(() => {
    const side = this.side();
    const matrix = toPhoto(side);
    const path = (points: Point[]) => points.map(({ x, y }) => `${x},${y}`).join(' ');
    const placement = this.placement();
    const design = this.design();
    const area = path(side.printCorners);
    if (!placement || !design) return { area, handle: 0, box: null };
    const box = corners(placement, design).map((point) => apply(matrix, point));
    const middle = { x: (box[0].x + box[1].x) / 2, y: (box[0].y + box[1].y) / 2 };
    // Always upwards from the design, also when it is very small.
    const angle = Math.atan2(box[1].y - box[0].y, box[1].x - box[0].x) - Math.PI / 2;
    const handle = this.view().width / 45;
    const turn = {
      x: middle.x + Math.cos(angle) * handle * 3,
      y: middle.y + Math.sin(angle) * handle * 3,
    };
    // Next to the corner, so that a small design can still be grabbed.
    const middleOf = apply(matrix, { x: placement.centerXMm, y: placement.centerYMm });
    const outwards = Math.atan2(box[2].y - middleOf.y, box[2].x - middleOf.x);
    const corner = {
      x: box[2].x + Math.cos(outwards) * handle,
      y: box[2].y + Math.sin(outwards) * handle,
    };
    return { area, handle, box: { path: path(box), corner, middle, turn } };
  });

  constructor() {
    // The canvas is outside of Angular, so it is redrawn after every change.
    effect(() => this.draw());
  }

  private draw() {
    const side = this.side();
    const canvas = this.canvas().nativeElement;
    const context = canvas.getContext('2d');
    const fabric = this.fabric();
    if (!context || !fabric || !this.photo.hasValue()) return;
    const { base, product, mask } = this.photo.value();
    const view = this.view();
    const scale = this.scale();
    const size = this.size();
    canvas.width = size.width;
    canvas.height = size.height;
    context.setTransform(scale, 0, 0, scale, -view.x * scale, -view.y * scale);
    context.drawImage(base, 0, 0);

    const color = this.color();
    if (!color.baseUrls[side.name]) {
      const tint = newLayer(size, scale, view);
      tint.drawImage(product, 0, 0);
      tint.globalCompositeOperation = 'source-in';
      tint.fillStyle = color.hex;
      tint.fillRect(0, 0, side.imageWidth, side.imageHeight);
      combine(context, tint, 'multiply');
    }

    const placement = this.placement();
    const design = this.design();
    if (!placement || !design || !this.art.hasValue()) return;
    const { a, b, c, d, e, f } = toPhoto(side);
    const ink = newLayer(size, scale, view);
    ink.save();
    ink.transform(a, b, c, d, e, f);
    ink.beginPath();
    ink.rect(0, 0, side.printWidthMm, side.printHeightMm);
    ink.clip();
    ink.translate(placement.centerXMm, placement.centerYMm);
    ink.rotate((placement.rotationDegrees * Math.PI) / 180);
    const { widthMm } = placement;
    const height = heightMm(placement, design);
    ink.drawImage(this.art.value(), -widthMm / 2, -height / 2, widthMm, height);
    ink.restore();
    const flat = ink.getImageData(0, 0, size.width, size.height);
    const printed = bend(flat, fabric.shifts, fabric.shading);
    ink.putImageData(new ImageData(printed, size.width, size.height), 0, 0);
    const area = newLayer(size, scale, view);
    area.drawImage(mask, 0, 0);
    combine(ink, area, 'destination-in');
    combine(context, ink, 'source-over');
  }

  protected start(event: PointerEvent, kind: Drag['kind']) {
    const placement = this.placement();
    if (!placement || this.disabled() || event.button !== 0) return;
    event.preventDefault();
    const overlay = (event.currentTarget as SVGElement).ownerSVGElement!;
    overlay.setPointerCapture(event.pointerId);
    const at = this.toArea(overlay, event);
    const design = this.design()!;
    const target =
      kind === 'resize'
        ? corners(placement, design)[2]
        : { x: placement.centerXMm, y: placement.centerYMm };
    const offset = { x: target.x - at.x, y: target.y - at.y };
    this.drag.set({ kind, pointerId: event.pointerId, offset });
  }

  protected follow(event: PointerEvent) {
    const drag = this.drag();
    const placement = this.placement();
    const design = this.design();
    if (!drag || drag.pointerId !== event.pointerId || !placement || !design) return;
    const at = this.toArea(event.currentTarget as SVGSVGElement, event);
    const side = this.side();
    const to = { x: at.x + drag.offset.x, y: at.y + drag.offset.y };
    if (drag.kind === 'move') {
      this.placementChange.emit(moveTo(placement, to, side));
    } else if (drag.kind === 'resize') {
      this.placementChange.emit(resizeTo(placement, to, design, side));
    } else {
      this.placementChange.emit(turnTo(placement, at));
    }
  }

  protected stop() {
    this.drag.set(null);
  }

  private toArea(overlay: SVGSVGElement, event: PointerEvent): Point {
    const side = this.side();
    const view = this.view();
    const bounds = overlay.getBoundingClientRect();
    return applyInverse(toPhoto(side), {
      x: view.x + ((event.clientX - bounds.left) / bounds.width) * view.width,
      y: view.y + ((event.clientY - bounds.top) / bounds.height) * view.height,
    });
  }
}
