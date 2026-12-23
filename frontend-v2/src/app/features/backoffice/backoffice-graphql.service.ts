import { HttpClient } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { Router } from '@angular/router';
import { firstValueFrom } from 'rxjs';

import { environment } from '../../../environments/environment';
import { AuthService } from '../../core/auth/auth.service';
import { renewSession } from '../../core/http/auth.interceptor';
import { httpErrorMessage } from '../../core/http/http-error';
import { TokenStorageService } from '../../core/storage/token-storage.service';

// Ported from frontend/packages/shared/services/backofficeGraphql.ts. Lives
// under features/backoffice (not shared/) because it is scoped to one
// domain's GraphQL endpoint and header contract - agent/ANGULAR_STYLE_GUIDE.md
// requires shared/ to stay domain-neutral.
type GraphQLErrorItem = {
  message?: string;
  extensions?: {
    code?: string;
    permission?: string;
    resource?: string;
    field?: string;
  };
};

type GraphQLPayload<T> = {
  data?: T;
  errors?: GraphQLErrorItem[];
};

export type GraphQLFailure = {
  success: false;
  message: string;
  // The input field that the server refused, such as `variants.0.sku`.
  field?: string;
  code?: string;
};

export type GraphQLResult<T> = { success: true; data: T } | GraphQLFailure;

function graphQLErrorMessage(error?: GraphQLErrorItem): string {
  if (!error) return 'GraphQL request failed';
  const code = error.extensions?.code;
  const permission = error.extensions?.permission;
  const resource = error.extensions?.resource;

  if (code === 'FORBIDDEN' && permission) {
    return resource && resource !== '*'
      ? `Missing permission: ${permission} on ${resource}`
      : `Missing permission: ${permission}`;
  }
  if (code === 'UNAUTHENTICATED') {
    return error.message || 'Authentication is required.';
  }
  return error.message || 'GraphQL request failed';
}

// Conservative on purpose: anything that is not plainly a query counts as a
// mutation, so it is never resent automatically.
function isReadOperation(document: string): boolean {
  return /^\s*(query\b|\{)/.test(document);
}

@Injectable({ providedIn: 'root' })
export class BackofficeGraphqlService {
  private readonly http = inject(HttpClient);
  private readonly auth = inject(AuthService);
  private readonly router = inject(Router);
  private readonly tokenStorage = inject(TokenStorageService);

  // storeId is optional: some backoffice queries (e.g. `stores`, the
  // tenant-level store list) are tenant-scoped only and must omit
  // X-Store-ID entirely - matches frontend/'s `includeStoreHeader: false`
  // option on the equivalent SolidJS call.
  async query<T>(
    query: string,
    variables: Record<string, unknown> | undefined,
    scope: { tenantId: string; storeId?: string },
  ): Promise<GraphQLResult<T>> {
    const tenantId = scope.tenantId.trim();
    const storeId = scope.storeId?.trim() ?? '';
    if (!tenantId) {
      return { success: false, message: 'No active tenant to query' };
    }

    const headers: Record<string, string> = { 'X-Tenant-ID': tenantId };
    if (storeId) headers['X-Store-ID'] = storeId;

    try {
      let payload = await this.post<T>(query, variables, headers);

      // GraphQL errors come with HTTP 200, so the interceptor does not see an
      // expired token. The request was refused before anything ran, so
      // mutations can be resent too.
      if (
        payload.errors?.[0]?.extensions?.code === 'UNAUTHENTICATED' &&
        (await renewSession(this.tokenStorage, this.router))
      ) {
        payload = await this.post<T>(query, variables, headers);
      }

      // Another tab moved the shared session to a different workspace. Move it
      // back to this page's workspace and resend, for reads only.
      if (payload.errors?.[0]?.extensions?.code === 'TENANT_MISMATCH') {
        if (!isReadOperation(query)) {
          return {
            success: false,
            message:
              'The active workspace was changed in another tab, so nothing was saved. Reload this page and try again.',
          };
        }
        const switched = await this.auth.ensureActiveTenant(tenantId);
        if (!switched.success) return { success: false, message: switched.message };
        payload = await this.post<T>(query, variables, headers);
      }

      if (payload.errors && payload.errors.length > 0) {
        const { field, code } = payload.errors[0].extensions ?? {};
        return {
          success: false,
          message: graphQLErrorMessage(payload.errors[0]),
          ...(field ? { field } : {}),
          ...(code ? { code } : {}),
        };
      }
      if (!payload.data) {
        return { success: false, message: 'GraphQL request returned no data' };
      }
      return { success: true, data: payload.data };
    } catch (error) {
      return { success: false, message: httpErrorMessage(error, 'GraphQL request failed') };
    }
  }
  private post<T>(
    query: string,
    variables: Record<string, unknown> | undefined,
    headers: Record<string, string>,
  ): Promise<GraphQLPayload<T>> {
    return firstValueFrom(
      this.http.post<GraphQLPayload<T>>(
        environment.graphqlApiUrl,
        { query, variables },
        { headers },
      ),
    );
  }
}
