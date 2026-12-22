import { Injectable, computed, inject, resource } from '@angular/core';

import {
  normalizePageInfo,
  toGraphQLCollectionInput,
  type WirePageInfo,
} from '../../../shared/services/collection-types';
import { BackofficeGraphqlService } from '../backoffice-graphql.service';
import type { OrderListItem } from '../order.types';
import { injectCollectionQuery, injectStorePermission, injectStoreScope } from '../store-scope';

const ORDERS_QUERY = `
  query Orders($collection: CollectionInput) {
    orders(collection: $collection) {
      items {
        id status customerName country createdAt
        total { amount currency }
        margin { amount currency }
        lines { title quantity }
      }
      pageInfo { total page pageSize totalPages hasNext hasPrevious }
    }
  }
`;

// Route-scoped: owns the list of what buyers ordered (PZEP-0025).
@Injectable()
export class OrderListService {
  private readonly graphql = inject(BackofficeGraphqlService);
  private readonly collection = injectCollectionQuery();

  readonly scope = injectStoreScope();
  readonly canCreate = injectStorePermission(this.scope, 'store:update');
  readonly query = this.collection.query;
  readonly updateQuery = this.collection.update;

  readonly page = resource({
    params: () => {
      const scope = this.scope();
      return scope && { scope, query: this.query() };
    },
    loader: async ({ params }) => {
      const result = await this.graphql.query<{
        orders: { items: OrderListItem[]; pageInfo: WirePageInfo };
      }>(ORDERS_QUERY, { collection: toGraphQLCollectionInput(params.query) }, params.scope);
      if (!result.success) throw new Error(result.message);
      return {
        items: result.data.orders.items,
        total: normalizePageInfo(result.data.orders.pageInfo, params.query).total,
      };
    },
  });

  // `value()` throws while the resource is in its error state.
  readonly rows = computed(() => (this.page.hasValue() ? this.page.value().items : []));
  readonly total = computed(() => (this.page.hasValue() ? this.page.value().total : 0));
}
