import { HttpClient } from '@angular/common/http';
import { computed, effect, inject, resource, type Signal } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute, Router } from '@angular/router';
import { firstValueFrom } from 'rxjs';

import { environment } from '../../../environments/environment';
import { StoreStorageService } from '../../core/storage/store-storage.service';
import { TokenStorageService } from '../../core/storage/token-storage.service';
import type {
  CollectionFilter,
  CollectionQuery,
  CollectionSortDirection,
} from '../../shared/services/collection-types';

export type StoreScope = { tenantId: string; storeId: string };

// The store of the page: the one in the URL, else the last one opened. A store in
// the URL is remembered, so that the menu stays in it.
export function injectStoreScope(): Signal<StoreScope | undefined> {
  const route = inject(ActivatedRoute);
  const storage = inject(StoreStorageService);
  const paramMap = toSignal(route.paramMap, { requireSync: true });
  const queryParams = toSignal(route.queryParamMap, { requireSync: true });
  const scope = computed(
    () => {
      const tenantId = paramMap().get('tenantId') ?? '';
      const storeId = queryParams().get('storeId') || storage.getStoreId(tenantId);
      return tenantId && storeId ? { tenantId, storeId } : undefined;
    },
    { equal: (a, b) => a?.tenantId === b?.tenantId && a?.storeId === b?.storeId },
  );
  effect(() => {
    const current = scope();
    if (current) storage.setStoreId(current.tenantId, current.storeId);
  });
  return scope;
}

// Only decides what to show; Backoffice checks every request again.
export function injectStorePermission(
  scope: Signal<StoreScope | undefined>,
  permission: string,
): Signal<boolean> {
  const http = inject(HttpClient);
  const userId = Number(inject(TokenStorageService).getUserId() ?? 0);
  const check = resource({
    params: () => scope(),
    loader: async ({ params }) => {
      const response = await firstValueFrom(
        http.post<{ allowed?: boolean }>(
          `${environment.apiBaseUrl}/auth/v1/iam/permissions:check`,
          {
            tenantId: params.tenantId,
            userId,
            permission,
            resource: `podzone:tenant/${params.tenantId}/store/${params.storeId}`,
          },
        ),
      );
      return response.allowed === true;
    },
  });
  return computed(() => check.hasValue() && check.value());
}

function parseFilters(raw: string | null): CollectionFilter[] {
  if (!raw) return [];
  try {
    const parsed = JSON.parse(raw) as unknown;
    return Array.isArray(parsed) ? (parsed as CollectionFilter[]) : [];
  } catch {
    return [];
  }
}

// Search, filters, sort and page of a collection screen, kept in the URL.
export function injectCollectionQuery() {
  const router = inject(Router);
  const params = toSignal(inject(ActivatedRoute).queryParamMap, { requireSync: true });
  const query = computed<CollectionQuery>(() => ({
    page: Number(params().get('page')) || 1,
    pageSize: Number(params().get('pageSize')) || 20,
    search: params().get('search') ?? undefined,
    sortBy: params().get('sortBy') ?? 'createdAt',
    sortDirection:
      (params().get('sortDirection') as CollectionSortDirection | null) ?? 'SORT_DIRECTION_DESC',
    filters: parseFilters(params().get('filters')),
  }));
  const update = (patch: Partial<CollectionQuery>): void => {
    const { filters, search, page, ...rest } = patch;
    const queryParams: Record<string, string | number | null | undefined> = {
      ...rest,
      page: page ?? 1,
    };
    if (search !== undefined) queryParams['search'] = search || null;
    if (filters) queryParams['filters'] = filters.length > 0 ? JSON.stringify(filters) : null;
    void router.navigate([], { queryParams, queryParamsHandling: 'merge' });
  };
  return { query, update };
}
