import {
  HttpClient,
  HttpContext,
  HttpHeaders,
  provideHttpClient,
  withInterceptors,
} from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
} from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { firstValueFrom, forkJoin } from 'rxjs';
import { vi } from 'vitest';

import { environment } from '../../../environments/environment';
import { User } from '../models/user.model';
import { AuthService } from '../services/auth.service';
import { authInterceptor } from './auth.interceptor';
import {
  PUBLIC_API_ENDPOINT,
  REQUIRE_AUTH_HEADER,
  SKIP_AUTH_REFRESH,
} from './http-context.tokens';

describe('authInterceptor', () => {
  let http: HttpClient;
  let httpMock: HttpTestingController;
  let authService: AuthService;
  let router: Router;

  const apiBase = environment.apiBaseUrl;
  const mockUser: User = {
    id: '22222222-2222-2222-2222-222222222222',
    full_name: 'Hanna Tadesse',
    email: 'hanna@crowdline.et',
    phone: null,
    role: 'ADMIN',
    is_active: true,
    created_at: '2026-12-08T10:00:00Z',
    updated_at: '2026-12-08T10:00:00Z',
  };

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        provideHttpClient(withInterceptors([authInterceptor])),
        provideHttpClientTesting(),
      ],
    });

    http = TestBed.inject(HttpClient);
    httpMock = TestBed.inject(HttpTestingController);
    authService = TestBed.inject(AuthService);
    router = TestBed.inject(Router);
  });

  afterEach(() => {
    httpMock.verify();
  });

  async function seedLogin(token = 'initial-access-jwt'): Promise<void> {
    const p = firstValueFrom(
      authService.login({ email: mockUser.email, password: 'Password123!' }),
    );
    httpMock
      .expectOne(`${apiBase}/auth/login`)
      .flush({ data: { access_token: token, user: mockUser } });
    await p;
  }

  it('attaches Bearer token to protected /api/v1 requests and skips external URLs', async () => {
    await seedLogin('jwt-xyz');

    const apiPromise = firstValueFrom(http.get(`${apiBase}/admin/users`));
    const apiReq = httpMock.expectOne(`${apiBase}/admin/users`);
    expect(apiReq.request.headers.get('Authorization')).toBe('Bearer jwt-xyz');
    apiReq.flush({ data: [] });
    await apiPromise;

    const extPromise = firstValueFrom(
      http.get('https://external.example.com/data'),
    );
    const extReq = httpMock.expectOne('https://external.example.com/data');
    expect(extReq.request.headers.has('Authorization')).toBe(false);
    extReq.flush({ ok: true });
    await extPromise;
  });

  it('does not attach Bearer or trigger refresh/redirect on public API endpoints', async () => {
    await seedLogin('jwt-logged-in');
    const navSpy = vi.spyOn(router, 'navigate').mockResolvedValue(true);

    // 1. Default public GET catalog endpoint (/api/v1/events)
    const eventsPromise = firstValueFrom(http.get(`${apiBase}/events?page=1`));
    const eventsReq = httpMock.expectOne(`${apiBase}/events?page=1`);
    expect(eventsReq.request.headers.has('Authorization')).toBe(false);
    eventsReq.flush(
      { error: { code: 'UNAUTHORIZED', message: 'Public endpoint 401' } },
      { status: 401, statusText: 'Unauthorized' },
    );
    await expect(eventsPromise).rejects.toBeTruthy();
    httpMock.expectNone(`${apiBase}/auth/refresh`);
    expect(authService.isAuthenticated()).toBe(true);
    expect(navSpy).not.toHaveBeenCalled();

    // 2. Explicit PUBLIC_API_ENDPOINT context token on any route
    const customPublicPromise = firstValueFrom(
      http.post(
        `${apiBase}/public/newsletter`,
        { email: 'guest@crowdline.et' },
        { context: new HttpContext().set(PUBLIC_API_ENDPOINT, true) },
      ),
    );
    const customPublicReq = httpMock.expectOne(`${apiBase}/public/newsletter`);
    expect(customPublicReq.request.headers.has('Authorization')).toBe(false);
    customPublicReq.flush(null, { status: 401, statusText: 'Unauthorized' });
    await expect(customPublicPromise).rejects.toBeTruthy();
    httpMock.expectNone(`${apiBase}/auth/refresh`);
    expect(authService.isAuthenticated()).toBe(true);
  });

  it('preserves explicit Authorization on first attempt and replaces with refreshed token on 401 retry', async () => {
    await seedLogin('stored-jwt');

    const p = firstValueFrom(
      http.get(`${apiBase}/auth/me`, {
        headers: new HttpHeaders({ Authorization: 'Bearer explicit-jwt' }),
      }),
    );

    const firstReq = httpMock.expectOne(`${apiBase}/auth/me`);
    expect(firstReq.request.headers.get('Authorization')).toBe(
      'Bearer explicit-jwt',
    );
    firstReq.flush(null, { status: 401, statusText: 'Unauthorized' });

    const refreshReq = httpMock.expectOne(`${apiBase}/auth/refresh`);
    refreshReq.flush({ data: { access_token: 'refreshed-session-jwt' } });

    await Promise.resolve();

    const retryReq = httpMock.expectOne(`${apiBase}/auth/me`);
    expect(retryReq.request.headers.get('Authorization')).toBe(
      'Bearer refreshed-session-jwt',
    );
    retryReq.flush({ data: mockUser });

    await expect(p).resolves.toEqual({ data: mockUser });
  });

  it('skips 401 refresh recovery when SKIP_AUTH_REFRESH is set', async () => {
    await seedLogin('stored-jwt');

    const p = firstValueFrom(
      http.get(`${apiBase}/auth/me`, {
        headers: new HttpHeaders({ Authorization: 'Bearer isolated-token' }),
        context: new HttpContext().set(SKIP_AUTH_REFRESH, true),
      }),
    );

    const req = httpMock.expectOne(`${apiBase}/auth/me`);
    expect(req.request.headers.get('Authorization')).toBe(
      'Bearer isolated-token',
    );
    req.flush(null, { status: 401, statusText: 'Unauthorized' });

    await expect(p).rejects.toBeTruthy();
    httpMock.expectNone(`${apiBase}/auth/refresh`);
    expect(authService.isAuthenticated()).toBe(true);
  });

  it('preserves refreshed session and does NOT redirect if the retried request fails with 500', async () => {
    await seedLogin('expired-jwt');
    const navSpy = vi.spyOn(router, 'navigate').mockResolvedValue(true);

    const reqPromise = firstValueFrom(http.get(`${apiBase}/admin/users`));

    const firstReq = httpMock.expectOne(`${apiBase}/admin/users`);
    firstReq.flush(
      { error: { code: 'INVALID_OR_EXPIRED_TOKEN', message: 'Expired' } },
      { status: 401, statusText: 'Unauthorized' },
    );

    const refreshReq = httpMock.expectOne(`${apiBase}/auth/refresh`);
    refreshReq.flush({ data: { access_token: 'fresh-valid-jwt' } });

    await Promise.resolve();

    const retryReq = httpMock.expectOne(`${apiBase}/admin/users`);
    expect(retryReq.request.headers.get('Authorization')).toBe(
      'Bearer fresh-valid-jwt',
    );
    retryReq.flush(
      { error: { code: 'INTERNAL_ERROR', message: 'Upstream DB timeout' } },
      { status: 500, statusText: 'Internal Server Error' },
    );

    await expect(reqPromise).rejects.toBeTruthy();
    expect(authService.isAuthenticated()).toBe(true);
    expect(authService.accessToken()).toBe('fresh-valid-jwt');
    expect(navSpy).not.toHaveBeenCalled();
  });

  it('refreshes once on concurrent 401s and replays all failed requests with the new token', async () => {
    await seedLogin('expired-jwt');

    const parallelPromise = firstValueFrom(
      forkJoin([
        http.get(`${apiBase}/admin/users`),
        http.get(`${apiBase}/auth/me`),
      ]),
    );

    const firstUsersReq = httpMock.expectOne(`${apiBase}/admin/users`);
    const firstMeReq = httpMock.expectOne(`${apiBase}/auth/me`);

    firstUsersReq.flush(
      { error: { code: 'INVALID_OR_EXPIRED_TOKEN', message: 'Expired' } },
      { status: 401, statusText: 'Unauthorized' },
    );
    firstMeReq.flush(
      { error: { code: 'INVALID_OR_EXPIRED_TOKEN', message: 'Expired' } },
      { status: 401, statusText: 'Unauthorized' },
    );

    const refreshReq = httpMock.expectOne(`${apiBase}/auth/refresh`);
    expect(refreshReq.request.withCredentials).toBe(true);
    refreshReq.flush({ data: { access_token: 'fresh-rotated-jwt' } });

    await Promise.resolve();

    const retryUsersReq = httpMock.expectOne(`${apiBase}/admin/users`);
    const retryMeReq = httpMock.expectOne(`${apiBase}/auth/me`);
    expect(retryUsersReq.request.headers.get('Authorization')).toBe(
      'Bearer fresh-rotated-jwt',
    );
    expect(retryMeReq.request.headers.get('Authorization')).toBe(
      'Bearer fresh-rotated-jwt',
    );

    retryUsersReq.flush({ data: [mockUser] });
    retryMeReq.flush({ data: mockUser });

    const [usersRes, meRes] = await parallelPromise;
    expect(usersRes).toEqual({ data: [mockUser] });
    expect(meRes).toEqual({ data: mockUser });
  });

  it('clears session and navigates to /auth/login when refresh fails after a 401', async () => {
    await seedLogin('stale-jwt');
    const navSpy = vi.spyOn(router, 'navigate').mockResolvedValue(true);
    vi.spyOn(router, 'url', 'get').mockReturnValue('/admin/users');

    const reqPromise = firstValueFrom(http.get(`${apiBase}/admin/users`));

    httpMock
      .expectOne(`${apiBase}/admin/users`)
      .flush(null, { status: 401, statusText: 'Unauthorized' });

    httpMock.expectOne(`${apiBase}/auth/refresh`).flush(
      {
        error: {
          code: 'REFRESH_TOKEN_REUSE_DETECTED',
          message: 'Session revoked',
        },
      },
      { status: 401, statusText: 'Unauthorized' },
    );

    await expect(reqPromise).rejects.toBeTruthy();
    expect(authService.isAuthenticated()).toBe(false);
    expect(navSpy).toHaveBeenCalledWith(['/auth/login'], {
      queryParams: { returnUrl: '/admin/users' },
    });
  });

  it('clears session and redirects without looping if the retried request also returns 401', async () => {
    await seedLogin('jwt-1');
    const navSpy = vi.spyOn(router, 'navigate').mockResolvedValue(true);

    const reqPromise = firstValueFrom(http.get(`${apiBase}/auth/me`));

    httpMock
      .expectOne(`${apiBase}/auth/me`)
      .flush(null, { status: 401, statusText: 'Unauthorized' });

    httpMock
      .expectOne(`${apiBase}/auth/refresh`)
      .flush({ data: { access_token: 'jwt-2' } });

    await Promise.resolve();

    httpMock
      .expectOne(`${apiBase}/auth/me`)
      .flush(null, { status: 401, statusText: 'Unauthorized' });

    await expect(reqPromise).rejects.toBeTruthy();
    httpMock.expectNone(`${apiBase}/auth/refresh`);
    expect(authService.isAuthenticated()).toBe(false);
    expect(navSpy).toHaveBeenCalledWith(['/auth/login'], { queryParams: undefined });
  });

  it('attaches Bearer token on private event document downloads and REQUIRE_AUTH_HEADER image previews', async () => {
    await seedLogin('jwt-private-doc');

    const docPromise = firstValueFrom(
      http.get(`${apiBase}/events/evt-1/documents/doc-1`, {
        responseType: 'blob',
      }),
    );
    const docReq = httpMock.expectOne(`${apiBase}/events/evt-1/documents/doc-1`);
    expect(docReq.request.headers.get('Authorization')).toBe(
      'Bearer jwt-private-doc',
    );
    docReq.flush(new Blob(['pdf'], { type: 'application/pdf' }));
    await docPromise;

    const imgPromise = firstValueFrom(
      http.get(`${apiBase}/events/evt-1/images/img-1`, {
        responseType: 'blob',
        context: new HttpContext().set(REQUIRE_AUTH_HEADER, true),
      }),
    );
    const imgReq = httpMock.expectOne(`${apiBase}/events/evt-1/images/img-1`);
    expect(imgReq.request.headers.get('Authorization')).toBe(
      'Bearer jwt-private-doc',
    );
    imgReq.flush(new Blob(['png'], { type: 'image/png' }));
    await imgPromise;
  });
});
