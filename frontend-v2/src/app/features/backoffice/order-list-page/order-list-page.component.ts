import { DatePipe } from '@angular/common';
import { Component, TemplateRef, computed, inject, viewChild } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { RouterLink } from '@angular/router';

import { Badge } from '../../../shared/ui/badge/badge.component';
import { Card } from '../../../shared/ui/card/card.component';
import { CollectionFilters } from '../../../shared/ui/collection-filters/collection-filters.component';
import { CollectionToolbar } from '../../../shared/ui/collection-toolbar/collection-toolbar.component';
import {
  DataTable,
  type DataTableColumn,
  type DataTableSort,
} from '../../../shared/ui/data-table/data-table.component';
import { EmptyBlock } from '../../../shared/ui/empty-block/empty-block.component';
import { countryName } from '../countries';
import { formatMoney } from '../money';
import { ORDER_STATUS, orderFieldSpec, type OrderListItem } from '../order.types';
import { OrderListService } from './order-list.service';

type OrderCell = TemplateRef<{ $implicit: OrderListItem }>;

function lineSummary({ lines }: OrderListItem): string {
  if (lines.length === 0) return '—';
  const first = `${lines[0].quantity} × ${lines[0].title}`;
  return lines.length > 1 ? `${first} + ${lines.length - 1} more` : first;
}

@Component({
  selector: 'app-order-list-page',
  imports: [
    Badge,
    Card,
    CollectionFilters,
    CollectionToolbar,
    DataTable,
    DatePipe,
    EmptyBlock,
    MatButtonModule,
    RouterLink,
  ],
  providers: [OrderListService],
  templateUrl: './order-list-page.component.html',
  styleUrl: '../page.scss',
})
export class OrderListPage {
  protected readonly orders = inject(OrderListService);
  protected readonly fieldSpec = orderFieldSpec;
  protected readonly statusOf = (order: OrderListItem) => ORDER_STATUS[order.status];

  private readonly customerCell = viewChild<OrderCell>('customerCell');
  private readonly statusCell = viewChild<OrderCell>('statusCell');
  private readonly createdCell = viewChild<OrderCell>('createdCell');

  protected readonly columns = computed<DataTableColumn<OrderListItem>[]>(() => [
    {
      key: 'customerName',
      header: 'Customer',
      cellTemplate: this.customerCell(),
      sortable: true,
    },
    { key: 'lines', header: 'Products', cell: lineSummary },
    { key: 'country', header: 'Country', cell: (row) => countryName(row.country) || '—' },
    { key: 'status', header: 'Status', cellTemplate: this.statusCell(), sortable: true },
    { key: 'total', header: 'Total', cell: (row) => formatMoney(row.total) },
    { key: 'margin', header: 'Margin', cell: (row) => formatMoney(row.margin) },
    { key: 'createdAt', header: 'Created', cellTemplate: this.createdCell(), sortable: true },
  ]);

  protected readonly sortDirection = computed<'asc' | 'desc'>(() =>
    this.orders.query().sortDirection === 'SORT_DIRECTION_ASC' ? 'asc' : 'desc',
  );

  protected onSortChange(sort: DataTableSort) {
    this.orders.updateQuery({
      sortBy: sort.active,
      sortDirection: sort.direction === 'asc' ? 'SORT_DIRECTION_ASC' : 'SORT_DIRECTION_DESC',
    });
  }

  protected onPageChange(event: { pageIndex: number; pageSize: number }) {
    this.orders.updateQuery({ page: event.pageIndex + 1, pageSize: event.pageSize });
  }
}
