import { HttpClient } from '@angular/common/http';
import { DOCUMENT, Injectable, computed, inject, signal } from '@angular/core';
import { Router } from '@angular/router';
import { firstValueFrom } from 'rxjs';

import { environment } from '../../../environments/environment';
import { httpErrorMessage } from '../http/http-error';
import { TenantStorageService } from '../storage/tenant-storage.service';
import { TokenStorageService, type StoredUser } from '../storage/token-storage.service';

// Set in this tab when it starts a Google sign-in. A callback without it was not
// started here, so its exchange code may belong to someone else.
const GOOGLE_LOGIN_PENDING_KEY = 'google_login_pending';

export type AuthResponseData = {
  jwtToken?: string;
  refreshToken?: string;
  userInfo?: StoredUser;
  message?: string;
  [key: string]: unknown;
};

export type AuthResult =
  | { success: true; data: AuthResponseData; message: string }
  | { success: false; data: null; message: string };

export type ActionResult = { success: boolean; message: string };

@Injectable({ providedIn: 'root' })
export class AuthService {
  private readonly http = inject(HttpClient);
  private readonly tokenStorage = inject(TokenStorageService);
  private readonly tenantStorage = inject(TenantStorageService);
  private readonly router = inject(Router);
  private readonly document = inject(DOCUMENT);

  private readonly _currentUser = signal<StoredUser | null>(this.tokenStorage.getUser());
  readonly currentUser = this._currentUser.asReadonly();
  readonly isAuthenticated = computed(() => this._currentUser() !== null);
  // Only an explicit false: sessions stored before this field existed lack it.
  readonly needsEmailVerification = computed(() => this._currentUser()?.emailVerified === false);
  // Google accounts have a generated username, so the full name comes first.
  readonly displayName = computed(() => {
    const user = this._currentUser();
    return user?.fullName || user?.username || user?.email || '';
  });

  async login(payload: { username: string; password: string }): Promise<AuthResult> {
    try {
      const data = await firstValueFrom(
        this.http.post<AuthResponseData>(`${environment.apiBaseUrl}/auth/v1/login`, payload),
      );
      this.persistAuth(data);
      return { success: true, data, message: '' };
    } catch (error) {
      return this.toFailure(error, 'Login failed');
    }
  }

  async register(payload: {
    username: string;
    email: string;
    password: string;
  }): Promise<AuthResult> {
    try {
      const data = await firstValueFrom(
        this.http.post<AuthResponseData>(`${environment.apiBaseUrl}/auth/v1/register`, payload),
      );
      this.persistAuth(data);
      return { success: true, data, message: '' };
    } catch (error) {
      return this.toFailure(error, 'Register failed');
    }
  }

  startGoogleLogin(): void {
    sessionStorage.setItem(GOOGLE_LOGIN_PENDING_KEY, '1');
    this.document.location.assign(`${environment.apiBaseUrl}/auth/v1/google/login`);
  }

  /** True once per sign-in started in this tab. */
  takePendingGoogleLogin(): boolean {
    const pending = sessionStorage.getItem(GOOGLE_LOGIN_PENDING_KEY) !== null;
    sessionStorage.removeItem(GOOGLE_LOGIN_PENDING_KEY);
    return pending;
  }

  async exchangeGoogleLogin(exchangeCode: string): Promise<AuthResult> {
    try {
      const data = await firstValueFrom(
        this.http.post<AuthResponseData>(`${environment.apiBaseUrl}/auth/v1/google/exchange`, {
          exchangeCode,
        }),
      );
      this.persistAuth(data);
      return { success: true, data, message: '' };
    } catch (error) {
      return this.toFailure(error, 'Google sign-in failed');
    }
  }

  sendVerificationEmail(): Promise<ActionResult> {
    return this.act('email:send-verification', {});
  }

  async verifyEmail(token: string): Promise<ActionResult> {
    const result = await this.act('email:verify', { token });
    const user = this._currentUser();
    if (result.success && user) {
      const verified = { ...user, emailVerified: true };
      this.tokenStorage.setUser(verified);
      this._currentUser.set(verified);
    }
    return result;
  }

  /** Succeeds whether or not the email has an account. */
  forgotPassword(email: string): Promise<ActionResult> {
    return this.act('password:forgot', { email });
  }

  resetPassword(payload: {
    token: string;
    password: string;
    username?: string;
  }): Promise<ActionResult> {
    return this.act('password:reset', payload);
  }

  async ensureActiveTenant(tenantId: string): Promise<AuthResult> {
    const normalized = tenantId.trim();
    if (!normalized) {
      return { success: false, data: null, message: 'Tenant id is required' };
    }

    if (this.tokenStorage.getActiveTenantId() === normalized) {
      this.tenantStorage.setTenantId(normalized);
      return {
        success: true,
        data: {
          jwtToken: this.tokenStorage.getToken(),
          userInfo: this.tokenStorage.getUser() ?? undefined,
        },
        message: '',
      };
    }

    return this.switchActiveTenant(normalized);
  }

  async switchActiveTenant(tenantId: string): Promise<AuthResult> {
    const normalized = tenantId.trim();
    if (!normalized) {
      return { success: false, data: null, message: 'Tenant id is required' };
    }

    const userId = this.tokenStorage.getUserId();
    if (!userId) {
      return { success: false, data: null, message: 'No authenticated user found' };
    }
    const accessToken = this.tokenStorage.getToken();
    if (!accessToken) {
      return { success: false, data: null, message: 'No active session token found' };
    }

    try {
      const data = await firstValueFrom(
        this.http.post<AuthResponseData>(`${environment.apiBaseUrl}/auth/v1/iam/tenants:switch`, {
          userId,
          tenantId: normalized,
          accessToken,
        }),
      );
      this.persistAuth(data);
      this.tenantStorage.setTenantId(normalized);
      return { success: true, data, message: '' };
    } catch (error) {
      return this.toFailure(error, 'Switch tenant failed');
    }
  }

  async logout(): Promise<void> {
    const token = this.tokenStorage.getToken();
    try {
      if (token) {
        await firstValueFrom(this.http.post(`${environment.apiBaseUrl}/auth/v1/logout`, { token }));
      }
    } catch {
      // Revoke on server is best-effort; local credentials are cleared regardless.
    } finally {
      this.tokenStorage.clearAll();
      this.tenantStorage.clearTenantId();
      this._currentUser.set(null);
      void this.router.navigateByUrl('/login');
    }
  }

  private async act(path: string, body: object): Promise<ActionResult> {
    try {
      await firstValueFrom(this.http.post(`${environment.apiBaseUrl}/auth/v1/${path}`, body));
      return { success: true, message: '' };
    } catch (error) {
      return { success: false, message: httpErrorMessage(error, 'The request failed') };
    }
  }

  private persistAuth(data: AuthResponseData): void {
    if (data.jwtToken) this.tokenStorage.setToken(data.jwtToken);
    if (data.refreshToken) this.tokenStorage.setRefreshToken(data.refreshToken);
    if (data.userInfo) {
      const existingId = this.tokenStorage.getUserId();
      const user: StoredUser = {
        ...data.userInfo,
        id: data.userInfo.id ?? (existingId != null ? String(existingId) : undefined),
      };
      this.tokenStorage.setUser(user);
      this._currentUser.set(user);
    }
    const activeTenantId = this.tokenStorage.getActiveTenantId();
    if (activeTenantId) this.tenantStorage.setTenantId(activeTenantId);
  }

  private toFailure(error: unknown, fallback: string): AuthResult {
    return { success: false, data: null, message: httpErrorMessage(error, fallback) };
  }
}
