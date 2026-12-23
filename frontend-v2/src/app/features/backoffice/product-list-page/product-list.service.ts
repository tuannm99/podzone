import { Injectable, computed, inject, resource } from '@angular/core';

import {
  normalizePageInfo,
  toGraphQLCollectionInput,
  type WirePageInfo,
} from '../../../shared/services/collection-types';
import { BackofficeGraphqlService } from '../backoffice-graphql.service';
import { PRODUCT_FIELDS, type Product } from '../product.types';
import { injectCollectionQuery, injectStorePermission, injectStoreScope } from '../store-scope';

const PRODUCTS_QUERY = `
  query Products($collection: CollectionInput) {
    products(collection: $collection) {
      items { ${PRODUCT_FIELDS} }
      pageInfo { total page pageSize totalPages hasNext hasPrevious }
    }
  }
`;

// Route-scoped: owns the product list (PZEP-0025).
@Injectable()
export class ProductListService {
  private readonly graphql = inject(BackofficeGraphqlService);
  private readonly collection = injectCollectionQuery();

  readonly scope = injectStoreScope();
  readonly canEdit = injectStorePermission(this.scope, 'store_config:update');
  readonly query = this.collection.query;
  readonly updateQuery = this.collection.update;

  readonly page = resource({
    params: () => {
      const scope = this.scope();
      return scope && { scope, query: this.query() };
    },
    loader: async ({ params }) => {
      const result = await this.graphql.query<{
        products: { items: Product[]; pageInfo: WirePageInfo };
      }>(PRODUCTS_QUERY, { collection: toGraphQLCollectionInput(params.query) }, params.scope);
      if (!result.success) throw new Error(result.message);
      return {
        items: result.data.products.items,
        total: normalizePageInfo(result.data.products.pageInfo, params.query).total,
      };
    },
  });

  // `value()` throws while the resource is in its error state.
  readonly rows = computed(() => (this.page.hasValue() ? this.page.value().items : []));
  readonly total = computed(() => (this.page.hasValue() ? this.page.value().total : 0));
}
