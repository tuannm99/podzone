import { Component, inject, signal } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';
import { Router, RouterLink } from '@angular/router';

import { AuthService } from '../../../core/auth/auth.service';
import { Button } from '../../../shared/ui/button/button.component';
import { Card } from '../../../shared/ui/card/card.component';
import { ToasterService } from '../../../shared/services/toaster.service';
import { OnboardingStoreService } from '../store/onboarding-store.service';
import { StoreChooser } from '../store/store-chooser/store-chooser.component';
import type { StoreRequest } from '../store/store.types';

@Component({
  selector: 'app-store-chooser-page',
  imports: [Card, StoreChooser, Button, MatIconModule, RouterLink],
  providers: [OnboardingStoreService],
  templateUrl: './store-chooser-page.component.html',
  styleUrl: './store-chooser-page.component.scss',
})
export class StoreChooserPage {
  private readonly router = inject(Router);
  private readonly toaster = inject(ToasterService);
  private readonly auth = inject(AuthService);
  protected readonly store = inject(OnboardingStoreService);

  protected readonly tenantId = this.store.tenantId;

  protected newStoreName = signal('');

  protected logout() {
    void this.auth.logout();
  }

  async onCreateStore() {
    const name = this.newStoreName();
    const result = await this.store.createStore(name);
    if (!result.success) {
      this.toaster.error(result.message);
      return;
    }
    this.newStoreName.set('');
    this.toaster.success(`Store "${name}" requested.`);
  }

  async onRetryStore(requestId: string) {
    const result = await this.store.retryStore(requestId);
    if (!result.success) {
      this.toaster.error(result.message);
      return;
    }
    this.toaster.success('Retry requested.');
  }

  onOpenStore(store: StoreRequest) {
    void this.router.navigate(['/t', this.tenantId(), 'backoffice'], {
      queryParams: { storeId: store.store_id },
    });
  }
}
