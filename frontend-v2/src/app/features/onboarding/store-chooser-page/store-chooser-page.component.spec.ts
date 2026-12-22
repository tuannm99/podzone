import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { vi } from 'vitest';

import { fakeJwt } from '../../../../testing/jwt';
import { TokenStorageService } from '../../../core/storage/token-storage.service';
import { StoreChooserPage } from './store-chooser-page.component';

const isList = (request: { url: string }) => request.url.endsWith('/onboarding/v1/requests');

describe('StoreChooserPage', () => {
  let backend: HttpTestingController;

  beforeEach(() => {
    localStorage.clear();
    TestBed.configureTestingModule({
      providers: [
        provideRouter([{ path: 't/:tenantId/stores', component: StoreChooserPage }]),
        provideHttpClient(),
        provideHttpClientTesting(),
      ],
    });
    backend = TestBed.inject(HttpTestingController);
    activate('tenant-a');
  });

  afterEach(() => {
    backend.verify();
    localStorage.clear();
  });

  const activate = (tenantId: string) =>
    TestBed.inject(TokenStorageService).setToken(
      fakeJwt({ user_id: 7, active_tenant_id: tenantId }),
    );
  const nextList = () => vi.waitFor(() => backend.expectOne(isList));

  it('loads the stores of the new workspace when only the URL changes', async () => {
    const harness = await RouterTestingHarness.create('/t/tenant-a/stores');
    const first = await nextList();
    expect(first.request.headers.get('X-Tenant-ID')).toBe('tenant-a');
    first.flush({ items: [] });

    activate('tenant-b');
    await harness.navigateByUrl('/t/tenant-b/stores');
    const second = await nextList();
    expect(second.request.headers.get('X-Tenant-ID')).toBe('tenant-b');
    second.flush({ items: [] });
  });

  it('returns to its own workspace before loading when another tab switched', async () => {
    activate('tenant-b');
    await RouterTestingHarness.create('/t/tenant-a/stores');

    const switched = await vi.waitFor(() =>
      backend.expectOne((request) => request.url.endsWith('/iam/tenants:switch')),
    );
    expect(switched.request.body.tenantId).toBe('tenant-a');
    switched.flush({ jwtToken: fakeJwt({ user_id: 7, active_tenant_id: 'tenant-a' }) });

    const list = await nextList();
    expect(list.request.headers.get('X-Tenant-ID')).toBe('tenant-a');
    list.flush({ items: [] });
  });

  it('shows the message when loading fails', async () => {
    const harness = await RouterTestingHarness.create('/t/tenant-a/stores');
    (await nextList()).flush(
      { error: 'stores unavailable' },
      { status: 500, statusText: 'Server Error' },
    );
    await harness.fixture.whenStable();

    expect(harness.routeNativeElement?.textContent).toContain('stores unavailable');
  });
});
