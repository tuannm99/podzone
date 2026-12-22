import { HttpClient } from '@angular/common/http';
import { DestroyRef, Injectable, computed, inject, resource, signal } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute } from '@angular/router';
import { firstValueFrom } from 'rxjs';

import { environment } from '../../../../environments/environment';
import { AuthService } from '../../../core/auth/auth.service';
import { httpErrorMessage } from '../../../core/http/http-error';
import { activeProvisioningStatuses, type StoreReadiness, type StoreRequest } from './store.types';

const READINESS_POLL_INTERVAL_MS = 10_000;

type ActionResult = { success: boolean; message: string };

function tenantHeaders(tenantId: string) {
  return { 'X-Tenant-ID': tenantId.trim() };
}

// Ported from frontend/apps/onboarding/src/pages/admin-home/presentation.ts.
function slugify(value: string): string {
  return value
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '');
}

@Injectable()
export class OnboardingStoreService {
  private readonly http = inject(HttpClient);
  private readonly auth = inject(AuthService);
  private readonly destroyRef = inject(DestroyRef);

  private readonly paramMap = toSignal(inject(ActivatedRoute).paramMap, { requireSync: true });
  readonly tenantId = computed(() => this.paramMap().get('tenantId') ?? '');

  private readonly _creating = signal(false);
  private readonly _retryingId = signal('');

  readonly creating = this._creating.asReadonly();
  readonly retryingId = this._retryingId.asReadonly();

  // Another tab may have moved the shared session to a different workspace, and
  // onboarding refuses a tenant that is not the active one, so every action
  // first makes this page's workspace active. No request is sent when it is.
  readonly requests = resource({
    params: () => (this.tenantId() ? { tenantId: this.tenantId() } : undefined),
    loader: async ({ params }) => {
      const active = await this.auth.ensureActiveTenant(params.tenantId);
      if (!active.success) throw new Error(active.message);
      const result = await this.listStoreRequests(params.tenantId);
      if (!result.success) throw new Error(result.message);
      return result.data;
    },
  });

  // `value()` throws while the resource is in its error state.
  readonly stores = computed(() => (this.requests.hasValue() ? this.requests.value() : []));

  // Recomputed on every `requests` reload (including the 10s poll below),
  // matching Solid's createStoreReadinessViewModel.ts. `request.status`
  // alone is not authoritative for whether a store can be opened - see
  // `isReadyToOpen` in store.types.ts.
  readonly readiness = resource({
    params: () => {
      const tenantId = this.tenantId();
      const requests = this.stores();
      if (!tenantId || requests.length === 0) return undefined;
      return { tenantId, ids: requests.map((request) => request.id) };
    },
    loader: async ({ params }) => {
      const entries = await Promise.all(
        params.ids.map(async (id) => {
          const result = await this.getStoreReadiness(params.tenantId, id);
          return [id, result.success ? result.data : undefined] as const;
        }),
      );
      return Object.fromEntries(entries) as Record<string, StoreReadiness | undefined>;
    },
  });

  readonly readinessByRequest = computed(() =>
    this.readiness.hasValue() ? this.readiness.value() : {},
  );

  constructor() {
    const timer = setInterval(() => {
      // A background tab must not pull the shared session back to its workspace.
      if (document.hidden) return;
      const hasActiveProvisioning = this.stores().some((request) =>
        activeProvisioningStatuses.includes(request.status),
      );
      if (hasActiveProvisioning && !this.requests.isLoading()) {
        this.requests.reload();
      }
    }, READINESS_POLL_INTERVAL_MS);
    this.destroyRef.onDestroy(() => clearInterval(timer));
  }

  async createStore(name: string): Promise<ActionResult> {
    const tenantId = this.tenantId();
    const trimmedName = name.trim();
    if (!tenantId || !trimmedName) {
      return { success: false, message: 'Store name is required' };
    }

    this._creating.set(true);
    try {
      const active = await this.auth.ensureActiveTenant(tenantId);
      if (!active.success) return { success: false, message: active.message };
      await firstValueFrom(
        this.http.post<StoreRequest>(
          `${environment.onboardingApiUrl}/onboarding/v1/requests`,
          { name: trimmedName, subdomain: slugify(trimmedName) },
          { headers: tenantHeaders(tenantId) },
        ),
      );
      this.requests.reload();
      return { success: true, message: '' };
    } catch (error) {
      return { success: false, message: httpErrorMessage(error, 'Failed to create store') };
    } finally {
      this._creating.set(false);
    }
  }

  async retryStore(requestId: string): Promise<ActionResult> {
    const tenantId = this.tenantId();
    if (!tenantId) {
      return { success: false, message: 'No active workspace' };
    }

    this._retryingId.set(requestId);
    try {
      const active = await this.auth.ensureActiveTenant(tenantId);
      if (!active.success) return { success: false, message: active.message };
      await firstValueFrom(
        this.http.post(
          `${environment.onboardingApiUrl}/onboarding/v1/requests/${encodeURIComponent(requestId)}/retry`,
          undefined,
          { headers: tenantHeaders(tenantId) },
        ),
      );
      this.requests.reload();
      return { success: true, message: '' };
    } catch (error) {
      return { success: false, message: httpErrorMessage(error, 'Failed to retry store') };
    } finally {
      this._retryingId.set('');
    }
  }

  private async listStoreRequests(
    tenantId: string,
  ): Promise<{ success: true; data: StoreRequest[] } | { success: false; message: string }> {
    try {
      const response = await firstValueFrom(
        this.http.get<{ items?: StoreRequest[] }>(
          `${environment.onboardingApiUrl}/onboarding/v1/requests`,
          { headers: tenantHeaders(tenantId) },
        ),
      );
      return { success: true, data: response.items ?? [] };
    } catch (error) {
      return { success: false, message: httpErrorMessage(error, 'Failed to load stores') };
    }
  }

  private async getStoreReadiness(
    tenantId: string,
    requestId: string,
  ): Promise<{ success: true; data: StoreReadiness } | { success: false; message: string }> {
    try {
      const response = await firstValueFrom(
        this.http.get<StoreReadiness>(
          `${environment.onboardingApiUrl}/onboarding/v1/requests/${encodeURIComponent(requestId)}/readiness`,
          { headers: tenantHeaders(tenantId) },
        ),
      );
      return { success: true, data: response };
    } catch (error) {
      return { success: false, message: httpErrorMessage(error, 'Failed to load store readiness') };
    }
  }
}
