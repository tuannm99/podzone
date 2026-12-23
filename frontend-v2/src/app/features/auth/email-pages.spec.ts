import { provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { vi } from 'vitest';

import { fakeJwt } from '../../../testing/jwt';
import { authInterceptor } from '../../core/http/auth.interceptor';
import { TokenStorageService } from '../../core/storage/token-storage.service';
import { ToasterService } from '../../shared/services/toaster.service';
import { ForgotPasswordPage } from './forgot-password-page/forgot-password-page.component';
import { LoginPage } from './login-page/login-page.component';
import { ResetPasswordPage } from './reset-password-page/reset-password-page.component';
import { VerifyEmailBanner } from './verify-email-banner/verify-email-banner.component';
import { VerifyEmailPage } from './verify-email-page/verify-email-page.component';

@Component({ imports: [VerifyEmailBanner], template: 'home <app-verify-email-banner />' })
class Home {}

describe('email pages', () => {
  let http: HttpTestingController;
  let harness: RouterTestingHarness;

  beforeEach(() => {
    localStorage.clear();
    TestBed.configureTestingModule({
      providers: [
        provideRouter([
          { path: '', component: Home },
          { path: 'login', component: LoginPage },
          { path: 'forgot-password', component: ForgotPasswordPage },
          { path: 'reset-password', component: ResetPasswordPage },
          { path: 'verify-email', component: VerifyEmailPage },
        ]),
        provideHttpClient(withInterceptors([authInterceptor])),
        provideHttpClientTesting(),
      ],
    });
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    http.verify();
    localStorage.clear();
  });

  const page = () => harness.routeNativeElement as HTMLElement;
  const url = () => TestBed.inject(Router).url;
  const toasts = () =>
    TestBed.inject(ToasterService)
      .toasts()
      .map((toast) => toast.message);
  const button = (text: string) =>
    [...page().querySelectorAll('button')].find((item) => item.textContent?.trim() === text)!;

  function signIn(emailVerified?: boolean) {
    const tokens = TestBed.inject(TokenStorageService);
    tokens.setToken(fakeJwt({ user_id: 7 }));
    tokens.setUser({ id: '7', email: 'bob@x.io', emailVerified });
  }

  async function open(path: string) {
    harness = await RouterTestingHarness.create(path);
    await harness.fixture.whenStable();
  }

  async function fill(...values: string[]) {
    const inputs = [...page().querySelectorAll('input')];
    expect(inputs.length).toBe(values.length);
    for (const [index, value] of values.entries()) {
      inputs[index].value = value;
      inputs[index].dispatchEvent(new Event('input'));
    }
    await harness.fixture.whenStable();
  }

  const submit = () =>
    page()
      .querySelector('form')!
      .dispatchEvent(new Event('submit', { cancelable: true }));
  const request = (path: string) =>
    vi.waitFor(() => http.expectOne((item) => item.url.endsWith(`/auth/v1/${path}`)));
  const refuse = { status: 400, statusText: 'Bad Request' };

  describe('verify email', () => {
    it('confirms only after a click, then hides the banner', async () => {
      signIn(false);
      await open('/verify-email#token=abc');
      http.expectNone(() => true);
      expect(page().textContent).toContain('bob@x.io');

      button('Confirm email').click();
      const sent = await request('email:verify');
      expect(sent.request.body).toEqual({ token: 'abc' });
      sent.flush({});
      await vi.waitFor(() => expect(url()).toBe('/'));
      await harness.fixture.whenStable();
      expect(page().querySelector('.verify-email-banner')).toBeNull();
      expect(TestBed.inject(TokenStorageService).getUser()?.emailVerified).toBe(true);
    });

    it('shows why the link was refused', async () => {
      signIn(false);
      await open('/verify-email#token=abc');
      button('Confirm email').click();
      (await request('email:verify')).flush({ message: 'expired' }, refuse);
      await vi.waitFor(() => expect(page().textContent).toContain('expired'));
    });

    it('comes back to the link after signing in', async () => {
      await open('/verify-email#token=abc');
      button('Sign in').click();
      await vi.waitFor(() => expect(url()).toBe('/login'));
      await harness.fixture.whenStable();

      await fill('bob', 'password');
      submit();
      (await request('login')).flush({
        jwtToken: fakeJwt({ user_id: 7 }),
        userInfo: { id: '7', email: 'bob@x.io', emailVerified: false },
      });
      await vi.waitFor(() => expect(url()).toBe('/verify-email#token=abc'));
    });

    it('explains a link without a token', async () => {
      signIn(false);
      await open('/verify-email');
      expect(page().textContent).toContain('This link is incomplete');
      expect(button('Confirm email')).toBeUndefined();
    });
  });

  describe('forgot password', () => {
    it('gives the same answer for every address', async () => {
      await open('/forgot-password');
      await fill(' bob@x.io ');
      submit();
      const sent = await request('password:forgot');
      expect(sent.request.body).toEqual({ email: 'bob@x.io' });
      sent.flush({});
      await vi.waitFor(() => expect(page().textContent).toContain('If bob@x.io has an account'));
    });

    it('shows when mail is not available', async () => {
      await open('/forgot-password');
      await fill('bob@x.io');
      submit();
      (await request('password:forgot')).flush(
        { message: 'email cannot be sent right now' },
        { status: 503, statusText: 'Unavailable' },
      );
      await vi.waitFor(() => expect(page().textContent).toContain('cannot be sent right now'));
    });
  });

  describe('reset password', () => {
    it('saves a new password and goes to sign in', async () => {
      await open('/reset-password#token=abc');
      await fill('new password', 'new password');
      submit();
      const sent = await request('password:reset');
      expect(sent.request.body).toEqual({ token: 'abc', password: 'new password' });
      sent.flush({});
      await vi.waitFor(() => expect(url()).toBe('/login'));
      expect(toasts()).toEqual(['Password saved. Sign in with it.']);
    });

    it('asks an invited person for a username', async () => {
      await open('/reset-password#new=1&token=abc');
      await fill('', 'new password', 'new password');
      submit();
      http.expectNone(() => true);

      await fill('alice', 'new password', 'new password');
      submit();
      const sent = await request('password:reset');
      expect(sent.request.body.username).toBe('alice');
      sent.flush({ message: 'username existed' }, refuse);
      await vi.waitFor(() => expect(page().textContent).toContain('username existed'));
    });

    it.each([
      { name: 'short', values: ['1234567', '1234567'], message: 'at least 8 characters' },
      { name: 'long', values: ['é'.repeat(37), 'é'.repeat(37)], message: 'too long' },
      { name: 'different', values: ['password1', 'password2'], message: 'do not match' },
    ])('refuses a $name password', async ({ values, message }) => {
      await open('/reset-password#token=abc');
      await fill(...values);
      submit();
      expect(page().textContent).toContain(message);
    });

    it('explains a link without a token', async () => {
      await open('/reset-password');
      expect(page().textContent).toContain('This link is incomplete');
      expect(page().querySelector('form')).toBeNull();
    });
  });

  describe('banner', () => {
    it.each([
      { emailVerified: true, shown: false },
      { emailVerified: undefined, shown: false },
      { emailVerified: false, shown: true },
    ])('is shown: $shown when verified is $emailVerified', async ({ emailVerified, shown }) => {
      signIn(emailVerified);
      await open('/');
      expect(!!page().querySelector('.verify-email-banner')).toBe(shown);
    });

    it('sends a link and reports a refusal', async () => {
      signIn(false);
      await open('/');
      button('Send link').click();
      (await request('email:send-verification')).flush({});
      await vi.waitFor(() => expect(toasts()).toHaveLength(1));
      await harness.fixture.whenStable();

      button('Send link').click();
      (await request('email:send-verification')).flush(
        { message: 'wait a while' },
        { status: 429, statusText: 'Too Many Requests' },
      );
      await vi.waitFor(() => expect(toasts()[1]).toBe('wait a while'));
    });
  });
});
