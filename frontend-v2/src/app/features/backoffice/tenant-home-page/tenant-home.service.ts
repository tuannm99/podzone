import { Injectable, computed, inject, resource } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute } from '@angular/router';

import { StoreStorageService } from '../../../core/storage/store-storage.service';
import { BackofficeGraphqlService } from '../backoffice-graphql.service';

type ProductCounts = Record<'active' | 'draft', { pageInfo: { total: number } }>;

const COUNTS_QUERY = `
  query ProductCounts($active: CollectionInput, $draft: CollectionInput) {
    active: products(collection: $active) { pageInfo { total } }
    draft: products(collection: $draft) { pageInfo { total } }
  }
`;

const withStatus = (status: string) => ({
  pageSize: 1,
  filters: [{ field: 'status', operator: 'EQ', values: [status] }],
});

// Route-scoped: owns the one protected read this page makes, per
// agent/ANGULAR_STYLE_GUIDE.md's "one feature service owns remote reads"
// convention. The page shows two counts, not the dashboard of frontend/ (see
// PZEP-0011 Non-Goals).
@Injectable()
export class TenantHomeService {
  private readonly graphql = inject(BackofficeGraphqlService);

  private readonly route = inject(ActivatedRoute);
  private readonly storeStorage = inject(StoreStorageService);

  private readonly paramMap = toSignal(this.route.paramMap, { requireSync: true });
  private readonly queryParamMap = toSignal(this.route.queryParamMap, { requireSync: true });

  readonly tenantId = computed(() => this.paramMap().get('tenantId') ?? '');
  // Query param wins (fresh handoff from the store chooser); falls back to the
  // persisted active store for direct/reload navigation - mirrors frontend/'s
  // TenantWorkspaceProvider `initialStoreID` pattern.
  readonly storeId = computed(() => {
    const requested = this.queryParamMap().get('storeId') ?? '';
    return requested || this.storeStorage.getStoreId(this.tenantId());
  });

  readonly scope = computed(() => {
    const tenantId = this.tenantId();
    const storeId = this.storeId();
    return tenantId && storeId ? { tenantId, storeId } : undefined;
  });

  readonly counts = resource({
    params: () => this.scope(),
    loader: async ({ params }) => {
      const result = await this.graphql.query<ProductCounts>(
        COUNTS_QUERY,
        { active: withStatus('active'), draft: withStatus('draft') },
        params,
      );
      if (!result.success) throw new Error(result.message);
      return {
        active: result.data.active.pageInfo.total,
        draft: result.data.draft.pageInfo.total,
      };
    },
  });
}
