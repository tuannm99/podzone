import { HttpClient, provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { vi, type Mock } from 'vitest';

import { TokenStorageService } from '../storage/token-storage.service';
import { authInterceptor } from './auth.interceptor';

const UNAUTHORIZED = { status: 401, statusText: 'Unauthorized' };

describe('authInterceptor', () => {
  let http: HttpClient;
  let backend: HttpTestingController;
  let tokens: TokenStorageService;
  let navigate: Mock;
  let refresh: Mock;

  beforeEach(() => {
    localStorage.clear();
    refresh = vi.fn();
    vi.stubGlobal('fetch', refresh);
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        provideHttpClient(withInterceptors([authInterceptor])),
        provideHttpClientTesting(),
      ],
    });
    http = TestBed.inject(HttpClient);
    backend = TestBed.inject(HttpTestingController);
    tokens = TestBed.inject(TokenStorageService);
    navigate = vi.fn().mockResolvedValue(true);
    TestBed.inject(Router).navigateByUrl = navigate;
  });

  afterEach(() => {
    backend.verify();
    vi.unstubAllGlobals();
    localStorage.clear();
  });

  it('attaches the stored bearer token', async () => {
    tokens.setToken('token-1');
    const response = firstValueFrom(http.get('/api/data'));

    const request = backend.expectOne('/api/data');
    expect(request.request.headers.get('Authorization')).toBe('Bearer token-1');
    request.flush({});
    await response;
  });

  it('refreshes once on 401 and retries with the new token', async () => {
    tokens.setToken('expired');
    tokens.setRefreshToken('refresh-1');
    refresh.mockResolvedValue({ ok: true, json: async () => ({ jwtToken: 'renewed' }) });
    const response = firstValueFrom(http.get('/api/data'));

    backend.expectOne('/api/data').flush({}, UNAUTHORIZED);
    const retried = await vi.waitFor(() => backend.expectOne('/api/data'));
    expect(retried.request.headers.get('Authorization')).toBe('Bearer renewed');
    retried.flush({ ok: true });

    expect(await response).toEqual({ ok: true });
    expect(tokens.getToken()).toBe('renewed');
  });

  it('shares one refresh between concurrent 401 responses', async () => {
    tokens.setToken('expired');
    tokens.setRefreshToken('refresh-1');
    refresh.mockResolvedValue({ ok: true, json: async () => ({ jwtToken: 'renewed' }) });
    const responses = Promise.all([
      firstValueFrom(http.get('/api/a')),
      firstValueFrom(http.get('/api/b')),
    ]);

    backend.expectOne('/api/a').flush({}, UNAUTHORIZED);
    backend.expectOne('/api/b').flush({}, UNAUTHORIZED);
    (await vi.waitFor(() => backend.expectOne('/api/a'))).flush({});
    (await vi.waitFor(() => backend.expectOne('/api/b'))).flush({});
    await responses;

    expect(refresh).toHaveBeenCalledTimes(1);
  });

  it('does not loop when the retried request is also rejected', async () => {
    tokens.setToken('expired');
    tokens.setRefreshToken('refresh-1');
    refresh.mockResolvedValue({ ok: true, json: async () => ({ jwtToken: 'renewed' }) });
    const response = firstValueFrom(http.get('/api/data'));
    const rejected = expect(response).rejects.toMatchObject({ status: 401 });

    backend.expectOne('/api/data').flush({}, UNAUTHORIZED);
    (await vi.waitFor(() => backend.expectOne('/api/data'))).flush({}, UNAUTHORIZED);

    await rejected;
    expect(refresh).toHaveBeenCalledTimes(1);
  });

  it('clears the session and goes to login when the refresh is rejected', async () => {
    tokens.setToken('expired');
    tokens.setRefreshToken('refresh-1');
    refresh.mockResolvedValue({ ok: false });
    const response = firstValueFrom(http.get('/api/data'));
    const rejected = expect(response).rejects.toMatchObject({ status: 401 });

    backend.expectOne('/api/data').flush({}, UNAUTHORIZED);

    await rejected;
    expect(tokens.getToken()).toBe('');
    expect(navigate).toHaveBeenCalledWith('/login');
  });

  it('does not refresh for a failed login', async () => {
    tokens.setRefreshToken('refresh-1');
    const response = firstValueFrom(http.post('/auth/v1/login', {}));
    const rejected = expect(response).rejects.toMatchObject({ status: 401 });

    backend.expectOne('/auth/v1/login').flush({}, UNAUTHORIZED);

    await rejected;
    expect(refresh).not.toHaveBeenCalled();
  });
});
