import { NgTemplateOutlet } from '@angular/common';
import { Component, computed, inject, linkedSignal, signal } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute, Router } from '@angular/router';

import { ToasterService } from '../../../shared/services/toaster.service';
import { Badge } from '../../../shared/ui/badge/badge.component';
import { Button } from '../../../shared/ui/button/button.component';
import { Card } from '../../../shared/ui/card/card.component';
import { EmptyBlock } from '../../../shared/ui/empty-block/empty-block.component';
import { ErrorAlert } from '../../../shared/ui/error-alert/error-alert.component';
import { InputField } from '../../../shared/ui/input-field/input-field.component';
import { LoadingBlock } from '../../../shared/ui/loading-block/loading-block.component';
import { Tabs } from '../../../shared/ui/tabs/tabs.component';
import type { GraphQLFailure } from '../backoffice-graphql.service';
import { DesignPanel } from '../design/design-panel.component';
import { CURRENCIES, toMinorUnits } from '../money';
import {
  PRODUCT_STATUS,
  combineVariants,
  toDraft,
  type ProductDraft,
  type ProductStatus,
  type VariantDraft,
} from '../product.types';
import { ProductService } from './product.service';

const NEW_COMBINATIONS = { colors: '', sizes: '', baseCost: '', retailPrice: '' };

const TABS = [
  { label: 'Details', value: 'details' },
  { label: 'Design', value: 'design' },
];

@Component({
  selector: 'app-product-page',
  imports: [
    Badge,
    Button,
    Card,
    DesignPanel,
    EmptyBlock,
    ErrorAlert,
    InputField,
    LoadingBlock,
    NgTemplateOutlet,
    Tabs,
  ],
  providers: [ProductService],
  templateUrl: './product-page.component.html',
  styleUrls: ['../page.scss', './product-page.component.scss'],
})
export class ProductPage {
  protected readonly products = inject(ProductService);
  private readonly router = inject(Router);
  private readonly toaster = inject(ToasterService);

  private readonly queryParams = toSignal(inject(ActivatedRoute).queryParamMap, {
    requireSync: true,
  });

  protected readonly tabs = TABS;
  protected readonly tab = computed(() =>
    this.queryParams().get('tab') === 'design' ? 'design' : 'details',
  );

  protected readonly currencies = CURRENCIES;
  protected readonly statuses = PRODUCT_STATUS;

  protected readonly product = computed(() =>
    this.products.product.hasValue() ? this.products.product.value() : undefined,
  );
  private readonly saved = computed(() => toDraft(this.product()));

  // The edited copy. It starts again from the product after every load and save.
  protected readonly draft = linkedSignal<ProductDraft>(() => this.saved());
  protected readonly combinations = signal(NEW_COMBINATIONS);
  protected readonly failure = signal<GraphQLFailure | null>(null);

  protected readonly dirty = computed(
    () => JSON.stringify(this.draft()) !== JSON.stringify(this.saved()),
  );
  protected readonly readOnly = computed(() => !this.products.canEdit() || this.products.saving());

  // The chosen partner stays visible after it became inactive.
  protected readonly partnerOptions = computed(() => {
    const partners = this.products.partners();
    const chosen = this.draft().preferredPartnerId;
    if (!partners || !chosen || partners.some((partner) => partner.id === chosen)) return partners;
    return [...partners, { id: chosen, name: 'Inactive partner' }];
  });

  protected readonly missing = computed(() => {
    const { title, productType, variants, currency } = this.draft();
    if (!title.trim()) return 'Enter a title.';
    if (!productType.trim()) return 'Enter a product type.';
    for (const { sku, baseCost, retailPrice } of variants) {
      if (!sku.trim()) return 'Every variant needs a SKU.';
      for (const amount of [baseCost, retailPrice]) {
        if (amount.trim() && toMinorUnits(amount, currency) === null) {
          return `"${amount}" is not an amount in ${currency}.`;
        }
      }
    }
    return '';
  });

  protected showTab(tab: string) {
    void this.router.navigate([], {
      queryParams: { tab: tab === 'design' ? tab : null },
      queryParamsHandling: 'merge',
    });
  }

  protected edit(patch: Partial<ProductDraft>) {
    this.draft.update((current) => ({ ...current, ...patch }));
  }

  protected editVariant(key: string, patch: Partial<VariantDraft>) {
    this.edit({
      variants: this.draft().variants.map((variant) =>
        variant.key === key ? { ...variant, ...patch } : variant,
      ),
    });
  }

  protected removeVariant(key: string) {
    this.edit({ variants: this.draft().variants.filter((variant) => variant.key !== key) });
  }

  protected editCombinations(patch: Partial<typeof NEW_COMBINATIONS>) {
    this.combinations.update((current) => ({ ...current, ...patch }));
  }

  protected addCombinations() {
    const added = combineVariants(this.draft(), this.combinations());
    if (added.length === 0) {
      this.toaster.error('These combinations already exist.');
      return;
    }
    this.edit({ variants: [...this.draft().variants, ...added] });
    this.combinations.update((current) => ({ ...current, colors: '', sizes: '' }));
  }

  // `field` is the name that the server gives, such as `variants.0.sku`.
  protected fieldError(field: string): string {
    const failure = this.failure();
    return failure?.field === field ? failure.message : '';
  }

  protected discard() {
    this.failure.set(null);
    this.draft.set(this.saved());
    this.products.product.reload();
  }

  protected async onSave(event: SubmitEvent) {
    event.preventDefault();
    if (this.missing() || this.readOnly()) return;
    const result = await this.products.save(this.draft());
    this.failure.set(result.success ? null : result);
    if (!result.success) return;
    this.toaster.success('Product saved.');
    if (this.products.productId()) return;
    const { tenantId, storeId } = this.products.scope()!;
    void this.router.navigate(['/t', tenantId, 'backoffice', 'products', result.data.product.id], {
      queryParams: { storeId },
      replaceUrl: true,
    });
  }

  protected async onStatus(status: ProductStatus) {
    const result = await this.products.setStatus(status);
    this.failure.set(result.success ? null : result);
    if (result.success) this.toaster.success(`The product is now ${status}.`);
  }
}
