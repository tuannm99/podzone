import {
  DestroyRef,
  Injectable,
  computed,
  effect,
  inject,
  linkedSignal,
  resource,
  signal,
} from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute, Router } from '@angular/router';

import { normalizePageInfo, type CollectionQuery } from '../../../shared/services/collection-types';
import { ProductService } from '../product-page/product.service';
import type { StoreScope } from '../store-scope';
import { DesignApiService } from './design-api.service';
import { MockupApiService } from './mockup-api.service';
import { MAX_DESIGN_BYTES, sameName, type Art, type Design, type Placement } from './mockup.types';
import { fit, samePlacements } from './placement';

const POLL_MS = 2000;
const DESIGNS_PER_PAGE = 12;

type Side = { design: Art; placement: Placement };

const message = (error: unknown) => (error instanceof Error ? error.message : String(error));

// Owns the design of the product of the page (PZEP-0026): what is placed, the saved
// revision with its images, and the designs of the store.
@Injectable()
export class DesignService {
  private readonly mockups = inject(MockupApiService);
  private readonly designApi = inject(DesignApiService);
  private readonly products = inject(ProductService);
  private readonly router = inject(Router);
  private readonly queryParams = toSignal(inject(ActivatedRoute).queryParamMap, {
    requireSync: true,
  });
  private destroyed = false;

  private readonly product = computed(() =>
    this.products.product.hasValue() ? this.products.product.value() : undefined,
  );
  private readonly productType = computed(() => this.product()?.productType ?? '');
  readonly approvedId = computed(() => this.product()?.approvedDesignRevisionId ?? '');
  readonly canEdit = this.products.canEdit;

  // ---- What was saved last, with everything that is needed to draw it.

  readonly saved = resource({
    params: () => {
      const scope = this.products.scope();
      const productId = this.products.productId();
      return scope && productId ? { scope, productId } : undefined;
    },
    loader: async ({ params: { scope, productId } }) => {
      const [catalog, revision] = await Promise.all([
        this.mockups.listTemplates(),
        this.mockups.latestRevision(scope, productId),
      ]);
      if (!revision) return { catalog, revision, template: undefined, sides: [] };
      // Usually an older version of a template in the catalog.
      const template =
        catalog.templates.find((item) => item.id === revision.templateId) ??
        (await this.mockups.getTemplate(revision.templateId));
      const sides = revision.placements.map(({ art, ...placement }) => ({
        placement,
        design: art,
      }));
      return { catalog, revision, template, sides };
    },
  });
  private readonly loaded = computed(() =>
    this.saved.hasValue() ? this.saved.value() : undefined,
  );

  readonly revision = linkedSignal(() => this.loaded()?.revision);
  readonly warnDpi = computed(() => this.loaded()?.catalog.warnDpi ?? 0);
  readonly minDpi = computed(() => this.loaded()?.catalog.minDpi ?? 0);

  // ---- What is edited.

  readonly template = linkedSignal(() => {
    const loaded = this.loaded();
    const templates = loaded?.catalog.templates ?? [];
    return (
      loaded?.template ??
      templates.find((item) => sameName(item.productType, this.productType())) ??
      templates[0]
    );
  });
  readonly templates = computed(() => {
    const templates = this.loaded()?.catalog.templates ?? [];
    const current = this.template();
    return !current || templates.some((item) => item.id === current.id)
      ? templates
      : [{ ...current, name: `${current.name} (older version)` }, ...templates];
  });
  readonly sides = linkedSignal<Record<string, Side>>(() =>
    Object.fromEntries((this.loaded()?.sides ?? []).map((side) => [side.placement.side, side])),
  );
  private readonly placements = computed(() =>
    Object.values(this.sides()).map((side) => side.placement),
  );
  readonly dirty = computed(() => {
    const revision = this.revision();
    if (!revision) return this.placements().length > 0;
    return (
      revision.templateId !== this.template()?.id ||
      !samePlacements(revision.placements, this.placements())
    );
  });

  // The colors of the active variants, and which of them the template can show.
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

  chooseTemplate(id: string) {
    const template = this.templates().find((item) => item.id === id);
    if (!template) return;
    this.template.set(template);
    // Another product has other print areas, so the designs are placed again.
    this.sides.update((current) =>
      Object.fromEntries(
        template.sides
          .filter((side) => current[side.name])
          .map((side) => {
            const { design, placement } = current[side.name];
            return [side.name, { design, placement: fit(placement.designId, design, side) }];
          }),
      ),
    );
  }

  // Sides with a design that share a part of the product with this one.
  conflicts(sideName: string): string[] {
    const side = this.template()?.sides.find((item) => item.name === sideName);
    return side?.overlaps.filter((name) => this.sides()[name]) ?? [];
  }

  place(sideName: string, design: Design) {
    const side = this.template()?.sides.find((item) => item.name === sideName);
    if (!side || design.status !== 'ready' || this.conflicts(sideName).length > 0) return;
    const placement = fit(design.id, design, side);
    this.sides.update((current) => ({ ...current, [sideName]: { design, placement } }));
  }

  move(placement: Placement) {
    this.sides.update((current) => ({
      ...current,
      [placement.side]: { ...current[placement.side], placement },
    }));
  }

  clear(sideName: string) {
    this.sides.update(({ [sideName]: _removed, ...rest }) => rest);
  }

  // ---- The photos to make.

  private readonly madeViews = computed(() => {
    const revision = this.revision();
    const made = revision?.templateId === this.template()?.id ? revision?.renders : undefined;
    return new Set(made?.map((render) => render.view).filter(Boolean));
  });
  // What was switched on or off by hand, by the name of the view.
  private readonly viewChoices = linkedSignal<string | undefined, Record<string, boolean>>({
    source: () => this.template()?.id,
    computation: () => ({}),
  });
  // Every photo that shows a design. A fixed one is made in any case, or was made already.
  readonly views = computed(() => {
    const template = this.template();
    const placed = this.sides();
    const made = this.madeViews();
    const main = template?.sides.filter((side) => placed[side.name]).map((side) => side.mainView);
    const shown = (template?.views ?? []).filter((view) => view.sides.some((name) => placed[name]));
    const scene = shown.find((view) => view.kind === 'scene');
    return shown.map((view) => {
      const fixed = !!main?.includes(view.name) || (made.has(view.name) && !this.dirty());
      const usual = made.size > 0 ? made.has(view.name) : view === scene;
      const chosen = fixed || (this.viewChoices()[view.name] ?? usual);
      return { name: view.name, fixed, chosen };
    });
  });

  chooseView(name: string, chosen: boolean) {
    this.viewChoices.update((choices) => ({ ...choices, [name]: chosen }));
  }

  // ---- The designs of the store.

  readonly designQuery = computed<CollectionQuery>(() => ({
    page: Number(this.queryParams().get('designPage')) || 1,
    pageSize: DESIGNS_PER_PAGE,
    search: this.queryParams().get('designSearch') ?? undefined,
    sortBy: 'createdAt',
    sortDirection: 'SORT_DIRECTION_DESC',
  }));
  readonly designs = resource({
    params: () => {
      const scope = this.products.scope();
      return scope ? { scope, query: this.designQuery() } : undefined;
    },
    loader: async ({ params: { scope, query } }) => {
      const { designs, pageInfo } = await this.designApi.listDesigns(scope, query);
      return { items: designs ?? [], pageInfo: normalizePageInfo(pageInfo, query) };
    },
  });

  searchDesigns(search: string) {
    this.navigate({ designSearch: search || null, designPage: null });
  }

  showDesignPage(page: number) {
    this.navigate({ designPage: page });
  }

  private navigate(queryParams: Record<string, string | number | null>) {
    void this.router.navigate([], { queryParams, queryParamsHandling: 'merge' });
  }

  // ---- Actions. Each returns an empty text, or what went wrong.

  readonly busy = signal<'' | 'upload' | 'generate' | 'approve'>('');

  upload(file: File, sideName: string): Promise<string> {
    return this.run('upload', async (scope) => {
      if (file.type !== 'image/png') return 'Choose a PNG file.';
      if (file.size > MAX_DESIGN_BYTES) return 'The file is larger than 50 MB.';
      let design = await this.designApi.upload(scope, file);
      while (design.status === 'uploading' || design.status === 'checking') {
        await new Promise((resolve) => setTimeout(resolve, POLL_MS / 2));
        if (this.destroyed) return '';
        design = await this.designApi.getDesign(scope, design.id);
      }
      this.designs.reload();
      if (design.status === 'rejected') return `${design.name}: ${design.error}`;
      this.place(sideName, design);
      return '';
    });
  }

  // Saves the placement if it changed, and starts every image that is missing.
  generate(shownColor: string): Promise<string> {
    return this.run('generate', async (scope) => {
      let revision = this.revision();
      const template = this.template();
      const views = this.views().filter((view) => view.chosen);
      if (!template) return 'Choose a product template first.';
      if (!revision || this.dirty()) {
        const id = await this.designApi.createRevision(scope, {
          productId: this.products.productId(),
          templateId: template.id,
          placements: this.placements(),
        });
        revision = await this.mockups.getRevision(scope, id);
        this.revision.set(revision);
      }
      const { matched } = this.colors();
      const colors = matched.length > 0 ? matched : [shownColor];
      this.revision.set(
        await this.mockups.renderRevision(
          scope,
          revision.id,
          colors,
          views.map((view) => view.name),
        ),
      );
      return '';
    });
  }

  approve(): Promise<string> {
    return this.run('approve', async () => {
      const revision = this.revision();
      if (!revision) return 'Generate the images first.';
      const result = await this.products.approveDesign(revision.id);
      return result.success ? '' : result.message;
    });
  }

  async download(side: string): Promise<string> {
    const scope = this.products.scope();
    const revision = this.revision();
    if (!scope || !revision) return '';
    try {
      await this.mockups.downloadPrintFile(scope, revision.id, side);
      return '';
    } catch (error) {
      return message(error);
    }
  }

  private async run(
    name: 'upload' | 'generate' | 'approve',
    action: (scope: StoreScope) => Promise<string>,
  ): Promise<string> {
    const scope = this.products.scope();
    if (!scope || this.busy()) return '';
    this.busy.set(name);
    try {
      return await action(scope);
    } catch (error) {
      return message(error);
    } finally {
      this.busy.set('');
    }
  }

  // ---- Progress of the images.

  readonly pending = computed(
    () =>
      this.revision()?.renders.filter(({ status }) => status === 'queued' || status === 'running')
        .length ?? 0,
  );
  private readonly polls = signal(0);

  constructor() {
    inject(DestroyRef).onDestroy(() => (this.destroyed = true));
    effect((onCleanup) => {
      this.polls();
      if (this.pending() === 0) return;
      const timer = setTimeout(() => void this.poll(), POLL_MS);
      onCleanup(() => clearTimeout(timer));
    });
  }

  private async poll() {
    const scope = this.products.scope();
    const id = this.revision()?.id;
    if (!scope || !id) return;
    try {
      const latest = await this.mockups.getRevision(scope, id);
      if (this.revision()?.id === id) this.revision.set(latest);
    } catch {
      // The next poll tries again.
    } finally {
      this.polls.update((count) => count + 1);
    }
  }
}
