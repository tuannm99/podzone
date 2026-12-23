import { Injectable, computed, inject, resource, signal } from '@angular/core';

import { BackofficeGraphqlService, type GraphQLResult } from '../backoffice-graphql.service';
import { PRODUCT_FIELDS, type Product } from '../product.types';
import { injectStorePermission, injectStoreScope } from '../store-scope';

const ACTIVE_PRODUCTS_QUERY = `
  query OrderableProducts($collection: CollectionInput) {
    products(collection: $collection) {
      items { ${PRODUCT_FIELDS} }
      pageInfo { hasNext }
    }
  }
`;
const CREATE_ORDER = `
  mutation CreateOrder($input: CreateOrderInput!) { createOrder(input: $input) { id } }
`;

export type CreateOrderInput = {
  customerName: string;
  email: string;
  phone: string;
  shippingAddress: {
    line1: string;
    line2: string;
    city: string;
    region: string;
    postalCode: string;
    country: string;
  };
  lines: { variantId: string; quantity: number }[];
  shippingCharged: string | null;
  discount: string | null;
  tax: string | null;
};

// crypto.randomUUID is missing on pages served without HTTPS.
function randomId(): string {
  return [...crypto.getRandomValues(new Uint8Array(16))]
    .map((byte) => byte.toString(16).padStart(2, '0'))
    .join('');
}

// Route-scoped: finds what can be ordered and creates one order (PZEP-0025).
@Injectable()
export class NewOrderService {
  private readonly graphql = inject(BackofficeGraphqlService);

  readonly scope = injectStoreScope();
  readonly canCreate = injectStorePermission(this.scope, 'store:update');
  readonly search = signal('');

  // One id for the whole visit: if the answer to a first try is lost, the second
  // try gets the same order instead of making another one.
  private readonly requestId = randomId();
  private readonly _saving = signal(false);
  readonly saving = this._saving.asReadonly();

  readonly found = resource({
    params: () => {
      const scope = this.scope();
      return scope && { scope, search: this.search() };
    },
    loader: async ({ params }) => {
      const result = await this.graphql.query<{
        products: { items: Product[]; pageInfo: { hasNext: boolean } };
      }>(
        ACTIVE_PRODUCTS_QUERY,
        {
          collection: {
            page: 1,
            pageSize: 10,
            search: params.search,
            filters: [{ field: 'status', operator: 'EQ', values: ['active'] }],
            sortBy: 'title',
            sortDirection: 'ASC',
          },
        },
        params.scope,
      );
      if (!result.success) throw new Error(result.message);
      return result.data.products;
    },
  });
  readonly products = computed(() => (this.found.hasValue() ? this.found.value().items : []));
  readonly hasMore = computed(() => this.found.hasValue() && this.found.value().pageInfo.hasNext);

  async create(input: CreateOrderInput): Promise<GraphQLResult<{ createOrder: { id: string } }>> {
    const scope = this.scope();
    if (!scope) return { success: false, message: 'No store selected.' };
    this._saving.set(true);
    try {
      return await this.graphql.query<{ createOrder: { id: string } }>(
        CREATE_ORDER,
        { input: { requestId: this.requestId, ...input } },
        scope,
      );
    } finally {
      this._saving.set(false);
    }
  }
}
