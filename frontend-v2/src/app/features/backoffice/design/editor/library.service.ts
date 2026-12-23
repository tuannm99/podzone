import { Injectable, computed, inject, resource } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute, Router } from '@angular/router';

import {
  normalizePageInfo,
  type CollectionQuery,
} from '../../../../shared/services/collection-types';
import { ProductService } from '../../product-page/product.service';
import { DesignApiService } from '../design-api.service';

const DESIGNS_PER_PAGE = 12;

// The pictures of the store.
@Injectable()
export class LibraryService {
  private readonly api = inject(DesignApiService);
  private readonly products = inject(ProductService);
  private readonly router = inject(Router);
  private readonly queryParams = toSignal(inject(ActivatedRoute).queryParamMap, {
    requireSync: true,
  });

  readonly query = computed<CollectionQuery>(() => ({
    page: Number(this.queryParams().get('designPage')) || 1,
    pageSize: DESIGNS_PER_PAGE,
    search: this.queryParams().get('designSearch') ?? undefined,
    sortBy: 'createdAt',
    sortDirection: 'SORT_DIRECTION_DESC',
  }));
  readonly designs = resource({
    params: () => {
      const scope = this.products.scope();
      return scope ? { scope, query: this.query() } : undefined;
    },
    loader: async ({ params: { scope, query } }) => {
      const { designs, pageInfo } = await this.api.listDesigns(scope, query);
      return { items: designs ?? [], pageInfo: normalizePageInfo(pageInfo, query) };
    },
  });

  search(text: string) {
    this.navigate({ designSearch: text || null, designPage: null });
  }

  showPage(page: number) {
    this.navigate({ designPage: page });
  }

  private navigate(queryParams: Record<string, string | number | null>) {
    void this.router.navigate([], { queryParams, queryParamsHandling: 'merge' });
  }
}
