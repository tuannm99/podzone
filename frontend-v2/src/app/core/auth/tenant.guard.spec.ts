import { Component, computed, inject } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { TestBed } from '@angular/core/testing';
import { ActivatedRoute, Router, provideRouter } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { vi, type Mock } from 'vitest';

import { ToasterService } from '../../shared/services/toaster.service';
import { TokenStorageService } from '../storage/token-storage.service';
import { authGuard } from './auth.guard';
import { AuthService } from './auth.service';
import { tenantGuard } from './tenant.guard';

@Component({ template: 'tenant {{ tenantId() }}' })
class TenantPage {
  private readonly paramMap = toSignal(inject(ActivatedRoute).paramMap, { requireSync: true });
  protected readonly tenantId = computed(() => this.paramMap().get('tenantId'));
}

@Component({ template: 'other page' })
class OtherPage {}

describe('tenantGuard', () => {
  let signedIn: boolean;
  let ensureActiveTenant: Mock;

  beforeEach(() => {
    localStorage.clear();
    signedIn = true;
    ensureActiveTenant = vi.fn().mockResolvedValue({ success: true });
    TestBed.configureTestingModule({
      providers: [
        provideRouter([
          { path: '', component: OtherPage },
          { path: 'login', component: OtherPage },
          { path: 't/:tenantId', component: TenantPage, canActivate: [authGuard, tenantGuard] },
        ]),
        {
          provide: AuthService,
          useValue: { isAuthenticated: () => signedIn, ensureActiveTenant },
        },
      ],
    });
    TestBed.inject(TokenStorageService).setToken('token');
  });

  afterEach(() => localStorage.clear());

  it('activates the workspace in the URL, again when only the workspace changes', async () => {
    const harness = await RouterTestingHarness.create('/t/A');
    expect(harness.routeNativeElement?.textContent).toBe('tenant A');

    await harness.navigateByUrl('/t/B');
    expect(harness.routeNativeElement?.textContent).toBe('tenant B');
    expect(ensureActiveTenant.mock.calls).toEqual([['A'], ['B']]);
  });

  it('returns to the workspace list with the reason when the workspace is refused', async () => {
    ensureActiveTenant.mockResolvedValue({ success: false, message: 'membership not found' });
    await RouterTestingHarness.create('/t/A');

    expect(TestBed.inject(Router).url).toBe('/');
    expect(TestBed.inject(ToasterService).toasts()[0].message).toBe('membership not found');
  });

  it('goes to login when the session ended during the switch', async () => {
    ensureActiveTenant.mockImplementation(async () => {
      TestBed.inject(TokenStorageService).clearAll();
      return { success: false, message: 'expired' };
    });
    await RouterTestingHarness.create('/t/A');

    expect(TestBed.inject(Router).url).toBe('/login');
  });

  it('does not switch for a signed-out visitor', async () => {
    signedIn = false;
    await RouterTestingHarness.create('/t/A');

    expect(TestBed.inject(Router).url).toBe('/login');
    expect(ensureActiveTenant).not.toHaveBeenCalled();
  });
});
