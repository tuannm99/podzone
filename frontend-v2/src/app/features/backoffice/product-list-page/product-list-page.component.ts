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
import { TrialOffer } from '../design/trial/trial-offer.component';
import { PRODUCT_STATUS, productFieldSpec, type Product } from '../product.types';
import { ProductListService } from './product-list.service';

type ProductCell = TemplateRef<{ $implicit: Product }>;

@Component({
  selector: 'app-product-list-page',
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
    TrialOffer,
  ],
  providers: [ProductListService],
  templateUrl: './product-list-page.component.html',
  styleUrl: '../page.scss',
})
export class ProductListPage {
  protected readonly products = inject(ProductListService);
  protected readonly fieldSpec = productFieldSpec;
  protected readonly statusOf = (product: Product) => PRODUCT_STATUS[product.status];

  private readonly titleCell = viewChild<ProductCell>('titleCell');
  private readonly statusCell = viewChild<ProductCell>('statusCell');
  private readonly updatedCell = viewChild<ProductCell>('updatedCell');

  protected readonly columns = computed<DataTableColumn<Product>[]>(() => [
    { key: 'title', header: 'Title', cellTemplate: this.titleCell(), sortable: true },
    { key: 'productType', header: 'Type', cell: (row) => row.productType, sortable: true },
    { key: 'status', header: 'Status', cellTemplate: this.statusCell(), sortable: true },
    {
      key: 'variants',
      header: 'Variants',
      cell: (row) => String(row.variants.filter((variant) => !variant.archived).length),
    },
    { key: 'updatedAt', header: 'Updated', cellTemplate: this.updatedCell(), sortable: true },
  ]);

  protected readonly sortDirection = computed<'asc' | 'desc'>(() =>
    this.products.query().sortDirection === 'SORT_DIRECTION_ASC' ? 'asc' : 'desc',
  );

  protected onSortChange(sort: DataTableSort) {
    this.products.updateQuery({
      sortBy: sort.active,
      sortDirection: sort.direction === 'asc' ? 'SORT_DIRECTION_ASC' : 'SORT_DIRECTION_DESC',
    });
  }

  protected onPageChange(event: { pageIndex: number; pageSize: number }) {
    this.products.updateQuery({ page: event.pageIndex + 1, pageSize: event.pageSize });
  }
}
