import { Component, computed, inject, signal } from '@angular/core';
import { Router } from '@angular/router';

import { ToasterService } from '../../../shared/services/toaster.service';
import { Button } from '../../../shared/ui/button/button.component';
import { Card } from '../../../shared/ui/card/card.component';
import { CollectionToolbar } from '../../../shared/ui/collection-toolbar/collection-toolbar.component';
import { EmptyBlock } from '../../../shared/ui/empty-block/empty-block.component';
import { ErrorAlert } from '../../../shared/ui/error-alert/error-alert.component';
import { InputField } from '../../../shared/ui/input-field/input-field.component';
import { LoadingBlock } from '../../../shared/ui/loading-block/loading-block.component';
import type { GraphQLFailure } from '../backoffice-graphql.service';
import { COUNTRIES } from '../countries';
import { DEFAULT_CURRENCY, formatMoney, fromMinorUnits, toMinorUnits } from '../money';
import { variantOptions, type Product, type ProductVariant } from '../product.types';
import { NewOrderService } from './new-order.service';

type OrderLineDraft = {
  variantId: string;
  title: string;
  options: string;
  sku: string;
  currency: string;
  price: string;
  quantity: string;
};

const EMPTY_BUYER = {
  customerName: '',
  email: '',
  phone: '',
  line1: '',
  line2: '',
  city: '',
  region: '',
  postalCode: '',
  country: '',
  shippingCharged: '',
  discount: '',
  tax: '',
};
type OrderForm = typeof EMPTY_BUYER;
type OrderField = { key: keyof OrderForm; label: string; name: string; type?: string };

@Component({
  selector: 'app-new-order-page',
  imports: [Button, Card, CollectionToolbar, EmptyBlock, ErrorAlert, InputField, LoadingBlock],
  providers: [NewOrderService],
  templateUrl: './new-order-page.component.html',
  styleUrls: ['../page.scss', './new-order-page.component.scss'],
})
export class NewOrderPage {
  protected readonly orders = inject(NewOrderService);
  private readonly router = inject(Router);
  private readonly toaster = inject(ToasterService);

  protected readonly countries = COUNTRIES;
  protected readonly formatMoney = formatMoney;
  protected readonly variantOptions = variantOptions;
  // `name` is what the server calls the field in an error.
  protected readonly buyerFields: OrderField[] = [
    { key: 'customerName', label: 'Name', name: 'customerName' },
    { key: 'email', label: 'Email', name: 'email', type: 'email' },
    { key: 'phone', label: 'Phone', name: 'phone', type: 'tel' },
    { key: 'line1', label: 'Address', name: 'shippingAddress.line1' },
    { key: 'line2', label: 'Address line 2', name: 'shippingAddress.line2' },
    { key: 'city', label: 'City', name: 'shippingAddress.city' },
    { key: 'region', label: 'State or region', name: 'shippingAddress.region' },
    { key: 'postalCode', label: 'Postal code', name: 'shippingAddress.postalCode' },
  ];
  protected readonly amountFields: OrderField[] = [
    { key: 'shippingCharged', label: 'Shipping charged', name: 'shippingCharged' },
    { key: 'discount', label: 'Discount', name: 'discount' },
    { key: 'tax', label: 'Tax', name: 'tax' },
  ];

  protected readonly form = signal<OrderForm>(EMPTY_BUYER);
  protected readonly lines = signal<OrderLineDraft[]>([]);
  protected readonly failure = signal<GraphQLFailure | null>(null);

  protected readonly currency = computed(() => this.lines()[0]?.currency ?? DEFAULT_CURRENCY);

  // Null while an input is not a number.
  protected readonly totals = computed(() => {
    const currency = this.currency();
    let subtotal = 0n;
    for (const line of this.lines()) {
      const price = toMinorUnits(line.price, currency);
      if (price === null || !/^[1-9]\d*$/.test(line.quantity.trim())) return null;
      subtotal += price * BigInt(line.quantity.trim());
    }
    const { shippingCharged, discount, tax } = this.form();
    const [shipping, off, taxes] = [shippingCharged, discount, tax].map((text) =>
      text.trim() ? toMinorUnits(text, currency) : 0n,
    );
    if (shipping === null || off === null || taxes === null || off > subtotal) return null;
    return {
      subtotal: fromMinorUnits(subtotal, currency),
      total: fromMinorUnits(subtotal - off + shipping + taxes, currency),
    };
  });

  protected readonly missing = computed(() => {
    const { customerName, line1, city, country } = this.form();
    if (this.lines().length === 0) return 'Add at least one product.';
    if (!this.totals()) return 'Check the quantities and amounts.';
    if (!customerName.trim() || !line1.trim() || !city.trim() || !country) {
      return 'Enter the name, address, city and country of the buyer.';
    }
    return '';
  });

  protected availableVariants(product: Product): ProductVariant[] {
    return product.variants.filter((variant) => !variant.archived);
  }

  protected isAdded(variantId: string): boolean {
    return this.lines().some((line) => line.variantId === variantId);
  }

  // One order has one currency.
  protected otherCurrency(product: Product): boolean {
    return this.lines().length > 0 && product.currency !== this.currency();
  }

  protected add(product: Product, variant: ProductVariant) {
    if (this.isAdded(variant.id)) return;
    this.lines.update((lines) => [
      ...lines,
      {
        variantId: variant.id,
        title: product.title,
        options: variantOptions(variant),
        sku: variant.sku,
        currency: product.currency,
        price: variant.retailPrice?.amount ?? '',
        quantity: '1',
      },
    ]);
  }

  protected setQuantity(variantId: string, quantity: string) {
    this.lines.update((lines) =>
      lines.map((line) => (line.variantId === variantId ? { ...line, quantity } : line)),
    );
  }

  protected remove(variantId: string) {
    this.lines.update((lines) => lines.filter((line) => line.variantId !== variantId));
  }

  protected edit(key: keyof OrderForm, value: string) {
    this.form.update((current) => ({ ...current, [key]: value }));
  }

  protected fieldError(name: string): string {
    const failure = this.failure();
    return failure?.field === name ? failure.message : '';
  }

  protected async onSubmit() {
    if (this.missing() || this.orders.saving()) return;
    const { customerName, email, phone, shippingCharged, discount, tax, ...shippingAddress } =
      this.form();
    const result = await this.orders.create({
      customerName,
      email,
      phone,
      shippingAddress,
      lines: this.lines().map((line) => ({
        variantId: line.variantId,
        quantity: Number(line.quantity),
      })),
      shippingCharged: shippingCharged.trim() || null,
      discount: discount.trim() || null,
      tax: tax.trim() || null,
    });
    this.failure.set(result.success ? null : result);
    if (!result.success) return;
    this.toaster.success('Order created.');
    const { tenantId, storeId } = this.orders.scope()!;
    void this.router.navigate(
      ['/t', tenantId, 'backoffice', 'orders', result.data.createOrder.id],
      { queryParams: { storeId }, replaceUrl: true },
    );
  }
}
