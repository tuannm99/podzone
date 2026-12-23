import {
  Injectable,
  computed,
  effect,
  inject,
  linkedSignal,
  resource,
  signal,
} from '@angular/core';

import { ProductService } from '../product-page/product.service';
import { MockupApiService } from './mockup-api.service';
import type { Render, Revision } from './mockup.types';

const POLL_MS = 2000;

const message = (error: unknown) => (error instanceof Error ? error.message : String(error));

// The last revision of the product of the page, with its images (PZEP-0026).
@Injectable()
export class RevisionService {
  private readonly api = inject(MockupApiService);
  private readonly products = inject(ProductService);

  readonly saved = resource({
    params: () => {
      const scope = this.products.scope();
      const productId = this.products.productId();
      return scope && productId ? { scope, productId } : undefined;
    },
    // Null when the product has none.
    loader: async ({ params: { scope, productId } }) =>
      (await this.api.latestRevision(scope, productId)) ?? null,
  });
  readonly revision = linkedSignal<Revision | undefined>(() =>
    this.saved.hasValue() ? (this.saved.value() ?? undefined) : undefined,
  );

  readonly approvedId = computed(() =>
    this.products.product.hasValue()
      ? (this.products.product.value().approvedDesignRevisionId ?? '')
      : '',
  );

  readonly renders = computed(() => {
    const all: Render[] = this.revision()?.renders ?? [];
    const count = (...statuses: Render['status'][]) =>
      all.filter((render) => statuses.includes(render.status)).length;
    return {
      total: all.length,
      mockups: all.filter((render) => render.kind === 'mockup'),
      prints: all.filter((render) => render.kind === 'print'),
      pending: count('queued', 'running'),
      failed: count('failed'),
    };
  });

  readonly cannotApprove = computed(() => {
    const { total, pending, failed } = this.renders();
    if (total === 0) return 'Generate the images first.';
    if (pending > 0) return 'Wait until all images are ready.';
    return failed > 0 ? 'Some images failed. Generate again in the editor.' : '';
  });

  // The following return an empty text, or what went wrong.

  readonly approving = signal(false);

  async approve(): Promise<string> {
    const revision = this.revision();
    if (!revision || this.approving()) return '';
    this.approving.set(true);
    try {
      const result = await this.products.approveDesign(revision.id);
      return result.success ? '' : result.message;
    } catch (error) {
      return message(error);
    } finally {
      this.approving.set(false);
    }
  }

  async download(side: string): Promise<string> {
    const scope = this.products.scope();
    const revision = this.revision();
    if (!scope || !revision) return '';
    try {
      await this.api.downloadPrintFile(scope, revision.id, side);
      return '';
    } catch (error) {
      return message(error);
    }
  }

  // ---- Progress of the images.

  private readonly polls = signal(0);

  constructor() {
    effect((onCleanup) => {
      this.polls();
      if (this.renders().pending === 0) return;
      const timer = setTimeout(() => void this.poll(), POLL_MS);
      onCleanup(() => clearTimeout(timer));
    });
  }

  private async poll() {
    const scope = this.products.scope();
    const id = this.revision()?.id;
    if (!scope || !id) return;
    try {
      const latest = await this.api.getRevision(scope, id);
      if (this.revision()?.id === id) this.revision.set(latest);
    } catch {
      // The next poll tries again.
    } finally {
      this.polls.update((count) => count + 1);
    }
  }
}
