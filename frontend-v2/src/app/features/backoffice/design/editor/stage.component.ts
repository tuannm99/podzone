import {
  Component,
  DestroyRef,
  ElementRef,
  computed,
  effect,
  inject,
  linkedSignal,
  output,
  resource,
  signal,
  viewChild,
} from '@angular/core';

import { ErrorAlert } from '../../../../shared/ui/error-alert/error-alert.component';
import type { TemplateView } from '../mockup.types';
import * as commands from './core/commands';
import {
  isLocked,
  pathTo,
  placeOf,
  visibleArt,
  type Box,
  type Guide,
  type Place,
  type ShapeLayer,
} from './core/document';
import type { ShapeKind } from './core/art';
import { drawLayers } from './core/draw';
import {
  apply,
  applyInverse,
  boundsOf,
  contains,
  corners,
  overlap,
  pointOf,
  resizeBox,
  round,
  tidy,
  toPhoto,
  turnTowards,
  type Handle,
  type Matrix,
  type Point,
} from './core/geometry';
import { ProductPainter, loadPhoto } from './core/product';
import { GRID_MM, snap, targetsOf, type Targets } from './core/snapping';
import { EditorService, areaOf } from './editor.service';
import { loadImage } from './pictures';

export type StageMode = 'flat' | 'product';
export type StageTool = 'move' | 'hand' | 'text' | 'shape';

// Limits the work for one picture on large screens.
const MAX_PIXELS = 1_400_000;
const SNAP_PX = 6;
// Below this a click does not move anything.
const DRAG_PX = 3;
const RULER_PX = 20;
const [MIN_ZOOM, MAX_ZOOM] = [0.25, 16];

const HANDLES: Handle[] = [
  { x: -1, y: -1 },
  { x: 0, y: -1 },
  { x: 1, y: -1 },
  { x: 1, y: 0 },
  { x: 1, y: 1 },
  { x: 0, y: 1 },
  { x: -1, y: 1 },
  { x: -1, y: 0 },
];

type Drag =
  | { kind: 'pan'; from: Point; center: Point }
  | { kind: 'move'; from: Point; start: Place; targets: Targets; moved: boolean }
  | { kind: 'resize'; handle: Handle; start: Place; box: Box; targets: Targets; offset: Point }
  | { kind: 'turn'; start: Place; box: Box }
  | { kind: 'select'; from: Point; to: Point; kept: string[] }
  | { kind: 'shape'; from: Point; start: Place; layer: ShapeLayer; drawn: boolean }
  | { kind: 'guide'; axis: Guide['axis']; index: number; start: Place }
  | { kind: 'pinch'; distance: number; zoom: number };

const pathOf = (points: Point[]) => points.map(({ x, y }) => `${x},${y}`).join(' ');

const roundPoint = ({ x, y }: Point): Point => ({ x: round(x), y: round(y) });

const LINE_MM = 2;

function boxBetween(
  kind: ShapeKind,
  from: Point,
  to: Point,
  { shiftKey, altKey }: { shiftKey: boolean; altKey: boolean },
): Box {
  const [x, y] = [to.x - from.x, to.y - from.y];
  if (kind === 'line') {
    const turned = (Math.atan2(y, x) * 180) / Math.PI;
    const rotation = shiftKey ? Math.round(turned / 15) * 15 : turned;
    const width = Math.hypot(x, y) * (altKey ? 2 : 1);
    const end = pointOf({ ...from, width, height: LINE_MM, rotation }, altKey ? 0 : 1, 0);
    return { ...end, width, height: LINE_MM, rotation };
  }
  const equal = Math.max(Math.abs(x), Math.abs(y));
  const [width, height] = shiftKey ? [equal, equal] : [Math.abs(x), Math.abs(y)];
  if (altKey) return { ...from, width: width * 2, height: height * 2, rotation: 0 };
  return {
    x: from.x + (Math.sign(x) * width) / 2,
    y: from.y + (Math.sign(y) * height) / 2,
    width,
    height,
    rotation: 0,
  };
}

// The layers of one side, flat or on a photo of the product, and the pointer. The panels do the
// same with inputs for the keyboard.
@Component({
  selector: 'app-stage',
  imports: [ErrorAlert],
  templateUrl: './stage.component.html',
  styleUrl: './stage.component.scss',
})
export class Stage {
  protected readonly editor = inject(EditorService);
  private readonly frame = viewChild.required<ElementRef<HTMLElement>>('frame');
  private readonly canvas = viewChild.required<ElementRef<HTMLCanvasElement>>('canvas');

  readonly mode = signal<StageMode>('product');
  readonly tool = signal<StageTool>('move');
  // What the shape tool draws.
  readonly shapeKind = signal<ShapeKind>('rectangle');
  readonly grid = signal(false);
  readonly snapping = signal(true);
  readonly picked = output();
  // Space is held down.
  readonly panning = signal(false);
  protected readonly hand = computed(() => this.tool() === 'hand' || this.panning());

  // ---- The photo.

  // Of the shown side, until another one with that side is chosen.
  private readonly viewName = linkedSignal(() => this.editor.side()?.mainView ?? '');
  protected readonly view = computed(() => {
    const views = this.editor.template()?.views ?? [];
    return views.find((view) => view.name === this.viewName()) ?? views[0];
  });
  protected readonly surface = computed(() =>
    this.view()?.surfaces.find((surface) => surface.side === this.editor.sideName()),
  );
  readonly shownView = computed(() => (this.mode() === 'product' ? this.view()?.name : ''));

  showView(view: TemplateView) {
    const shows = (side: string) => view.surfaces.some((surface) => surface.side === side);
    if (!shows(this.editor.sideName()) && view.surfaces[0]) {
      this.editor.sideName.set(view.surfaces[0].side);
    }
    this.mode.set('product');
    this.viewName.set(view.name);
  }

  protected readonly photo = resource({
    params: () => {
      const view = this.view();
      return this.mode() === 'product' && view
        ? { view, color: this.editor.colorName() }
        : undefined;
    },
    loader: async ({ params: { view, color } }) =>
      new ProductPainter(await loadPhoto(await this.editor.photoOf(view), color, loadImage)),
  });
  protected readonly failure = computed(
    () =>
      this.photo.error()?.message || this.editor.pictures.failure() || this.editor.fonts.failure(),
  );

  // ---- The camera. The world has millimeters in the flat mode, and pixels of the photo in the
  // other one.

  private readonly size = signal({ width: 0, height: 0 });
  // Millimeters to the world.
  private readonly toWorld = computed<Matrix>(() => {
    const surface = this.surface();
    return this.mode() === 'product' && surface
      ? toPhoto(surface.printCorners, this.editor.area())
      : { a: 1, b: 0, c: 0, d: 1, e: 0, f: 0 };
  });
  // The part of the world that is shown without zoom.
  private readonly home = computed(() => {
    const { width, height } = this.editor.area();
    const view = this.view();
    if (this.mode() === 'flat' || !view) {
      const size = Math.max(width, height) * 1.12;
      return { x: width / 2, y: height / 2, width: size, height: size };
    }
    const { imageWidth, imageHeight } = view;
    const surface = this.surface();
    const xs = surface?.printCorners.map((point) => point.x) ?? [0, imageWidth];
    const ys = surface?.printCorners.map((point) => point.y) ?? [0, imageHeight];
    const [left, right] = [Math.max(0, Math.min(...xs)), Math.min(imageWidth, Math.max(...xs))];
    const [top, bottom] = [Math.max(0, Math.min(...ys)), Math.min(imageHeight, Math.max(...ys))];
    // The print area with some of the product around it.
    const size = Math.min(Math.max(right - left, bottom - top) * 1.4, imageWidth, imageHeight);
    const within = (at: number, whole: number) =>
      Math.min(Math.max(at, size / 2), whole - size / 2);
    return {
      x: within((left + right) / 2, imageWidth),
      y: within((top + bottom) / 2, imageHeight),
      width: size,
      height: size,
    };
  });
  readonly zoom = linkedSignal({ source: () => this.home(), computation: () => 1 });
  private readonly center = linkedSignal<Point>(() => this.home());
  // Screen pixels for a unit of the world.
  private readonly scale = computed(() => {
    const { width, height } = this.size();
    const home = this.home();
    return Math.min(width / home.width, height / home.height) * this.zoom();
  });
  private readonly origin = computed<Point>(() => {
    const { width, height } = this.size();
    const { x, y } = this.center();
    return { x: width / 2 - x * this.scale(), y: height / 2 - y * this.scale() };
  });
  // Millimeters to the screen.
  private readonly toScreen = computed<Matrix>(() => {
    const { a, b, c, d, e, f } = this.toWorld();
    const scale = this.scale();
    const { x, y } = this.origin();
    return {
      a: a * scale,
      b: b * scale,
      c: c * scale,
      d: d * scale,
      e: e * scale + x,
      f: f * scale + y,
    };
  });
  private readonly mmPerPixel = computed(() => {
    const { a, b, c, d } = this.toScreen();
    return 1 / Math.max(Math.sqrt(Math.abs(a * d - b * c)), 1e-6);
  });

  // `at` stays where it is, on the screen.
  zoomTo(zoom: number, at?: Point) {
    const next = Math.min(Math.max(zoom, MIN_ZOOM), MAX_ZOOM);
    const { width, height } = this.size();
    const point = at ?? { x: width / 2, y: height / 2 };
    const before = this.worldAt(point);
    this.zoom.set(next);
    const after = this.worldAt(point);
    this.center.update(({ x, y }) => ({ x: x + before.x - after.x, y: y + before.y - after.y }));
  }

  fit() {
    this.zoom.set(1);
    this.center.set(this.home());
  }

  private worldAt({ x, y }: Point): Point {
    const origin = this.origin();
    return { x: (x - origin.x) / this.scale(), y: (y - origin.y) / this.scale() };
  }

  // ---- What is above the picture.

  protected readonly overlay = computed(() => {
    const matrix = this.toScreen();
    const area = this.editor.area();
    const at = (x: number, y: number) => apply(matrix, { x, y });
    const line = (axis: 'x' | 'y', value: number) => {
      const [from, to] =
        axis === 'x'
          ? [at(value, 0), at(value, area.height)]
          : [at(0, value), at(area.width, value)];
      return { x1: from.x, y1: from.y, x2: to.x, y2: to.y };
    };
    const grid: string[] = [];
    if (this.grid()) {
      for (const [axis, length] of [['x', area.width] as const, ['y', area.height] as const]) {
        for (let value = GRID_MM; value < length; value += GRID_MM) {
          const { x1, y1, x2, y2 } = line(axis, value);
          grid.push(`M${x1} ${y1}L${x2} ${y2}`);
        }
      }
    }
    return {
      area: pathOf([at(0, 0), at(area.width, 0), at(area.width, area.height), at(0, area.height)]),
      grid: grid.join(''),
      guides: this.editor.place().guides.map((guide) => line(guide.axis, guide.at)),
      snaps: this.snapLines().map((item) => line(item.axis, item.at)),
    };
  });

  private readonly snapLines = signal<Guide[]>([]);

  protected readonly selected = computed(() => {
    const matrix = this.toScreen();
    const box = this.editor.box();
    if (!box) return undefined;
    const images = this.editor.selectedArt();
    const screen = (point: Point) => apply(matrix, point);
    const top = screen(pointOf(box, 0, -1));
    const middle = screen(box);
    const length = Math.hypot(top.x - middle.x, top.y - middle.y) || 1;
    // Always upwards from the box, also when it is very small.
    const [upX, upY] =
      length > 1 ? [(top.x - middle.x) / length, (top.y - middle.y) / length] : [0, -1];
    const editable = !this.editor.readOnly() && !this.editor.locked() && !this.hand();
    // A turned picture cannot be stretched together with others.
    const handles = HANDLES.filter((handle) => images.length === 1 || (handle.x && handle.y));
    return {
      frame: pathOf(corners(box).map(screen)),
      images: images.length > 1 ? images.map((image) => pathOf(corners(image).map(screen))) : [],
      top,
      turn: { x: top.x + upX * 26, y: top.y + upY * 26 },
      handles: editable
        ? handles.map((handle) => ({
            ...screen(pointOf(box, handle.x, handle.y)),
            name: `${handle.x},${handle.y}`,
          }))
        : [],
      editable,
    };
  });

  protected readonly marquee = computed(() => {
    const drag = this.drag();
    if (drag?.kind !== 'select') return undefined;
    const [a, b] = [drag.from, drag.to];
    return {
      x: Math.min(a.x, b.x),
      y: Math.min(a.y, b.y),
      width: Math.abs(a.x - b.x),
      height: Math.abs(a.y - b.y),
    };
  });

  protected readonly rulers = computed(() => {
    if (this.mode() !== 'flat') return undefined;
    const { a, e, f } = this.toScreen();
    const { width, height } = this.size();
    // Numbers at least 50 pixels apart.
    const step = [1, 2, 5, 10, 20, 50, 100, 200, 500].find((mm) => mm * a >= 50) ?? 1000;
    const ticks = (offset: number, length: number) => {
      const first = Math.ceil((RULER_PX - offset) / a / step);
      const last = Math.floor((length - offset) / a / step);
      return Array.from({ length: Math.max(0, last - first + 1) }, (_, index) => {
        const mm = (first + index) * step;
        return { mm, at: offset + mm * a };
      });
    };
    return { x: ticks(e, width), y: ticks(f, height), width, height };
  });

  // ---- Drawing.

  constructor() {
    const observer =
      typeof ResizeObserver === 'undefined'
        ? undefined
        : new ResizeObserver(([entry]) => {
            const { width, height } = entry.contentRect;
            this.size.set({ width: Math.round(width), height: Math.round(height) });
          });
    effect((onCleanup) => {
      const element = this.frame().nativeElement;
      observer?.observe(element);
      onCleanup(() => observer?.unobserve(element));
    });
    inject(DestroyRef).onDestroy(() => observer?.disconnect());
    // The canvas is outside of Angular, so it is drawn again after every change.
    effect(() => this.draw());
  }

  private draw() {
    const { width, height } = this.size();
    const canvas = this.canvas().nativeElement;
    const color = this.editor.color();
    if (width === 0 || height === 0 || !color) return;
    const density = Math.min(
      window.devicePixelRatio || 1,
      Math.sqrt(MAX_PIXELS / (width * height)),
    );
    const size = { width: Math.round(width * density), height: Math.round(height * density) };
    if (canvas.width !== size.width) canvas.width = size.width;
    if (canvas.height !== size.height) canvas.height = size.height;
    const sources = this.editor.sources;
    if (this.mode() === 'product') {
      if (!this.photo.hasValue()) return;
      const { x, y } = this.origin();
      const camera = { scale: this.scale() * density, x: x * density, y: y * density };
      const template = this.editor.template();
      const { document } = this.editor.work();
      const printOf = (name: string) => {
        const side = template?.sides.find((item) => item.name === name);
        return side && { area: areaOf(side), layers: placeOf(document, name).layers };
      };
      this.photo.value().paint(canvas, camera, color, printOf, sources);
      return;
    }
    const context = canvas.getContext('2d');
    if (!context) return;
    // Alone first: layers blend with each other and not with the product, as in the print.
    const ink = window.document.createElement('canvas');
    ink.width = size.width;
    ink.height = size.height;
    const flat = ink.getContext('2d')!;
    const { a, b, c, d, e, f } = this.toScreen();
    const area = this.editor.area();
    for (const target of [context, flat]) {
      target.setTransform(
        a * density,
        b * density,
        c * density,
        d * density,
        e * density,
        f * density,
      );
    }
    flat.imageSmoothingQuality = 'high';
    flat.beginPath();
    flat.rect(0, 0, area.width, area.height);
    flat.clip();
    drawLayers(flat, this.editor.place().layers, sources);
    context.save();
    context.resetTransform();
    context.clearRect(0, 0, size.width, size.height);
    context.restore();
    context.fillStyle = color.hex;
    context.fillRect(0, 0, area.width, area.height);
    context.resetTransform();
    context.drawImage(ink, 0, 0);
  }

  // ---- The pointer.

  private readonly drag = signal<Drag | undefined>(undefined);
  private readonly pointers = new Map<number, Point>();

  // Escape.
  cancel(): boolean {
    const drag = this.drag();
    if (!drag) return false;
    if (drag.kind === 'select') this.editor.select(drag.kept);
    this.editor.preview(undefined);
    this.snapLines.set([]);
    this.drag.set(undefined);
    return true;
  }

  private at(event: PointerEvent | WheelEvent): Point {
    const bounds = this.frame().nativeElement.getBoundingClientRect();
    return { x: event.clientX - bounds.left, y: event.clientY - bounds.top };
  }

  private readonly mm = (point: Point) => applyInverse(this.toScreen(), point);

  protected wheel(event: WheelEvent) {
    event.preventDefault();
    if (event.ctrlKey || event.metaKey) {
      this.zoomTo(this.zoom() * Math.exp(-event.deltaY / 300), this.at(event));
      return;
    }
    const [x, y] = event.shiftKey ? [event.deltaY, 0] : [event.deltaX, event.deltaY];
    this.center.update((at) => ({ x: at.x + x / this.scale(), y: at.y + y / this.scale() }));
  }

  protected down(event: PointerEvent) {
    const at = this.at(event);
    this.picked.emit();
    (event.currentTarget as Element).setPointerCapture(event.pointerId);
    this.pointers.set(event.pointerId, at);
    if (this.pointers.size === 2) {
      this.cancel();
      this.drag.set({ kind: 'pinch', distance: this.spread(), zoom: this.zoom() });
      return;
    }
    if (this.pointers.size > 2 || event.button > 1) return;
    event.preventDefault();
    if (this.hand() || event.button === 1) {
      this.drag.set({ kind: 'pan', from: at, center: this.center() });
      return;
    }
    const start = this.editor.place();
    const { handle, guide, ruler } = (event.target as SVGElement).dataset;
    const box = this.editor.box();
    if (ruler || guide) {
      if (this.editor.readOnly()) return;
      const axis = ruler ? (ruler as Guide['axis']) : start.guides[Number(guide)].axis;
      const index = ruler ? start.guides.length : Number(guide);
      this.drag.set({ kind: 'guide', axis, index, start });
    } else if (handle === 'turn' && box) {
      this.drag.set({ kind: 'turn', start, box });
    } else if (handle && box) {
      const [x, y] = handle.split(',').map(Number) as [Handle['x'], Handle['y']];
      const corner = pointOf(box, x, y);
      const from = this.mm(at);
      this.drag.set({
        kind: 'resize',
        handle: { x, y },
        start,
        box,
        targets: this.targets(),
        offset: { x: corner.x - from.x, y: corner.y - from.y },
      });
    } else if (this.tool() === 'text') {
      // It is typed in the panel, and the next click selects again.
      void this.editor.addText(roundPoint(this.mm(at)));
      this.tool.set('move');
    } else if (this.tool() === 'shape') {
      if (this.editor.readOnly()) return;
      const layer = this.editor.makeShape(this.shapeKind());
      this.drag.set({ kind: 'shape', from: at, start, layer, drawn: false });
    } else {
      this.pick(event, at);
    }
  }

  // The topmost picture under the pointer, or a frame to select several.
  private pick(event: PointerEvent, at: Point) {
    const add = event.shiftKey;
    const hit = this.layerAt(this.mm(at), event.ctrlKey || event.metaKey);
    const selection = this.editor.selection();
    if (!hit) {
      const kept = add ? selection : [];
      this.editor.select(kept);
      this.drag.set({ kind: 'select', from: at, to: at, kept });
      return;
    }
    if (add) {
      const rest = selection.filter((id) => id !== hit);
      this.editor.select(rest.length < selection.length ? rest : [...selection, hit]);
      if (rest.length < selection.length) return;
    } else if (!selection.includes(hit)) {
      this.editor.select([hit]);
    }
    if (this.editor.readOnly() || this.editor.locked()) return;
    const start = this.editor.place();
    this.drag.set({ kind: 'move', from: at, start, targets: this.targets(), moved: false });
  }

  // `inside` takes the picture itself and not its group.
  private layerAt(point: Point, inside: boolean): string | undefined {
    const { layers } = this.editor.place();
    const hit = visibleArt(layers)
      .reverse()
      .find((image) => contains(image, point) && !isLocked(layers, image.id));
    if (!hit) return undefined;
    const path = pathTo(layers, hit.id).map((layer) => layer.id);
    const selection = this.editor.selection();
    return inside ? hit.id : (path.find((id) => selection.includes(id)) ?? path[0]);
  }

  protected enter(event: MouseEvent) {
    const bounds = this.frame().nativeElement.getBoundingClientRect();
    const at = { x: event.clientX - bounds.left, y: event.clientY - bounds.top };
    const hit = this.hand() ? undefined : this.layerAt(this.mm(at), true);
    if (!hit) return;
    this.editor.select([hit]);
    if (this.editor.single()?.type === 'text') this.editor.textToType.set(hit);
  }

  private targets(): Targets {
    const moving = new Set(this.editor.selectedArt().map((image) => image.id));
    return targetsOf(this.editor.place(), this.editor.area(), moving);
  }

  private spread(): number {
    const [a, b] = [...this.pointers.values()];
    return Math.hypot(a.x - b.x, a.y - b.y) || 1;
  }

  protected move(event: PointerEvent) {
    if (!this.pointers.has(event.pointerId)) return;
    const at = this.at(event);
    const before = this.pointers.get(event.pointerId)!;
    this.pointers.set(event.pointerId, at);
    const drag = this.drag();
    const snapping = this.snapping() && !event.ctrlKey && !event.metaKey;
    switch (drag?.kind) {
      case 'pan':
        this.center.set({
          x: drag.center.x - (at.x - drag.from.x) / this.scale(),
          y: drag.center.y - (at.y - drag.from.y) / this.scale(),
        });
        break;
      case 'pinch': {
        const [a, b] = [...this.pointers.values()];
        const middle = { x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 };
        this.center.update(({ x, y }) => ({
          x: x - (at.x - before.x) / 2 / this.scale(),
          y: y - (at.y - before.y) / 2 / this.scale(),
        }));
        this.zoomTo((drag.zoom * this.spread()) / drag.distance, middle);
        break;
      }
      case 'select':
        this.drag.set({ ...drag, to: at });
        this.editor.select([...new Set([...drag.kept, ...this.within(drag.from, at)])]);
        break;
      case 'guide': {
        const { width, height } = this.editor.area();
        const value = round(this.mm(at)[drag.axis]);
        const inside = value >= 0 && value <= (drag.axis === 'x' ? width : height);
        const guides = drag.start.guides.filter((_, index) => index !== drag.index);
        this.editor.preview({
          ...drag.start,
          guides: inside ? [...guides, { axis: drag.axis, at: value }] : guides,
        });
        break;
      }
      case 'move':
        this.dragMove(drag, at, event.shiftKey, snapping);
        break;
      case 'resize':
        this.dragResize(drag, at, event, snapping);
        break;
      case 'shape':
        this.dragShape(drag, at, event);
        break;
      case 'turn': {
        const degrees = turnTowards(drag.box, this.mm(at)) - drag.box.rotation;
        const step = event.shiftKey ? Math.round(degrees / 15) * 15 : degrees;
        const { selection, area } = this.editor;
        this.editor.preview(commands.turnBy(drag.start, selection(), drag.box, step, area()));
        break;
      }
    }
  }

  private dragMove(
    drag: Extract<Drag, { kind: 'move' }>,
    at: Point,
    straight: boolean,
    snapping: boolean,
  ) {
    const far = Math.hypot(at.x - drag.from.x, at.y - drag.from.y) >= DRAG_PX;
    if (!drag.moved && !far) return;
    if (!drag.moved) this.drag.set({ ...drag, moved: true });
    const [from, to] = [this.mm(drag.from), this.mm(at)];
    const by = { x: to.x - from.x, y: to.y - from.y };
    if (straight && Math.abs(by.x) >= Math.abs(by.y)) by.y = 0;
    else if (straight) by.x = 0;
    const ids = this.editor.selection();
    const area = this.editor.area();
    const bounds = boundsOf(this.artOf(drag.start));
    if (snapping && bounds) {
      const { left, right, top, bottom } = bounds;
      const moved = {
        left: left + by.x,
        right: right + by.x,
        top: top + by.y,
        bottom: bottom + by.y,
      };
      const hit = snap(moved, drag.targets, SNAP_PX * this.mmPerPixel(), this.grid());
      by.x += hit.by.x;
      by.y += hit.by.y;
      this.snapLines.set(hit.lines);
    } else {
      this.snapLines.set([]);
    }
    this.editor.preview(commands.moveBy(drag.start, ids, by, area));
  }

  // Alt draws from the middle, and Shift with equal sides or in steps of 15 degrees.
  private dragShape(
    drag: Extract<Drag, { kind: 'shape' }>,
    at: Point,
    keys: { shiftKey: boolean; altKey: boolean },
  ) {
    if (!drag.drawn && Math.hypot(at.x - drag.from.x, at.y - drag.from.y) < DRAG_PX) return;
    const [from, to] = [this.mm(drag.from), this.mm(at)];
    const layer = { ...drag.layer, ...boxBetween(drag.layer.shape.kind, from, to, keys) };
    this.drag.set({ ...drag, layer, drawn: true });
    this.editor.preview(commands.add(drag.start, [layer]));
  }

  private finishShape({ layer, from, drawn }: Extract<Drag, { kind: 'shape' }>) {
    this.editor.preview(undefined);
    // A click without dragging makes one of a usual size.
    this.editor.addArt(
      drawn ? tidy(layer, this.editor.area()) : { ...layer, ...roundPoint(this.mm(from)) },
    );
    this.tool.set('move');
  }

  private artOf(place: Place) {
    const ids = new Set(this.editor.selectedArt().map((image) => image.id));
    return visibleArt(place.layers).filter((image) => ids.has(image.id));
  }

  private dragResize(
    drag: Extract<Drag, { kind: 'resize' }>,
    at: Point,
    keys: { shiftKey: boolean; altKey: boolean },
    snapping: boolean,
  ) {
    const { box, handle, start, offset } = drag;
    const pointer = this.mm(at);
    pointer.x += offset.x;
    pointer.y += offset.y;
    this.snapLines.set([]);
    if (snapping && box.rotation === 0) {
      const { x, y } = pointer;
      const point = { left: x, right: x, top: y, bottom: y };
      const { by, lines } = snap(point, drag.targets, SNAP_PX * this.mmPerPixel(), this.grid());
      if (handle.x) pointer.x += by.x;
      if (handle.y) pointer.y += by.y;
      this.snapLines.set(lines.filter((line) => handle[line.axis] !== 0));
    }
    const options = { free: keys.shiftKey, centered: keys.altKey };
    const area = this.editor.area();
    const single = this.editor.single();
    if (single) {
      const { x, y, width, height } = resizeBox(box, handle, pointer, options);
      this.editor.preview(commands.setBox(start, single.id, { x, y, width, height }, area));
      return;
    }
    const resized = resizeBox(box, handle, pointer, { ...options, free: false });
    const origin = options.centered ? box : pointOf(box, -handle.x, -handle.y);
    const factor = resized.width / box.width;
    const ids = this.editor.selection();
    this.editor.preview(commands.scaleBy(start, ids, origin, factor, area));
  }

  // The outermost layers with a picture in the frame.
  private within(from: Point, to: Point): string[] {
    const { layers } = this.editor.place();
    const points = [
      this.mm(from),
      this.mm(to),
      this.mm({ x: from.x, y: to.y }),
      this.mm({ x: to.x, y: from.y }),
    ];
    const frame = {
      left: Math.min(...points.map((point) => point.x)),
      right: Math.max(...points.map((point) => point.x)),
      top: Math.min(...points.map((point) => point.y)),
      bottom: Math.max(...points.map((point) => point.y)),
    };
    const hits = visibleArt(layers).filter(
      (image) => !isLocked(layers, image.id) && overlap(boundsOf([image])!, frame),
    );
    return [...new Set(hits.map((image) => pathTo(layers, image.id)[0].id))];
  }

  protected up(event: PointerEvent) {
    if (!this.pointers.delete(event.pointerId)) return;
    const drag = this.drag();
    this.drag.set(undefined);
    this.snapLines.set([]);
    if (drag?.kind === 'shape') return this.finishShape(drag);
    const place = this.editor.place();
    if (!drag || !('start' in drag)) return;
    if (place === drag.start) return;
    const labels = { move: 'Move', resize: 'Resize', turn: 'Turn', guide: 'Guide' };
    this.editor.commit(labels[drag.kind], place);
  }

  protected lost(event: PointerEvent) {
    if (this.pointers.delete(event.pointerId)) this.cancel();
  }
}
