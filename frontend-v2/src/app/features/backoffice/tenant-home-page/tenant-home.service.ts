import { Injectable, computed, inject, resource } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute } from '@angular/router';

import { StoreStorageService } from '../../../core/storage/store-storage.service';
import { BackofficeGraphqlService } from '../backoffice-graphql.service';

type ProductSetupSnapshot = {
  drafts: { id: string }[];
  candidates: { id: string; status: string }[];
};

const SNAPSHOT_QUERY = `
  query ProductSetupSnapshot {
    productSetupSnapshot {
      drafts { id }
      candidates { id status }
    }
  }
`;

// Route-scoped: owns the one protected read this page makes, per
// agent/ANGULAR_STYLE_GUIDE.md's "one feature service owns remote reads"
// convention. Deliberately queries a subset of the fields frontend/'s
// SolidJS home page did - this page shows two counts, not the full ported
// dashboard (see PZEP-0011 Non-Goals).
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

  readonly snapshot = resource({
    params: () => {
      const tenantId = this.tenantId();
      const storeId = this.storeId();
      return tenantId && storeId ? { tenantId, storeId } : undefined;
    },
    loader: async ({ params }) => {
      const result = await this.graphql.query<{ productSetupSnapshot: ProductSetupSnapshot }>(
        SNAPSHOT_QUERY,
        undefined,
        params,
      );
      if (!result.success) throw new Error(result.message);
      return result.data.productSetupSnapshot;
    },
  });
}
