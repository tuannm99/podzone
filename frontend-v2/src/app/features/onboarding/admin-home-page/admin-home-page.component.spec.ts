import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { vi } from 'vitest';

import { fakeJwt } from '../../../../testing/jwt';
import { ToasterService } from '../../../shared/services/toaster.service';
import { TokenStorageService } from '../../../core/storage/token-storage.service';
import { AdminHomePage } from './admin-home-page.component';

@Component({ template: 'stores' })
class StoresPage {}

const isList = (request: { url: string }) => request.url.endsWith('/iam/users/7/tenants');
const isCreate = (request: { url: string }) => request.url.endsWith('/iam/tenants');
const isSwitch = (request: { url: string }) => request.url.endsWith('/iam/tenants:switch');
const membership = (status: string) => ({
  tenantId: 'tenant-1',
  userId: 7,
  roleName: 'tenant_owner',
  status,
});

describe('AdminHomePage', () => {
  let backend: HttpTestingController;
  let harness: RouterTestingHarness;

  beforeEach(async () => {
    localStorage.clear();
    TestBed.configureTestingModule({
      providers: [
        provideRouter([
          { path: '', component: AdminHomePage },
          { path: 't/:tenantId/stores', component: StoresPage },
        ]),
        provideHttpClient(),
        provideHttpClientTesting(),
      ],
    });
    const tokens = TestBed.inject(TokenStorageService);
    tokens.setToken(fakeJwt({ user_id: 7 }));
    tokens.setUser({ id: '7' });
    backend = TestBed.inject(HttpTestingController);
    harness = await RouterTestingHarness.create('/');
  });

  afterEach(() => {
    backend.verify();
    localStorage.clear();
  });

  const page = () => harness.routeNativeElement as HTMLElement;
  const inputs = () => Array.from(page().querySelectorAll('input'));

  async function type(field: HTMLInputElement, value: string) {
    field.value = value;
    field.dispatchEvent(new Event('input'));
    await harness.fixture.whenStable();
  }

  async function submitNamed(name: string) {
    await type(inputs()[0], name);
    page()
      .querySelector('form')!
      .dispatchEvent(new Event('submit', { cancelable: true }));
    return vi.waitFor(() => backend.expectOne(isCreate));
  }

  async function listReturns(memberships?: object[]) {
    (await vi.waitFor(() => backend.expectOne(isList))).flush({ memberships });
    await harness.fixture.whenStable();
  }

  it('creates the first workspace, activates it and opens its stores', async () => {
    await listReturns();
    const create = await submitNamed('Cửa hàng Đà Lạt');
    expect(create.request.body).toEqual({ name: 'Cửa hàng Đà Lạt', slug: 'cua-hang-da-lat' });
    create.flush({ tenant: { id: 'tenant-1' } });

    const switched = await vi.waitFor(() => backend.expectOne(isSwitch));
    expect(switched.request.body.tenantId).toBe('tenant-1');
    switched.flush({ jwtToken: fakeJwt({ user_id: 7, active_tenant_id: 'tenant-1' }) });

    await vi.waitFor(() => expect(TestBed.inject(Router).url).toBe('/t/tenant-1/stores'));
  });

  it('shows a taken slug on the form and keeps the input', async () => {
    await listReturns([]);
    (await submitNamed('Urban Finds')).flush(
      { message: 'iam: tenant slug already exists' },
      { status: 409, statusText: 'Conflict' },
    );
    await vi.waitFor(() => expect(page().textContent).toContain('This slug is already taken'));
    expect(inputs().map((field) => field.value)).toEqual(['Urban Finds', 'urban-finds']);

    await type(inputs()[1], 'urban-finds-2');
    expect(page().textContent).not.toContain('This slug is already taken');
    await type(inputs()[0], 'Urban Finds HN');
    expect(inputs()[1].value).toBe('urban-finds-2');
  });

  it('shows other failures and keeps the input', async () => {
    await listReturns([]);
    (await submitNamed('Urban Finds')).flush(
      { message: 'service unavailable' },
      { status: 503, statusText: 'Unavailable' },
    );
    await vi.waitFor(() => expect(page().textContent).toContain('service unavailable'));
    expect(inputs()[0].value).toBe('Urban Finds');
  });

  it('lists a workspace that was created but could not be opened', async () => {
    await listReturns([]);
    (await submitNamed('Urban Finds')).flush({ tenant: { id: 'tenant-1' } });
    (await vi.waitFor(() => backend.expectOne(isSwitch))).flush(
      { message: 'switch failed' },
      { status: 500, statusText: 'Server Error' },
    );
    await listReturns([membership('active')]);

    expect(page().querySelector('form')).toBeNull();
    expect(page().textContent).toContain('Workspace tenant-1');
    expect(TestBed.inject(ToasterService).toasts()[0].message).toContain('switch failed');
  });

  it.each([
    { status: 'active', text: 'Workspace tenant-1' },
    { status: 'inactive', text: 'memberships are inactive' },
  ])('does not offer creation to a user with an $status membership', async ({ status, text }) => {
    await listReturns([membership(status)]);
    expect(page().querySelector('form')).toBeNull();
    expect(page().textContent).toContain(text);
  });

  it('shows the error, not the form, when memberships cannot be loaded', async () => {
    (await vi.waitFor(() => backend.expectOne(isList))).flush(
      { message: 'iam unavailable' },
      { status: 503, statusText: 'Unavailable' },
    );
    await harness.fixture.whenStable();
    expect(page().querySelector('form')).toBeNull();
    expect(page().textContent).toContain('iam unavailable');
  });
});
