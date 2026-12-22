import { Injectable, computed, inject, resource, signal } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute } from '@angular/router';

import { BackofficeGraphqlService } from '../backoffice-graphql.service';
import { MockupApiService } from '../design/mockup-api.service';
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
        id productId fulfillmentOrderId designRevisionId quantity title sku color size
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
  private readonly mockups = inject(MockupApiService);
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

  private readonly designIds = computed(
    () => [
      ...new Set(
        (this.order.hasValue() ? this.order.value().lines : [])
          .map((line) => line.designRevisionId)
          .filter((id) => id !== null),
      ),
    ],
    { equal: (a, b) => a.join() === b.join() },
  );

  // The printed sides of every design of the order.
  readonly printSides = resource({
    params: () => {
      const scope = this.scope();
      const ids = this.designIds();
      return scope && ids.length > 0 ? { scope, ids } : undefined;
    },
    loader: async ({ params: { scope, ids } }) => {
      const files = await Promise.all(ids.map((id) => this.mockups.printFiles(scope, id)));
      return Object.fromEntries(
        ids.map((id, index) => [id, files[index].map((file) => file.side)]),
      );
    },
  });

  private readonly _downloading = signal(false);
  readonly downloading = this._downloading.asReadonly();

  // Returns an empty text, or what went wrong.
  async downloadPrintFile(revisionId: string, side: string): Promise<string> {
    const scope = this.scope();
    if (!scope || this._downloading()) return '';
    this._downloading.set(true);
    try {
      await this.mockups.downloadPrintFile(scope, revisionId, side);
      return '';
    } catch (error) {
      return error instanceof Error ? error.message : String(error);
    } finally {
      this._downloading.set(false);
    }
  }
}
