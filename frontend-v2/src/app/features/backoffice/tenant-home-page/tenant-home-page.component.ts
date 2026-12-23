import { Component, effect, inject } from '@angular/core';

import { StoreStorageService } from '../../../core/storage/store-storage.service';
import { Badge } from '../../../shared/ui/badge/badge.component';
import { Card } from '../../../shared/ui/card/card.component';
import { EmptyBlock } from '../../../shared/ui/empty-block/empty-block.component';
import { ErrorAlert } from '../../../shared/ui/error-alert/error-alert.component';
import { LoadingBlock } from '../../../shared/ui/loading-block/loading-block.component';
import { TrialOffer } from '../design/trial/trial-offer.component';
import { TenantHomeService } from './tenant-home.service';

@Component({
  selector: 'app-tenant-home-page',
  imports: [Card, Badge, LoadingBlock, ErrorAlert, EmptyBlock, TrialOffer],
  providers: [TenantHomeService],
  templateUrl: './tenant-home-page.component.html',
  styleUrl: './tenant-home-page.component.scss',
})
export class TenantHomePage {
  private readonly storeStorage = inject(StoreStorageService);
  protected readonly home = inject(TenantHomeService);

  protected readonly tenantId = this.home.tenantId;
  protected readonly storeId = this.home.storeId;

  constructor() {
    // localStorage write-back: remembers the store for the next direct visit.
    effect(() => {
      const tenantId = this.tenantId();
      const storeId = this.storeId();
      if (tenantId && storeId) this.storeStorage.setStoreId(tenantId, storeId);
    });
  }
}
