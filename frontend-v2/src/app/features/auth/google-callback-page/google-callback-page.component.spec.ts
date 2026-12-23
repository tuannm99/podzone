import { Component, DOCUMENT } from '@angular/core';
import { provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';

import { AuthService } from '../../../core/auth/auth.service';
import { authInterceptor } from '../../../core/http/auth.interceptor';
import { TokenStorageService } from '../../../core/storage/token-storage.service';
import { fakeJwt } from '../../../../testing/jwt';
import { LoginPage } from '../login-page/login-page.component';
import { GoogleCallbackPage } from './google-callback-page.component';

@Component({ template: 'home' })
class Home {}

const EXCHANGE = (request: { url: string }) => request.url.endsWith('/auth/v1/google/exchange');

describe('Google sign-in', () => {
  let http: HttpTestingController;
  let router: Router;

  beforeEach(() => {
    localStorage.clear();
    sessionStorage.clear();
    TestBed.configureTestingModule({
      providers: [
        provideRouter([
          { path: '', component: Home },
          { path: 'login', component: LoginPage },
          { path: 'auth/google/callback', component: GoogleCallbackPage },
        ]),
        provideHttpClient(withInterceptors([authInterceptor])),
        provideHttpClientTesting(),
      ],
    });
    http = TestBed.inject(HttpTestingController);
    router = TestBed.inject(Router);
  });

  afterEach(() => {
    http.verify();
    localStorage.clear();
    sessionStorage.clear();
  });

  const start = () => sessionStorage.setItem('google_login_pending', '1');

  it('exchanges the code once and opens the workspace screen', async () => {
    start();
    await RouterTestingHarness.create('/auth/google/callback?exchange_code=abc');
    const request = http.expectOne(EXCHANGE);
    expect(request.request.body).toEqual({ exchangeCode: 'abc' });
    request.flush({
      jwtToken: fakeJwt({ user_id: 7 }),
      refreshToken: 'r',
      userInfo: { id: '7', username: 'google_108', fullName: 'John Doe' },
    });

    await vi.waitFor(() => expect(router.url).toBe('/'));
    expect(TestBed.inject(TokenStorageService).getUserId()).toBe(7);
    expect(TestBed.inject(AuthService).displayName()).toBe('John Doe');
    expect(TestBed.inject(AuthService).takePendingGoogleLogin()).toBe(false);
  });

  it('refuses a callback that this tab did not start', async () => {
    const harness = await RouterTestingHarness.create('/auth/google/callback?exchange_code=abc');
    http.expectNone(EXCHANGE);
    await vi.waitFor(() => expect(router.url).toBe('/login?error=session_expired'));
    await harness.fixture.whenStable();
    expect(harness.routeNativeElement?.textContent).toContain('started in another tab');
  });

  it('returns to login when the code is refused, without a token refresh', async () => {
    start();
    const refresh = vi.spyOn(globalThis, 'fetch');
    await RouterTestingHarness.create('/auth/google/callback?exchange_code=used');
    http.expectOne(EXCHANGE).flush({}, { status: 401, statusText: 'Unauthorized' });
    await vi.waitFor(() => expect(router.url).toBe('/login?error=google_failed'));
    expect(refresh).not.toHaveBeenCalled();
    refresh.mockRestore();
  });

  it.each([
    ['account_exists', 'already has a Podzone account'],
    ['email_unverified', 'has not verified this email'],
    ['session_expired', 'expired'],
    ['google_failed', 'did not complete'],
    ['<b>unknown</b>', 'did not complete'],
  ])('explains %s on the login page', async (code, text) => {
    start();
    const harness = await RouterTestingHarness.create(
      `/auth/google/callback?error=${encodeURIComponent(code)}`,
    );
    await vi.waitFor(() => expect(router.url).toContain('/login?error='));
    await harness.fixture.whenStable();
    expect(harness.routeNativeElement?.textContent).toContain(text);
  });

  it('marks the tab before leaving for Google', () => {
    const assign = vi.fn();
    TestBed.resetTestingModule().configureTestingModule({
      providers: [
        provideHttpClient(),
        { provide: Router, useValue: {} },
        { provide: DOCUMENT, useValue: { location: { assign } } },
      ],
    });
    const auth = TestBed.inject(AuthService);
    auth.startGoogleLogin();
    expect(assign).toHaveBeenCalledWith(expect.stringMatching(/\/auth\/v1\/google\/login$/));
    expect(auth.takePendingGoogleLogin()).toBe(true);
  });
});
