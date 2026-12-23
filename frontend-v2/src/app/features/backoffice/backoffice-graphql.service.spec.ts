import { provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { vi } from 'vitest';

import { environment } from '../../../environments/environment';
import { fakeJwt } from '../../../testing/jwt';
import { authInterceptor } from '../../core/http/auth.interceptor';
import { TokenStorageService } from '../../core/storage/token-storage.service';
import { BackofficeGraphqlService } from './backoffice-graphql.service';

const MISMATCH = { errors: [{ message: 'mismatch', extensions: { code: 'TENANT_MISMATCH' } }] };
const tokenFor = (tenantId: string) => fakeJwt({ user_id: 7, active_tenant_id: tenantId });
const isSwitch = (request: { url: string }) => request.url.endsWith('/iam/tenants:switch');

describe('BackofficeGraphqlService tenant mismatch', () => {
  let graphql: BackofficeGraphqlService;
  let backend: HttpTestingController;

  beforeEach(() => {
    localStorage.clear();
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        provideHttpClient(withInterceptors([authInterceptor])),
        provideHttpClientTesting(),
      ],
    });
    // Another tab has already moved the shared token to workspace B.
    TestBed.inject(TokenStorageService).setToken(tokenFor('B'));
    graphql = TestBed.inject(BackofficeGraphqlService);
    backend = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    backend.verify();
    localStorage.clear();
  });

  it('switches back and resends a query with the new token', async () => {
    const result = graphql.query('\n  query Stores { stores }', undefined, { tenantId: 'A' });
    backend.expectOne(environment.graphqlApiUrl).flush(MISMATCH);

    const switched = await vi.waitFor(() => backend.expectOne(isSwitch));
    expect(switched.request.body.tenantId).toBe('A');
    switched.flush({ jwtToken: tokenFor('A') });

    const resent = await vi.waitFor(() => backend.expectOne(environment.graphqlApiUrl));
    expect(resent.request.headers.get('Authorization')).toBe(`Bearer ${tokenFor('A')}`);
    expect(resent.request.headers.get('X-Tenant-ID')).toBe('A');
    resent.flush({ data: { stores: [] } });

    expect(await result).toEqual({ success: true, data: { stores: [] } });
  });

  it('gives up after one resend', async () => {
    const result = graphql.query('query Stores { stores }', undefined, { tenantId: 'A' });
    backend.expectOne(environment.graphqlApiUrl).flush(MISMATCH);
    (await vi.waitFor(() => backend.expectOne(isSwitch))).flush({ jwtToken: tokenFor('A') });
    (await vi.waitFor(() => backend.expectOne(environment.graphqlApiUrl))).flush(MISMATCH);

    expect(await result).toEqual({
      success: false,
      message: 'mismatch',
      code: 'TENANT_MISMATCH',
    });
  });

  it('reports the reason when the workspace is no longer allowed', async () => {
    const result = graphql.query('query Stores { stores }', undefined, { tenantId: 'A' });
    backend.expectOne(environment.graphqlApiUrl).flush(MISMATCH);
    (await vi.waitFor(() => backend.expectOne(isSwitch))).flush(
      { message: 'membership not found' },
      { status: 404, statusText: 'Not Found' },
    );

    expect(await result).toEqual({ success: false, message: 'membership not found' });
  });

  describe('expired token', () => {
    const EXPIRED = {
      errors: [{ message: 'invalid token', extensions: { code: 'UNAUTHENTICATED' } }],
    };
    const mutation = 'mutation Create { createStore { id } }';
    const refresh = vi.fn();

    beforeEach(() => {
      vi.stubGlobal('fetch', refresh);
      TestBed.inject(TokenStorageService).setRefreshToken('refresh-1');
    });
    afterEach(() => vi.unstubAllGlobals());

    it('renews the token and resends once, mutations included', async () => {
      refresh.mockResolvedValue({ ok: true, json: async () => ({ jwtToken: tokenFor('A') }) });
      const result = graphql.query(mutation, undefined, { tenantId: 'A' });
      backend.expectOne(environment.graphqlApiUrl).flush(EXPIRED);

      const resent = await vi.waitFor(() => backend.expectOne(environment.graphqlApiUrl));
      expect(resent.request.headers.get('Authorization')).toBe(`Bearer ${tokenFor('A')}`);
      resent.flush(EXPIRED);
      expect(await result).toEqual({
        success: false,
        message: 'invalid token',
        code: 'UNAUTHENTICATED',
      });
    });

    it('goes to sign-in when the session is over', async () => {
      const navigate = vi.spyOn(TestBed.inject(Router), 'navigateByUrl').mockResolvedValue(true);
      refresh.mockResolvedValue({ ok: false });
      const result = graphql.query(mutation, undefined, { tenantId: 'A' });
      backend.expectOne(environment.graphqlApiUrl).flush(EXPIRED);

      expect(await result).toMatchObject({ success: false });
      expect(navigate).toHaveBeenCalledWith('/login');
      expect(TestBed.inject(TokenStorageService).getToken()).toBeFalsy();
    });
  });

  it('never resends a mutation', async () => {
    const result = graphql.query('mutation Create { createStore { id } }', undefined, {
      tenantId: 'A',
    });
    backend.expectOne(environment.graphqlApiUrl).flush(MISMATCH);

    // afterEach verifies that no switch and no second request was sent.
    expect(await result).toMatchObject({ success: false });
  });
});
