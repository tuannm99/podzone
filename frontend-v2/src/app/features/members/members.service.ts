import { HttpClient } from '@angular/common/http';
import { Injectable, computed, inject, resource, signal } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute, Router } from '@angular/router';
import { firstValueFrom } from 'rxjs';

import { environment } from '../../../environments/environment';
import { httpErrorMessage } from '../../core/http/http-error';
import { TokenStorageService } from '../../core/storage/token-storage.service';
import {
  normalizePageInfo,
  toCollectionParams,
  type CollectionFilter,
  type CollectionQuery,
  type CollectionSortDirection,
  type WirePageInfo,
} from '../../shared/services/collection-types';
import { toMembers, type MembersResponse } from './members.types';

type ActionResult = { success: boolean; message: string };

function parseFilters(raw: string | null): CollectionFilter[] {
  if (!raw) return [];
  try {
    const parsed = JSON.parse(raw) as unknown;
    return Array.isArray(parsed) ? (parsed as CollectionFilter[]) : [];
  } catch {
    return [];
  }
}

// Route-scoped: owns the member list and its changes (PZEP-0024). The query
// lives in the URL, like the other collection screens.
@Injectable()
export class MembersService {
  private readonly http = inject(HttpClient);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);

  private readonly paramMap = toSignal(this.route.paramMap, { requireSync: true });
  private readonly queryParams = toSignal(this.route.queryParamMap, { requireSync: true });
  private readonly tenantId = computed(() => this.paramMap().get('tenantId') ?? '');

  readonly currentUserId = Number(inject(TokenStorageService).getUserId() ?? 0);

  private readonly _saving = signal(false);
  readonly saving = this._saving.asReadonly();

  readonly query = computed<CollectionQuery>(() => {
    const params = this.queryParams();
    return {
      page: Number(params.get('page') ?? '1') || 1,
      pageSize: Number(params.get('pageSize') ?? '20') || 20,
      search: params.get('search') ?? undefined,
      sortBy: params.get('sortBy') ?? 'createdAt',
      sortDirection:
        (params.get('sortDirection') as CollectionSortDirection | null) ?? 'SORT_DIRECTION_DESC',
      filters: parseFilters(params.get('filters')),
    };
  });

  readonly page = resource({
    params: () => ({ tenantId: this.tenantId(), query: this.query() }),
    loader: async ({ params }) => {
      try {
        const response = await firstValueFrom(
          this.http.get<MembersResponse & { pageInfo?: WirePageInfo }>(
            this.membersUrl(params.tenantId),
            { params: toCollectionParams(params.query) },
          ),
        );
        return {
          members: toMembers(response),
          rootUserId: Number(response.rootUserId ?? 0),
          total: normalizePageInfo(response.pageInfo, params.query).total,
        };
      } catch (error) {
        throw new Error(httpErrorMessage(error, 'Failed to load members'));
      }
    },
  });

  // Only decides what to show; IAM checks every change again.
  private readonly permission = resource({
    params: () => ({ tenantId: this.tenantId() }),
    loader: async ({ params }) => {
      const response = await firstValueFrom(
        this.http.post<{ allowed?: boolean }>(
          `${environment.apiBaseUrl}/auth/v1/iam/permissions:check`,
          {
            tenantId: params.tenantId,
            userId: this.currentUserId,
            permission: 'tenant:manage_members',
          },
        ),
      );
      return response.allowed === true;
    },
  });

  // `value()` throws while a resource is in its error state.
  readonly rows = computed(() => (this.page.hasValue() ? this.page.value().members : []));
  readonly total = computed(() => (this.page.hasValue() ? this.page.value().total : 0));
  readonly rootUserId = computed(() => (this.page.hasValue() ? this.page.value().rootUserId : 0));
  readonly canManage = computed(() => this.permission.hasValue() && this.permission.value());

  updateQuery(patch: Partial<CollectionQuery>): void {
    const queryParams: Record<string, string | number | null> = { page: patch.page ?? 1 };
    if (patch.pageSize !== undefined) queryParams['pageSize'] = patch.pageSize;
    if (patch.search !== undefined) queryParams['search'] = patch.search || null;
    if (patch.sortBy !== undefined) queryParams['sortBy'] = patch.sortBy;
    if (patch.sortDirection !== undefined) queryParams['sortDirection'] = patch.sortDirection;
    if (patch.filters !== undefined) {
      queryParams['filters'] = patch.filters.length > 0 ? JSON.stringify(patch.filters) : null;
    }
    void this.router.navigate([], { queryParams, queryParamsHandling: 'merge' });
  }

  async add(email: string, roleName: string): Promise<ActionResult & { createdUser: boolean }> {
    let createdUser = false;
    const result = await this.save(async () => {
      const response = await firstValueFrom(
        this.http.post<{ createdUser?: boolean }>(`${this.membersUrl(this.tenantId())}:resolve`, {
          identity: email,
          roleName,
        }),
      );
      createdUser = response.createdUser === true;
    }, 'Failed to add this person');
    return { ...result, createdUser };
  }

  changeRole(userId: number, roleName: string): Promise<ActionResult> {
    return this.save(
      () =>
        firstValueFrom(
          this.http.patch(`${this.membersUrl(this.tenantId())}/${userId}`, { roleName }),
        ),
      'Failed to change the role',
    );
  }

  remove(userId: number): Promise<ActionResult> {
    return this.save(
      () => firstValueFrom(this.http.delete(`${this.membersUrl(this.tenantId())}/${userId}`)),
      'Failed to remove this person',
    );
  }

  reload(): void {
    this.permission.reload();
    this.page.reload();
  }

  private membersUrl(tenantId: string): string {
    return `${environment.apiBaseUrl}/auth/v1/iam/tenants/${encodeURIComponent(tenantId)}/members`;
  }

  private async save(action: () => Promise<unknown>, fallback: string): Promise<ActionResult> {
    this._saving.set(true);
    try {
      await action();
      return { success: true, message: '' };
    } catch (error) {
      // IAM's messages are written for people, except for this prefix.
      const message = httpErrorMessage(error, fallback).replace(/^iam: /, '');
      return { success: false, message: message.charAt(0).toUpperCase() + message.slice(1) };
    } finally {
      this._saving.set(false);
    }
  }
}
