import { Component, computed, inject, input } from '@angular/core';
import { Router } from '@angular/router';

import { Button } from '../../../shared/ui/button/button.component';
import { Card } from '../../../shared/ui/card/card.component';
import { ErrorAlert } from '../../../shared/ui/error-alert/error-alert.component';
import { LoadingBlock } from '../../../shared/ui/loading-block/loading-block.component';
import { ProductService } from '../product-page/product.service';
import { DesignImages } from './design-images.component';
import { RevisionService } from './revision.service';

// The "Design" tab of a product: its images, and the way to the editor.
@Component({
  selector: 'app-design-panel',
  imports: [Button, Card, DesignImages, ErrorAlert, LoadingBlock],
  providers: [RevisionService],
  template: `
    <app-card>
      <div class="page__section">
        <div>
          <app-button [disabled]="unsavedProduct()" (buttonClick)="open()">{{
            canEdit() ? 'Open the editor' : 'View the design'
          }}</app-button>
        </div>
        @if (unsavedProduct()) {
          <p class="page__note">Save or discard your changes to the product details first.</p>
        }
        @if (revisions.saved.error()) {
          <app-error-alert>{{ revisions.saved.error()?.message }}</app-error-alert>
          <div>
            <app-button variant="stroked" (buttonClick)="revisions.saved.reload()"
              >Try again</app-button
            >
          </div>
        } @else if (!revisions.saved.hasValue()) {
          <app-loading-block label="Loading design…" />
        } @else {
          <app-design-images [blocked]="blocked()" />
        }
      </div>
    </app-card>
  `,
  styleUrl: '../page.scss',
})
export class DesignPanel {
  // The details of the product have changes that are not saved. Leaving the page or approving
  // would lose them.
  readonly unsavedProduct = input(false);

  protected readonly revisions = inject(RevisionService);
  private readonly products = inject(ProductService);
  protected readonly canEdit = this.products.canEdit;
  private readonly router = inject(Router);
  protected readonly blocked = computed(() =>
    this.unsavedProduct() ? 'Save or discard your changes to the product details first.' : '',
  );

  protected open() {
    const scope = this.products.scope();
    if (!scope) return;
    void this.router.navigate(
      ['/t', scope.tenantId, 'backoffice', 'products', this.products.productId(), 'design'],
      { queryParams: { storeId: scope.storeId } },
    );
  }
}
