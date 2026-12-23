import { DatePipe } from '@angular/common';
import { Component, TemplateRef, computed, inject, signal, viewChild } from '@angular/core';
import { RouterLink } from '@angular/router';

import { Badge } from '../../../shared/ui/badge/badge.component';
import { Card } from '../../../shared/ui/card/card.component';
import { CollectionFilters } from '../../../shared/ui/collection-filters/collection-filters.component';
import { CollectionToolbar } from '../../../shared/ui/collection-toolbar/collection-toolbar.component';
import { ColumnPicker } from '../../../shared/ui/column-picker/column-picker.component';
import {
  DataTable,
  type DataTableColumn,
  type DataTableSort,
} from '../../../shared/ui/data-table/data-table.component';
import type { CollectionFilter } from '../../../shared/services/collection-types';
import { FULFILLMENT_TONES, humanize, isShipmentLate } from '../order.types';
import { RoutedOrderListService } from './routed-order-list.service';
import { routedOrderFieldSpec, type RoutedOrder } from './routed-order-list.types';

const COLUMNS: DataTableColumn<RoutedOrder>[] = [
  { key: 'partner', header: 'Partner', cell: (row) => row.partner },
  { key: 'customerName', header: 'Customer', cell: (row) => row.customerName },
];

// Second declarative-collection screen — see PZEP-0014, builds on
// PZEP-0012's pattern. Store-scoped (routedOrders needs X-Store-ID). Sort
// is driven by app-data-table's clickable column headers.
@Component({
  selector: 'app-routed-order-list-page',
  imports: [
    Badge,
    DatePipe,
    Card,
    CollectionToolbar,
    CollectionFilters,
    ColumnPicker,
    DataTable,
    RouterLink,
  ],
  providers: [RoutedOrderListService],
  templateUrl: './routed-order-list-page.component.html',
  styleUrl: './routed-order-list-page.component.scss',
})
export class RoutedOrderListPage {
  protected readonly orders = inject(RoutedOrderListService);

  protected readonly fieldSpec = routedOrderFieldSpec;
  protected readonly humanize = humanize;
  protected readonly isLate = isShipmentLate;
  protected readonly toneOf = (row: RoutedOrder) => FULFILLMENT_TONES[row.status] ?? 'neutral';
  // The work of one partner. The product links to the whole order.
  private readonly productCell = viewChild<TemplateRef<{ $implicit: RoutedOrder }>>('productCell');
  private readonly statusCell = viewChild<TemplateRef<{ $implicit: RoutedOrder }>>('statusCell');
  private readonly dueCell = viewChild<TemplateRef<{ $implicit: RoutedOrder }>>('dueCell');
  private readonly updatedCell = viewChild<TemplateRef<{ $implicit: RoutedOrder }>>('updatedCell');
  protected readonly columns = computed<DataTableColumn<RoutedOrder>[]>(() => [
    {
      key: 'productTitle',
      header: 'Product',
      cellTemplate: this.productCell(),
      sortable: true,
    },
    ...COLUMNS,
    { key: 'status', header: 'Status', cellTemplate: this.statusCell(), sortable: true },
    {
      key: 'exceptionStatus',
      header: 'Issue',
      cell: (row) =>
        row.exceptionStatus ? `${humanize(row.exceptionType)} (${row.exceptionStatus})` : '—',
    },
    { key: 'shipmentStatus', header: 'Shipment', cell: (row) => humanize(row.shipmentStatus) },
    {
      key: 'operatorAssignee',
      header: 'Responsible',
      cell: (row) => humanize(row.operatorAssignee || 'unassigned'),
    },
    { key: 'shipmentSlaDueAt', header: 'Ship by', cellTemplate: this.dueCell() },
    { key: 'updatedAt', header: 'Updated', cellTemplate: this.updatedCell(), sortable: true },
  ]);

  protected readonly sortDirection = computed<'asc' | 'desc'>(() =>
    this.orders.query().sortDirection === 'SORT_DIRECTION_ASC' ? 'asc' : 'desc',
  );

  // Display preference, not collection state - deliberately not URL-synced.
  protected hiddenColumns = signal<ReadonlySet<string>>(new Set());

  protected onSearch(search: string) {
    this.orders.updateQuery({ search });
  }

  protected onSortChange(sort: DataTableSort) {
    this.orders.updateQuery({
      sortBy: sort.active,
      sortDirection: sort.direction === 'asc' ? 'SORT_DIRECTION_ASC' : 'SORT_DIRECTION_DESC',
    });
  }

  protected onFiltersChange(filters: CollectionFilter[]) {
    this.orders.updateQuery({ filters });
  }

  protected onToggleColumn(key: string) {
    this.hiddenColumns.update((current) => {
      const next = new Set(current);
      if (next.has(key)) {
        next.delete(key);
      } else {
        next.add(key);
      }
      return next;
    });
  }

  protected onPageChange(event: { pageIndex: number; pageSize: number }) {
    this.orders.updateQuery({ page: event.pageIndex + 1, pageSize: event.pageSize });
  }
}
