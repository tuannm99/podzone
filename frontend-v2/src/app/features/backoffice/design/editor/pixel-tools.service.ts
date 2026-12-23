import { Injectable, inject, signal } from '@angular/core';

import * as commands from './core/commands';
import { fullSize, paintLayer, type Art, type ImageLayer } from './core/document';
import { drawLine, newContext, readAll } from './core/canvas';
import { round, type Point } from './core/geometry';
import { similarPlace } from './core/heal';
import { alphaOf, simplify, wandRegion } from './core/pixels';
import { sampleOf, subjectOf } from './core/raster';
import {
  MAX_MASK_STEPS,
  MAX_POINTS,
  MAX_RETOUCHES,
  MAX_STROKES,
  noCrop,
  withPixels,
  type AreaStep,
  type MaskOp,
  type MaskStep,
  type PixelSettings,
  type RetouchStep,
  type SubjectStep,
  type WandStep,
} from './core/settings';
import { fromPart, readyWarp, toPart, type WarpKind } from './core/warp';
import { EditorService } from './editor.service';

export type MaskKind = 'rectangle' | 'ellipse' | 'lasso' | 'subject';

const [MIN_SIZE, MAX_SIZE] = [0.5, 200];
// Parts of a millimeter that nobody sees.
const SMOOTH_MM = 0.08;
// Around the subject, as a part of the picture. What is there shows what the background is.
const MARGIN = 0.02;

const fine = (value: number) => Math.round(value * 1e5) / 1e5 || 0;

// Brush, eraser, wand and masks (PZEP-0028). Each of them adds a setting to a layer; the picture
// itself does not change.
@Injectable()
export class PixelTools {
  private readonly editor = inject(EditorService);

  // Of the brush and the eraser, in millimeters.
  readonly size = signal(10);
  readonly hardness = signal(0.8);
  readonly opacity = signal(1);
  readonly color = signal('');
  // The eraser brings back what was erased.
  readonly restore = signal(false);
  readonly maskKind = signal<MaskKind>('rectangle');
  readonly maskOp = signal<MaskOp>('only');
  readonly tolerance = signal(12);
  readonly everywhere = signal(false);

  resize(factor: number) {
    this.size.update((size) => round(Math.min(Math.max(size * factor, MIN_SIZE), MAX_SIZE)));
  }

  readonly brushColor = () => this.color() || this.editor.nextColor();

  // The selected layer if it can be changed, or a message why not.
  target(): Art | undefined {
    if (this.editor.readOnly()) return undefined;
    const layer = this.editor.single();
    const problem = !layer
      ? 'Select one layer first.'
      : this.editor.locked()
        ? 'This layer is locked. Unlock it first.'
        : '';
    this.editor.failure.set(problem);
    return problem ? undefined : layer;
  }

  change(
    label: string,
    id: string,
    settings: (layer: Art) => PixelSettings & { clip?: boolean },
    merge = false,
  ) {
    const { editor } = this;
    if (editor.locked()) return;
    const make = (layer: Art) => withPixels(layer, settings(layer));
    editor.commit(label, commands.setArt(editor.place(), id, make, editor.area()), merge);
  }

  addStep(label: string, layer: Art, step: MaskStep) {
    if ((layer.mask?.length ?? 0) >= MAX_MASK_STEPS) {
      this.editor.failure.set(`A mask has at most ${MAX_MASK_STEPS} steps.`);
      return;
    }
    this.change(label, layer.id, ({ mask = [] }) => ({ mask: [...mask, step] }));
  }

  // ---- What was drawn on the stage. Points are millimeters of the place: x, y, x, y.

  private smooth(points: number[]): number[] {
    let out = points;
    for (let tolerance = SMOOTH_MM; ; tolerance *= 2) {
      out = simplify(points, tolerance);
      if (out.length <= 2 * MAX_POINTS) return out;
    }
  }

  // In parts of the layer.
  private within(layer: Art, points: number[]): number[] {
    return points.flatMap((x, at) => {
      if (at % 2) return [];
      const point = toPart(layer, { x, y: points[at + 1] });
      return [fine(point.x), fine(point.y)];
    });
  }

  brush(points: number[]) {
    const { editor } = this;
    const { width, height } = editor.area();
    const color = this.brushColor();
    const layer = editor.single();
    const stroke = {
      size: this.size(),
      hardness: this.hardness(),
      opacity: this.opacity(),
      color,
      erase: false,
    };
    editor.lastColor = color;
    if (layer?.type === 'paint' && !editor.locked()) {
      this.addStroke('Brush', layer, points, stroke);
      return;
    }
    const strokes = [{ ...stroke, points: this.smooth(points).map(round) }];
    const box = { x: round(width / 2), y: round(height / 2), width, height, rotation: 0 };
    editor.addArt(paintLayer({ width, height, strokes }, 'Paint', box));
  }

  private addStroke(
    label: string,
    layer: Extract<Art, { type: 'paint' }>,
    points: number[],
    stroke: { size: number; hardness: number; opacity: number; color: string; erase: boolean },
  ) {
    const { paint } = layer;
    if (paint.strokes.length >= MAX_STROKES) {
      this.editor.failure.set(`A layer has at most ${MAX_STROKES} strokes. Add another one.`);
      return;
    }
    const own = this.within(layer, this.smooth(points)).map((value, at) =>
      round(value * (at % 2 ? paint.height : paint.width)),
    );
    const size = Math.max(round((stroke.size * paint.width) / layer.width), 0.01);
    const strokes = [...paint.strokes, { ...stroke, size, points: own }];
    const make = (item: Art) => ({ ...item, paint: { ...paint, strokes } }) as Art;
    const { editor } = this;
    editor.commit(label, commands.setArt(editor.place(), layer.id, make, editor.area()));
  }

  erase(points: number[], back = this.restore()) {
    const layer = this.target();
    if (!layer) return;
    const hardness = this.hardness();
    if (layer.type === 'paint' && !back) {
      const stroke = { size: this.size(), hardness, opacity: this.opacity(), color: '#000000' };
      this.addStroke('Eraser', layer, points, { ...stroke, erase: true });
      return;
    }
    this.addStep(back ? 'Bring back' : 'Eraser', layer, {
      op: back ? 'add' : 'cut',
      kind: 'brush',
      points: this.within(layer, this.smooth(points)),
      brush: { size: Math.max(fine(this.size() / fullSize(layer).width), 1e-5), hardness },
    });
  }

  lasso(points: number[]) {
    const layer = this.target();
    const own = layer && this.within(layer, this.smooth(points));
    if (!layer || !own || own.length < 6) return;
    this.addStep('Mask', layer, { op: this.maskOp(), kind: 'lasso', points: own });
  }

  // Between two corners, along the edges of the layer.
  static areaBetween(layer: Art, from: Point, to: Point): AreaStep['area'] {
    const [a, b] = [toPart(layer, from), toPart(layer, to)];
    return {
      x: fine(Math.min(a.x, b.x)),
      y: fine(Math.min(a.y, b.y)),
      width: fine(Math.abs(a.x - b.x)),
      height: fine(Math.abs(a.y - b.y)),
    };
  }

  maskArea(kind: AreaStep['kind'] | 'subject', from: Point, to: Point) {
    const layer = this.target();
    if (!layer) return;
    const area = PixelTools.areaBetween(layer, from, to);
    if (kind === 'subject') {
      void this.cutOut(area);
      return;
    }
    if (area.width > 0 && area.height > 0) {
      this.addStep('Mask', layer, { op: this.maskOp(), kind, area });
    }
  }

  // ---- The subject of a photo.

  // In a box around it, or in nearly the whole picture.
  async cutOut(area?: AreaStep['area']) {
    const target = this.target();
    const layer = target && this.pictureOf(target, 'This');
    const picture = layer && this.editor.sources.sample(layer.designId);
    if (!layer || !picture || (area && Math.min(area.width, area.height) < 0.02)) return;
    const { left, top, right, bottom } = layer.crop ?? noCrop;
    const [width, height] = [1 - left - right, 1 - top - bottom];
    const inside = {
      x: fine(left + width * MARGIN),
      y: fine(top + height * MARGIN),
      width: fine(width * (1 - 2 * MARGIN)),
      height: fine(height * (1 - 2 * MARGIN)),
    };
    const step: SubjectStep = { op: 'only', kind: 'subject', area: area ?? inside };
    await this.editor.run('subject', async () => {
      this.editor.progress.set('Looking for the subject…');
      // It takes a second or two, so the text is shown first.
      await new Promise((resolve) => setTimeout(resolve, 50));
      const { region } = subjectOf(step, picture);
      const found = region.reduce((sum, value) => sum + value, 0) / region.length;
      if (found < 0.002 || found > 0.995) {
        throw new Error('No subject was found. Draw a box around it with the mask tool.');
      }
      this.addStep('Cut out the subject', layer, step);
    });
  }

  // ---- Clone and heal.

  readonly retouchKind = signal<RetouchStep['kind']>('heal');
  // Where the copy comes from, and how far that is from the pointer after the first line.
  private readonly source = signal<{ layer: string; at: Point; shift?: Point } | undefined>(
    undefined,
  );
  private readonly sourceOfLayer = (layer: Art | undefined) => {
    const source = this.source();
    return source && source.layer === layer?.id ? source : undefined;
  };

  takeFrom(at: Point) {
    const target = this.target();
    const layer = target && this.pictureOf(target, 'Copying');
    if (layer) this.source.set({ layer: layer.id, at: toPart(layer, at) });
  }

  forgetSource() {
    this.source.set(undefined);
  }

  readonly hasSource = () => !!this.sourceOfLayer(this.editor.single());

  // Where the next copy comes from, in millimeters of the place.
  sourceAt(pointer: Point | undefined): Point | undefined {
    const layer = this.editor.single();
    const source = this.sourceOfLayer(layer);
    if (!layer || !source) return undefined;
    const { at, shift } = source;
    if (!shift || !pointer) return fromPart(layer, at);
    const to = toPart(layer, pointer);
    return fromPart(layer, { x: to.x + shift.x, y: to.y + shift.y });
  }

  retouch(points: number[]) {
    const target = this.target();
    const layer = target && this.pictureOf(target, 'Copying');
    if (!layer) return;
    if ((layer.retouch?.length ?? 0) >= MAX_RETOUCHES) {
      this.editor.failure.set(`A picture takes at most ${MAX_RETOUCHES} of these lines.`);
      return;
    }
    const kind = this.retouchKind();
    const own = this.within(layer, this.smooth(points));
    const size = Math.max(fine(this.size() / fullSize(layer).width), 1e-5);
    const brush = { size, hardness: this.hardness() };
    const source = this.sourceOfLayer(layer);
    let shift = source?.shift;
    if (source && !shift) {
      shift = { x: source.at.x - own[0], y: source.at.y - own[1] };
      this.source.set({ ...source, shift });
    }
    if (!shift && kind === 'heal') shift = this.similar(layer, own, brush);
    if (!shift) {
      this.editor.failure.set('Hold Alt and click on the part to copy from first.');
      return;
    }
    const step = { kind, points: own, brush, shiftX: fine(shift.x), shiftY: fine(shift.y) };
    const label = kind === 'heal' ? 'Heal' : 'Clone';
    this.change(label, layer.id, ({ retouch = [] }) => ({ retouch: [...retouch, step] }));
  }

  private similar(layer: ImageLayer, points: number[], brush: RetouchStep['brush']) {
    const picture = this.editor.sources.sample(layer.designId);
    if (!picture) return undefined;
    const sample = sampleOf(picture);
    const { width, height } = sample;
    const mask = newContext(width, height, true);
    const size = brush.size * width;
    const line = points.map((value, at) => value * (at % 2 ? height : width));
    drawLine(mask, { points: line, size, hardness: 1, opacity: 1 });
    const found = similarPlace(sample, alphaOf(readAll(mask)), size);
    return found && { x: found.x / width, y: found.y / height };
  }

  // ---- Bending.

  readonly warpKind = signal<WarpKind>('arc');
  // From -100 to 100.
  readonly bend = signal(50);

  warp(kind: WarpKind, bend: number, merge = false) {
    const layer = this.target();
    if (!layer) return;
    this.warpKind.set(kind);
    this.bend.set(bend);
    this.change('Warp', layer.id, () => ({ warp: readyWarp(kind, bend / 100) }), merge);
  }

  unwarp() {
    const layer = this.target();
    if (layer) this.change('Remove the warp', layer.id, () => ({ warp: undefined }));
  }

  // ---- The wand.

  private pictureOf(layer: Art, tool = 'The magic wand'): ImageLayer | undefined {
    if (layer.type === 'image') return layer;
    this.editor.failure.set(`${tool} works on pictures. For others use a mask.`);
    return undefined;
  }

  wand(at: Point, back = false) {
    const target = this.target();
    const layer = target && this.pictureOf(target);
    if (!layer) return;
    const { x, y } = toPart(layer, at);
    if (x < 0 || y < 0 || x > 1 || y > 1) return;
    this.addStep('Magic wand', layer, this.wandStep(back ? 'add' : 'cut', x, y));
  }

  private wandStep(op: MaskOp, x: number, y: number): WandStep {
    const wand = { x: fine(x), y: fine(y), tolerance: this.tolerance() };
    return { op, kind: 'wand', wand: { ...wand, everywhere: this.everywhere() } };
  }

  // Takes away what has the color of a corner and touches it.
  removeBackground() {
    const target = this.target();
    const layer = target && this.pictureOf(target);
    const picture = layer && this.editor.sources.sample(layer.designId);
    if (!layer || !picture) return;
    const sample = sampleOf(picture);
    const { data, width, height } = sample;
    const taken = new Uint8Array(width * height);
    const steps: MaskStep[] = [];
    // A little inside, because the outermost pixels are often mixed with nothing.
    const near = (length: number) => Math.min(1, length - 1);
    for (const y of [near(height), height - 1 - near(height)]) {
      for (const x of [near(width), width - 1 - near(width)]) {
        const at = y * width + x;
        if (taken[at] || data[at * 4 + 3] < 16) continue;
        const wand = { x: fine((x + 0.5) / width), y: fine((y + 0.5) / height) };
        const step: WandStep = {
          op: 'cut',
          kind: 'wand',
          wand: { ...wand, tolerance: this.tolerance(), everywhere: false },
        };
        wandRegion(sample, step.wand).region.forEach((value, index) => {
          if (value) taken[index] = 1;
        });
        steps.push(step);
      }
    }
    if (steps.length === 0) {
      this.editor.failure.set('The corners of this picture are already transparent.');
      return;
    }
    if (taken.every((value, at) => value || data[at * 4 + 3] < 16)) {
      this.editor.failure.set(
        'This would remove the whole picture. Lower the tolerance of the magic wand.',
      );
      return;
    }
    this.change('Remove background', layer.id, ({ mask = [] }) => ({ mask: [...mask, ...steps] }));
  }
}
