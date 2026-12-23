import { Injectable, computed, inject, resource, signal } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute } from '@angular/router';

import { BackofficeGraphqlService, type GraphQLFailure } from '../backoffice-graphql.service';
import { MockupApiService } from '../design/mockup-api.service';
import type { Order } from '../order.types';
import { injectStorePermission, injectStoreScope } from '../store-scope';

const MONEY = '{ amount currency }';
const ORDER_QUERY = `
  query Order($id: ID!) {
    order(id: $id) {
      id status customerName country createdAt contactVisible email phone
      shippingAddress { line1 line2 city region postalCode country }
      subtotal ${MONEY} shippingCharged ${MONEY} discount ${MONEY} tax ${MONEY}
      total ${MONEY} margin ${MONEY}
      lines {
        id productId variantId fulfillmentOrderId designRevisionId quantity title sku color size
        unitPrice ${MONEY} discount ${MONEY} total ${MONEY}
      }
      fulfillmentOrders {
        id version partner status routingBlockReason exceptionType exceptionStatus
        shipmentStatus shipmentCarrier shipmentTrackingNumber shipmentTrackingUrl
        shipmentNotes shipmentSlaDueAt issueSlaDueAt operatorAssignee
        fulfillmentCost shippingCost issueCost issueResolution issueNotes realizedMargin
        settlementStatus settlementNotes
        activityLog { actor message createdAt }
      }
    }
  }
`;

// The changes of one fulfillment order (PZEP-0027).
const CHANGES = {
  route: ['forceRerouteBlockedOrder', 'ForceRerouteBlockedOrderInput'],
  openIssue: ['openOrderException', 'OpenOrderExceptionInput'],
  issueStatus: ['updateOrderExceptionStatus', 'UpdateOrderExceptionStatusInput'],
  issueCost: ['updateOrderIssueHandling', 'UpdateOrderIssueHandlingInput'],
  shipment: ['updateOrderShipment', 'UpdateOrderShipmentInput'],
  settlement: ['updateOrderSettlement', 'UpdateOrderSettlementInput'],
  assignment: ['updateOrderQueueControl', 'UpdateOrderQueueControlInput'],
} as const;

const ADVANCE = `
  mutation AdvanceRoutedOrder($id: ID!, $version: Int) {
    advanceRoutedOrder(id: $id, version: $version) { id }
  }
`;

const PARTNER_OPTIONS_QUERY = `
  query PartnerOptions($input: RoutedOrderRecommendationInput!) {
    routedOrderRecommendation(input: $input) {
      options {
        eligible reason estimatedFulfillmentCost estimatedShippingCost estimatedMargin
        partner { id name }
      }
    }
  }
`;

export type FulfillmentChange = keyof typeof CHANGES;

export type PartnerOption = {
  eligible: boolean;
  reason: string;
  estimatedFulfillmentCost: string;
  estimatedShippingCost: string;
  estimatedMargin: string;
  partner: { id: string; name: string };
};

// Route-scoped: owns one order (PZEP-0025) and the work on it (PZEP-0027).
@Injectable()
export class OrderService {
  private readonly graphql = inject(BackofficeGraphqlService);
  private readonly mockups = inject(MockupApiService);
  private readonly paramMap = toSignal(inject(ActivatedRoute).paramMap, { requireSync: true });
  private readonly orderId = computed(() => this.paramMap().get('orderId') ?? '');

  readonly scope = injectStoreScope();
  readonly canEdit = injectStorePermission(this.scope, 'store:update');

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

  private readonly _saving = signal(false);
  // Also until the saved order is read again: a form opened before would send the old version.
  readonly saving = computed(() => this._saving() || this.order.isLoading());

  // Returns what went wrong, or null after the order was saved and read again.
  change(
    change: FulfillmentChange,
    input: { orderId: string; version: number } & Record<string, unknown>,
  ): Promise<GraphQLFailure | null> {
    const [field, type] = CHANGES[change];
    const name = field.charAt(0).toUpperCase() + field.slice(1);
    return this.save(`mutation ${name}($input: ${type}!) { ${field}(input: $input) { id } }`, {
      input,
    });
  }

  startProduction(id: string, version: number): Promise<GraphQLFailure | null> {
    return this.save(ADVANCE, { id, version });
  }

  private async save(mutation: string, variables: Record<string, unknown>) {
    const scope = this.scope();
    if (!scope || this._saving()) return null;
    this._saving.set(true);
    try {
      const result = await this.graphql.query(mutation, variables, scope);
      if (!result.success) return result;
      this.order.reload();
      return null;
    } finally {
      this._saving.set(false);
    }
  }

  async partnerOptions(
    lines: { variantId: string; quantity: number }[],
    country: string,
  ): Promise<PartnerOption[]> {
    const result = await this.graphql.query<{
      routedOrderRecommendation: { options: PartnerOption[] };
    }>(PARTNER_OPTIONS_QUERY, { input: { lines, country } }, this.scope()!);
    if (!result.success) throw new Error(result.message);
    return result.data.routedOrderRecommendation.options;
  }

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
