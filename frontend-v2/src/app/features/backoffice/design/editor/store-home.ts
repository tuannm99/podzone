import { Injectable, computed, inject } from '@angular/core';

import { ProductService } from '../../product-page/product.service';
import type { StoreScope } from '../../store-scope';
import { DesignApiService } from '../design-api.service';
import { MockupApiService } from '../mockup-api.service';
import { MAX_DESIGN_BYTES, type Design, type Revision } from '../mockup.types';
import { RevisionService } from '../revision.service';
import { emptyDocument, imageLayer, withPlace, type DesignDocument } from './core/document';
import type { EditorHome, Opened, Work } from './editor-home';

// The draft of the product of the page.
@Injectable()
export class StoreHome implements EditorHome {
  private readonly api = inject(DesignApiService);
  private readonly mockups = inject(MockupApiService);
  private readonly products = inject(ProductService);
  private readonly revisions = inject(RevisionService);

  private readonly product = computed(() =>
    this.products.product.hasValue() ? this.products.product.value() : undefined,
  );
  readonly title = computed(() => this.product()?.title ?? '');
  readonly productType = computed(() => this.product()?.productType ?? '');
  readonly productColors = computed(() =>
    (this.product()?.variants ?? [])
      .filter((variant) => !variant.archived && variant.color)
      .map((variant) => variant.color),
  );
  readonly canEdit = this.products.canEdit;
  readonly made = computed(() => {
    const revision = this.revisions.revision();
    return (
      revision && {
        templateId: revision.templateId,
        views: revision.renders.map((render) => render.view).filter(Boolean),
      }
    );
  });

  readonly request = computed(() => {
    const scope = this.products.scope();
    const productId = this.products.productId();
    return scope && productId && this.revisions.saved.hasValue()
      ? { scope, productId, revision: this.revisions.saved.value() }
      : undefined;
  });

  // Of the draft that is open.
  private number = 0;

  async open(): Promise<Opened> {
    const { scope, productId, revision } = this.request()!;
    const [catalog, draft] = await Promise.all([
      this.mockups.listTemplates(),
      this.api.getDraft(scope, productId),
    ]);
    this.number = Number(draft.number);
    const saved = this.number > 0 ? draft : undefined;
    const templateId = saved?.templateId ?? revision?.templateId;
    const older =
      templateId && !catalog.templates.some((item) => item.id === templateId)
        ? await this.mockups.getTemplate(templateId)
        : undefined;
    return {
      catalog,
      older,
      templateId,
      document: saved
        ? (JSON.parse(saved.document) as DesignDocument)
        : revision
          ? documentOf(revision)
          : emptyDocument,
      designs: saved ? (saved.designs ?? []) : (revision?.placements ?? []).map(designOf),
      published: !!revision && (!saved || saved.revisionId === revision.id),
    };
  }

  reopen() {
    this.revisions.saved.reload();
  }

  getTemplate(id: string) {
    return this.mockups.getTemplate(id);
  }

  async save(work: Work) {
    this.number = await this.api.saveDraft(this.scope(), this.products.productId(), {
      templateId: work.templateId,
      document: JSON.stringify(work.document),
      number: this.number,
    });
  }

  async ignoreOther() {
    const other = await this.api.getDraft(this.scope(), this.products.productId());
    this.number = Number(other.number);
  }

  upload(file: File) {
    if (file.size > MAX_DESIGN_BYTES) throw new Error('The file is larger than 50 MB.');
    return this.api.upload(this.scope(), file);
  }

  getDesign(id: string) {
    return this.api.getDesign(this.scope(), id);
  }

  // Makes a revision of the saved draft, and returns it.
  async publish(drawn: { side: string; designId: string }[]): Promise<Revision> {
    const scope = this.scope();
    const id = await this.api.publishDraft(scope, this.products.productId(), {
      number: this.number,
      drawn,
    });
    return this.mockups.getRevision(scope, id);
  }

  scope(): StoreScope {
    const scope = this.products.scope();
    if (!scope) throw new Error('Choose a store first.');
    return scope;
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
