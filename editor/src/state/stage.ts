import { batch, computed, effect, signal, untracked } from "@preact/signals-react";
import * as commands from "../core/commands";
import {
  contentMatrix,
  isLocked,
  pathTo,
  placeOf,
  selectedArt,
  visibleArt,
  type Art,
  type Box,
  type Guide,
  type ImageLayer,
  type Place,
  type ShapeLayer,
} from "../core/document";
import type { ShapeKind } from "../core/art";
import { newContext, type Context } from "../core/canvas";
import { GlPainter } from "../core/product-gl";
import { StillLayers } from "../core/draw";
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
} from "../core/geometry";
import { ProductPainter, loadPhoto, type Camera, type Photo } from "../core/product";
import { GRID_MM, snap, targetsOf, type Targets } from "../core/snapping";
import { distanceTo } from "../core/pixels";
import { flatten, nodesInPlace, pulled, corner, type Node, type NodePart } from "../core/path";
import { MAX_CROP, flatWarp, noCrop, withPixels } from "../core/settings";
import { boxMatrix, fromPart, moveControl, toPart, unwarpPoint, warpPoint } from "../core/warp";
import type { TemplateView } from "../core/template";
import { t } from "../texts";
import { areaOf, type Editor } from "./editor";
import type { NodeDrag, PenTool } from "./penTool";
import { areaBetween, type MaskKind, type PixelTools } from "./pixelTools";
import { LargePhotos, loadBitmap, photoKey, type LargePhoto } from "./photos";
import { loadImage } from "./previews";
import { linked } from "./signals";

export type StageMode = "flat" | "product";
export type StageTool =
  | "move"
  | "hand"
  | "text"
  | "shape"
  | "pen"
  | "crop"
  | "brush"
  | "eraser"
  | "wand"
  | "mask"
  | "retouch"
  | "warp";
// These work on one layer. A click selects it when none is selected.
const LAYER_TOOLS: StageTool[] = ["crop", "eraser", "wand", "mask", "retouch", "warp"];

// Limits the work for one picture on large screens.
const MAX_PIXELS = 1_400_000;
// With a graphics card.
const MOST_PIXELS = 4_200_000;
// After the last drawing.
const RESTS_AFTER_MS = 160;
// Before that, the pointer only passes a photo.
const POINTS_AFTER_MS = 60;
// The longest side of what is drawn while the large photo is on its way.
const ROUGH = 640;
// The least that a wheel turns at once, in pixels.
const WHEEL_STEP = 40;
// The part of the way that a zoom goes in each frame.
const GLIDE = 0.35;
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
  | { kind: "pan"; from: Point; center: Point }
  // With `copy` a copy is moved, and the layer stays.
  | {
      kind: "move";
      from: Point;
      start: Place;
      targets: Targets;
      moved: boolean;
      copy: boolean;
    }
  | { kind: "resize"; handle: Handle; start: Place; box: Box; targets: Targets; offset: Point }
  | { kind: "turn"; start: Place; box: Box }
  | { kind: "select"; from: Point; to: Point; kept: string[] }
  | { kind: "shape"; from: Point; start: Place; layer: ShapeLayer; drawn: boolean }
  | { kind: "crop"; handle: Handle; start: Place; layer: ImageLayer }
  // Points are millimeters: x, y, x, y.
  | {
      kind: "draw";
      tool: "brush" | "eraser" | "mask" | "retouch";
      points: number[];
      back: boolean;
      // The design shows it already.
      live: boolean;
    }
  // Pulls the handles out of the point that the pen made.
  | { kind: "pull"; from: Point; at: Point }
  | ({ kind: "node" } & NodeDrag)
  | { kind: "warp"; start: Place; layer: Art; index: number }
  | { kind: "guide"; axis: Guide["axis"]; index: number; start: Place }
  | { kind: "pinch"; distance: number; zoom: number };

const pathOf = (points: Point[]) => points.map(({ x, y }) => `${x},${y}`).join(" ");

// The arrow that shows where a handle goes, also when the layer is turned.
function cursorOf({ x, y }: Handle, rotation: number): string {
  const angle = (Math.atan2(y, x) * 180) / Math.PI + rotation;
  const turn = ((Math.round(angle / 45) % 4) + 4) % 4;
  return ["ew-resize", "nwse-resize", "ns-resize", "nesw-resize"][turn];
}

const roundPoint = ({ x, y }: Point): Point => ({ x: round(x), y: round(y) });

// The card has them, and they are large.
const closeAll = ({ base, mask, shading, surfaces }: Photo) =>
  [base, mask, shading, ...surfaces.flatMap((item) => [item.mask, item.displacement])].forEach(
    (picture) => picture instanceof ImageBitmap && picture.close(),
  );

const LINE_MM = 2;

function boxBetween(
  kind: ShapeKind,
  from: Point,
  to: Point,
  { shiftKey, altKey }: { shiftKey: boolean; altKey: boolean },
): Box {
  const [x, y] = [to.x - from.x, to.y - from.y];
  if (kind === "line") {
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

/**
 * The layers of one side, flat or on a photo of the product, and the pointer. The panels do the same with
 * inputs for the keyboard.
 */
export class Stage {
  private readonly editor: Editor;
  private readonly pixels: PixelTools;
  private readonly pen: PenTool;
  private frame: HTMLElement | undefined;
  private readonly canvas = signal<HTMLCanvasElement | undefined>(undefined);

  constructor(editor: Editor, pixels: PixelTools, pen: PenTool) {
    this.editor = editor;
    this.pixels = pixels;
    this.pen = pen;
  }

  readonly mode = signal<StageMode>("product");
  readonly tool = signal<StageTool>("move");
  // What the shape tool draws.
  readonly shapeKind = signal<ShapeKind>("rectangle");
  readonly grid = signal(false);
  readonly snapping = signal(true);
  // Space is held down.
  readonly panning = signal(false);
  readonly hand = computed(() => this.tool.value === "hand" || this.panning.value);

  // ---- The photo.

  // Of the shown side, until another one with that side is chosen.
  private readonly viewName = linked(
    () => this.editor.side.value?.view ?? "",
    (name) => name,
  );
  readonly view = computed(() => {
    const views = this.editor.template.value?.views ?? [];
    return views.find((view) => view.name === this.viewName.value) ?? views[0];
  });
  readonly surface = computed(() =>
    this.view.value?.surfaces.find((surface) => surface.side === this.editor.sideName.value),
  );
  readonly shownView = computed(() => (this.mode.value === "product" ? this.view.value?.name : ""));

  showView(view: TemplateView) {
    const shows = (side: string) => view.surfaces.some((surface) => surface.side === side);
    if (!shows(this.editor.sideName.value) && view.surfaces[0]) {
      this.editor.sideName.value = view.surfaces[0].side;
    }
    this.mode.value = "product";
    this.viewName.value = view.name;
  }

  // Somebody points at it.
  private expected: ReturnType<typeof setTimeout> | undefined;

  /** Loads the photo that the pointer rests on. */
  expectView(view: TemplateView | undefined) {
    clearTimeout(this.expected);
    const blank = this.editor.template.peek();
    if (!view || !blank) return;
    this.expected = setTimeout(
      () => this.photos.want(blank.id, view, this.editor.colorName.value),
      POINTS_AFTER_MS,
    );
  }

  private readonly photos = new LargePhotos(
    async (view, color, stop) => {
      const card = this.card.peek();
      const load = (url: string) => (card ? loadBitmap(url, stop) : loadImage(url));
      const photo = await loadPhoto(await this.editor.photoOf(view), color, load);
      if (!card || stop.aborted) return photo;
      await card.take(photo);
      closeAll(photo);
      return photo;
    },
    (photo) => {
      this.card.peek()?.drop(photo);
      closeAll(photo);
    },
  );
  private readonly large = signal<LargePhoto | undefined>(undefined);
  private readonly photo = computed(() => {
    const [blank, view, large] = [this.editor.template.value, this.view.value, this.large.value];
    if (!blank || !view) return undefined;
    const color = this.editor.colorName.value;
    return {
      large: large?.key === photoKey(blank.id, view, color) ? large : undefined,
      small: this.editor.photos.get(blank.id, view, color),
    };
  });
  private showPhoto() {
    const [blank, view] = [this.editor.template.value, this.view.value];
    const color = this.editor.colorName.value;
    untracked(() => {
      this.large.value = blank && view && this.photos.show(blank.id, view, color);
    });
  }
  readonly failure = computed(
    () =>
      this.photo.value?.large?.error.value?.message ||
      this.editor.previews.failure.value ||
      this.editor.fonts.failure.value,
  );

  // ---- The camera. The world has millimeters in the flat mode, and pixels of the photo in the
  // other one.

  private readonly size = signal({ width: 0, height: 0 });
  // Millimeters to the world.
  private readonly toWorld = computed<Matrix>(() => {
    const surface = this.surface.value;
    return this.mode.value === "product" && surface
      ? toPhoto(surface.corners, this.editor.area.value)
      : { a: 1, b: 0, c: 0, d: 1, e: 0, f: 0 };
  });
  // The part of the world that is shown without zoom.
  private readonly home = computed(() => {
    const { width, height } = this.editor.area.value;
    const view = this.view.value;
    if (this.mode.value === "flat" || !view) {
      const size = Math.max(width, height) * 1.12;
      return { x: width / 2, y: height / 2, width: size, height: size };
    }
    const surface = this.surface.value;
    const xs = surface?.corners.map((point) => point.x) ?? [0, view.width];
    const ys = surface?.corners.map((point) => point.y) ?? [0, view.height];
    const [left, right] = [Math.max(0, Math.min(...xs)), Math.min(view.width, Math.max(...xs))];
    const [top, bottom] = [Math.max(0, Math.min(...ys)), Math.min(view.height, Math.max(...ys))];
    // The print area with some of the product around it.
    const size = Math.min(Math.max(right - left, bottom - top) * 1.4, view.width, view.height);
    const within = (at: number, whole: number) =>
      Math.min(Math.max(at, size / 2), whole - size / 2);
    return {
      x: within((left + right) / 2, view.width),
      y: within((top + bottom) / 2, view.height),
      width: size,
      height: size,
    };
  });
  readonly zoom = linked(
    () => this.home.value,
    () => 1,
  );
  private readonly center = linked(
    () => this.home.value,
    ({ x, y }): Point => ({ x, y }),
  );
  // Screen pixels for a unit of the world.
  private readonly scale = computed(() => {
    const { width, height } = this.size.value;
    const home = this.home.value;
    return Math.min(width / home.width, height / home.height) * this.zoom.value;
  });
  private readonly origin = computed<Point>(() => {
    const { width, height } = this.size.value;
    const { x, y } = this.center.value;
    return { x: width / 2 - x * this.scale.value, y: height / 2 - y * this.scale.value };
  });
  // Millimeters to the screen.
  private readonly toScreen = computed<Matrix>(() => {
    const { a, b, c, d, e, f } = this.toWorld.value;
    const scale = this.scale.value;
    const { x, y } = this.origin.value;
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
    const { a, b, c, d } = this.toScreen.value;
    return 1 / Math.max(Math.sqrt(Math.abs(a * d - b * c)), 1e-6);
  });

  private gliding: { zoom: number; frame: number } | undefined;

  /** Zooms within a few frames, so that the eye can follow. */
  glideBy(factor: number, at?: Point) {
    const zoom = (this.gliding?.zoom ?? this.zoom.value) * factor;
    const goal = Math.min(Math.max(zoom, MIN_ZOOM), MAX_ZOOM);
    this.stopGliding();
    const step = () => {
      const left = goal / this.zoom.value;
      const near = Math.abs(Math.log(left)) < 0.01;
      batch(() => this.zoomBy(near ? left : left ** GLIDE, at));
      this.gliding = near ? undefined : { zoom: goal, frame: requestAnimationFrame(step) };
    };
    this.gliding = { zoom: goal, frame: requestAnimationFrame(step) };
  }

  private stopGliding() {
    if (this.gliding) cancelAnimationFrame(this.gliding.frame);
    this.gliding = undefined;
  }

  // `at` stays where it is, on the screen.
  zoomTo(zoom: number, at?: Point) {
    this.stopGliding();
    this.zoomBy(zoom / this.zoom.value, at);
  }

  private zoomBy(factor: number, at?: Point) {
    const zoom = this.zoom.value * factor;
    const next = Math.min(Math.max(zoom, MIN_ZOOM), MAX_ZOOM);
    const { width, height } = this.size.value;
    const point = at ?? { x: width / 2, y: height / 2 };
    const before = this.worldAt(point);
    this.zoom.value = next;
    const after = this.worldAt(point);
    const { x, y } = this.center.value;
    this.center.value = { x: x + before.x - after.x, y: y + before.y - after.y };
  }

  fit() {
    this.stopGliding();
    this.zoom.value = 1;
    this.center.value = this.home.value;
  }

  private worldAt({ x, y }: Point): Point {
    const origin = this.origin.value;
    return { x: (x - origin.x) / this.scale.value, y: (y - origin.y) / this.scale.value };
  }

  // ---- What is above the picture.

  readonly overlay = computed(() => {
    const matrix = this.toScreen.value;
    const area = this.editor.area.value;
    const at = (x: number, y: number) => apply(matrix, { x, y });
    const line = (axis: "x" | "y", value: number) => {
      const [from, to] =
        axis === "x"
          ? [at(value, 0), at(value, area.height)]
          : [at(0, value), at(area.width, value)];
      return { x1: from.x, y1: from.y, x2: to.x, y2: to.y };
    };
    const grid: string[] = [];
    if (this.grid.value) {
      for (const [axis, length] of [["x", area.width] as const, ["y", area.height] as const]) {
        for (let value = GRID_MM; value < length; value += GRID_MM) {
          const { x1, y1, x2, y2 } = line(axis, value);
          grid.push(`M${x1} ${y1}L${x2} ${y2}`);
        }
      }
    }
    return {
      area: pathOf([at(0, 0), at(area.width, 0), at(area.width, area.height), at(0, area.height)]),
      grid: grid.join(""),
      line,
    };
  });
  private readonly guides = computed(() => this.editor.place.value.guides);
  readonly guideLines = computed(() => {
    const { line } = this.overlay.value;
    return this.guides.value.map((guide) => line(guide.axis, guide.at));
  });
  readonly snapped = computed(() => {
    const { line } = this.overlay.value;
    return this.snapLines.value.map((item) => line(item.axis, item.at));
  });

  private readonly snapLines = signal<Guide[]>([]);

  readonly selected = computed(() => {
    const matrix = this.toScreen.value;
    const box = this.editor.box.value;
    if (!box) return undefined;
    const images = this.editor.selectedArt.value;
    const screen = (point: Point) => apply(matrix, point);
    const top = screen(pointOf(box, 0, -1));
    const middle = screen(box);
    const length = Math.hypot(top.x - middle.x, top.y - middle.y) || 1;
    // Always upwards from the box, also when it is very small.
    const [upX, upY] =
      length > 1 ? [(top.x - middle.x) / length, (top.y - middle.y) / length] : [0, -1];
    const cropping = this.tool.value === "crop" && this.editor.single.value?.type === "image";
    const editable =
      !this.editor.readOnly.value &&
      !this.editor.locked.value &&
      !this.hand.value &&
      (this.tool.value === "move" || cropping);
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
            cursor: cursorOf(handle, box.rotation),
          }))
        : [],
      editable,
      turns: editable && !cropping,
    };
  });

  // Numbers beside the selection, as the panel waits for the end of the drag.
  readonly badge = computed(() => {
    const drag = this.drag.value;
    const box = this.editor.box.value;
    if (!box || !drag || !this.editor.dragging.value) return undefined;
    const matrix = this.toScreen.value;
    const points = corners(box).map((point) => apply(matrix, point));
    const x = (Math.min(...points.map((p) => p.x)) + Math.max(...points.map((p) => p.x))) / 2;
    const below = Math.max(...points.map((point) => point.y)) + 24;
    const y = Math.min(below, this.size.value.height - 12);
    const mm = (value: number) => value.toFixed(1);
    switch (drag.kind) {
      case "move":
        return { x, y, text: `${mm(box.x)} · ${mm(box.y)} mm` };
      case "resize":
      case "crop":
        return { x, y, text: `${mm(box.width)} × ${mm(box.height)} mm` };
      case "turn":
        return { x, y, text: `${mm(box.rotation)}°` };
      default:
        return undefined;
    }
  });

  // What a click would select.
  private readonly over = computed(() => {
    const at = this.pointer.value;
    if (!at || this.drag.value || this.hand.value || this.tool.value !== "move") return "";
    return this.layerAt(this.mm(at), false) ?? "";
  });
  readonly hovered = computed(() => {
    const id = this.over.value;
    if (!id || this.editor.selection.value.includes(id)) return [];
    const matrix = this.toScreen.value;
    return selectedArt(this.editor.place.value.layers, [id]).map((layer) =>
      pathOf(corners(layer).map((point) => apply(matrix, point))),
    );
  });
  readonly overLayer = computed(() => !!this.over.value);

  // The whole picture while it is cropped, as a transform of a square with a side of 1.
  readonly cropped = computed(() => {
    const layer = this.editor.single.value;
    if (this.tool.value !== "crop" || layer?.type !== "image") return undefined;
    const own = contentMatrix(layer);
    const matrix = this.toScreen.value;
    const [zero, x, y] = [
      { x: 0, y: 0 },
      { x: 1, y: 0 },
      { x: 0, y: 1 },
    ].map((point) => apply(matrix, apply(own, point)));
    const values = [x.x - zero.x, x.y - zero.y, y.x - zero.x, y.y - zero.y, zero.x, zero.y];
    return {
      url: this.editor.previews.get(layer.pictureId)?.src,
      transform: `matrix(${values.join(" ")})`,
    };
  });

  // What is being drawn. It becomes a part of the design when the pointer is let go.
  readonly line = computed(() => {
    const drag = this.drag.value;
    if (drag?.kind !== "draw" || drag.live) return undefined;
    const matrix = this.toScreen.value;
    const screen = (points: number[]) =>
      points.flatMap((x, at) => (at % 2 ? [] : [apply(matrix, { x, y: points[at + 1] })]));
    if (drag.tool === "mask") {
      const kind = this.pixels.maskKind.value;
      return { shape: pathOf(screen(kind === "lasso" ? drag.points : this.areaPath(drag.points))) };
    }
    const points = screen(drag.points);
    // A line without length would not be seen.
    const [first] = points;
    return {
      path: pathOf(points.length > 1 ? points : [first, { x: first.x + 0.01, y: first.y }]),
      width: this.pixels.size.value / this.mmPerPixel.value,
      color:
        drag.tool === "brush"
          ? this.pixels.brushColor()
          : drag.back
            ? "#2e7d32"
            : drag.tool === "retouch"
              ? "#6b8afd"
              : "#ffffff",
      opacity: drag.tool === "brush" ? this.pixels.opacity.value : 0.6,
    };
  });

  // The corners of a rectangle along the edges of the layer, or points of an ellipse in it.
  private areaPath(points: number[]): number[] {
    const layer = this.editor.single.value;
    if (!layer) return [];
    const from = { x: points[0], y: points[1] };
    const to = { x: points.at(-2)!, y: points.at(-1)! };
    const { x, y, width, height } = areaBetween(layer, from, to);
    const count = this.pixels.maskKind.value === "ellipse" ? 48 : 4;
    const reach = count === 4 ? Math.SQRT1_2 : 0.5;
    return Array.from({ length: count }, (_, index) => {
      const angle = ((index + 0.5) / count) * 2 * Math.PI;
      const point = fromPart(layer, {
        x: x + width * (0.5 + Math.cos(angle) * reach),
        y: y + height * (0.5 + Math.sin(angle) * reach),
      });
      return [point.x, point.y];
    }).flat();
  }

  // ---- The points of the pen, and of a warp.

  private toDots(nodes: Node[], ends: boolean) {
    const matrix = this.toScreen.value;
    return nodes.map((node, index) => {
      const at = apply(matrix, node.at);
      const parts: NodePart[] = ["before", "after"];
      const handles = parts
        .map((part) => ({ ...apply(matrix, node[part]), name: `${index},${part}` }))
        .filter(({ x, y }) => ends && Math.hypot(x - at.x, y - at.y) > 1);
      return { ...at, name: `${index},at`, handles };
    });
  }

  readonly penLine = computed(() => {
    if (this.tool.value !== "pen") return undefined;
    const matrix = this.toScreen.value;
    const screen = (points: number[]) =>
      pathOf(points.flatMap((x, at) => (at % 2 ? [] : [apply(matrix, { x, y: points[at + 1] })])));
    if (this.pen.drawing.value) {
      const nodes = this.pen.nodes.value;
      const pointer = this.pointer.value;
      // To where the next point would be.
      const next = pointer && !this.drag.value ? [corner(this.mm(pointer))] : [];
      return {
        line: screen(flatten([...nodes, ...next], false)),
        dots: this.toDots(nodes, true),
      };
    }
    const layer = this.pen.path.value;
    if (!layer) return undefined;
    const nodes = nodesInPlace(layer);
    return {
      line: screen(flatten(nodes, layer.shape.path!.closed)),
      dots: this.toDots(nodes, true),
    };
  });

  readonly net = computed(() => {
    const layer = this.editor.single.value;
    if (this.tool.value !== "warp" || !layer) return undefined;
    const warp = layer.warp ?? flatWarp;
    const own = boxMatrix(layer);
    const matrix = this.toScreen.value;
    const screen = (point: Point) => apply(matrix, apply(own, point));
    const lines: string[] = [];
    for (let line = 0; line <= 3; line++) {
      const steps = Array.from({ length: 25 }, (_, step) => step / 24);
      lines.push(pathOf(steps.map((at) => screen(warpPoint(warp, { x: at, y: line / 3 })))));
      lines.push(pathOf(steps.map((at) => screen(warpPoint(warp, { x: line / 3, y: at })))));
    }
    const dots = Array.from({ length: 16 }, (_, index) => ({
      ...screen({ x: warp[index * 2], y: warp[index * 2 + 1] }),
      index,
      corner: index % 3 === 0 && [0, 1, 4, 5].includes(index / 3),
    }));
    return { lines, dots: this.editor.readOnly.value || this.editor.locked.value ? [] : dots };
  });

  // Where a copy comes from.
  readonly source = computed(() => {
    if (this.tool.value !== "retouch") return undefined;
    const pointer = this.pointer.value;
    const at = this.pixels.sourceAt(pointer && this.mm(pointer));
    return at && apply(this.toScreen.value, at);
  });

  // How large the brush is, under the pointer.
  private readonly pointer = signal<Point | undefined>(undefined);
  readonly cursor = computed(() => {
    const at = this.pointer.value;
    if (!at || this.hand.value || !["brush", "eraser", "retouch"].includes(this.tool.value)) {
      return undefined;
    }
    return { ...at, radius: this.pixels.size.value / 2 / this.mmPerPixel.value };
  });

  private readonly leave = () => {
    this.pointer.value = undefined;
  };

  readonly marquee = computed(() => {
    const drag = this.drag.value;
    if (drag?.kind !== "select") return undefined;
    const [a, b] = [drag.from, drag.to];
    return {
      x: Math.min(a.x, b.x),
      y: Math.min(a.y, b.y),
      width: Math.abs(a.x - b.x),
      height: Math.abs(a.y - b.y),
    };
  });

  readonly rulers = computed(() => {
    if (this.mode.value !== "flat") return undefined;
    const { a, e, f } = this.toScreen.value;
    const { width, height } = this.size.value;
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

  /** Draws into the canvas from now on. Returns what stops it. */
  start(frame: HTMLElement, canvas: HTMLCanvasElement): () => void {
    this.frame = frame;
    this.canvas.value = canvas;
    const card = GlPainter.make(() => (this.card.value = undefined));
    this.card.value = card;
    this.editor.sources.cache.reads = !card;
    const observer = new ResizeObserver(([entry]) => {
      this.bounds = undefined;
      const { width, height } = entry.contentRect;
      this.size.value = { width: Math.round(width), height: Math.round(height) };
    });
    observer.observe(frame);
    const listening = new AbortController();
    const { signal: until } = listening;
    // Not with React, whose wheel events cannot be stopped from scrolling the page.
    frame.addEventListener("wheel", this.wheel, { signal: until, passive: false });
    frame.addEventListener("pointerdown", this.down, { signal: until });
    frame.addEventListener("pointermove", this.move, { signal: until });
    frame.addEventListener("pointerup", this.up, { signal: until });
    frame.addEventListener("pointercancel", this.lost, { signal: until });
    frame.addEventListener("pointerleave", this.leave, { signal: until });
    frame.addEventListener("dblclick", this.enter, { signal: until });
    const stops = [
      () => listening.abort(),
      effect(() => {
        // Another card has none of the photos.
        void this.card.value;
        return () => this.photos.clear();
      }),
      effect(() => {
        void this.card.value;
        this.showPhoto();
      }),
      effect(() => this.drawSoon()),
      // Another side has other places, and another tool ends the path.
      effect(() => {
        void this.editor.sideName.value;
        untracked(() => this.pen.clear());
      }),
      effect(() => {
        if (this.tool.value !== "pen") untracked(() => this.pen.finish(false));
      }),
    ];
    return () => {
      observer.disconnect();
      stops.forEach((stop) => stop());
      this.stopGliding();
      clearTimeout(this.expected);
      this.card.value = undefined;
      card?.close();
    };
  }

  private readonly card = signal<GlPainter | undefined>(undefined);
  private flat: Context | undefined;
  private readonly still = new StillLayers();
  // Another one whenever the same layers may look different.
  private readonly looks = computed(() => {
    const { subjects, previews, fonts, adjusting } = this.editor;
    return [previews.all, fonts.loaded.value, subjects.found.value, adjusting.value];
  });

  // Once for each picture of the screen, however often something changes in between.
  private drawSoon() {
    // What is read here draws again. The drawing itself comes later.
    this.editor.sources.cache.rough = this.editor.adjusting.value;
    const draw = this.drawing();
    if (!draw) return;
    const frame = requestAnimationFrame(() => draw(false));
    const rest = setTimeout(() => draw(true), RESTS_AFTER_MS);
    return () => {
      cancelAnimationFrame(frame);
      clearTimeout(rest);
    };
  }

  private painted: ProductPainter | undefined;
  private readonly rough = newContext(1, 1);
  private roughPainter: ProductPainter | undefined;

  // The small photo, for the moment until the large one is there. Few pixels, so that it takes no time.
  private drawRough(
    canvas: HTMLCanvasElement,
    camera: Camera,
    photo: Photo | undefined,
    paint: (painter: ProductPainter, camera: Camera) => void,
  ) {
    const context = canvas.getContext("2d")!;
    context.resetTransform();
    context.clearRect(0, 0, canvas.width, canvas.height);
    if (!photo) return;
    if (this.roughPainter?.photo !== photo) this.roughPainter = new ProductPainter(photo);
    const part = Math.min(1, ROUGH / Math.max(canvas.width, canvas.height));
    this.rough.canvas.width = Math.ceil(canvas.width * part);
    this.rough.canvas.height = Math.ceil(canvas.height * part);
    paint(this.roughPainter, {
      scale: camera.scale * part,
      x: camera.x * part,
      y: camera.y * part,
    });
    context.imageSmoothingQuality = "high";
    context.scale(1 / part, 1 / part);
    context.drawImage(this.rough.canvas, 0, 0);
    context.resetTransform();
  }

  // Undefined when there is nothing to draw yet.
  private drawing(): ((rests: boolean) => void) | undefined {
    const { width, height } = this.size.value;
    const canvas = this.canvas.value;
    const color = this.editor.color.value;
    if (!canvas || width === 0 || height === 0 || !color) return;
    const density = Math.min(
      window.devicePixelRatio || 1,
      Math.sqrt((this.card.value ? MOST_PIXELS : MAX_PIXELS) / (width * height)),
    );
    const size = { width: Math.round(width * density), height: Math.round(height * density) };
    const fit = () => {
      if (canvas.width !== size.width) canvas.width = size.width;
      if (canvas.height !== size.height) canvas.height = size.height;
    };
    const sources = this.editor.sources;
    if (this.mode.value === "product") {
      const painter = this.photo.value?.large?.painter.value;
      const small = this.photo.value?.small;
      const { x, y } = this.origin.value;
      const camera = { scale: this.scale.value * density, x: x * density, y: y * density };
      const template = this.editor.template.value;
      const { document } = this.editor.work.value;
      const printOf = (name: string) => {
        const side = template?.sides.find((item) => item.name === name);
        return side && { area: areaOf(side), layers: placeOf(document, name).layers };
      };
      // Read now, so that a change of them draws again.
      const prints = new Map(template?.sides.map(({ name }) => [name, printOf(name)]));
      const print = (name: string) => prints.get(name);
      const card = this.card.value;
      const side = this.editor.sideName.value;
      const stamp = this.looks.value;
      return (rests) => {
        fit();
        const moment = { stamp, rests };
        // The canvas shows what another one has drawn.
        if (this.painted !== painter) painter?.forget();
        this.painted = painter;
        if (!painter) {
          if (rests) return;
          this.drawRough(canvas, camera, small, (rough, camera) =>
            rough.paint(this.rough.canvas, camera, color, print, sources),
          );
          return;
        }
        if (card) {
          card.paint(canvas, painter.photo, camera, color, print, sources, moment);
          return;
        }
        painter.paint(canvas, camera, color, print, sources, moment);
        if (rests) painter.prepare(side);
      };
    }
    const { a, b, c, d, e, f } = this.toScreen.value;
    const area = this.editor.area.value;
    const { layers } = this.editor.place.value;
    const looks = this.looks.value;
    return (rests) => {
      fit();
      this.painted = undefined;
      const context = canvas.getContext("2d")!;
      // Alone first: layers blend with each other and not with the product, as in the print.
      const flat = (this.flat ??= newContext(1, 1));
      if (flat.canvas.width !== size.width) flat.canvas.width = size.width;
      if (flat.canvas.height !== size.height) flat.canvas.height = size.height;
      flat.resetTransform();
      flat.clearRect(0, 0, size.width, size.height);
      flat.imageSmoothingQuality = rests ? "high" : "low";
      flat.save();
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
      flat.beginPath();
      flat.rect(0, 0, area.width, area.height);
      flat.clip();
      this.still.draw(flat, layers, sources, looks);
      flat.restore();
      context.save();
      context.resetTransform();
      context.clearRect(0, 0, size.width, size.height);
      context.restore();
      context.fillStyle = color.hex;
      context.fillRect(0, 0, area.width, area.height);
      context.resetTransform();
      context.drawImage(flat.canvas, 0, 0);
    };
  }

  // ---- The pointer.

  private readonly drag = signal<Drag | undefined>(undefined);
  private readonly pointers = new Map<number, Point>();

  // Escape.
  cancel(): boolean {
    const drag = this.drag.value;
    if (!drag) return false;
    if (drag.kind === "select") this.editor.select(drag.kept);
    this.editor.preview(undefined);
    this.snapLines.value = [];
    this.drag.value = undefined;
    return true;
  }

  private bounds: DOMRect | undefined;

  private at(event: { clientX: number; clientY: number }): Point {
    // Asking for it each time would stop the page to compute where everything is.
    const bounds = (this.bounds ??= this.frame!.getBoundingClientRect());
    return { x: event.clientX - bounds.left, y: event.clientY - bounds.top };
  }

  private readonly mm = (point: Point) => applyInverse(this.toScreen.value, point);

  private readonly wheel = (event: WheelEvent) => {
    event.preventDefault();
    // Firefox counts lines.
    const unit = event.deltaMode === WheelEvent.DOM_DELTA_LINE ? 33 : 1;
    const [deltaX, deltaY] = [event.deltaX * unit, event.deltaY * unit];
    if (event.ctrlKey || event.metaKey) {
      const factor = Math.exp(-deltaY / 300);
      // A wheel has steps, and a touchpad sends many small numbers.
      if (Math.abs(deltaY) < WHEEL_STEP) this.zoomTo(this.zoom.value * factor, this.at(event));
      else this.glideBy(factor, this.at(event));
      return;
    }
    const [x, y] = event.shiftKey ? [deltaY, 0] : [deltaX, deltaY];
    const { x: left, y: top } = this.center.value;
    this.center.value = { x: left + x / this.scale.value, y: top + y / this.scale.value };
  };

  private readonly down = (event: PointerEvent) => batch(() => this.onDown(event));
  private readonly move = (event: PointerEvent) => batch(() => this.onMove(event));
  private readonly up = (event: PointerEvent) => batch(() => this.onUp(event));

  private onDown(event: PointerEvent) {
    this.bounds = undefined;
    const at = this.at(event);
    this.frame!.setPointerCapture(event.pointerId);
    this.pointers.set(event.pointerId, at);
    if (this.pointers.size === 2) {
      this.cancel();
      this.drag.value = { kind: "pinch", distance: this.spread(), zoom: this.zoom.value };
      return;
    }
    if (this.pointers.size > 2 || event.button > 1) return;
    event.preventDefault();
    if (this.hand.value || event.button === 1) {
      this.drag.value = { kind: "pan", from: at, center: this.center.value };
      return;
    }
    const start = this.editor.place.value;
    const { handle, guide, ruler, node, control } = (event.target as SVGElement).dataset;
    const box = this.editor.box.value;
    if (ruler || guide) {
      if (this.editor.readOnly.value) return;
      const axis = ruler ? (ruler as Guide["axis"]) : start.guides[Number(guide)].axis;
      const index = ruler ? start.guides.length : Number(guide);
      this.drag.value = { kind: "guide", axis, index, start };
    } else if (this.tool.value === "pen") {
      this.beginPen(event, at, node);
    } else if (control) {
      const layer = this.editor.single.value;
      if (layer) this.drag.value = { kind: "warp", start, layer, index: Number(control) };
    } else if (handle && this.tool.value === "crop") {
      const layer = this.editor.single.value;
      if (layer?.type !== "image") return;
      const [x, y] = handle.split(",").map(Number) as [Handle["x"], Handle["y"]];
      this.drag.value = { kind: "crop", handle: { x, y }, start, layer };
    } else if (handle === "turn" && box) {
      this.drag.value = { kind: "turn", start, box };
    } else if (handle && box) {
      const [x, y] = handle.split(",").map(Number) as [Handle["x"], Handle["y"]];
      const corner = pointOf(box, x, y);
      const from = this.mm(at);
      this.drag.value = {
        kind: "resize",
        handle: { x, y },
        start,
        box,
        targets: this.targets(),
        offset: { x: corner.x - from.x, y: corner.y - from.y },
      };
    } else if (this.tool.value === "text") {
      // It is typed in the panel, and the next click selects again.
      void this.editor.addText(roundPoint(this.mm(at)));
      this.tool.value = "move";
    } else if (this.tool.value === "shape") {
      if (this.editor.readOnly.value) return;
      const layer = this.editor.makeShape(this.shapeKind.value);
      this.drag.value = { kind: "shape", from: at, start, layer, drawn: false };
    } else if (this.tool.value !== "move") {
      this.beginPixels(event, this.mm(at));
    } else {
      this.pick(event, at);
    }
  }

  private beginPen(event: PointerEvent, at: Point, name: string | undefined) {
    if (this.editor.readOnly.value) return;
    const point = this.mm(at);
    const { pen } = this;
    const [index, part] = name?.split(",") ?? [];
    if (pen.drawing.value) {
      if (index === "0" && pen.nodes.value.length > 1) pen.finish(true);
      else if (pen.add(point)) this.drag.value = { kind: "pull", from: at, at: point };
      return;
    }
    const layer = pen.path.value;
    if (layer && name) {
      if (event.altKey && part === "at") {
        pen.remove(Number(index));
        return;
      }
      const start = this.editor.place.value;
      const which = { index: Number(index), part: part as NodePart };
      this.drag.value = { kind: "node", start, layer, ...which };
      return;
    }
    if (pen.split(point, 6 * this.mmPerPixel.value)) return;
    if (pen.purpose.value === "mask" && !this.pixels.target()) return;
    if (pen.add(point)) this.drag.value = { kind: "pull", from: at, at: point };
  }

  // Alt brings back with the eraser and the wand.
  private beginPixels(event: PointerEvent, point: Point) {
    const tool = this.tool.value;
    if (this.editor.readOnly.value) return;
    // These have handles for the rest.
    const selects = tool === "crop" || tool === "warp";
    if (LAYER_TOOLS.includes(tool) && (!this.editor.single.value || selects)) {
      const hit = this.layerAt(point, true);
      if (hit) this.editor.select([hit]);
      // The first click only selects. The next one is meant for the layer.
      if (selects) {
        if (hit && tool === "crop" && this.editor.single.value?.type !== "image") {
          this.editor.failure.value = t("Only pictures can be cropped. For others use a mask.");
        }
        return;
      }
      if (hit) return;
    }
    if (tool === "wand") {
      this.pixels.wand(point, event.altKey);
      return;
    }
    if (tool === "retouch" && event.altKey) {
      this.pixels.takeFrom(point);
      return;
    }
    if (tool !== "brush" && tool !== "eraser" && tool !== "mask" && tool !== "retouch") return;
    if (tool !== "brush" && !this.pixels.target()) return;
    const back = tool === "eraser" && (event.altKey || this.pixels.restore.value);
    this.showLine({ kind: "draw", tool, points: [point.x, point.y], back, live: false });
  }

  private showLine(drag: Extract<Drag, { kind: "draw" }>) {
    const { tool, points, back } = drag;
    const place = tool === "mask" ? undefined : this.pixels.liveLine(tool, points, back);
    this.editor.preview(place);
    this.drag.value = { ...drag, live: !!place };
  }

  private dragCrop({ handle, start, layer }: Extract<Drag, { kind: "crop" }>, at: Point) {
    const { x, y } = applyInverse(contentMatrix(layer), this.mm(at));
    const crop = { ...(layer.crop ?? noCrop) };
    const cut = (value: number, other: number) =>
      Math.round(Math.min(Math.max(value, 0), MAX_CROP - other) * 1e4) / 1e4;
    if (handle.x < 0) crop.left = cut(x, crop.right);
    if (handle.x > 0) crop.right = cut(1 - x, crop.left);
    if (handle.y < 0) crop.top = cut(y, crop.bottom);
    if (handle.y > 0) crop.bottom = cut(1 - y, crop.top);
    this.editor.preview(commands.cropTo(start, layer.id, crop, this.editor.area.value));
  }

  private finishLine({ tool, points, back }: Extract<Drag, { kind: "draw" }>) {
    this.editor.preview(undefined);
    if (tool === "brush") this.pixels.brush(points);
    else if (tool === "eraser") this.pixels.erase(points, back);
    else if (tool === "retouch") this.pixels.retouch(points);
    else if (this.pixels.maskKind.value === "lasso") this.pixels.lasso(points);
    else {
      const from = { x: points[0], y: points[1] };
      const to = { x: points.at(-2)!, y: points.at(-1)! };
      this.pixels.maskArea(this.pixels.maskKind.value as Exclude<MaskKind, "lasso">, from, to);
    }
  }

  // The topmost picture under the pointer, or a frame to select several.
  private pick(event: PointerEvent, at: Point) {
    const add = event.shiftKey;
    const hit = this.layerAt(this.mm(at), event.ctrlKey || event.metaKey);
    const selection = this.editor.selection.value;
    if (!hit) {
      const kept = add ? selection : [];
      this.editor.select(kept);
      this.drag.value = { kind: "select", from: at, to: at, kept };
      return;
    }
    if (add) {
      const rest = selection.filter((id) => id !== hit);
      this.editor.select(rest.length < selection.length ? rest : [...selection, hit]);
      if (rest.length < selection.length) return;
    } else if (!selection.includes(hit)) {
      this.editor.select([hit]);
    }
    if (this.editor.readOnly.value || this.editor.locked.value) return;
    this.drag.value = { ...this.toMove(), from: at, moved: false, copy: event.altKey };
  }

  private toMove() {
    return { kind: "move", start: this.editor.place.value, targets: this.targets() } as const;
  }

  // `inside` takes the picture itself and not its group.
  private layerAt(point: Point, inside: boolean): string | undefined {
    const { layers } = this.editor.place.value;
    const hit = visibleArt(layers)
      .reverse()
      .find((layer) => this.isAt(layer, point) && !isLocked(layers, layer.id));
    if (!hit) return undefined;
    const path = pathTo(layers, hit.id).map((layer) => layer.id);
    const selection = this.editor.selection.value;
    return inside ? hit.id : (path.find((id) => selection.includes(id)) ?? path[0]);
  }

  // A paint layer covers the whole area, but only its strokes can be clicked.
  private isAt(layer: Art, point: Point): boolean {
    if (!layer.warp && !contains(layer, point)) return false;
    if (layer.warp) {
      const from = unwarpPoint(layer.warp, applyInverse(boxMatrix(layer), point));
      if (from.x < 0 || from.y < 0 || from.x > 1 || from.y > 1) return false;
    }
    if (layer.type !== "paint") return true;
    const { paint } = layer;
    const { x, y } = toPart(layer, point);
    return paint.strokes.some(
      (stroke) =>
        !stroke.erase &&
        distanceTo(stroke.points, x * paint.width, y * paint.height) <= stroke.size / 2 + 1,
    );
  }

  private readonly enter = (event: MouseEvent) => {
    if (this.tool.value === "pen") {
      const [index, part] = (event.target as SVGElement).dataset["node"]?.split(",") ?? [];
      if (part === "at") this.pen.toggle(Number(index));
      return;
    }
    if (this.tool.value !== "move") return;
    const at = this.at(event);
    const hit = this.hand.value ? undefined : this.layerAt(this.mm(at), true);
    if (!hit) return;
    this.editor.select([hit]);
    if (this.editor.single.value?.type === "text") this.editor.textToType.value = hit;
  };

  private targets(): Targets {
    const moving = new Set(this.editor.selectedArt.value.map((image) => image.id));
    return targetsOf(this.editor.place.value, this.editor.area.value, moving);
  }

  private spread(): number {
    const [a, b] = [...this.pointers.values()];
    return Math.hypot(a.x - b.x, a.y - b.y) || 1;
  }

  private onMove(event: PointerEvent) {
    const at = this.at(event);
    if (event.pointerType !== "touch") this.pointer.value = at;
    if (!this.pointers.has(event.pointerId)) return;
    const before = this.pointers.get(event.pointerId)!;
    this.pointers.set(event.pointerId, at);
    const drag = this.drag.value;
    const snapping = this.snapping.value && !event.ctrlKey && !event.metaKey;
    switch (drag?.kind) {
      case "pan":
        this.center.value = {
          x: drag.center.x - (at.x - drag.from.x) / this.scale.value,
          y: drag.center.y - (at.y - drag.from.y) / this.scale.value,
        };
        break;
      case "pinch": {
        const [a, b] = [...this.pointers.values()];
        const middle = { x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 };
        const { x, y } = this.center.value;
        this.center.value = {
          x: x - (at.x - before.x) / 2 / this.scale.value,
          y: y - (at.y - before.y) / 2 / this.scale.value,
        };
        this.zoomTo((drag.zoom * this.spread()) / drag.distance, middle);
        break;
      }
      case "select":
        this.drag.value = { ...drag, to: at };
        this.editor.select([...new Set([...drag.kept, ...this.within(drag.from, at)])]);
        break;
      case "guide": {
        const { width, height } = this.editor.area.value;
        const value = round(this.mm(at)[drag.axis]);
        const inside = value >= 0 && value <= (drag.axis === "x" ? width : height);
        const guides = drag.start.guides.filter((_, index) => index !== drag.index);
        this.editor.preview({
          ...drag.start,
          guides: inside ? [...guides, { axis: drag.axis, at: value }] : guides,
        });
        break;
      }
      case "move":
        this.dragMove(drag, at, event.shiftKey, snapping);
        break;
      case "resize":
        this.dragResize(drag, at, event, snapping);
        break;
      case "shape":
        this.dragShape(drag, at, event);
        break;
      case "crop":
        this.dragCrop(drag, at);
        break;
      case "pull": {
        const far = Math.hypot(at.x - drag.from.x, at.y - drag.from.y) >= DRAG_PX;
        this.pen.changeLast(far ? pulled(drag.at, this.mm(at)) : corner(drag.at));
        break;
      }
      case "node":
        this.pen.drag(drag, this.mm(at), event.altKey);
        break;
      case "warp": {
        const { start, layer, index } = drag;
        const to = applyInverse(boxMatrix(layer), this.mm(at));
        const warp = moveControl(layer.warp ?? flatWarp, index, to);
        const change = (item: Art) => withPixels(item, { warp });
        this.editor.preview(commands.setArt(start, layer.id, change, this.editor.area.value));
        break;
      }
      case "draw": {
        // The pointer reports more places than the screen has frames.
        const all = event.getCoalescedEvents?.() ?? [];
        for (const one of all.length > 0 ? all : [event]) {
          const { x, y } = this.mm(this.at(one));
          drag.points.push(x, y);
        }
        this.showLine(drag);
        break;
      }
      case "turn": {
        const degrees = turnTowards(drag.box, this.mm(at)) - drag.box.rotation;
        const step = event.shiftKey ? Math.round(degrees / 15) * 15 : degrees;
        const { selection, area } = this.editor;
        this.editor.preview(
          commands.turnBy(drag.start, selection.value, drag.box, step, area.value),
        );
        break;
      }
    }
  }

  private dragMove(
    drag: Extract<Drag, { kind: "move" }>,
    at: Point,
    straight: boolean,
    snapping: boolean,
  ) {
    const far = Math.hypot(at.x - drag.from.x, at.y - drag.from.y) >= DRAG_PX;
    if (!drag.moved && !far) return;
    if (!drag.moved) {
      if (drag.copy) this.editor.duplicate();
      drag = { ...drag, ...this.toMove(), moved: true };
      this.drag.value = drag;
    }
    const [from, to] = [this.mm(drag.from), this.mm(at)];
    const by = { x: to.x - from.x, y: to.y - from.y };
    if (straight && Math.abs(by.x) >= Math.abs(by.y)) by.y = 0;
    else if (straight) by.x = 0;
    const ids = this.editor.selection.value;
    const area = this.editor.area.value;
    const bounds = boundsOf(this.artOf(drag.start));
    if (snapping && bounds) {
      const { left, right, top, bottom } = bounds;
      const moved = {
        left: left + by.x,
        right: right + by.x,
        top: top + by.y,
        bottom: bottom + by.y,
      };
      const hit = snap(moved, drag.targets, SNAP_PX * this.mmPerPixel.value, this.grid.value);
      by.x += hit.by.x;
      by.y += hit.by.y;
      this.snapLines.value = hit.lines;
    } else {
      this.snapLines.value = [];
    }
    this.editor.preview(commands.moveBy(drag.start, ids, by, area));
  }

  // Alt draws from the middle, and Shift with equal sides or in steps of 15 degrees.
  private dragShape(
    drag: Extract<Drag, { kind: "shape" }>,
    at: Point,
    keys: { shiftKey: boolean; altKey: boolean },
  ) {
    if (!drag.drawn && Math.hypot(at.x - drag.from.x, at.y - drag.from.y) < DRAG_PX) return;
    const [from, to] = [this.mm(drag.from), this.mm(at)];
    const layer = { ...drag.layer, ...boxBetween(drag.layer.shape.kind, from, to, keys) };
    this.drag.value = { ...drag, layer, drawn: true };
    this.editor.preview(commands.add(drag.start, [layer]));
  }

  private finishShape({ layer, from, drawn }: Extract<Drag, { kind: "shape" }>) {
    this.editor.preview(undefined);
    // A click without dragging makes one of a usual size.
    this.editor.addArt(
      drawn ? tidy(layer, this.editor.area.value) : { ...layer, ...roundPoint(this.mm(from)) },
    );
    this.tool.value = "move";
  }

  private artOf(place: Place) {
    const ids = new Set(this.editor.selectedArt.value.map((image) => image.id));
    return visibleArt(place.layers).filter((image) => ids.has(image.id));
  }

  private dragResize(
    drag: Extract<Drag, { kind: "resize" }>,
    at: Point,
    keys: { shiftKey: boolean; altKey: boolean },
    snapping: boolean,
  ) {
    const { box, handle, start, offset } = drag;
    const pointer = this.mm(at);
    pointer.x += offset.x;
    pointer.y += offset.y;
    this.snapLines.value = [];
    if (snapping && box.rotation === 0) {
      const { x, y } = pointer;
      const point = { left: x, right: x, top: y, bottom: y };
      const { by, lines } = snap(
        point,
        drag.targets,
        SNAP_PX * this.mmPerPixel.value,
        this.grid.value,
      );
      if (handle.x) pointer.x += by.x;
      if (handle.y) pointer.y += by.y;
      this.snapLines.value = lines.filter((line) => handle[line.axis] !== 0);
    }
    const options = { free: keys.shiftKey, centered: keys.altKey };
    const area = this.editor.area.value;
    const single = this.editor.single.value;
    if (single) {
      const { x, y, width, height } = resizeBox(box, handle, pointer, options);
      this.editor.preview(commands.setBox(start, single.id, { x, y, width, height }, area));
      return;
    }
    const resized = resizeBox(box, handle, pointer, { ...options, free: false });
    const origin = options.centered ? box : pointOf(box, -handle.x, -handle.y);
    const factor = resized.width / box.width;
    const ids = this.editor.selection.value;
    this.editor.preview(commands.scaleBy(start, ids, origin, factor, area));
  }

  // The outermost layers with a picture in the frame.
  private within(from: Point, to: Point): string[] {
    const { layers } = this.editor.place.value;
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

  private onUp(event: PointerEvent) {
    if (!this.pointers.delete(event.pointerId)) return;
    const drag = this.drag.value;
    this.drag.value = undefined;
    this.snapLines.value = [];
    if (drag?.kind === "shape") return this.finishShape(drag);
    if (drag?.kind === "draw") return this.finishLine(drag);
    const place = this.editor.place.value;
    if (!drag || !("start" in drag)) return;
    if (place === drag.start) return;
    const labels = {
      move: t("Move"),
      resize: t("Resize"),
      turn: t("Turn"),
      guide: t("Guide"),
      crop: t("Crop"),
      node: t("Bend the path"),
      warp: t("Warp"),
    };
    this.editor.commit(labels[drag.kind], place);
  }

  private readonly lost = (event: PointerEvent) => {
    if (this.pointers.delete(event.pointerId)) this.cancel();
  };
}
