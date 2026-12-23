import { Injectable, inject, resource, signal } from '@angular/core';

import { BackofficeGraphqlService } from '../../backoffice-graphql.service';
import { toDraft, toProductInput } from '../../product.types';
import type { StoreScope } from '../../store-scope';
import { DesignApiService } from '../design-api.service';
import { allLayers, changeLayers, isImage, type DesignDocument } from '../editor/core/document';
import { TrialStorage, type TrialWork } from './trial-storage';

const CREATE_PRODUCT = `
  mutation CreateProduct($input: ProductInput!) {
    product: createProduct(input: $input) { id }
  }
`;

// Makes a draft of a store out of what somebody designed before they had an account (PZEP-0028).
@Injectable()
export class TrialOfferService {
  private readonly storage = inject(TrialStorage);
  private readonly graphql = inject(BackofficeGraphqlService);
  private readonly designs = inject(DesignApiService);

  // A browser that keeps nothing has nothing to offer.
  private readonly stored = resource({
    loader: async () => (await this.storage.work().catch(() => undefined)) ?? null,
  });
  readonly work = () => {
    const work = this.stored.hasValue() ? this.stored.value() : null;
    const used = Object.values(work?.document.places ?? {}).some(
      (place) => place.layers.length > 0,
    );
    return work?.templateId && used ? work : undefined;
  };
  readonly progress = signal('');

  // Returns the id of the product. A second try goes on where the first one stopped.
  async take(scope: StoreScope): Promise<string> {
    let work = this.work();
    if (!work) throw new Error('This design is no longer in the browser.');
    const remember = async (taken: NonNullable<TrialWork['taken']>) => {
      work = { ...work!, taken };
      this.stored.set(work);
      await this.storage.saveWork(work);
      return taken;
    };
    try {
      this.progress.set('Creating the product…');
      let taken =
        work.taken?.storeId === scope.storeId
          ? work.taken
          : await remember({
              storeId: scope.storeId,
              productId: await this.createProduct(scope, work),
              designs: {},
            });
      const pictures = await this.storage.pictures();
      for (const id of usedPictures(work.document)) {
        if (taken.designs[id]) continue;
        const picture = pictures.find((item) => item.id === id);
        if (!picture) throw new Error('A picture of this design is no longer in the browser.');
        this.progress.set(`Uploading ${picture.name}…`);
        const file = new File([picture.file], picture.name, { type: 'image/png' });
        const design = await this.designs.upload(scope, file);
        taken = await remember({ ...taken, designs: { ...taken.designs, [id]: design.id } });
      }
      this.progress.set('Saving the design…');
      await this.designs.saveDraft(scope, taken.productId, {
        templateId: work.templateId,
        document: JSON.stringify(withPictures(work.document, taken.designs)),
        number: 0,
      });
      await this.forget();
      return taken.productId;
    } finally {
      this.progress.set('');
    }
  }

  async forget() {
    await this.storage.clear();
    this.stored.set(null);
  }

  private async createProduct(scope: StoreScope, work: TrialWork): Promise<string> {
    const input = toProductInput({
      ...toDraft(),
      title: `${work.name} from my trial`,
      productType: work.productType,
    });
    const result = await this.graphql.query<{ product: { id: string } }>(
      CREATE_PRODUCT,
      { input },
      scope,
    );
    if (!result.success) throw new Error(result.message);
    return result.data.product.id;
  }
}

function usedPictures(document: DesignDocument): Set<string> {
  const layers = Object.values(document.places).flatMap((place) => allLayers(place.layers));
  return new Set(layers.filter(isImage).map((layer) => layer.designId));
}

function withPictures(document: DesignDocument, ids: Record<string, string>): DesignDocument {
  const places = Object.entries(document.places).map(([side, place]) => [
    side,
    {
      ...place,
      layers: changeLayers(place.layers, (layer) =>
        isImage(layer) ? { ...layer, designId: ids[layer.designId] } : layer,
      ),
    },
  ]);
  return { ...document, places: Object.fromEntries(places) };
}
