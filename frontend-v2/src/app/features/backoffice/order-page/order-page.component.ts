import { DatePipe } from '@angular/common';
import { Component, computed, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';

import { Badge } from '../../../shared/ui/badge/badge.component';
import { Button } from '../../../shared/ui/button/button.component';
import { Card } from '../../../shared/ui/card/card.component';
import { EmptyBlock } from '../../../shared/ui/empty-block/empty-block.component';
import { ErrorAlert } from '../../../shared/ui/error-alert/error-alert.component';
import { LoadingBlock } from '../../../shared/ui/loading-block/loading-block.component';
import { isExternalUrl } from '../../../shared/utils';
import { countryName } from '../countries';
import { formatMoney } from '../money';
import { FULFILLMENT_TONES, ORDER_STATUS, humanize, isShipmentLate } from '../order.types';
import { variantOptions } from '../product.types';
import { FulfillmentWork } from './fulfillment-work.component';
import { OrderService } from './order.service';

@Component({
  selector: 'app-order-page',
  imports: [
    Badge,
    Button,
    Card,
    DatePipe,
    EmptyBlock,
    ErrorAlert,
    FulfillmentWork,
    LoadingBlock,
    RouterLink,
  ],
  providers: [OrderService],
  templateUrl: './order-page.component.html',
  styleUrls: ['../page.scss', './order-page.component.scss'],
})
export class OrderPage {
  protected readonly orders = inject(OrderService);

  protected readonly statuses = ORDER_STATUS;
  protected readonly countryName = countryName;
  protected readonly formatMoney = formatMoney;
  protected readonly humanize = humanize;
  protected readonly isExternalUrl = isExternalUrl;
  protected readonly variantOptions = variantOptions;

  // Amounts of a fulfillment order are text, with TBD for an unknown one.
  protected readonly costText = (amount: string) => (amount === 'TBD' ? 'Unknown' : amount);

  protected readonly order = computed(() =>
    this.orders.order.hasValue() ? this.orders.order.value() : undefined,
  );

  protected readonly printSides = computed(() =>
    this.orders.printSides.hasValue() ? this.orders.printSides.value() : {},
  );
  protected readonly downloadFailure = signal('');

  protected async onDownload(revisionId: string, side: string) {
    this.downloadFailure.set(await this.orders.downloadPrintFile(revisionId, side));
  }

  protected readonly parts = computed(() => {
    const order = this.order();
    return (order?.fulfillmentOrders ?? []).map((part) => ({
      ...part,
      tone: FULFILLMENT_TONES[part.status] ?? 'neutral',
      late: isShipmentLate(part),
      lines: order!.lines.filter((line) => line.fulfillmentOrderId === part.id),
    }));
  });
}
