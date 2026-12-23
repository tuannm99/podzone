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

import { ProductService } from '../../product-page/product.service';
import type { StoreScope } from '../../store-scope';
import { DesignApiService, DraftChangedError } from '../design-api.service';
import { MockupApiService } from '../mockup-api.service';
import {
  MAX_DESIGN_BYTES,
  sameName,
  words,
  type Design,
  type Revision,
  type Template,
  type TemplateSide,
  type TemplateView,
} from '../mockup.types';
import { RevisionService } from '../revision.service';
import * as commands from './core/commands';
import {
  allLayers,
  emptyDocument,
  findLayer,
  imageLayer,
  isImage,
  isLocked,
  placeOf,
  plainImage,
  selectedImages,
  tooLarge,
  visibleImages,
  withPlace,
  type DesignDocument,
  type Place,
  type Size,
} from './core/document';
import { boundsOf, boxOf, coverage, dpiOf, fitBox } from './core/geometry';
import { current, go, push, startHistory } from './core/history';
import { printFile } from './core/print';
import { Pictures, loadImage } from './pictures';

const SAVE_AFTER_MS = 1000;
// Steps of the same kind belong together when they follow each other this fast.
const MERGE_MS = 800;
// Addresses of photos work for 15 minutes, and people work for longer.
const RENEW_AFTER_MS = 10 * 60 * 1000;
// The server deletes drawn files after a day.
const REUSE_DRAWN_MS = 60 * 60 * 1000;

export type Work = { templateId: string; document: DesignDocument };
export type SaveState = 'saved' | 'waiting' | 'saving' | 'failed' | 'changed-elsewhere';

const message = (error: unknown) => (error instanceof Error ? error.message : String(error));

export const areaOf = (side: TemplateSide): Size => ({
  width: side.printWidthMm,
  height: side.printHeightMm,
});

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

// Owns the draft of the product of the page (PZEP-0028): its steps, what is selected, saving, and
// making a revision of it.
@Injectable()
export class EditorService {
  private readonly api = inject(DesignApiService);
  private readonly mockups = inject(MockupApiService);
  private readonly products = inject(ProductService);
  private readonly revisions = inject(RevisionService);
  readonly pictures = inject(Pictures);
  readonly canEdit = this.products.canEdit;

  readonly product = computed(() =>
    this.products.product.hasValue() ? this.products.product.value() : undefined,
  );

  // ---- What is opened: the draft, or what was generated before drafts existed.

  readonly opened = resource({
    params: () => {
      const scope = this.products.scope();
      const productId = this.products.productId();
      return scope && productId && this.revisions.saved.hasValue()
        ? { scope, productId, revision: this.revisions.saved.value() }
        : undefined;
    },
    loader: async ({ params: { scope, productId, revision } }) => {
      const [catalog, draft] = await Promise.all([
        this.mockups.listTemplates(),
        this.api.getDraft(scope, productId),
      ]);
      const number = Number(draft.number);
      const saved = number > 0 ? draft : undefined;
      const templateId = saved?.templateId ?? revision?.templateId;
      // Usually an older version of a template in the catalog.
      const older =
        templateId && !catalog.templates.some((item) => item.id === templateId)
          ? await this.mockups.getTemplate(templateId)
          : undefined;
      const document = saved
        ? (JSON.parse(saved.document) as DesignDocument)
        : revision
          ? documentOf(revision)
          : emptyDocument;
      const designs = saved ? (saved.designs ?? []) : (revision?.placements ?? []).map(designOf);
      const published = !!revision && (!saved || saved.revisionId === revision.id);
      return { at: Date.now(), catalog, older, templateId, document, designs, number, published };
    },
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

  // Not the product itself, which changes with an approval. That must not begin a new history.
  private readonly productType = computed(() => this.product()?.productType ?? '');
  private readonly opening = computed<Work>(() => {
    const loaded = this.loaded();
    const type = this.productType();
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
      this.fresh = { id, at: now, template: this.mockups.getTemplate(id) };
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
    for (const variant of this.product()?.variants ?? []) {
      if (variant.archived || !variant.color) continue;
      const color = known.find((item) => sameName(item.name, variant.color))?.name;
      const list = color ? matched : missing;
      const name = color ?? variant.color;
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
  readonly selectedImages = computed(() => selectedImages(this.place().layers, this.selection()));
  // One picture, alone or in a selected group.
  readonly single = computed(() => {
    const images = this.selectedImages();
    return images.length === 1 ? images[0] : undefined;
  });
  readonly locked = computed(() =>
    this.selection().some((id) => isLocked(this.place().layers, id)),
  );
  // The frame around the selection. That of a single picture is turned with it.
  readonly box = computed(() => {
    const single = this.single();
    if (single) return single;
    const bounds = boundsOf(this.selectedImages());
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
    const size = layer && this.sizeOf(layer.designId);
    if (!layer || !size) return;
    this.change('Fit', (place, _, area) =>
      commands.setBox(place, layer.id, fitBox(size, area), area),
    );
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
      (name) => visibleImages(placeOf(document, name).layers).length > 0,
    );
  }

  // ---- Pictures.

  private readonly added = signal<Record<string, Design>>({});
  readonly designs = computed<Record<string, Design>>(() => ({
    ...Object.fromEntries((this.loaded()?.designs ?? []).map((design) => [design.id, design])),
    ...this.added(),
  }));
  readonly sizeOf = (designId: string): Size | undefined => this.designs()[designId];

  addDesign(design: Design) {
    if (design.status !== 'ready' || this.conflicts(this.sideName()).length > 0) return;
    this.added.update((all) => ({ ...all, [design.id]: design }));
    const name = design.name.replace(/\.png$/i, '');
    const layer = imageLayer(design.id, name, fitBox(design, this.area()));
    if (this.step(`Add ${name}`, this.with(commands.add(this.place(), [layer])))) {
      this.select([layer.id]);
    }
  }

  // ---- Problems of the print.

  quality(layer: { designId: string; width: number; height: number }): number {
    const size = this.sizeOf(layer.designId);
    return size ? Math.floor(dpiOf(layer, size)) : 0;
  }

  readonly cannotGenerate = computed(() => {
    const template = this.template();
    if (!template) return 'Choose a product template first.';
    let used = false;
    for (const side of template.sides) {
      const images = visibleImages(placeOf(this.work().document, side.name).layers);
      if (images.length === 0) continue;
      used = true;
      if (images.every((layer) => coverage(layer, areaOf(side)) === 'outside')) {
        return `The design on the ${words(side.name)} is outside the print area.`;
      }
      const [conflict] = this.conflicts(side.name);
      if (conflict) {
        return `The ${words(side.name)} and the ${words(conflict)} share a part of the product. Use one of them.`;
      }
      const coarse = images.find((layer) => this.quality(layer) < this.minDpi());
      if (coarse) {
        return `“${coarse.name}” on the ${words(side.name)} has ${this.quality(coarse)} DPI. A print needs at least ${this.minDpi()}: make it smaller or use a larger file.`;
      }
    }
    return used ? '' : 'Add a picture first.';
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

  private readonly madeViews = computed(() => {
    const revision = this.revisions.revision();
    const made = revision?.templateId === this.template()?.id ? revision?.renders : undefined;
    return new Set(made?.map((render) => render.view).filter(Boolean));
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
          .filter(([, place]) => visibleImages(place.layers).length > 0)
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
  private readonly number = linkedSignal(() => this.loaded()?.number ?? 0);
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
    const scope = this.products.scope();
    if (!scope) return;
    this.saveProblem.set(undefined);
    this.isSaving.set(true);
    try {
      const number = await this.api.saveDraft(scope, this.products.productId(), {
        templateId: work.templateId,
        document: JSON.stringify(work.document),
        number: this.number(),
      });
      this.number.set(number);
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
    this.revisions.saved.reload();
    this.opened.reload();
  }

  // This window wins.
  async keepMine(): Promise<void> {
    const scope = this.products.scope();
    if (!scope) return;
    try {
      const other = await this.api.getDraft(scope, this.products.productId());
      this.number.set(Number(other.number));
      this.saveProblem.set(undefined);
      this.changedElsewhere.set(false);
      await this.save();
    } catch (error) {
      this.failure.set(message(error));
    }
  }

  // ---- Actions that take a while.

  readonly busy = signal<'' | 'upload' | 'generate'>('');
  readonly progress = signal('');
  readonly failure = signal('');

  // Returns whether the picture is on the product now.
  upload(file: File): Promise<boolean> {
    return this.run('upload', async (scope) => {
      if (file.type !== 'image/png') throw new Error('Choose a PNG file.');
      if (file.size > MAX_DESIGN_BYTES) throw new Error('The file is larger than 50 MB.');
      this.progress.set('Uploading and checking the file…');
      const design = await this.api.upload(scope, file);
      if (!this.destroyed) this.addDesign(design);
    });
  }

  private readonly drawnFiles = new Map<string, { layers: string; designId: string; at: number }>();

  // Draws the sides that the server cannot make from one file, and returns the ids of the files.
  private async drawSides(scope: StoreScope): Promise<{ side: string; designId: string }[]> {
    const drawn: { side: string; designId: string }[] = [];
    for (const side of this.template()?.sides ?? []) {
      const place = placeOf(this.committed().document, side.name);
      const images = visibleImages(place.layers);
      if (images.length === 0 || plainImage(place, this.sizeOf)) continue;
      const layers = this.committed().templateId + JSON.stringify(place.layers);
      const earlier = this.drawnFiles.get(side.name);
      if (earlier?.layers === layers && Date.now() - earlier.at < REUSE_DRAWN_MS) {
        drawn.push({ side: side.name, designId: earlier.designId });
        continue;
      }
      this.progress.set(`Drawing the ${words(side.name)}…`);
      const originals = new Map<string, HTMLImageElement>();
      for (const id of new Set(images.map((layer) => layer.designId))) {
        // A new address, because the one from before may have expired.
        const { imageUrl } = await this.api.getDesign(scope, id);
        const image = await loadImage(imageUrl);
        await image.decode();
        originals.set(id, image);
      }
      const blob = await printFile(place, areaOf(side), (id) => originals.get(id));
      if (blob.size > MAX_DESIGN_BYTES) {
        throw new Error(`The drawing of the ${words(side.name)} is larger than 50 MB.`);
      }
      this.progress.set(`Uploading the ${words(side.name)}…`);
      const file = new File([blob], `${side.name}.png`, { type: 'image/png' });
      const { id } = await this.api.upload(scope, file, true);
      this.drawnFiles.set(side.name, { layers, designId: id, at: Date.now() });
      drawn.push({ side: side.name, designId: id });
    }
    return drawn;
  }

  // Makes a revision if something changed, and starts every image that is missing.
  generate(): Promise<boolean> {
    return this.run('generate', async (scope) => {
      const refusal = this.cannotGenerate();
      if (refusal) throw new Error(refusal);
      const views = this.views().filter((item) => item.chosen);
      let revision = this.revisions.revision();
      if (!revision || this.outdated()) {
        const work = this.committed();
        const productId = this.products.productId();
        this.progress.set('Saving…');
        if (!(await this.save())) throw new Error(this.saveError());
        const drawn = await this.drawSides(scope);
        this.progress.set('Starting the images…');
        const id = await this.api.publishDraft(scope, productId, { number: this.number(), drawn });
        revision = await this.mockups.getRevision(scope, id);
        this.revisions.revision.set(revision);
        this.published.set(work);
      }
      const { matched } = this.colors();
      const colors = matched.length > 0 ? matched : [this.colorName()];
      const names = views.map((item) => item.view.name);
      this.revisions.revision.set(
        await this.mockups.renderRevision(scope, revision.id, colors, names),
      );
    });
  }

  private async run(
    name: 'upload' | 'generate',
    action: (scope: StoreScope) => Promise<void>,
  ): Promise<boolean> {
    const scope = this.products.scope();
    if (!scope || this.busy() || !this.canEdit()) return false;
    this.failure.set('');
    this.busy.set(name);
    try {
      await action(scope);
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
    const scope = this.products.scope();
    return scope ? (await this.api.getDesign(scope, designId)).previewUrl : '';
  }

  private destroyed = false;

  constructor() {
    inject(DestroyRef).onDestroy(() => (this.destroyed = true));
    effect(() => {
      const designs = this.designs();
      const wanted = Object.values(this.work().document.places).flatMap((place) =>
        allLayers(place.layers).filter(isImage),
      );
      for (const { designId } of wanted) {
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

type SavedPlacement = Revision['placements'][number];

// The pictures of a revision. The Design service has the files themselves.
function designOf({ designId, art }: SavedPlacement): Design {
  return { ...art, id: designId, status: 'ready', error: '', imageUrl: '' };
}

function documentOf(revision: Revision): DesignDocument {
  return revision.placements.reduce((document, placement) => {
    const { side, designId, art, widthMm, centerXMm, centerYMm, rotationDegrees } = placement;
    const layer = imageLayer(designId, art.name.replace(/\.png$/i, ''), {
      x: centerXMm,
      y: centerYMm,
      width: widthMm,
      height: Math.round(((widthMm * art.height) / art.width) * 100) / 100,
      rotation: rotationDegrees,
    });
    return withPlace(document, side, { layers: [layer], guides: [] });
  }, emptyDocument);
}
