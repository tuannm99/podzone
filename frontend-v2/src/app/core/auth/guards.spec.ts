import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import {
  type ActivatedRouteSnapshot,
  type CanActivateFn,
  type RouterStateSnapshot,
  provideRouter,
} from '@angular/router';

import { fakeJwt } from '../../../testing/jwt';
import { TokenStorageService } from '../storage/token-storage.service';
import { authGuard } from './auth.guard';
import { platformAdminGuard } from './platform-admin.guard';

const CHECK_URL = (request: { url: string }) =>
  request.url.endsWith('/auth/v1/iam/platform-permissions:check');

function run(guard: CanActivateFn) {
  return TestBed.runInInjectionContext(() =>
    guard({} as ActivatedRouteSnapshot, {} as RouterStateSnapshot),
  );
}

describe('route guards', () => {
  let tokens: TokenStorageService;

  beforeEach(() => {
    localStorage.clear();
    TestBed.configureTestingModule({
      providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()],
    });
    tokens = TestBed.inject(TokenStorageService);
  });

  afterEach(() => localStorage.clear());

  describe('authGuard', () => {
    it('sends a signed-out visitor to login', () => {
      expect(String(run(authGuard))).toBe('/login');
    });

    it('lets a signed-in user through', () => {
      tokens.setUser({ id: '7' });
      expect(run(authGuard)).toBe(true);
    });
  });

  describe('platformAdminGuard', () => {
    const guard = platformAdminGuard('store:read_all');

    it('sends a visitor without a user id to login', async () => {
      expect(String(await run(guard))).toBe('/login');
    });

    it.each([
      { name: 'allowed', body: { allowed: true }, expected: 'true' },
      { name: 'denied', body: { allowed: false }, expected: '/' },
      { name: 'an empty response', body: {}, expected: '/' },
    ])('resolves $name', async ({ body, expected }) => {
      tokens.setToken(fakeJwt({ user_id: 7 }));
      const result = run(guard);
      const request = TestBed.inject(HttpTestingController).expectOne(CHECK_URL);
      expect(request.request.body).toEqual({ userId: 7, permission: 'store:read_all' });
      request.flush(body);
      expect(String(await result)).toBe(expected);
    });

    it('denies when the check itself fails', async () => {
      tokens.setToken(fakeJwt({ user_id: 7 }));
      const result = run(guard);
      TestBed.inject(HttpTestingController)
        .expectOne(CHECK_URL)
        .flush({}, { status: 500, statusText: 'Server Error' });
      expect(String(await result)).toBe('/');
    });
  });
});
