import {
  DestroyRef,
  Injectable,
  computed,
  effect,
  inject,
  linkedSignal,
  resource,
  signal,
  untracked,
} from '@angular/core';

import {
  sameName,
  words,
  type Design,
  type Template,
  type TemplateSide,
  type TemplateView,
} from '../mockup.types';
import * as commands from './core/commands';
import {
  colorsOfFill,
  newShape,
  newText,
  solid,
  type Shape,
  type ShapeKind,
  type Text,
} from './core/art';
import type { Sources } from './core/draw';
import { RasterCache } from './core/raster';
import { noCrop } from './core/settings';
import {
  MAX_LAYERS,
  allLayers,
  fullSize,
  emptyDocument,
  findLayer,
  imageLayer,
  isImage,
  isLocked,
  placeOf,
  selectedArt,
  tooLarge,
  visibleArt,
  withPlace,
  type DesignDocument,
  type Place,
  type Size,
  type Art,
  type Box,
  type ImageLayer,
  type ShapeLayer,
  type TextLayer,
  shapeLayer,
  textLayer,
} from './core/document';
import {
  boundsOf,
  boxOf,
  coverage,
  dpiOf,
  fitBox,
  pointOf,
  round,
  type Point,
} from './core/geometry';
import type { TextLayout } from './core/text';
import { stretchOf } from './core/warp';
import { current, go, push, startHistory } from './core/history';
import { DraftChangedError, EditorHome, type Work } from './editor-home';
import { Fonts } from './fonts';
import { asPng, importPsd, looksLikePsd } from './picture-import';
import { Pictures } from './pictures';

const SAVE_AFTER_MS = 1000;
// Steps of the same kind belong together when they follow each other this fast.
const MERGE_MS = 800;
// Addresses of photos work for 15 minutes, and people work for longer.
const RENEW_AFTER_MS = 10 * 60 * 1000;

export type SaveState = 'saved' | 'waiting' | 'saving' | 'failed' | 'changed-elsewhere';

const message = (error: unknown) => (error instanceof Error ? error.message : String(error));

export const areaOf = (side: TemplateSide): Size => ({
  width: side.printWidthMm,
  height: side.printHeightMm,
});

// A pattern covers everything.
export const coverOf = (layer: Art, area: Size) =>
  layer.pattern ? 'inside' : coverage(layer, area);

// A text is called like its beginning until somebody gives it another name.
const nameFor = (text: Text) => text.content.trim().replace(/\s+/g, ' ').slice(0, 40);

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

// Owns what is drawn for a product (PZEP-0028): its steps, what is selected, and saving.
@Injectable()
export class EditorService {
  private readonly home = inject(EditorHome);
  readonly pictures = inject(Pictures);
  readonly fonts = inject(Fonts);
  // What the layers are drawn with.
  readonly sources: Sources = {
    image: this.pictures.get,
    sample: this.pictures.get,
    text: this.fonts.get,
    cache: new RasterCache(60_000_000, false),
  };
  readonly title = this.home.title;
  readonly canEdit = this.home.canEdit;

  readonly opened = resource({
    params: () => this.home.request(),
    loader: async () => ({ at: Date.now(), ...(await this.home.open()) }),
  });
  private readonly loaded = computed(() =>
    this.opened.hasValue() ? this.opened.value() : undefined,
  );
  readonly warnDpi = computed(() => this.loaded()?.catalog.warnDpi ?? 0);
  readonly minDpi = computed(() => this.loaded()?.catalog.minDpi ?? 0);
  readonly templates = computed<Template[]>(() => {
    const loaded = this.loaded();
    if (!loaded) return [];
    const { older, catalog } = loaded;
    return older
      ? [{ ...older, name: `${older.name} (older version)` }, ...catalog.templates]
      : catalog.templates;
  });

  private readonly opening = computed<Work>(() => {
    const loaded = this.loaded();
    const type = this.home.productType();
    const templates = this.templates();
    const usual = templates.find((item) => sameName(item.productType, type)) ?? templates[0];
    return {
      templateId: loaded?.templateId ?? usual?.id ?? '',
      document: loaded?.document ?? emptyDocument,
    };
  });

  private fresh: { id: string; at: number; template: Promise<Template> } | undefined;

  // The photo with addresses that still work.
  async photoOf(view: TemplateView): Promise<TemplateView> {
    const id = this.template()?.id;
    const now = Date.now();
    if (!id || now - (this.loaded()?.at ?? 0) < RENEW_AFTER_MS) return view;
    if (this.fresh?.id !== id || now - this.fresh.at >= RENEW_AFTER_MS) {
      this.fresh = { id, at: now, template: this.home.getTemplate(id) };
    }
    let views = this.template()?.views ?? [];
    try {
      ({ views } = await this.fresh.template);
    } catch {
      // The next photo asks again.
      this.fresh = undefined;
    }
    return views.find((item) => item.name === view.name) ?? view;
  }

  // ---- Steps.

  readonly history = linkedSignal(() => startHistory('Open', this.opening()));
  // While something is dragged. It is not a step yet.
  private readonly dragged = linkedSignal<Work | undefined>(() => {
    this.history();
    return undefined;
  });
  readonly committed = computed(() => current(this.history()));
  readonly work = computed(() => this.dragged() ?? this.committed());
  private lastStep = 0;

  readonly template = computed(() =>
    this.templates().find((item) => item.id === this.work().templateId),
  );
  readonly sideName = linkedSignal<Template | undefined, string>({
    source: () => this.template(),
    computation: (template, previous) => {
      const sides = template?.sides ?? [];
      const document = untracked(() => this.committed().document);
      const used = sides.find((side) => placeOf(document, side.name).layers.length > 0);
      return (
        sides.find((side) => side.name === previous?.value)?.name ?? (used ?? sides[0])?.name ?? ''
      );
    },
  });
  readonly side = computed(() =>
    this.template()?.sides.find((item) => item.name === this.sideName()),
  );
  readonly area = computed<Size>(() => {
    const side = this.side();
    return side ? areaOf(side) : { width: 1, height: 1 };
  });
  readonly place = computed(() => placeOf(this.work().document, this.sideName()));

  readonly colors = computed(() => {
    const known = this.template()?.colors ?? [];
    const matched: string[] = [];
    const missing: string[] = [];
    for (const wanted of this.home.productColors()) {
      const color = known.find((item) => sameName(item.name, wanted))?.name;
      const list = color ? matched : missing;
      const name = color ?? wanted;
      if (!list.some((item) => sameName(item, name))) list.push(name);
    }
    return { matched, missing };
  });
  readonly colorName = linkedSignal<string>(
    () => this.colors().matched[0] ?? this.template()?.colors[0]?.name ?? '',
  );
  readonly color = computed(() =>
    this.template()?.colors.find((item) => item.name === this.colorName()),
  );

  readonly readOnly = computed(() => !this.canEdit() || this.busy() === 'generate');

  // Shows a change without making a step.
  preview(place: Place | undefined) {
    this.dragged.set(place && this.with(place));
  }

  // Makes a step of the place of the shown side. `merge` joins it with an equal one just before.
  commit(label: string, place: Place, merge = false) {
    this.step(label, this.with(place), merge);
  }

  private with(place: Place, side = this.sideName()): Work {
    const work = this.committed();
    return { ...work, document: withPlace(work.document, side, place) };
  }

  private step(label: string, work: Work, merge = false): boolean {
    this.dragged.set(undefined);
    if (this.readOnly()) return false;
    const refusal = tooLarge(work.document);
    this.failure.set(refusal);
    if (refusal) return false;
    const now = Date.now();
    const joined = merge && now - this.lastStep < MERGE_MS;
    this.lastStep = now;
    this.history.update((history) => push(history, label, work, joined));
    return true;
  }

  goTo(step: number) {
    if (this.readOnly()) return;
    this.lastStep = 0;
    this.history.update((history) => go(history, step));
  }

  undo() {
    this.goTo(this.history().at - 1);
  }

  redo() {
    this.goTo(this.history().at + 1);
  }

  // ---- The selection.

  private readonly chosen = linkedSignal<string, string[]>({
    source: () => this.sideName(),
    computation: () => [],
  });
  readonly selection = computed(() =>
    this.chosen().filter((id) => findLayer(this.place().layers, id)),
  );
  readonly selectedArt = computed(() => selectedArt(this.place().layers, this.selection()));
  // One layer, alone or in a selected group.
  readonly single = computed(() => {
    const art = this.selectedArt();
    return art.length === 1 ? art[0] : undefined;
  });
  readonly locked = computed(() =>
    this.selection().some((id) => isLocked(this.place().layers, id)),
  );
  // The frame around the selection. That of a single layer is turned with it.
  readonly box = computed(() => {
    const single = this.single();
    if (single) return single;
    const bounds = boundsOf(this.selectedArt());
    return bounds && boxOf(bounds);
  });

  select(ids: string[]) {
    this.chosen.set(ids);
  }

  selectAll() {
    const { layers } = this.committed().document.places[this.sideName()] ?? { layers: [] };
    this.select(layers.filter((l) => !l.hidden && !isLocked(layers, l.id)).map((l) => l.id));
  }

  // ---- Commands for the selection.

  // Changes the selection if it is not locked.
  change(label: string, make: (place: Place, ids: string[], area: Size) => Place, merge = false) {
    const ids = this.selection();
    if (ids.length === 0 || this.locked()) return;
    this.commit(label, make(this.place(), ids, this.area()), merge);
  }

  // Also for locked layers.
  configure(label: string, ids: string[], settings: commands.Settings, merge = false) {
    this.commit(label, commands.change(this.place(), ids, settings), merge);
  }

  nudge(x: number, y: number) {
    this.change('Move', (place, ids, area) => commands.moveBy(place, ids, { x, y }, area), true);
  }

  align(edge: commands.Edge) {
    this.change('Align', (place, ids, area) => commands.align(place, ids, edge, area));
  }

  fit() {
    const layer = this.single();
    if (!layer) return;
    // A layer that was stretched gets its own shape back if it has one.
    const size = this.naturalSize(layer) ?? layer;
    this.change('Fit', (place, _, area) =>
      commands.setBox(place, layer.id, fitBox(size, area), area),
    );
  }

  // The shape of a picture or a text without stretching.
  private naturalSize(layer: Art): Size | undefined {
    if (layer.type === 'image') {
      const size = this.sizeOf(layer.designId);
      const { left, top, right, bottom } = layer.crop ?? noCrop;
      return (
        size && {
          width: size.width * (1 - left - right),
          height: size.height * (1 - top - bottom),
        }
      );
    }
    return layer.type === 'text' ? this.fonts.get(layer.text)?.layout : undefined;
  }

  remove() {
    this.change(this.selection().length > 1 ? 'Delete layers' : 'Delete layer', commands.remove);
  }

  duplicate() {
    if (this.selection().length === 0) return;
    const { place, ids } = commands.duplicate(this.place(), this.selection());
    if (this.step('Duplicate', this.with(place))) this.select(ids);
  }

  group() {
    const made = commands.group(this.place(), this.selection());
    if (made && this.step('Group', this.with(made.place))) this.select([made.id]);
  }

  ungroup() {
    const { place, ids } = commands.ungroup(this.place(), this.selection());
    if (this.selection().length > 0 && this.step('Ungroup', this.with(place))) this.select(ids);
  }

  copyTo(sideName: string) {
    const side = this.template()?.sides.find((item) => item.name === sideName);
    if (!side || this.selection().length === 0 || this.conflicts(sideName).length > 0) return;
    const layers = commands.copies(this.place(), this.selection(), this.area(), areaOf(side));
    const place = commands.add(placeOf(this.committed().document, sideName), layers);
    if (this.step(`Copy to ${words(sideName)}`, this.with(place, sideName))) {
      this.sideName.set(sideName);
      this.select(layers.map((layer) => layer.id));
    }
  }

  chooseTemplate(id: string) {
    const from = this.template();
    const to = this.templates().find((item) => item.id === id);
    if (!from || !to || from === to) return;
    // Another product has other print areas.
    const places: DesignDocument['places'] = {};
    for (const side of to.sides) {
      const old = from.sides.find((item) => item.name === side.name);
      const place = this.committed().document.places[side.name];
      if (old && place) places[side.name] = commands.refit(place, areaOf(old), areaOf(side));
    }
    this.step(`Change to ${to.name}`, { templateId: id, document: { version: 1, places } });
  }

  // Sides with a design that share a part of the product with this one.
  conflicts(sideName: string): string[] {
    const side = this.template()?.sides.find((item) => item.name === sideName);
    const { document } = this.committed();
    return (side?.overlaps ?? []).filter(
      (name) => visibleArt(placeOf(document, name).layers).length > 0,
    );
  }

  // ---- Pictures.

  private readonly added = signal<Record<string, Design>>({});
  readonly designs = computed<Record<string, Design>>(() => ({
    ...Object.fromEntries((this.loaded()?.designs ?? []).map((design) => [design.id, design])),
    ...this.added(),
  }));
  readonly sizeOf = (designId: string): Size | undefined => this.designs()[designId];

  readonly previewUrlOf = (designId: string) => this.designs()[designId]?.previewUrl;

  addDesign(design: Design) {
    if (design.status !== 'ready' || this.conflicts(this.sideName()).length > 0) return;
    this.added.update((all) => ({ ...all, [design.id]: design }));
    const name = design.name.replace(/\.png$/i, '');
    const layer = imageLayer(design.id, name, fitBox(design, this.area()));
    if (this.step(`Add ${name}`, this.with(commands.add(this.place(), [layer])))) {
      this.select([layer.id]);
    }
  }

  // ---- Text, shapes and their colors.

  // Of what was drawn last, for the next one.
  lastColor = '';

  // One that can be seen on the product, until somebody chooses another.
  nextColor(): string {
    if (this.lastColor) return this.lastColor;
    const [red, green, blue] = [1, 3, 5].map((at) =>
      parseInt((this.color()?.hex ?? '#ffffff').slice(at, at + 2), 16),
    );
    return red * 0.3 + green * 0.59 + blue * 0.11 > 128 ? '#1a1a1a' : '#ffffff';
  }

  // The text layer whose content somebody is about to type.
  readonly textToType = signal('');

  // The colors of the design, for using them again.
  readonly usedColors = computed(() => {
    const colors = Object.values(this.committed().document.places).flatMap((place) =>
      allLayers(place.layers).flatMap((layer) => {
        if (layer.type === 'text') {
          return [...colorsOfFill(layer.text.fill), layer.text.outline?.color];
        }
        if (layer.type === 'shape') {
          return [...colorsOfFill(layer.shape.fill), layer.shape.border?.color];
        }
        if (layer.type === 'paint') return layer.paint.strokes.map((stroke) => stroke.color);
        return [];
      }),
    );
    return [...new Set(colors.filter((color) => color !== undefined))].slice(0, 12);
  });

  addArt(layer: Art): boolean {
    const [conflict] = this.conflicts(this.sideName());
    if (conflict) {
      this.failure.set(
        `The ${words(this.sideName())} shares a part of the product with the ${words(conflict)}. Remove the design there first.`,
      );
      return false;
    }
    const place = commands.add(this.place(), [layer]);
    const added = this.step(`Add ${layer.name}`, this.with(place));
    if (added) this.select([layer.id]);
    return added;
  }

  // In the middle of the area, or at a point.
  async addText(at?: Point): Promise<boolean> {
    if (this.readOnly()) return false;
    const text = newText(this.nextColor());
    const area = this.area();
    const side = this.sideName();
    const layout = await this.layoutOf(text);
    if (!layout || side !== this.sideName()) return false;
    const width = area.width * 0.6;
    const layer = textLayer(text, text.content, {
      x: at?.x ?? round(area.width / 2),
      y: at?.y ?? round(area.height / 2),
      width: round(width),
      height: round((width * layout.height) / layout.width),
      rotation: 0,
    });
    const added = this.addArt(layer);
    if (added) this.textToType.set(layer.id);
    return added;
  }

  private async layoutOf(text: Text): Promise<TextLayout | undefined> {
    try {
      await this.fonts.load(text);
      return this.fonts.get(text)?.layout;
    } catch (error) {
      this.failure.set(message(error));
      return undefined;
    }
  }

  // The letters keep their size, so the box changes. Without waiting when the font is there, as
  // typing is faster than that.
  changeText(label: string, id: string, change: (text: Text) => Text, merge = false) {
    const current = this.single();
    if (current?.type !== 'text' || current.id !== id || this.locked()) return;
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
    if (text.fill.kind === 'solid') this.lastColor = text.fill.color;
    const width = (current.width / before.width) * after.width;
    const height = (current.height / before.height) * after.height;
    // The side that the lines begin at stays.
    const side = text.arc !== 0 || text.align === 'center' ? 0 : text.align === 'left' ? -1 : 1;
    const anchor = pointOf(current, side, 0);
    const middle = pointOf({ ...current, x: 0, y: 0, width, height }, side, 0);
    const name = current.name === nameFor(current.text) ? nameFor(text) : current.name;
    const box = { x: anchor.x - middle.x, y: anchor.y - middle.y, width, height };
    const place = commands.setArt(
      this.place(),
      id,
      (item) => ({ ...item, ...box, name, text }) as TextLayer,
      this.area(),
    );
    this.commit(label, place, merge);
  }

  makeShape(kind: ShapeKind, box?: Box): ShapeLayer {
    const area = this.area();
    const size = Math.min(area.width, area.height) / 2;
    return shapeLayer(
      newShape(kind, this.nextColor()),
      kind[0].toUpperCase() + kind.slice(1),
      box ?? {
        x: round(area.width / 2),
        y: round(area.height / 2),
        width: round(size),
        height: kind === 'line' ? 2 : round(size),
        rotation: 0,
      },
    );
  }

  addShape(kind: ShapeKind): boolean {
    return this.addArt(this.makeShape(kind));
  }

  changeShape(label: string, layer: ShapeLayer, settings: Partial<Shape>, merge = false) {
    if (this.locked()) return;
    const shape = { ...layer.shape, ...settings };
    if (shape.fill?.kind === 'solid') this.lastColor = shape.fill.color;
    // Something has to be left to see.
    if (!shape.fill && !shape.border) shape.fill = solid(this.nextColor());
    const change = (item: Art) => ({ ...item, shape }) as ShapeLayer;
    this.commit(label, commands.setArt(this.place(), layer.id, change, this.area()), merge);
  }

  // ---- Problems of the print.

  quality(layer: ImageLayer): number {
    const size = this.sizeOf(layer.designId);
    const { width, height } = fullSize(layer);
    const { x, y } = stretchOf(layer.warp);
    return size ? Math.floor(dpiOf({ width: width * x, height: height * y }, size)) : 0;
  }

  readonly cannotGenerate = computed(() => {
    const template = this.template();
    if (!template) return 'Choose a product template first.';
    let used = false;
    for (const side of template.sides) {
      const art = visibleArt(placeOf(this.work().document, side.name).layers);
      if (art.length === 0) continue;
      used = true;
      if (art.every((layer) => coverOf(layer, areaOf(side)) === 'outside')) {
        return `The design on the ${words(side.name)} is outside the print area.`;
      }
      const [conflict] = this.conflicts(side.name);
      if (conflict) {
        return `The ${words(side.name)} and the ${words(conflict)} share a part of the product. Use one of them.`;
      }
      const coarse = art.filter(isImage).find((layer) => this.quality(layer) < this.minDpi());
      if (coarse) {
        return `“${coarse.name}” on the ${words(side.name)} has ${this.quality(coarse)} DPI. A print needs at least ${this.minDpi()}: make it smaller or use a larger file.`;
      }
    }
    return used ? '' : 'Add a picture, a text or a shape first.';
  });

  // ---- The photos to make.

  // Whether the images of the last revision show something else than the editor.
  private readonly published = linkedSignal<Work | undefined>(() =>
    this.loaded()?.published ? this.opening() : undefined,
  );
  readonly outdated = computed(() => {
    const published = this.published();
    return !published || !samePrint(published, this.committed());
  });

  markPublished(work: Work) {
    this.published.set(work);
  }

  private readonly madeViews = computed(() => {
    const made = this.home.made();
    return new Set(made?.templateId === this.template()?.id ? made?.views : undefined);
  });
  // What was switched on or off by hand, by the name of the view.
  private readonly viewChoices = linkedSignal<string | undefined, Record<string, boolean>>({
    source: () => this.template()?.id,
    computation: () => ({}),
  });
  private readonly usedSides = computed(
    () =>
      new Set(
        Object.entries(this.committed().document.places)
          .filter(([, place]) => visibleArt(place.layers).length > 0)
          .map(([side]) => side),
      ),
    { equal: (a, b) => a.size === b.size && [...a].every((side) => b.has(side)) },
  );
  // Every photo. One that shows a design can be chosen; a fixed one is made in any case, or was
  // made already.
  readonly views = computed(() => {
    const template = this.template();
    const used = this.usedSides();
    const made = this.madeViews();
    const main = template?.sides.filter((side) => used.has(side.name)).map((s) => s.mainView) ?? [];
    const shows = (view: Template['views'][number]) => view.surfaces.some((s) => used.has(s.side));
    const scene = template?.views.find((view) => view.kind === 'scene' && shows(view));
    return (template?.views ?? []).map((view) => {
      const shown = shows(view);
      const fixed = main.includes(view.name) || (made.has(view.name) && !this.outdated());
      const usual = made.size > 0 ? made.has(view.name) : view === scene;
      const chosen = shown && (fixed || (this.viewChoices()[view.name] ?? usual));
      return { view, shown, fixed, chosen };
    });
  });

  chooseView(name: string, chosen: boolean) {
    this.viewChoices.update((choices) => ({ ...choices, [name]: chosen }));
  }

  // ---- Saving. The draft is saved a moment after each step.

  private readonly savedWork = linkedSignal(() => this.opening());
  private readonly saveProblem = signal<{ work: Work; text: string } | undefined>(undefined);
  private readonly changedElsewhere = signal(false);
  private saving: Promise<void> | undefined;
  private readonly isSaving = signal(false);

  readonly unsaved = computed(() => this.canEdit() && this.committed() !== this.savedWork());
  readonly saveState = computed<SaveState>(() => {
    if (this.changedElsewhere()) return 'changed-elsewhere';
    if (this.isSaving()) return 'saving';
    if (!this.unsaved()) return 'saved';
    return this.saveProblem()?.work === this.committed() ? 'failed' : 'waiting';
  });
  readonly saveError = computed(() => this.saveProblem()?.text ?? '');

  // Saves until nothing is left. False when that failed.
  async save(): Promise<boolean> {
    while (this.unsaved() && !this.changedElsewhere()) {
      const work = this.committed();
      this.saving ??= this.saveOnce(work).finally(() => (this.saving = undefined));
      await this.saving;
      if (this.saveProblem()) return false;
    }
    return !this.unsaved();
  }

  private async saveOnce(work: Work): Promise<void> {
    this.saveProblem.set(undefined);
    this.isSaving.set(true);
    try {
      await this.home.save(work);
      this.savedWork.set(work);
    } catch (error) {
      if (error instanceof DraftChangedError) this.changedElsewhere.set(true);
      this.saveProblem.set({ work, text: message(error) });
    } finally {
      this.isSaving.set(false);
    }
  }

  // The other window wins.
  loadOther() {
    this.changedElsewhere.set(false);
    this.saveProblem.set(undefined);
    this.home.reopen();
    this.opened.reload();
  }

  // This window wins.
  async keepMine(): Promise<void> {
    try {
      await this.home.ignoreOther();
      this.saveProblem.set(undefined);
      this.changedElsewhere.set(false);
      await this.save();
    } catch (error) {
      this.failure.set(message(error));
    }
  }

  // ---- Actions that take a while.

  readonly busy = signal<'' | 'upload' | 'generate' | 'subject'>('');
  readonly progress = signal('');
  readonly failure = signal('');
  // What was different from what somebody may expect.
  readonly note = signal('');

  // Returns whether the picture is on the product now.
  upload(file: File): Promise<boolean> {
    return this.run('upload', async () => {
      this.note.set('');
      if (await looksLikePsd(file)) {
        await this.uploadPsd(file);
        return;
      }
      const png = await asPng(file);
      this.progress.set('Uploading and checking the file…');
      const design = await this.home.upload(png);
      if (!this.destroyed) this.addDesign(design);
    });
  }

  private async uploadPsd(file: File) {
    this.progress.set('Reading the Photoshop file…');
    const side = this.sideName();
    const count = Object.values(this.work().document.places).reduce(
      (sum, place) => sum + allLayers(place.layers).length,
      0,
    );
    const { layer, designs, notes } = await importPsd(
      file,
      this.area(),
      MAX_LAYERS - count,
      (png) => this.home.upload(png),
      (text) => this.progress.set(text),
    );
    if (this.destroyed) return;
    this.added.update((all) => ({
      ...all,
      ...Object.fromEntries(designs.map((design) => [design.id, design])),
    }));
    // The layers were made for the size of this side.
    this.sideName.set(side);
    const place = commands.add(this.place(), [layer]);
    if (this.step(`Add ${layer.name}`, this.with(place))) this.select([layer.id]);
    this.note.set(notes.join(' '));
  }

  // Does one thing at a time, and shows what went wrong.
  async run(
    name: 'upload' | 'generate' | 'subject',
    action: () => Promise<void>,
  ): Promise<boolean> {
    if (this.busy() || !this.canEdit()) return false;
    this.failure.set('');
    this.busy.set(name);
    try {
      await action();
      return true;
    } catch (error) {
      if (error instanceof DraftChangedError) this.changedElsewhere.set(true);
      this.failure.set(message(error));
      return false;
    } finally {
      this.busy.set('');
      this.progress.set('');
    }
  }

  private async renew(designId: string): Promise<string> {
    return (await this.home.getDesign(designId)).previewUrl;
  }

  private destroyed = false;

  constructor() {
    inject(DestroyRef).onDestroy(() => (this.destroyed = true));
    effect(() => {
      const designs = this.designs();
      const layers = Object.values(this.work().document.places).flatMap((place) =>
        allLayers(place.layers),
      );
      for (const layer of layers) {
        if (layer.type === 'text') {
          // What went wrong is in `fonts.failure`.
          untracked(() => this.fonts.load(layer.text).catch(() => undefined));
        }
        if (layer.type !== 'image') continue;
        const { designId } = layer;
        const url = designs[designId]?.previewUrl;
        if (url) untracked(() => this.pictures.load(designId, url, () => this.renew(designId)));
      }
    });
    effect((onCleanup) => {
      if (this.saveState() !== 'waiting') return;
      this.committed();
      const timer = setTimeout(() => void this.save(), SAVE_AFTER_MS);
      onCleanup(() => clearTimeout(timer));
    });
  }
}
