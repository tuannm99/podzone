import { Component, computed, inject, input, signal } from '@angular/core';
import { Router } from '@angular/router';

import { Button } from '../../../../shared/ui/button/button.component';
import { ErrorAlert } from '../../../../shared/ui/error-alert/error-alert.component';
import { injectStorePermission, type StoreScope } from '../../store-scope';
import { TrialOfferService } from './trial-offer.service';

// Offers to take over what was designed in this browser without an account.
@Component({
  selector: 'app-trial-offer',
  imports: [Button, ErrorAlert],
  providers: [TrialOfferService],
  template: `
    @if (allowed() && offer.work(); as work) {
      <section class="offer" aria-label="The design of your trial">
        <p class="offer__text">
          The design that you made in the trial, “{{ work.name }}”, is still in this browser.
        </p>
        @if (offer.progress()) {
          <p class="page__note" role="status">{{ offer.progress() }}</p>
        }
        @if (failure()) {
          <app-error-alert>{{ failure() }}</app-error-alert>
        }
        <div class="page__actions">
          <app-button [loading]="busy()" (buttonClick)="take()">Add it to this store</app-button>
          <app-button variant="stroked" [disabled]="busy()" (buttonClick)="forget()"
            >Delete it</app-button
          >
        </div>
      </section>
    }
  `,
  styleUrl: '../../page.scss',
  styles: `
    .offer {
      display: flex;
      flex-direction: column;
      gap: 0.75rem;
      border-radius: 12px;
      padding: 1rem;
      background-color: var(--mat-sys-secondary-container);
      color: var(--mat-sys-on-secondary-container);
    }
    .offer__text {
      margin: 0;
    }
  `,
})
export class TrialOffer {
  readonly scope = input.required<StoreScope>();
  protected readonly offer = inject(TrialOfferService);
  private readonly router = inject(Router);
  // Asks only when there is something to offer.
  protected readonly allowed = injectStorePermission(
    computed(() => (this.offer.work() ? this.scope() : undefined)),
    'store_config:update',
  );
  protected readonly busy = signal(false);
  protected readonly failure = signal('');

  protected async take() {
    await this.run(async () => {
      const { tenantId, storeId } = this.scope();
      const productId = await this.offer.take(this.scope());
      await this.router.navigate(['/t', tenantId, 'backoffice', 'products', productId, 'design'], {
        queryParams: { storeId },
      });
    });
  }

  protected async forget() {
    if (!window.confirm('Delete the design of your trial? It cannot be brought back.')) return;
    await this.run(() => this.offer.forget());
  }

  private async run(action: () => Promise<void>) {
    this.busy.set(true);
    this.failure.set('');
    try {
      await action();
    } catch (error) {
      this.failure.set(error instanceof Error ? error.message : String(error));
    } finally {
      this.busy.set(false);
    }
  }
}
