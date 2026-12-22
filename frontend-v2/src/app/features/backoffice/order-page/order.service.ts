import { Injectable, computed, inject, resource } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute } from '@angular/router';

import { BackofficeGraphqlService } from '../backoffice-graphql.service';
import type { Order } from '../order.types';
import { injectStoreScope } from '../store-scope';

const MONEY = '{ amount currency }';
const ORDER_QUERY = `
  query Order($id: ID!) {
    order(id: $id) {
      id status customerName country createdAt contactVisible email phone
      shippingAddress { line1 line2 city region postalCode country }
      subtotal ${MONEY} shippingCharged ${MONEY} discount ${MONEY} tax ${MONEY}
      total ${MONEY} margin ${MONEY}
      lines {
        id productId fulfillmentOrderId quantity title sku color size
        unitPrice ${MONEY} discount ${MONEY} total ${MONEY}
      }
      fulfillmentOrders {
        id partner status routingBlockReason exceptionType exceptionStatus
        shipmentStatus shipmentCarrier shipmentTrackingNumber shipmentTrackingUrl
        fulfillmentCost shippingCost realizedMargin
        activityLog { actor message createdAt }
      }
    }
  }
`;

// Route-scoped: owns one order (PZEP-0025).
@Injectable()
export class OrderService {
  private readonly graphql = inject(BackofficeGraphqlService);
  private readonly paramMap = toSignal(inject(ActivatedRoute).paramMap, { requireSync: true });
  private readonly orderId = computed(() => this.paramMap().get('orderId') ?? '');

  readonly scope = injectStoreScope();

  readonly order = resource({
    params: () => {
      const scope = this.scope();
      const id = this.orderId();
      return scope && id ? { scope, id } : undefined;
    },
    loader: async ({ params }) => {
      const result = await this.graphql.query<{ order: Order }>(
        ORDER_QUERY,
        { id: params.id },
        params.scope,
      );
      if (!result.success) throw new Error(result.message);
      return result.data.order;
    },
  });
}
