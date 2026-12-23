import { provideHttpClient } from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
  type TestRequest,
} from '@angular/common/http/testing';
import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { vi } from 'vitest';

import { fakeJwt } from '../../../testing/jwt';
import { TokenStorageService } from '../../core/storage/token-storage.service';
import { MembersPage } from './members-page.component';

@Component({ template: 'workspaces' })
class Workspaces {}

// The gateway writes 64-bit numbers as strings.
const PAGE = {
  memberships: [
    { userId: '7', roleName: 'tenant_owner', status: 'active', createdAt: '2026-12-01T00:00:00Z' },
    { userId: '1', roleName: 'tenant_owner', status: 'active', createdAt: '2026-11-01T00:00:00Z' },
    { userId: '9', roleName: 'tenant_viewer', status: 'active', createdAt: '2026-12-02T00:00:00Z' },
    { userId: '10', roleName: 'tenant_viewer', status: 'active' },
  ],
  users: [
    { id: '7', email: 'me@x.io', username: 'me' },
    { id: '1', email: 'boss@x.io', username: 'boss', displayName: 'The Boss' },
    { id: '9', email: 'neo@x.io', username: 'neo' },
    { id: '10', email: 'new@x.io', username: 'invited_34db8ee7' },
  ],
  rootUserId: '1',
  pageInfo: { total: '4', page: 1, pageSize: 20, totalPages: 1 },
};

describe('MembersPage', () => {
  let backend: HttpTestingController;
  let harness: RouterTestingHarness;

  beforeEach(() => {
    localStorage.clear();
    TestBed.configureTestingModule({
      providers: [
        provideRouter([
          { path: '', component: Workspaces },
          { path: 't/:tenantId/members', component: MembersPage },
        ]),
        provideHttpClient(),
        provideHttpClientTesting(),
      ],
    });
    backend = TestBed.inject(HttpTestingController);
    TestBed.inject(TokenStorageService).setToken(fakeJwt({ user_id: 7, active_tenant_id: 't1' }));
  });

  afterEach(() => {
    backend.verify();
    localStorage.clear();
  });

  const text = () => harness.routeNativeElement?.textContent ?? '';
  const find = <T extends HTMLElement>(selector: string) =>
    harness.routeNativeElement!.querySelector<T>(selector);
  const next = (method: string, end: string): Promise<TestRequest> =>
    vi.waitFor(() => backend.expectOne((r) => r.method === method && r.url.endsWith(end)));

  const answerLoad = async (canManage: boolean) => {
    (await next('POST', '/permissions:check')).flush({ allowed: canManage });
    (await next('GET', '/tenants/t1/members')).flush(PAGE);
    await harness.fixture.whenStable();
  };
  const open = async (canManage: boolean, url = '/t/t1/members') => {
    harness = await RouterTestingHarness.create(url);
    await answerLoad(canManage);
  };
  const button = (label: string) =>
    [...harness.routeNativeElement!.querySelectorAll('button')].find(
      (item) => item.textContent?.trim() === label,
    )!;
  const pickRole = async (name: string, role: string) => {
    const select = find<HTMLSelectElement>(`select[aria-label="Role of ${name}"]`)!;
    select.value = role;
    select.dispatchEvent(new Event('change'));
    await harness.fixture.whenStable();
    return select;
  };

  it('shows people without actions to somebody who may not manage them', async () => {
    await open(false);
    expect(text()).toContain('The Boss');
    expect(text()).not.toContain('invited_');
    expect(text()).toContain('neo@x.io');
    expect(text()).toContain('Viewer');
    expect(find('form.members-page__add-form')).toBeNull();
    expect(find('button[aria-label^="Remove "]')).toBeNull();
    expect(find('select[aria-label^="Role of"]')).toBeNull();
  });

  it('never offers actions on the workspace creator', async () => {
    await open(true);
    expect(text()).toContain('Workspace creator');
    expect(find('button[aria-label="Remove The Boss"]')).toBeNull();
    expect(find('select[aria-label="Role of The Boss"]')).toBeNull();
    expect(find('button[aria-label="Remove neo"]')).not.toBeNull();
  });

  it('sends the search and the role filter from the URL', async () => {
    const filters = JSON.stringify([
      { field: 'roleName', operator: 'FILTER_OPERATOR_EQ', values: ['tenant_viewer'] },
    ]);
    harness = await RouterTestingHarness.create(
      `/t/t1/members?search=neo&filters=${encodeURIComponent(filters)}`,
    );
    (await next('POST', '/permissions:check')).flush({ allowed: false });
    const list = await next('GET', '/tenants/t1/members');
    expect(list.request.params.get('collection.search')).toBe('neo');
    expect(list.request.params.get('collection.filters[0].field')).toBe('roleName');
    expect(list.request.params.get('collection.filters[0].values')).toBe('tenant_viewer');
    list.flush(PAGE);
    await harness.fixture.whenStable();
    expect(find('mat-chip')?.textContent).toContain('Viewer');
  });

  it('adds a person by email and shows why when it is refused', async () => {
    await open(true);
    const submit = async () => {
      const email = find<HTMLInputElement>('input[type="email"]')!;
      email.value = 'trin@x.io';
      email.dispatchEvent(new Event('input'));
      await harness.fixture.whenStable();
      find('form.members-page__add-form')!.dispatchEvent(new Event('submit'));
      return next('POST', '/tenants/t1/members:resolve');
    };

    (await submit()).flush(
      { message: 'iam: this person is already a member' },
      { status: 409, statusText: 'Conflict' },
    );
    await vi.waitFor(() => expect(text()).toContain('This person is already a member'));

    const added = await submit();
    expect(added.request.body).toEqual({ identity: 'trin@x.io', roleName: 'tenant_viewer' });
    added.flush({ userId: '12', createdUser: true });
    await answerLoad(true);
    expect(text()).not.toContain('already a member');
  });

  it('changes a role and keeps the saved one when it is refused', async () => {
    await open(true);
    const select = await pickRole('neo', 'tenant_editor');
    const change = await next('PATCH', '/tenants/t1/members/9');
    expect(change.request.body).toEqual({ roleName: 'tenant_editor' });
    change.flush({ message: 'refused' }, { status: 400, statusText: 'Bad Request' });
    await vi.waitFor(() => expect(text()).toContain('Refused'));
    expect(select.value).toBe('tenant_viewer');
  });

  it('removes a person only after a confirmation', async () => {
    await open(true);
    find('button[aria-label="Remove neo"]')!.click();
    await harness.fixture.whenStable();
    expect(text()).toContain('Remove neo?');
    button('Cancel').click();
    await harness.fixture.whenStable();
    expect(text()).not.toContain('Remove neo?');

    find('button[aria-label="Remove neo"]')!.click();
    await harness.fixture.whenStable();
    button('Confirm').click();
    (await next('DELETE', '/tenants/t1/members/9')).flush({});
    await answerLoad(true);
  });

  it('goes back to the workspaces after removing yourself', async () => {
    await open(true);
    find('button[aria-label="Remove me"]')!.click();
    await harness.fixture.whenStable();
    expect(text()).toContain('You will lose access');
    button('Confirm').click();
    (await next('DELETE', '/tenants/t1/members/7')).flush({});
    await vi.waitFor(() => expect(TestBed.inject(Router).url).toBe('/'));
  });

  it('becomes read-only after demoting yourself', async () => {
    await open(true);
    await pickRole('me', 'tenant_viewer');
    expect(text()).toContain('no longer be able to manage members');
    button('Confirm').click();
    (await next('PATCH', '/tenants/t1/members/7')).flush({});
    await answerLoad(false);
    expect(find('form.members-page__add-form')).toBeNull();
  });

  it('offers to try again when the list fails', async () => {
    harness = await RouterTestingHarness.create('/t/t1/members');
    (await next('POST', '/permissions:check')).flush({ allowed: true });
    (await next('GET', '/tenants/t1/members')).flush(
      { message: 'user directory is unavailable' },
      { status: 503, statusText: 'Service Unavailable' },
    );
    await harness.fixture.whenStable();
    expect(text()).toContain('user directory is unavailable');
    button('Try again').click();
    await answerLoad(true);
    expect(text()).toContain('neo@x.io');
  });
});
