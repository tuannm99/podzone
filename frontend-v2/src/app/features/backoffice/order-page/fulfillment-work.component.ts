import { Component, computed, inject, input, signal } from '@angular/core';

import { ToasterService } from '../../../shared/services/toaster.service';
import { Button } from '../../../shared/ui/button/button.component';
import { ErrorAlert } from '../../../shared/ui/error-alert/error-alert.component';
import { InputField } from '../../../shared/ui/input-field/input-field.component';
import { LoadingInline } from '../../../shared/ui/loading-inline/loading-inline.component';
import type { GraphQLFailure } from '../backoffice-graphql.service';
import { toMinorUnits } from '../money';
import {
  ISSUE_RESOLUTIONS,
  ISSUE_TYPES,
  SETTLEMENT_STATUSES,
  SHIPMENT_STATUSES,
  hasActiveIssue,
  humanize,
  type FulfillmentOrder,
  type OrderLine,
} from '../order.types';
import { OrderService, type FulfillmentChange, type PartnerOption } from './order.service';

type Panel = 'route' | 'shipment' | 'issue' | 'costs' | 'assignment';

// These show an error next to them, any other one is shown above the form.
const FIELDS_WITH_ERROR = [
  'preferredPartner',
  'carrier',
  'trackingUrl',
  'issueCost',
  'fulfillmentCost',
  'shippingCost',
];

// "$7.00" and "7.00 EUR" as "7.00". An unknown amount is empty.
const amountOf = (text: string) => text.replace(/[^\d.-]/g, '');

// The day of a date in this time zone, as a date field wants it.
function dayOf(iso: string | null): string {
  if (!iso) return '';
  const date = new Date(iso);
  const pad = (value: number) => String(value).padStart(2, '0');
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;
}

// Due at the end of the day. A day that did not change keeps its time.
function dueAt(day: string, before: string | null): string | null {
  if (!day) return null;
  return day === dayOf(before) ? before : new Date(`${day}T23:59:59`).toISOString();
}

// The buttons and forms of one fulfillment order (PZEP-0027).
@Component({
  selector: 'app-fulfillment-work',
  imports: [Button, ErrorAlert, InputField, LoadingInline],
  templateUrl: './fulfillment-work.component.html',
  styleUrl: '../page.scss',
})
export class FulfillmentWork {
  readonly part = input.required<FulfillmentOrder>();
  readonly lines = input.required<OrderLine[]>();
  readonly country = input.required<string>();
  readonly currency = input.required<string>();

  protected readonly orders = inject(OrderService);
  private readonly toaster = inject(ToasterService);

  protected readonly humanize = humanize;
  protected readonly fieldsWithError = FIELDS_WITH_ERROR;
  protected readonly issueTypes = ISSUE_TYPES;
  protected readonly resolutions = ISSUE_RESOLUTIONS;
  protected readonly settlementStatuses = SETTLEMENT_STATUSES;

  protected readonly panel = signal<Panel | ''>('');
  protected readonly failure = signal<GraphQLFailure | null>(null);
  protected readonly draft = signal<Record<string, string>>({});
  // The version that the open form shows.
  private version = 0;

  protected readonly blocked = computed(() => this.part().status === 'routing_blocked');
  protected readonly activeIssue = computed(() => hasActiveIssue(this.part()));
  protected readonly canStart = computed(
    () => this.part().status === 'queued' && !this.activeIssue(),
  );
  protected readonly canCostIssue = computed(
    () => !!this.part().exceptionType || this.part().shipmentStatus === 'delivery_issue',
  );
  // A shipped order cannot go back to the label.
  protected readonly shipmentStatuses = computed(() =>
    this.part().status === 'shipped' ? SHIPMENT_STATUSES.slice(2) : SHIPMENT_STATUSES,
  );
  protected readonly panels = computed<{ panel: Panel; label: string }[]>(() => [
    ...(this.blocked()
      ? [{ panel: 'route' as const, label: 'Choose partner' }]
      : [{ panel: 'shipment' as const, label: 'Shipment' }]),
    { panel: 'issue', label: this.canCostIssue() ? 'Issue' : 'Report an issue' },
    { panel: 'costs', label: 'Costs' },
    { panel: 'assignment', label: 'Responsible' },
  ]);

  protected readonly partners = signal<PartnerOption[] | null>(null);
  protected readonly partnersFailure = signal('');

  protected readonly fieldError = (field: string) =>
    this.failure()?.field === field ? this.failure()!.message : '';

  // Why the costs cannot be saved, by field.
  protected readonly badAmount = (field: string) => {
    const text = this.draft()[field] ?? '';
    return text && toMinorUnits(text, this.currency()) === null
      ? `"${text}" is not an amount in ${this.currency()}.`
      : '';
  };
  protected readonly costsReady = computed(() =>
    ['fulfillmentCost', 'shippingCost'].every((field) => this.isAmount(field)),
  );
  protected readonly issueCostReady = computed(
    () => this.isAmount('issueCost') && !!this.draft()['issueResolution'],
  );

  private isAmount(field: string): boolean {
    return toMinorUnits(this.draft()[field] ?? '', this.currency()) !== null;
  }

  protected edit(field: string, value: string) {
    this.draft.update((draft) => ({ ...draft, [field]: value }));
  }

  protected toggle(panel: Panel) {
    if (this.panel() === panel) return this.close();
    const part = this.part();
    this.version = part.version;
    this.failure.set(null);
    this.draft.set({
      partner: '',
      shipmentStatus: this.shipmentStatuses().includes(part.shipmentStatus)
        ? part.shipmentStatus
        : this.shipmentStatuses()[0],
      carrier: part.shipmentCarrier,
      trackingNumber: part.shipmentTrackingNumber,
      trackingUrl: part.shipmentTrackingUrl,
      shipmentNotes: part.shipmentNotes,
      exceptionType: ISSUE_TYPES[0],
      issueCost: amountOf(part.issueCost),
      issueResolution: part.issueResolution || ISSUE_RESOLUTIONS[0],
      issueNotes: part.issueNotes,
      fulfillmentCost: amountOf(part.fulfillmentCost),
      shippingCost: amountOf(part.shippingCost),
      settlementStatus: part.settlementStatus || SETTLEMENT_STATUSES[0],
      settlementNotes: part.settlementNotes,
      assignee: part.operatorAssignee === 'unassigned' ? '' : part.operatorAssignee,
      shipBy: dayOf(part.shipmentSlaDueAt),
      solveBy: dayOf(part.issueSlaDueAt),
    });
    this.panel.set(panel);
    if (panel === 'route') void this.loadPartners();
  }

  protected close() {
    this.panel.set('');
    this.failure.set(null);
  }

  protected loadCurrentState() {
    this.close();
    this.orders.order.reload();
  }

  private async loadPartners() {
    this.partners.set(null);
    this.partnersFailure.set('');
    try {
      const lines = this.lines().map(({ variantId, quantity }) => ({ variantId, quantity }));
      const options = await this.orders.partnerOptions(lines, this.country());
      this.partners.set(options);
      const first = options.find((option) => option.eligible);
      if (first) this.edit('partner', first.partner.id);
    } catch (error) {
      this.partnersFailure.set(error instanceof Error ? error.message : String(error));
    }
  }

  protected start() {
    this.close();
    const { id, version } = this.part();
    return this.finish(this.orders.startProduction(id, version), 'Production started');
  }

  protected route() {
    return this.save('route', { preferredPartner: this.draft()['partner'] }, 'Partner chosen');
  }

  protected saveShipment() {
    const draft = this.draft();
    return this.save(
      'shipment',
      {
        shipmentStatus: draft['shipmentStatus'],
        carrier: draft['carrier'],
        trackingNumber: draft['trackingNumber'],
        trackingUrl: draft['trackingUrl'],
        notes: draft['shipmentNotes'],
      },
      'Shipment saved',
    );
  }

  protected reportIssue() {
    return this.save(
      'openIssue',
      { exceptionType: this.draft()['exceptionType'] },
      'Issue reported',
    );
  }

  protected setIssueStatus(status: 'escalated' | 'resolved') {
    return this.save('issueStatus', { status }, `Issue ${status}`);
  }

  protected saveIssueCost() {
    const draft = this.draft();
    return this.save(
      'issueCost',
      {
        issueCost: draft['issueCost'],
        issueResolution: draft['issueResolution'],
        notes: draft['issueNotes'],
      },
      'Issue saved',
    );
  }

  protected saveCosts() {
    const draft = this.draft();
    return this.save(
      'settlement',
      {
        fulfillmentCost: draft['fulfillmentCost'],
        shippingCost: draft['shippingCost'],
        settlementStatus: draft['settlementStatus'],
        notes: draft['settlementNotes'],
      },
      'Costs saved',
    );
  }

  protected saveAssignment() {
    const draft = this.draft();
    const part = this.part();
    return this.save(
      'assignment',
      {
        operatorAssignee: draft['assignee'],
        shipmentSlaDueAt: dueAt(draft['shipBy'], part.shipmentSlaDueAt),
        issueSlaDueAt: dueAt(draft['solveBy'], part.issueSlaDueAt),
      },
      'Saved',
    );
  }

  private save(change: FulfillmentChange, input: Record<string, unknown>, done: string) {
    return this.finish(
      this.orders.change(change, { orderId: this.part().id, version: this.version, ...input }),
      done,
    );
  }

  private async finish(saving: Promise<GraphQLFailure | null>, done: string) {
    this.failure.set(null);
    const failure = await saving;
    if (failure) {
      this.failure.set(failure);
      return;
    }
    this.close();
    this.toaster.success(done);
  }
}
