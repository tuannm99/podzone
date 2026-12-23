import { Injectable, inject, signal } from '@angular/core';

import * as commands from './core/commands';
import { contentMatrix, fullSize, paintLayer, type Art, type ImageLayer } from './core/document';
import { applyInverse, round, type Point } from './core/geometry';
import { simplify, wandRegion } from './core/pixels';
import { sampleOf } from './core/raster';
import {
  MAX_MASK_STEPS,
  MAX_POINTS,
  MAX_STROKES,
  withPixels,
  type AreaStep,
  type MaskOp,
  type MaskStep,
  type PixelSettings,
  type WandStep,
} from './core/settings';
import { EditorService } from './editor.service';

export type MaskKind = 'rectangle' | 'ellipse' | 'lasso';

const [MIN_SIZE, MAX_SIZE] = [0.5, 200];
// Parts of a millimeter that nobody sees.
const SMOOTH_MM = 0.08;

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
    const matrix = contentMatrix(layer);
    return points.flatMap((x, at) => {
      if (at % 2) return [];
      const point = applyInverse(matrix, { x, y: points[at + 1] });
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
    const matrix = contentMatrix(layer);
    const [a, b] = [applyInverse(matrix, from), applyInverse(matrix, to)];
    return {
      x: fine(Math.min(a.x, b.x)),
      y: fine(Math.min(a.y, b.y)),
      width: fine(Math.abs(a.x - b.x)),
      height: fine(Math.abs(a.y - b.y)),
    };
  }

  maskArea(kind: AreaStep['kind'], from: Point, to: Point) {
    const layer = this.target();
    if (!layer) return;
    const area = PixelTools.areaBetween(layer, from, to);
    if (area.width > 0 && area.height > 0) {
      this.addStep('Mask', layer, { op: this.maskOp(), kind, area });
    }
  }

  // ---- The wand.

  private pictureOf(layer: Art): ImageLayer | undefined {
    if (layer.type === 'image') return layer;
    this.editor.failure.set('The magic wand works on pictures. For others use a mask.');
    return undefined;
  }

  wand(at: Point, back = false) {
    const target = this.target();
    const layer = target && this.pictureOf(target);
    if (!layer) return;
    const { x, y } = applyInverse(contentMatrix(layer), at);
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
