import type { CollectionFieldSpec } from '../../shared/services/collection-field-spec';
import type { BadgeTone } from '../../shared/ui/badge/badge.component';
import type { Money } from './money';

export type OrderStatus =
  'needs_attention' | 'queued' | 'in_production' | 'partially_shipped' | 'shipped';

export const ORDER_STATUS: Record<OrderStatus, { label: string; tone: BadgeTone }> = {
  needs_attention: { label: 'Needs attention', tone: 'danger' },
  queued: { label: 'Queued', tone: 'neutral' },
  in_production: { label: 'In production', tone: 'warning' },
  partially_shipped: { label: 'Partially shipped', tone: 'warning' },
  shipped: { label: 'Shipped', tone: 'success' },
};

export type OrderListItem = {
  id: string;
  status: OrderStatus;
  customerName: string;
  country: string;
  total: Money | null;
  margin: Money | null;
  lines: { title: string; quantity: number }[];
  createdAt: string;
};

export type OrderLine = {
  id: string;
  productId: string;
  variantId: string;
  fulfillmentOrderId: string;
  quantity: number;
  // What the partner prints. Null when the product had no approved design.
  designRevisionId: string | null;
  title: string;
  sku: string;
  color: string;
  size: string;
  unitPrice: Money | null;
  discount: Money | null;
  total: Money | null;
};

export type FulfillmentOrder = {
  id: string;
  // Sent back with a change, so that it is refused if someone else was faster.
  version: number;
  partner: string;
  status: string;
  routingBlockReason: string;
  exceptionType: string;
  exceptionStatus: string;
  shipmentStatus: string;
  shipmentCarrier: string;
  shipmentTrackingNumber: string;
  shipmentTrackingUrl: string;
  shipmentNotes: string;
  shipmentSlaDueAt: string | null;
  issueSlaDueAt: string | null;
  operatorAssignee: string;
  fulfillmentCost: string;
  shippingCost: string;
  issueCost: string;
  issueResolution: string;
  issueNotes: string;
  realizedMargin: string;
  settlementStatus: string;
  settlementNotes: string;
  activityLog: { actor: string; message: string; createdAt: string }[];
};

export type Order = Omit<OrderListItem, 'lines'> & {
  contactVisible: boolean;
  email: string | null;
  phone: string | null;
  shippingAddress: {
    line1: string;
    line2: string;
    city: string;
    region: string;
    postalCode: string;
    country: string;
  } | null;
  subtotal: Money | null;
  shippingCharged: Money;
  discount: Money;
  tax: Money;
  lines: OrderLine[];
  fulfillmentOrders: FulfillmentOrder[];
};

// The values that Backoffice accepts, see internal/backoffice/domain.
export const SHIPMENT_STATUSES = [
  'awaiting_label',
  'label_ready',
  'in_transit',
  'delivered',
  'delivery_issue',
];
export const ISSUE_TYPES = ['artwork_issue', 'partner_delay', 'address_hold', 'reprint_request'];
export const ISSUE_RESOLUTIONS = ['monitor', 'reprint', 'refund', 'carrier_claim', 'address_retry'];
export const SETTLEMENT_STATUSES = ['pending', 'reconciled', 'paid', 'disputed'];

export const FULFILLMENT_TONES: Record<string, BadgeTone> = {
  routing_blocked: 'danger',
  in_production: 'warning',
  shipped: 'success',
};

export function hasActiveIssue(part: { exceptionStatus: string }): boolean {
  return part.exceptionStatus === 'open' || part.exceptionStatus === 'escalated';
}

// The shipment is late: due, and not on its way.
export function isShipmentLate(part: { status: string; shipmentSlaDueAt?: string | null }) {
  return (
    !!part.shipmentSlaDueAt &&
    part.status !== 'shipped' &&
    new Date(part.shipmentSlaDueAt).getTime() < Date.now()
  );
}

// The fields of internal/backoffice/infrastructure/repository/routing/customer_order.go.
export const orderFieldSpec: CollectionFieldSpec<OrderListItem & { product: string }>[] = [
  {
    field: 'status',
    label: 'Status',
    kind: 'enum',
    filterable: true,
    sortable: true,
    options: Object.entries(ORDER_STATUS).map(([value, { label }]) => ({ value, label })),
  },
  { field: 'customerName', label: 'Customer', kind: 'text', filterable: true, sortable: true },
  { field: 'country', label: 'Country code', kind: 'text', filterable: true, sortable: true },
  { field: 'product', label: 'Product or SKU', kind: 'text', filterable: true },
  { field: 'id', label: 'Order id', kind: 'text', filterable: true },
  { field: 'createdAt', label: 'Created', kind: 'timestamp', filterable: true, sortable: true },
];

// "in_production" as "In production".
export function humanize(value: string): string {
  const text = value.replace(/_/g, ' ');
  return text.charAt(0).toUpperCase() + text.slice(1);
}
