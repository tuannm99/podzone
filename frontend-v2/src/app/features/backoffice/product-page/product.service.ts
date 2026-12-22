import { HttpClient } from '@angular/common/http';
import { Injectable, computed, inject, resource, signal } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute } from '@angular/router';
import { firstValueFrom } from 'rxjs';

import { environment } from '../../../../environments/environment';
import { BackofficeGraphqlService, type GraphQLResult } from '../backoffice-graphql.service';
import {
  PRODUCT_FIELDS,
  toProductInput,
  type Product,
  type ProductDraft,
  type ProductStatus,
} from '../product.types';
import { injectStorePermission, injectStoreScope } from '../store-scope';

const PRODUCT_QUERY = `query Product($id: ID!) { product(id: $id) { ${PRODUCT_FIELDS} } }`;
const CREATE_PRODUCT = `
  mutation CreateProduct($input: ProductInput!) {
    product: createProduct(input: $input) { ${PRODUCT_FIELDS} }
  }
`;
const UPDATE_PRODUCT = `
  mutation UpdateProduct($id: ID!, $version: Int!, $input: ProductInput!) {
    product: updateProduct(id: $id, version: $version, input: $input) { ${PRODUCT_FIELDS} }
  }
`;
const SET_STATUS = `
  mutation SetProductStatus($id: ID!, $status: ProductStatus!) {
    product: setProductStatus(id: $id, status: $status) { ${PRODUCT_FIELDS} }
  }
`;
const APPROVE_DESIGN = `
  mutation ApproveProductDesign($id: ID!, $revisionId: ID!) {
    product: approveProductDesign(productId: $id, revisionId: $revisionId) { ${PRODUCT_FIELDS} }
  }
`;

export type PartnerOption = { id: string; name: string };

// Route-scoped: owns one product and its changes (PZEP-0025). Without an id in the
// URL the page makes a new one.
@Injectable()
export class ProductService {
  private readonly graphql = inject(BackofficeGraphqlService);
  private readonly http = inject(HttpClient);
  private readonly paramMap = toSignal(inject(ActivatedRoute).paramMap, { requireSync: true });

  readonly scope = injectStoreScope();
  readonly canEdit = injectStorePermission(this.scope, 'store_config:update');
  readonly productId = computed(() => this.paramMap().get('productId') ?? '');

  private readonly _saving = signal(false);
  readonly saving = this._saving.asReadonly();

  readonly product = resource({
    params: () => {
      const scope = this.scope();
      const id = this.productId();
      return scope && id ? { scope, id } : undefined;
    },
    loader: async ({ params }) => {
      const result = await this.graphql.query<{ product: Product }>(
        PRODUCT_QUERY,
        { id: params.id },
        params.scope,
      );
      if (!result.success) throw new Error(result.message);
      return result.data.product;
    },
  });

  // Not everybody may read partners. The page then leaves the choice as it is.
  private readonly partnerList = resource({
    params: () => this.scope(),
    loader: async ({ params }) => {
      const response = await firstValueFrom(
        this.http.get<{ partners?: PartnerOption[] }>(
          `${environment.apiBaseUrl}/partner/v1/partners`,
          {
            params: {
              tenant_id: params.tenantId,
              status: 'active',
              'collection.pageSize': 100,
              'collection.sortBy': 'name',
              'collection.sortDirection': 'SORT_DIRECTION_ASC',
            },
          },
        ),
      );
      return response.partners ?? [];
    },
  });
  readonly partners = computed(() =>
    this.partnerList.hasValue() ? this.partnerList.value() : undefined,
  );

  save(draft: ProductDraft): Promise<GraphQLResult<{ product: Product }>> {
    const input = toProductInput(draft);
    const current = this.product.hasValue() ? this.product.value() : undefined;
    return current
      ? this.change(UPDATE_PRODUCT, { id: current.id, version: current.version, input })
      : this.change(CREATE_PRODUCT, { input });
  }

  setStatus(status: ProductStatus): Promise<GraphQLResult<{ product: Product }>> {
    return this.change(SET_STATUS, { id: this.productId(), status });
  }

  approveDesign(revisionId: string): Promise<GraphQLResult<{ product: Product }>> {
    return this.change(APPROVE_DESIGN, { id: this.productId(), revisionId });
  }

  private async change(
    mutation: string,
    variables: Record<string, unknown>,
  ): Promise<GraphQLResult<{ product: Product }>> {
    const scope = this.scope();
    if (!scope) return { success: false, message: 'No store selected.' };
    this._saving.set(true);
    try {
      const result = await this.graphql.query<{ product: Product }>(mutation, variables, scope);
      if (result.success && this.productId()) this.product.set(result.data.product);
      return result;
    } finally {
      this._saving.set(false);
    }
  }
}
