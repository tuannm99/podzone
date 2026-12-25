import { batch, computed, effect, signal, untracked } from "@preact/signals-react";
import { colorsOfFill, newShape, newText, solid } from "../core/art";
import type { Shape, ShapeKind, Text } from "../core/art";
import * as commands from "../core/commands";
import {
  MAX_LAYERS,
  allLayers,
  emptyDocument,
  findLayer,
  fullSize,
  imageLayer,
  isImage,
  isLocked,
  placeOf,
  selectedArt,
  shapeLayer,
  textLayer,
  tooLarge,
  visibleArt,
  withPlace,
} from "../core/document";
import type {
  Art,
  Box,
  DesignDocument,
  ImageLayer,
  Layer,
  Place,
  ShapeLayer,
  Size,
  TextLayer,
} from "../core/document";
import type { Sources } from "../core/draw";
import { boundsOf, boxOf, coverage, dpiOf, fitBox, pointOf, round } from "../core/geometry";
import type { Point } from "../core/geometry";
import { current, go, push, startHistory } from "../core/history";
import { RasterCache } from "../core/raster";
import { noCrop } from "../core/settings";
import { sameName } from "../core/template";
import type { TemplateSide, TemplateView } from "../core/template";
import type { TextLayout } from "../core/text";
import { stretchOf } from "../core/warp";
import { nameOfPlace, nameOfShape } from "../names";
import { t } from "../texts";
import { Fonts } from "./fonts";
import { ChangedElsewhereError } from "./home";
import type { Blank, Home, Picture, Work } from "./home";
import { Subjects } from "./subjects";
import { asPng, importPsd, looksLikePsd } from "./importPicture";
import { SmallPhotos } from "./photos";
import { Previews } from "./previews";
import { Loader, linked, messageOf } from "./signals";

const SAVE_AFTER_MS = 1000;
// Steps of the same kind belong together when they follow each other this fast.
const RESTS_AFTER_MS = 200;
const MERGE_MS = 800;
// Links to photos are asked for again this long before they end.
const RENEW_BEFORE_MS = 5 * 60 * 1000;

export type SaveState = "saved" | "waiting" | "saving" | "failed" | "changed-elsewhere";
export type Task = "upload" | "generate" | "subject" | "product";

export const areaOf = (side: TemplateSide): Size => ({
  width: side.widthMm,
  height: side.heightMm,
});

// A pattern covers everything.
export const coverOf = (layer: Art, area: Size) =>
  layer.pattern ? "inside" : coverage(layer, area);

// A text is called like its beginning until somebody gives it another name.
const nameFor = (text: Text) => text.content.trim().replace(/\s+/g, " ").slice(0, 40);

// Guides are saved, but they change nothing that is printed.
function samePrint(a: Work, b: Work): boolean {
  if (a === b) return true;
  const sides = new Set([...Object.keys(a.document.places), ...Object.keys(b.document.places)]);
  return (
    a.templateId === b.templateId &&
    [...sides].every(
      (side) => placeOf(a.document, side).layers === placeOf(b.document, side).layers,
    )
  );
}

const nothing: Work = { templateId: "", document: emptyDocument };

function frameOf(art: Art[]) {
  if (art.length === 1) return art[0];
  const bounds = boundsOf(art);
  return bounds && boxOf(bounds);
}

/** Owns what is drawn for a product (PZEP-0028): its steps, what is selected, and saving. */
export class Editor {
  private readonly home: Home;
  readonly previews = new Previews();
  readonly fonts: Fonts;
  readonly subjects = new Subjects();
  readonly photos = new SmallPhotos((view) => this.photoOf(view));
  private readonly cache = new RasterCache(60_000_000, false);
  // What the layers are drawn with.
  readonly sources: Sources;

  constructor(home: Home, fonts = new Fonts()) {
    this.home = home;
    this.fonts = fonts;
    const { get } = this.previews;
    this.sources = {
      image: get,
      sample: get,
      text: fonts.get,
      waits: (layer) => this.subjects.waits(layer, get(layer.pictureId)),
      cache: this.cache,
    };
  }

  readonly opened = new Loader(
    () => true,
    async () => {
      const [work, blanks] = await Promise.all([this.home.open(), this.home.listBlanks()]);
      const blank = await this.home.getBlank(work.templateId);
      this.blanks.value = { [blank.id]: blank };
      return { ...work, blanks };
    },
  );
  private readonly loaded = computed(() => this.opened.value);
  // The products that were used so far, with their photos.
  private readonly blanks = signal<Record<string, Blank>>({});

  readonly title = computed(() => this.loaded.value?.title ?? "");
  readonly canEdit = computed(() => this.home.canEdit);
  readonly warnDpi = computed(() => this.template.value?.warnDpi ?? 0);
  readonly minDpi = computed(() => this.template.value?.minDpi ?? 0);
  // What somebody can choose, also the older version of one that is used.
  readonly templates = computed(() => {
    const all = (this.loaded.value?.blanks ?? []).map(({ id, name }) => ({ id, name }));
    const used = this.template.value;
    return !used || all.some((item) => item.id === used.id)
      ? all
      : [{ id: used.id, name: t("{name} (older version)", { name: used.name }) }, ...all];
  });

  private readonly opening = computed<Work>(() => this.loaded.value ?? nothing);

  private renewing: { id: string; blank: Promise<Blank> } | undefined;

  // The photo with links that still work.
  async photoOf(view: TemplateView): Promise<TemplateView> {
    const blank = this.template.peek();
    if (!blank) return view;
    if (Date.parse(blank.expiresAt) - Date.now() > RENEW_BEFORE_MS) return view;
    if (this.renewing?.id !== blank.id) {
      this.renewing = { id: blank.id, blank: this.home.getBlank(blank.id) };
    }
    try {
      const fresh = await this.renewing.blank;
      // Not in `blanks`, as that would draw everything again.
      Object.assign(blank, { expiresAt: fresh.expiresAt, views: fresh.views });
    } catch {
      // The next photo asks again.
    }
    this.renewing = undefined;
    return blank.views.find((item) => item.name === view.name) ?? view;
  }

  // ---- Steps.

  readonly history = linked(
    () => this.opening.value,
    (work) => startHistory(t("Open"), work),
  );
  // While something is dragged. It is not a step yet.
  private readonly dragged = linked(
    () => this.history.value,
    (): Work | undefined => undefined,
  );
  readonly dragging = computed(() => !!this.dragged.value);
  readonly committed = computed(() => current(this.history.value));
  readonly work = computed(() => this.dragged.value ?? this.committed.value);
  private lastStep = 0;

  readonly template = computed<Blank | undefined>(
    () => this.blanks.value[this.work.value.templateId],
  );
  readonly sideName = linked<Blank | undefined, string>(
    () => this.template.value,
    (template, previous) => {
      const sides = template?.sides ?? [];
      const { document } = this.committed.value;
      const used = sides.find((side) => placeOf(document, side.name).layers.length > 0);
      return sides.find((side) => side.name === previous)?.name ?? (used ?? sides[0])?.name ?? "";
    },
  );
  readonly side = computed(() =>
    this.template.value?.sides.find((item) => item.name === this.sideName.value),
  );
  readonly area = computed<Size>(() => {
    const side = this.side.value;
    return side ? areaOf(side) : { width: 1, height: 1 };
  });
  readonly place = computed(() => placeOf(this.work.value.document, this.sideName.value));
  // Without what is being dragged. The panels show this, as drawing them again for each frame would take
  // longer than the picture.
  readonly settled = computed(() => placeOf(this.committed.value.document, this.sideName.value));

  readonly colors = computed(() => {
    const known = this.template.value?.colors ?? [];
    const matched: string[] = [];
    const missing: string[] = [];
    for (const wanted of this.loaded.value?.productColors ?? []) {
      const color = known.find((item) => sameName(item.name, wanted))?.name;
      const list = color ? matched : missing;
      const name = color ?? wanted;
      if (!list.some((item) => sameName(item, name))) list.push(name);
    }
    return { matched, missing };
  });
  readonly colorName = linked(
    () => this.colors.value.matched[0] ?? this.template.value?.colors[0]?.name ?? "",
    (name) => name,
  );
  readonly color = computed(() =>
    this.template.value?.colors.find((item) => item.name === this.colorName.value),
  );

  readonly readOnly = computed(() => !this.canEdit.value || this.busy.value === "generate");

  // Shows a change without making a step.
  preview(place: Place | undefined) {
    this.dragged.value = place && this.with(place);
    if (place) this.adjust();
  }

  // Makes a step of the place of the shown side. `merge` joins it with an equal one just before.
  commit(label: string, place: Place, merge = false) {
    this.step(label, this.with(place), merge);
  }

  private with(place: Place, side = this.sideName.value): Work {
    const work = this.committed.value;
    return { ...work, document: withPlace(work.document, side, place) };
  }

  private step(label: string, work: Work, merge = false): boolean {
    return batch(() => {
      this.dragged.value = undefined;
      if (this.readOnly.value) return false;
      const refusal = tooLarge(work.document);
      this.failure.value = refusal;
      if (refusal) return false;
      const now = Date.now();
      const joined = merge && now - this.lastStep < MERGE_MS;
      this.lastStep = now;
      this.history.value = push(this.history.value, label, work, joined);
      if (merge) this.adjust();
      return true;
    });
  }

  // While a setting follows a slider. Then changed layers are drawn with fewer pixels.
  readonly adjusting = signal(false);
  private resting: ReturnType<typeof setTimeout> | undefined;

  private adjust() {
    this.adjusting.value = true;
    clearTimeout(this.resting);
    this.resting = setTimeout(() => (this.adjusting.value = false), RESTS_AFTER_MS);
  }

  goTo(step: number) {
    if (this.readOnly.value) return;
    this.lastStep = 0;
    this.history.value = go(this.history.value, step);
  }

  undo() {
    this.goTo(this.history.value.at - 1);
  }

  redo() {
    this.goTo(this.history.value.at + 1);
  }

  // ---- The selection.

  private readonly chosen = linked<string, string[]>(
    () => this.sideName.value,
    () => [],
  );
  readonly selection = computed(() =>
    this.chosen.value.filter((id) => findLayer(this.settled.value.layers, id)),
  );
  readonly selectedArt = computed(() => selectedArt(this.place.value.layers, this.selection.value));
  // One layer, alone or in a selected group.
  readonly single = computed(() => {
    const art = this.selectedArt.value;
    return art.length === 1 ? art[0] : undefined;
  });
  readonly locked = computed(() =>
    this.selection.value.some((id) => isLocked(this.settled.value.layers, id)),
  );
  // The frame around the selection. That of a single layer is turned with it.
  readonly box = computed(() => frameOf(this.selectedArt.value));
  readonly settledArt = computed(() =>
    selectedArt(this.settled.value.layers, this.selection.value),
  );
  readonly settledSingle = computed(() => {
    const art = this.settledArt.value;
    return art.length === 1 ? art[0] : undefined;
  });
  readonly settledBox = computed(() => frameOf(this.settledArt.value));

  select(ids: string[]) {
    this.chosen.value = ids;
  }

  selectAll() {
    const { layers } = this.committed.value.document.places[this.sideName.value] ?? { layers: [] };
    this.select(layers.filter((l) => !l.hidden && !isLocked(layers, l.id)).map((l) => l.id));
  }

  // ---- Commands for the selection.

  // Changes the selection if it is not locked.
  change(label: string, make: (place: Place, ids: string[], area: Size) => Place, merge = false) {
    const ids = this.selection.value;
    if (ids.length === 0 || this.locked.value) return;
    this.commit(label, make(this.place.value, ids, this.area.value), merge);
  }

  // Also for locked layers.
  configure(label: string, ids: string[], settings: commands.Settings, merge = false) {
    this.commit(label, commands.change(this.place.value, ids, settings), merge);
  }

  nudge(x: number, y: number) {
    this.change(t("Move"), (place, ids, area) => commands.moveBy(place, ids, { x, y }, area), true);
  }

  align(edge: commands.Edge) {
    this.change(t("Align"), (place, ids, area) => commands.align(place, ids, edge, area));
  }

  fit() {
    const layer = this.single.value;
    if (!layer) return;
    // A layer that was stretched gets its own shape back if it has one.
    const size = this.naturalSize(layer) ?? layer;
    this.change(t("Fit"), (place, _, area) =>
      commands.setBox(place, layer.id, fitBox(size, area), area),
    );
  }

  // The shape of a picture or a text without stretching.
  private naturalSize(layer: Art): Size | undefined {
    if (layer.type === "image") {
      const size = this.sizeOf(layer.pictureId);
      const { left, top, right, bottom } = layer.crop ?? noCrop;
      return (
        size && {
          width: size.width * (1 - left - right),
          height: size.height * (1 - top - bottom),
        }
      );
    }
    return layer.type === "text" ? this.fonts.get(layer.text)?.layout : undefined;
  }

  remove() {
    this.change(
      this.selection.value.length > 1 ? t("Delete layers") : t("Delete layer"),
      commands.remove,
    );
  }

  duplicate() {
    if (this.selection.value.length === 0) return;
    const { place, ids } = commands.duplicate(this.place.value, this.selection.value);
    if (this.step(t("Duplicate"), this.with(place))) this.select(ids);
  }

  group() {
    const made = commands.group(this.place.value, this.selection.value);
    if (made && this.step(t("Group"), this.with(made.place))) this.select([made.id]);
  }

  ungroup() {
    const { place, ids } = commands.ungroup(this.place.value, this.selection.value);
    if (this.selection.value.length > 0 && this.step(t("Ungroup"), this.with(place)))
      this.select(ids);
  }

  copyTo(sideName: string) {
    const side = this.template.value?.sides.find((item) => item.name === sideName);
    if (!side || this.selection.value.length === 0 || this.conflicts(sideName).length > 0) return;
    const layers = commands.copies(
      this.place.value,
      this.selection.value,
      this.area.value,
      areaOf(side),
    );
    const place = commands.add(placeOf(this.committed.value.document, sideName), layers);
    if (
      this.step(
        t("Copy to the {side}", { side: nameOfPlace(sideName) }),
        this.with(place, sideName),
      )
    ) {
      this.sideName.value = sideName;
      this.select(layers.map((layer) => layer.id));
    }
  }

  // Another blank product with the same design.
  chooseTemplate(id: string): Promise<boolean> {
    return this.run("product", async () => {
      const to = this.blanks.peek()[id] ?? (await this.home.getBlank(id));
      const from = this.template.peek();
      if (!from || from.id === to.id || this.stopped) return;
      this.blanks.value = { ...this.blanks.peek(), [to.id]: to };
      // It has other print areas.
      const places: DesignDocument["places"] = {};
      for (const side of to.sides) {
        const old = from.sides.find((item) => item.name === side.name);
        const place = this.committed.peek().document.places[side.name];
        if (old && place) places[side.name] = commands.refit(place, areaOf(old), areaOf(side));
      }
      const work = { templateId: id, document: { version: 1 as const, places } };
      this.step(t("Change to {name}", { name: to.name }), work);
    });
  }

  // Sides with a design that share a part of the product with this one.
  conflicts(sideName: string): string[] {
    const side = this.template.value?.sides.find((item) => item.name === sideName);
    const { document } = this.committed.value;
    return (side?.overlaps ?? []).filter(
      (name) => visibleArt(placeOf(document, name).layers).length > 0,
    );
  }

  // ---- Pictures.

  private readonly added = signal<Record<string, Picture>>({});
  readonly pictures = computed<Record<string, Picture>>(() => ({
    ...Object.fromEntries((this.loaded.value?.pictures ?? []).map((one) => [one.id, one])),
    ...this.added.value,
  }));
  readonly sizeOf = (pictureId: string): Size | undefined => {
    const picture = this.pictures.value[pictureId];
    return picture?.width ? picture : undefined;
  };

  addPicture(picture: Picture) {
    if (picture.status === "ready") this.put(picture);
  }

  private put(picture: Picture) {
    if (this.conflicts(this.sideName.value).length > 0) return;
    this.added.value = { ...this.added.value, [picture.id]: picture };
    const name = picture.name.replace(/\.png$/i, "");
    const layer = imageLayer(picture.id, name, fitBox(picture, this.area.value));
    if (this.step(t("Add {name}", { name }), this.with(commands.add(this.place.value, [layer])))) {
      this.select([layer.id]);
    }
  }

  // ---- Text, shapes and their colors.

  // Of what was drawn last, for the next one.
  lastColor = "";

  // One that can be seen on the product, until somebody chooses another.
  nextColor(): string {
    if (this.lastColor) return this.lastColor;
    const [red, green, blue] = [1, 3, 5].map((at) =>
      parseInt((this.color.value?.hex ?? "#ffffff").slice(at, at + 2), 16),
    );
    return red * 0.3 + green * 0.59 + blue * 0.11 > 128 ? "#1a1a1a" : "#ffffff";
  }

  // The text layer whose content somebody is about to type.
  readonly textToType = signal("");

  // The colors of the design, for using them again.
  readonly usedColors = computed(() => {
    const colors = Object.values(this.committed.value.document.places).flatMap((place) =>
      allLayers(place.layers).flatMap((layer) => {
        if (layer.type === "text") {
          return [...colorsOfFill(layer.text.fill), layer.text.outline?.color];
        }
        if (layer.type === "shape") {
          return [...colorsOfFill(layer.shape.fill), layer.shape.border?.color];
        }
        if (layer.type === "paint") return layer.paint.strokes.map((stroke) => stroke.color);
        return [];
      }),
    );
    return [...new Set(colors.filter((color) => color !== undefined))].slice(0, 12);
  });

  addArt(layer: Art): boolean {
    const [conflict] = this.conflicts(this.sideName.value);
    if (conflict) {
      this.failure.value = t(
        "The {side} shares a part of the product with the {other}. Remove the design there first.",
        { side: nameOfPlace(this.sideName.value), other: nameOfPlace(conflict) },
      );
      return false;
    }
    const place = commands.add(this.place.value, [layer]);
    const added = this.step(t("Add {name}", { name: layer.name }), this.with(place));
    if (added) this.select([layer.id]);
    return added;
  }

  // In the middle of the area, or at a point.
  async addText(at?: Point): Promise<boolean> {
    if (this.readOnly.value) return false;
    const text = newText(this.nextColor());
    const area = this.area.value;
    const side = this.sideName.value;
    const layout = await this.layoutOf(text);
    if (!layout || side !== this.sideName.value) return false;
    const width = area.width * 0.6;
    const layer = textLayer(text, text.content, {
      x: at?.x ?? round(area.width / 2),
      y: at?.y ?? round(area.height / 2),
      width: round(width),
      height: round((width * layout.height) / layout.width),
      rotation: 0,
    });
    const added = this.addArt(layer);
    if (added) this.textToType.value = layer.id;
    return added;
  }

  private async layoutOf(text: Text): Promise<TextLayout | undefined> {
    try {
      await this.fonts.load(text);
      return this.fonts.get(text)?.layout;
    } catch (error) {
      this.failure.value = messageOf(error);
      return undefined;
    }
  }

  // The letters keep their size, so the box changes. Without waiting when the font is there, as
  // typing is faster than that.
  changeText(label: string, id: string, change: (text: Text) => Text, merge = false) {
    const current = this.single.value;
    if (current?.type !== "text" || current.id !== id || this.locked.value) return;
    const text = change(current.text);
    if (!text.content.trim()) return;
    const before = this.fonts.get(current.text)?.layout;
    const after = this.fonts.get(text)?.layout;
    if (!before || !after) {
      void Promise.all([this.layoutOf(current.text), this.layoutOf(text)]).then((loaded) => {
        if (loaded.every(Boolean)) this.changeText(label, id, change, merge);
      });
      return;
    }
    if (text.fill.kind === "solid") this.lastColor = text.fill.color;
    const width = (current.width / before.width) * after.width;
    const height = (current.height / before.height) * after.height;
    // The side that the lines begin at stays.
    const side = text.arc !== 0 || text.align === "center" ? 0 : text.align === "left" ? -1 : 1;
    const anchor = pointOf(current, side, 0);
    const middle = pointOf({ ...current, x: 0, y: 0, width, height }, side, 0);
    const name = current.name === nameFor(current.text) ? nameFor(text) : current.name;
    const box = { x: anchor.x - middle.x, y: anchor.y - middle.y, width, height };
    const place = commands.setArt(
      this.place.value,
      id,
      (item) => ({ ...item, ...box, name, text }) as TextLayer,
      this.area.value,
    );
    this.commit(label, place, merge);
  }

  makeShape(kind: ShapeKind, box?: Box): ShapeLayer {
    const area = this.area.value;
    const size = Math.min(area.width, area.height) / 2;
    return shapeLayer(
      newShape(kind, this.nextColor()),
      nameOfShape(kind),
      box ?? {
        x: round(area.width / 2),
        y: round(area.height / 2),
        width: round(size),
        height: kind === "line" ? 2 : round(size),
        rotation: 0,
      },
    );
  }

  addShape(kind: ShapeKind): boolean {
    return this.addArt(this.makeShape(kind));
  }

  changeShape(label: string, layer: ShapeLayer, settings: Partial<Shape>, merge = false) {
    if (this.locked.value) return;
    const shape = { ...layer.shape, ...settings };
    if (shape.fill?.kind === "solid") this.lastColor = shape.fill.color;
    // Something has to be left to see.
    if (!shape.fill && !shape.border) shape.fill = solid(this.nextColor());
    const change = (item: Art) => ({ ...item, shape }) as ShapeLayer;
    this.commit(label, commands.setArt(this.place.value, layer.id, change, this.area.value), merge);
  }

  // ---- Problems of the print.

  quality(layer: ImageLayer): number {
    const size = this.sizeOf(layer.pictureId);
    const { width, height } = fullSize(layer);
    const { x, y } = stretchOf(layer.warp);
    return size ? Math.floor(dpiOf({ width: width * x, height: height * y }, size)) : 0;
  }

  readonly cannotGenerate = computed(() => {
    const template = this.template.value;
    if (!template) return t("Choose a product template first.");
    let used = false;
    for (const side of template.sides) {
      const art = visibleArt(placeOf(this.committed.value.document, side.name).layers);
      if (art.length === 0) continue;
      used = true;
      if (art.every((layer) => coverOf(layer, areaOf(side)) === "outside")) {
        return t("The design on the {side} is outside the print area.", {
          side: nameOfPlace(side.name),
        });
      }
      const [conflict] = this.conflicts(side.name);
      if (conflict) {
        return t("The {side} and the {other} share a part of the product. Use one of them.", {
          side: nameOfPlace(side.name),
          other: nameOfPlace(conflict),
        });
      }
      const coarse = art.filter(isImage).find((layer) => this.quality(layer) < this.minDpi.value);
      if (coarse) {
        return t(
          "“{name}” on the {side} has {dpi} DPI. A print needs at least {least}: make it smaller or use a larger file.",
          {
            name: coarse.name,
            side: nameOfPlace(side.name),
            dpi: this.quality(coarse),
            least: this.minDpi.value,
          },
        );
      }
    }
    return used ? "" : t("Add a picture, a text or a shape first.");
  });

  // ---- The photos to make.

  // Whether the images of the last revision show something else than the editor.
  private readonly published = linked<Work | undefined, Work | undefined>(
    () => (this.loaded.value?.published ? this.opening.value : undefined),
    (work) => work,
  );
  // The photos that were made of the last revision.
  readonly made = linked(
    () => this.loaded.value?.made,
    (made) => made,
  );
  readonly outdated = computed(() => {
    const published = this.published.value;
    return !published || !samePrint(published, this.committed.value);
  });

  markPublished(work: Work) {
    this.published.value = work;
  }

  private readonly madeViews = computed(() => {
    const made = this.made.value;
    return new Set(made?.templateId === this.template.value?.id ? made?.views : undefined);
  });
  // What was switched on or off by hand, by the name of the view.
  private readonly viewChoices = linked<string | undefined, Record<string, boolean>>(
    () => this.template.value?.id,
    () => ({}),
  );
  private readonly usedSides = computed(
    () =>
      new Set(
        Object.entries(this.committed.value.document.places)
          .filter(([, place]) => visibleArt(place.layers).length > 0)
          .map(([side]) => side),
      ),
  );
  // Every photo. One that shows a design can be chosen; a fixed one is made in any case, or was
  // made already.
  readonly views = computed(() => {
    const template = this.template.value;
    const used = this.usedSides.value;
    const made = this.madeViews.value;
    const main = template?.sides.filter((side) => used.has(side.name)).map((s) => s.view) ?? [];
    const shows = (view: TemplateView) => view.surfaces.some((s) => used.has(s.side));
    const scene = template?.views.find((view) => view.kind === "scene" && shows(view));
    return (template?.views ?? []).map((view) => {
      const shown = shows(view);
      const fixed = main.includes(view.name) || (made.has(view.name) && !this.outdated.value);
      const usual = made.size > 0 ? made.has(view.name) : view === scene;
      const chosen = shown && (fixed || (this.viewChoices.value[view.name] ?? usual));
      return { view, shown, fixed, chosen };
    });
  });

  chooseView(name: string, chosen: boolean) {
    this.viewChoices.value = { ...this.viewChoices.value, [name]: chosen };
  }

  // ---- Saving. The draft is saved a moment after each step.

  private readonly savedWork = linked(
    () => this.opening.value,
    (work) => work,
  );
  private readonly saveProblem = signal<{ work: Work; text: string } | undefined>(undefined);
  private readonly changedElsewhere = signal(false);
  private saving: Promise<void> | undefined;
  private readonly isSaving = signal(false);

  readonly unsaved = computed(
    () => this.canEdit.value && this.committed.value !== this.savedWork.value,
  );
  readonly saveState = computed<SaveState>(() => {
    if (this.changedElsewhere.value) return "changed-elsewhere";
    if (this.isSaving.value) return "saving";
    if (!this.unsaved.value) return "saved";
    return this.saveProblem.value?.work === this.committed.value ? "failed" : "waiting";
  });
  readonly saveError = computed(() => this.saveProblem.value?.text ?? "");

  // Saves until nothing is left. False when that failed.
  async save(): Promise<boolean> {
    while (this.unsaved.value && !this.changedElsewhere.value) {
      await this.arriving;
      const work = this.committed.value;
      this.saving ??= this.saveOnce(work).finally(() => (this.saving = undefined));
      await this.saving;
      if (this.saveProblem.value) return false;
    }
    return !this.unsaved.value;
  }

  private async saveOnce(work: Work): Promise<void> {
    this.saveProblem.value = undefined;
    this.isSaving.value = true;
    try {
      await this.home.save(work);
      this.savedWork.value = work;
    } catch (error) {
      if (error instanceof ChangedElsewhereError) this.changedElsewhere.value = true;
      this.saveProblem.value = { work, text: messageOf(error) };
    } finally {
      this.isSaving.value = false;
    }
  }

  // The other window wins.
  loadOther() {
    this.changedElsewhere.value = false;
    this.saveProblem.value = undefined;
    this.opened.reload();
  }

  // This window wins.
  async keepMine(): Promise<void> {
    try {
      await this.home.ignoreOther();
      this.saveProblem.value = undefined;
      this.changedElsewhere.value = false;
      await this.save();
    } catch (error) {
      this.failure.value = messageOf(error);
    }
  }

  // ---- Actions that take a while.

  readonly busy = signal<"" | Task>("");
  readonly progress = signal("");
  readonly failure = signal("");
  // What was different from what somebody may expect.
  readonly note = signal("");

  // Returns whether the picture is on the product now.
  upload(file: File): Promise<boolean> {
    return this.run("upload", async () => {
      this.note.value = "";
      if (await looksLikePsd(file)) {
        await this.uploadPsd(file);
        return;
      }
      const png = await asPng(file, this.home.photo);
      this.progress.value = t("Uploading the file…");
      let shown = "";
      let arrived = () => {};
      const arrival = new Promise<void>((resolve) => (arrived = resolve));
      try {
        const picture = await this.home.upload(png, {
          progress: (text) => (this.progress.value = text),
          started: (picture) => {
            if (this.stopped) return;
            shown = picture.id;
            // Before the step that asks for saving.
            this.arriving = arrival;
            this.put(picture);
          },
        });
        if (this.stopped) return;
        if (shown) this.added.value = { ...this.added.value, [picture.id]: picture };
        else this.addPicture(picture);
      } catch (error) {
        if (shown && !this.stopped) this.dropPicture(shown);
        throw error;
      } finally {
        this.arriving = undefined;
        arrived();
      }
    });
  }

  // While a picture of the design is on its way. The server does not take the design before.
  private arriving: Promise<void> | undefined;

  // Removes the layers with a picture that did not arrive.
  private dropPicture(pictureId: string) {
    const work = this.committed.value;
    const uses = (layer: Layer) => isImage(layer) && layer.pictureId === pictureId;
    const places = Object.entries(work.document.places).map(([side, place]) => {
      const ids = allLayers(place.layers)
        .filter(uses)
        .map((layer) => layer.id);
      return [side, ids.length > 0 ? commands.remove(place, ids) : place];
    });
    const document = { ...work.document, places: Object.fromEntries(places) };
    this.step(t("Remove a picture that did not arrive"), { ...work, document });
  }

  private async uploadPsd(file: File) {
    this.progress.value = t("Reading the Photoshop file…");
    const side = this.sideName.value;
    const count = Object.values(this.work.value.document.places).reduce(
      (sum, place) => sum + allLayers(place.layers).length,
      0,
    );
    const { layer, pictures, notes } = await importPsd(
      file,
      this.area.value,
      MAX_LAYERS - count,
      (png) => this.home.upload(png),
      (text) => (this.progress.value = text),
    );
    if (this.stopped) return;
    this.added.value = {
      ...this.added.value,
      ...Object.fromEntries(pictures.map((picture) => [picture.id, picture])),
    };
    // The layers were made for the size of this side.
    this.sideName.value = side;
    const place = commands.add(this.place.value, [layer]);
    if (this.step(t("Add {name}", { name: layer.name }), this.with(place))) this.select([layer.id]);
    this.note.value = notes.join(" ");
  }

  // Does one thing at a time, and shows what went wrong.
  async run(name: Task, action: () => Promise<void>): Promise<boolean> {
    if (this.busy.value || !this.canEdit.value) return false;
    this.failure.value = "";
    this.busy.value = name;
    try {
      await action();
      return true;
    } catch (error) {
      if (error instanceof ChangedElsewhereError) this.changedElsewhere.value = true;
      this.failure.value = messageOf(error);
      return false;
    } finally {
      this.busy.value = "";
      this.progress.value = "";
    }
  }

  // Links end, so they are asked for again.
  private readonly renew = async (pictureId: string) =>
    (await this.home.getPicture(pictureId)).previewUrl;

  private stopped = false;

  /** Opens the work, and saves it from then on. Returns what stops that. */
  start(): () => void {
    this.stopped = false;
    const stops = [
      this.opened.start(),
      effect(() => {
        const pictures = this.pictures.value;
        for (const place of Object.values(this.committed.value.document.places)) {
          for (const layer of allLayers(place.layers)) {
            untracked(() => {
              // What went wrong is in `fonts.failure`.
              if (layer.type === "text") this.fonts.load(layer.text).catch(() => undefined);
              if (layer.type !== "image") return;
              const url = pictures[layer.pictureId]?.previewUrl;
              if (url) this.previews.load(layer.pictureId, url, this.renew);
            });
          }
        }
      }),
      effect(() => {
        // Each step starts the time again.
        void this.committed.value;
        if (this.saveState.value !== "waiting") return;
        const timer = setTimeout(() => void this.save(), SAVE_AFTER_MS);
        return () => clearTimeout(timer);
      }),
    ];
    return () => {
      this.stopped = true;
      stops.forEach((stop) => stop());
    };
  }
}
