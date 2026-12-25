import { signal } from "@preact/signals-react";

import * as commands from "../core/commands";
import { findLayer, fullSize, paintLayer, type Art, type ImageLayer } from "../core/document";
import { drawLine, newContext, readAll } from "../core/canvas";
import { round, type Point } from "../core/geometry";
import { similarPlace } from "../core/heal";
import { alphaOf, simplify, wandRegion } from "../core/pixels";
import { sampleOf } from "../core/raster";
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
} from "../core/settings";
import { fromPart, readyWarp, toPart, type WarpKind } from "../core/warp";
import { t } from "../texts";
import type { Editor } from "./editor";

export type MaskKind = "rectangle" | "ellipse" | "lasso" | "subject";

const [MIN_SIZE, MAX_SIZE] = [0.5, 200];
// Parts of a millimeter that nobody sees.
const SMOOTH_MM = 0.08;
// Around the subject, as a part of the picture. What is there shows what the background is.
const MARGIN = 0.02;

const ONLY_PICTURES = {
  wand: "The magic wand works on pictures. For others use a mask.",
  copy: "Copying works on pictures. For others use a mask.",
  subject: "This works on pictures. For others use a mask.",
} as const;

const fine = (value: number) => Math.round(value * 1e5) / 1e5 || 0;

// Between two corners, along the edges of the layer.
export function areaBetween(layer: Art, from: Point, to: Point): AreaStep["area"] {
  const [a, b] = [toPart(layer, from), toPart(layer, to)];
  return {
    x: fine(Math.min(a.x, b.x)),
    y: fine(Math.min(a.y, b.y)),
    width: fine(Math.abs(a.x - b.x)),
    height: fine(Math.abs(a.y - b.y)),
  };
}

// Brush, eraser, wand and masks (PZEP-0028). Each of them adds a setting to a layer; the picture
// itself does not change.
export class PixelTools {
  private readonly editor: Editor;

  constructor(editor: Editor) {
    this.editor = editor;
  }

  // Of the brush and the eraser, in millimeters.
  readonly size = signal(10);
  readonly hardness = signal(0.8);
  readonly opacity = signal(1);
  readonly color = signal("");
  // The eraser brings back what was erased.
  readonly restore = signal(false);
  readonly maskKind = signal<MaskKind>("rectangle");
  readonly maskOp = signal<MaskOp>("only");
  readonly tolerance = signal(12);
  readonly everywhere = signal(false);

  resize(factor: number) {
    this.size.value = round(Math.min(Math.max(this.size.value * factor, MIN_SIZE), MAX_SIZE));
  }

  readonly brushColor = () => this.color.value || this.editor.nextColor();

  // The selected layer if it can be changed, or a message why not.
  target(): Art | undefined {
    if (this.editor.readOnly.value) return undefined;
    const layer = this.editor.single.value;
    const problem = !layer
      ? t("Select one layer first.")
      : this.editor.locked.value
        ? t("This layer is locked. Unlock it first.")
        : "";
    this.editor.failure.value = problem;
    return problem ? undefined : layer;
  }

  change(
    label: string,
    id: string,
    settings: (layer: Art) => PixelSettings & { clip?: boolean },
    merge = false,
  ) {
    const { editor } = this;
    if (editor.locked.value) return;
    const make = (layer: Art) => withPixels(layer, settings(layer));
    editor.commit(label, commands.setArt(editor.place.value, id, make, editor.area.value), merge);
  }

  addStep(label: string, layer: Art, step: MaskStep) {
    if ((layer.mask?.length ?? 0) >= MAX_MASK_STEPS) {
      this.editor.failure.value = t("A mask has at most {count} steps.", { count: MAX_MASK_STEPS });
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

  private strokeOf(color: string, erase: boolean) {
    const [size, hardness, opacity] = [this.size, this.hardness, this.opacity].map((s) => s.value);
    return { size, hardness, opacity, color, erase };
  }

  // The layer that the brush goes on with.
  private paintTarget() {
    const { settledSingle, locked } = this.editor;
    const layer = settledSingle.value;
    return layer?.type === "paint" && !locked.value ? layer : undefined;
  }

  private newPaint(points: number[], color: string) {
    const { width, height } = this.editor.area.value;
    const strokes = [{ ...this.strokeOf(color, false), points: this.smooth(points).map(round) }];
    const box = { x: round(width / 2), y: round(height / 2), width, height, rotation: 0 };
    return paintLayer({ width, height, strokes }, t("Paint"), box);
  }

  brush(points: number[]) {
    const { editor } = this;
    const color = this.brushColor();
    const layer = this.paintTarget();
    editor.lastColor = color;
    if (layer) this.addStroke(t("Brush"), layer, points, this.strokeOf(color, false));
    else editor.addArt(this.newPaint(points, color));
  }

  /**
   * What the side looks like with the line that is being drawn. Undefined when only the end of the line can
   * show it. It refuses nothing, that is for the end.
   */
  liveLine(tool: "brush" | "eraser" | "retouch", points: number[], back: boolean) {
    const { settled, area, settledSingle } = this.editor;
    const place = settled.value;
    const set = (id: string, make: (layer: Art) => Art) =>
      commands.setArt(place, id, make, area.value);
    const paint = this.paintTarget();
    if (tool === "brush") {
      const color = this.brushColor();
      if (!paint) return commands.add(place, [this.newPaint(points, color)]);
      if (paint.paint.strokes.length >= MAX_STROKES) return undefined;
      return set(paint.id, this.withStroke(paint, points, this.strokeOf(color, false)));
    }
    const layer = settledSingle.value;
    if (!layer) return undefined;
    if (tool === "eraser") {
      if (paint && !back) {
        if (paint.paint.strokes.length >= MAX_STROKES) return undefined;
        return set(paint.id, this.withStroke(paint, points, this.strokeOf("#000000", true)));
      }
      const mask = layer.mask ?? [];
      if (mask.length >= MAX_MASK_STEPS) return undefined;
      const step = this.eraserStep(layer, points, back);
      return set(layer.id, (item) => withPixels(item, { mask: [...mask, step] }));
    }
    // Healing takes too long for each frame.
    if (layer.type !== "image" || this.retouchKind.value !== "clone") return undefined;
    const retouch = layer.retouch ?? [];
    const own = this.within(layer, this.smooth(points));
    const shift = this.shiftFor(layer, own);
    if (!shift || retouch.length >= MAX_RETOUCHES) return undefined;
    const step = this.retouchStep(layer, own, shift);
    return set(layer.id, (item) => withPixels(item, { retouch: [...retouch, step] }));
  }

  private addStroke(
    label: string,
    layer: Extract<Art, { type: "paint" }>,
    points: number[],
    stroke: { size: number; hardness: number; opacity: number; color: string; erase: boolean },
  ) {
    const { paint } = layer;
    if (paint.strokes.length >= MAX_STROKES) {
      this.editor.failure.value = t("A layer has at most {count} strokes. Add another one.", {
        count: MAX_STROKES,
      });
      return;
    }
    const make = this.withStroke(layer, points, stroke);
    const { editor } = this;
    editor.commit(label, commands.setArt(editor.place.value, layer.id, make, editor.area.value));
  }

  private withStroke(
    layer: Extract<Art, { type: "paint" }>,
    points: number[],
    stroke: { size: number; hardness: number; opacity: number; color: string; erase: boolean },
  ): (item: Art) => Art {
    const { paint } = layer;
    const own = this.within(layer, this.smooth(points)).map((value, at) =>
      round(value * (at % 2 ? paint.height : paint.width)),
    );
    const size = Math.max(round((stroke.size * paint.width) / layer.width), 0.01);
    const strokes = [...paint.strokes, { ...stroke, size, points: own }];
    return (item) => ({ ...item, paint: { ...paint, strokes } }) as Art;
  }

  private eraserStep(layer: Art, points: number[], back: boolean): MaskStep {
    const size = Math.max(fine(this.size.value / fullSize(layer).width), 1e-5);
    return {
      op: back ? "add" : "cut",
      kind: "brush",
      points: this.within(layer, this.smooth(points)),
      brush: { size, hardness: this.hardness.value },
    };
  }

  erase(points: number[], back = this.restore.value) {
    const layer = this.target();
    if (!layer) return;
    if (layer.type === "paint" && !back) {
      this.addStroke(t("Eraser"), layer, points, this.strokeOf("#000000", true));
      return;
    }
    const label = back ? t("Bring back") : t("Eraser");
    this.addStep(label, layer, this.eraserStep(layer, points, back));
  }

  lasso(points: number[]) {
    const layer = this.target();
    const own = layer && this.within(layer, this.smooth(points));
    if (!layer || !own || own.length < 6) return;
    this.addStep(t("Mask"), layer, { op: this.maskOp.value, kind: "lasso", points: own });
  }

  maskArea(kind: AreaStep["kind"] | "subject", from: Point, to: Point) {
    const layer = this.target();
    if (!layer) return;
    const area = areaBetween(layer, from, to);
    if (kind === "subject") {
      void this.cutOut(area);
      return;
    }
    if (area.width > 0 && area.height > 0) {
      this.addStep(t("Mask"), layer, { op: this.maskOp.value, kind, area });
    }
  }

  // ---- The subject of a photo.

  // In a box around it, or in nearly the whole picture.
  async cutOut(area?: AreaStep["area"]) {
    const target = this.target();
    const layer = target && this.pictureOf(target, "subject");
    const picture = layer && this.editor.sources.sample(layer.pictureId);
    if (!layer || !picture || (area && Math.min(area.width, area.height) < 0.02)) return;
    const { left, top, right, bottom } = layer.crop ?? noCrop;
    const [width, height] = [1 - left - right, 1 - top - bottom];
    const inside = {
      x: fine(left + width * MARGIN),
      y: fine(top + height * MARGIN),
      width: fine(width * (1 - 2 * MARGIN)),
      height: fine(height * (1 - 2 * MARGIN)),
    };
    const step: SubjectStep = { op: "only", kind: "subject", area: area ?? inside };
    await this.editor.run("subject", async () => {
      this.editor.progress.value = t("Looking for the subject…");
      const { region } = await this.editor.subjects.find(step, picture);
      const found = region.reduce((sum, value) => sum + value, 0) / region.length;
      if (found < 0.002 || found > 0.995) {
        throw new Error(t("No subject was found. Draw a box around it with the mask tool."));
      }
      // It may have changed meanwhile.
      const now = findLayer(this.editor.place.value.layers, layer.id);
      if (now?.type === "image") this.addStep(t("Cut out the subject"), now, step);
    });
  }

  // ---- Clone and heal.

  readonly retouchKind = signal<RetouchStep["kind"]>("heal");
  // Where the copy comes from, and how far that is from the pointer after the first line.
  private readonly source = signal<{ layer: string; at: Point; shift?: Point } | undefined>(
    undefined,
  );
  private readonly sourceOfLayer = (layer: Art | undefined) => {
    const source = this.source.value;
    return source && source.layer === layer?.id ? source : undefined;
  };

  takeFrom(at: Point) {
    const target = this.target();
    const layer = target && this.pictureOf(target, "copy");
    if (layer) this.source.value = { layer: layer.id, at: toPart(layer, at) };
  }

  forgetSource() {
    this.source.value = undefined;
  }

  readonly hasSource = () => !!this.sourceOfLayer(this.editor.single.value);

  // Where the next copy comes from, in millimeters of the place.
  sourceAt(pointer: Point | undefined): Point | undefined {
    const layer = this.editor.single.value;
    const source = this.sourceOfLayer(layer);
    if (!layer || !source) return undefined;
    const { at, shift } = source;
    if (!shift || !pointer) return fromPart(layer, at);
    const to = toPart(layer, pointer);
    return fromPart(layer, { x: to.x + shift.x, y: to.y + shift.y });
  }

  retouch(points: number[]) {
    const target = this.target();
    const layer = target && this.pictureOf(target, "copy");
    if (!layer) return;
    if ((layer.retouch?.length ?? 0) >= MAX_RETOUCHES) {
      this.editor.failure.value = t("A picture takes at most {count} of these lines.", {
        count: MAX_RETOUCHES,
      });
      return;
    }
    const kind = this.retouchKind.value;
    const own = this.within(layer, this.smooth(points));
    const source = this.sourceOfLayer(layer);
    let shift = this.shiftFor(layer, own);
    if (source && !source.shift) this.source.value = { ...source, shift };
    if (!shift && kind === "heal") shift = this.similar(layer, own, this.retouchBrush(layer));
    if (!shift) {
      this.editor.failure.value = t("Hold Alt and click on the part to copy from first.");
      return;
    }
    const step = this.retouchStep(layer, own, shift);
    const label = kind === "heal" ? t("Heal") : t("Clone");
    this.change(label, layer.id, ({ retouch = [] }) => ({ retouch: [...retouch, step] }));
  }

  // From the line to where its copy comes from.
  private shiftFor(layer: Art, points: number[]): Point | undefined {
    const source = this.sourceOfLayer(layer);
    return source && (source.shift ?? { x: source.at.x - points[0], y: source.at.y - points[1] });
  }

  private retouchBrush(layer: ImageLayer): RetouchStep["brush"] {
    const size = Math.max(fine(this.size.value / fullSize(layer).width), 1e-5);
    return { size, hardness: this.hardness.value };
  }

  private retouchStep(layer: ImageLayer, points: number[], shift: Point): RetouchStep {
    const kind = this.retouchKind.value;
    const [shiftX, shiftY] = [fine(shift.x), fine(shift.y)];
    return { kind, points, brush: this.retouchBrush(layer), shiftX, shiftY };
  }

  private similar(layer: ImageLayer, points: number[], brush: RetouchStep["brush"]) {
    const picture = this.editor.sources.sample(layer.pictureId);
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

  readonly warpKind = signal<WarpKind>("arc");
  // From -100 to 100.
  readonly bend = signal(50);

  warp(kind: WarpKind, bend: number, merge = false) {
    const layer = this.target();
    if (!layer) return;
    this.warpKind.value = kind;
    this.bend.value = bend;
    this.change(t("Warp"), layer.id, () => ({ warp: readyWarp(kind, bend / 100) }), merge);
  }

  unwarp() {
    const layer = this.target();
    if (layer) this.change(t("Remove the warp"), layer.id, () => ({ warp: undefined }));
  }

  // ---- The wand.

  private pictureOf(
    layer: Art,
    tool: "wand" | "copy" | "subject" = "wand",
  ): ImageLayer | undefined {
    if (layer.type === "image") return layer;
    this.editor.failure.value = t(ONLY_PICTURES[tool]);
    return undefined;
  }

  wand(at: Point, back = false) {
    const target = this.target();
    const layer = target && this.pictureOf(target);
    if (!layer) return;
    const { x, y } = toPart(layer, at);
    if (x < 0 || y < 0 || x > 1 || y > 1) return;
    this.addStep(t("Magic wand"), layer, this.wandStep(back ? "add" : "cut", x, y));
  }

  private wandStep(op: MaskOp, x: number, y: number): WandStep {
    const wand = { x: fine(x), y: fine(y), tolerance: this.tolerance.value };
    return { op, kind: "wand", wand: { ...wand, everywhere: this.everywhere.value } };
  }

  // Takes away what has the color of a corner and touches it.
  removeBackground() {
    const target = this.target();
    const layer = target && this.pictureOf(target);
    const picture = layer && this.editor.sources.sample(layer.pictureId);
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
          op: "cut",
          kind: "wand",
          wand: { ...wand, tolerance: this.tolerance.value, everywhere: false },
        };
        wandRegion(sample, step.wand).region.forEach((value, index) => {
          if (value) taken[index] = 1;
        });
        steps.push(step);
      }
    }
    if (steps.length === 0) {
      this.editor.failure.value = t("The corners of this picture are already transparent.");
      return;
    }
    if (taken.every((value, at) => value || data[at * 4 + 3] < 16)) {
      this.editor.failure.value = t(
        "This would remove the whole picture. Lower the tolerance of the magic wand.",
      );
      return;
    }
    this.change(t("Remove background"), layer.id, ({ mask = [] }) => ({
      mask: [...mask, ...steps],
    }));
  }
}
