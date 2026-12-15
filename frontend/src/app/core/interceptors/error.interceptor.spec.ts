import {
  HttpClient,
  HttpContext,
  provideHttpClient,
  withInterceptors,
} from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
} from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { vi } from 'vitest';

import { environment } from '../../../environments/environment';
import { parseRetryAfterSeconds } from '../models/api-error.model';
import { User } from '../models/user.model';
import { AuthService } from '../services/auth.service';
import { NotificationService } from '../services/notification.service';
import { errorInterceptor } from './error.interceptor';
import { SKIP_GLOBAL_ERROR_TOAST } from './http-context.tokens';

describe('errorInterceptor & parseRetryAfterSeconds', () => {
  let http: HttpClient;
  let httpMock: HttpTestingController;
  let notifications: NotificationService;
  let authService: AuthService;
  let router: Router;

  const apiBase = environment.apiBaseUrl;
  const mockUser: User = {
    id: '33333333-3333-3333-3333-333333333333',
    full_name: 'Dawit Mekonnen',
    email: 'dawit@crowdline.et',
    phone: null,
    role: 'CUSTOMER',
    is_active: true,
    created_at: '2026-12-08T10:00:00Z',
    updated_at: '2026-12-08T10:00:00Z',
  };

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        provideHttpClient(withInterceptors([errorInterceptor])),
        provideHttpClientTesting(),
      ],
    });

    http = TestBed.inject(HttpClient);
    httpMock = TestBed.inject(HttpTestingController);
    notifications = TestBed.inject(NotificationService);
    authService = TestBed.inject(AuthService);
    router = TestBed.inject(Router);
  });

  afterEach(() => {
    vi.restoreAllMocks();
    httpMock.verify();
  });

  it('parses Retry-After in both delay-seconds and HTTP-date formats', () => {
    const fixedNow = Date.parse('2026-12-09T08:35:00.000Z');

    expect(parseRetryAfterSeconds('45', fixedNow)).toBe(45);
    expect(parseRetryAfterSeconds('0', fixedNow)).toBe(0);
    expect(
      parseRetryAfterSeconds('Wed, 09 Dec 2026 08:36:30 GMT', fixedNow),
    ).toBe(90);
    expect(
      parseRetryAfterSeconds('Wed, 09 Dec 2026 08:34:00 GMT', fixedNow),
    ).toBe(0);
    expect(parseRetryAfterSeconds('not-a-valid-header', fixedNow)).toBeNull();
    expect(parseRetryAfterSeconds(null, fixedNow)).toBeNull();
  });

  it('publishes global error notifications for 500 and 429 (seconds and HTTP-date)', async () => {
    const p500 = firstValueFrom(http.get(`${apiBase}/admin/users`));
    httpMock.expectOne(`${apiBase}/admin/users`).flush(
      {
        error: {
          code: 'INTERNAL_ERROR',
          message: 'Database query failed',
        },
        request_id: 'req-999',
      },
      { status: 500, statusText: 'Internal Server Error' },
    );
    await expect(p500).rejects.toBeTruthy();

    expect(notifications.notifications().length).toBe(1);
    expect(notifications.notifications()[0]).toMatchObject({
      severity: 'error',
      title: 'Server Error',
      message: 'Database query failed',
      requestId: 'req-999',
    });

    notifications.clear();

    // 429 with integer seconds
    const p429Seconds = firstValueFrom(http.post(`${apiBase}/auth/login`, {}));
    httpMock.expectOne(`${apiBase}/auth/login`).flush(
      {
        error: {
          code: 'RATE_LIMIT_EXCEEDED',
          message: 'Too many requests.',
        },
      },
      {
        status: 429,
        statusText: 'Too Many Requests',
        headers: { 'Retry-After': '45' },
      },
    );
    await expect(p429Seconds).rejects.toBeTruthy();
    expect(notifications.notifications()[0].message).toBe(
      'Too many requests. Please retry in 45 seconds.',
    );

    notifications.clear();

    // 429 with HTTP-date Retry-After header
    vi.spyOn(Date, 'now').mockReturnValue(
      Date.parse('2026-12-09T08:35:00.000Z'),
    );
    const p429Date = firstValueFrom(http.post(`${apiBase}/auth/login`, {}));
    httpMock.expectOne(`${apiBase}/auth/login`).flush(
      {
        error: {
          code: 'RATE_LIMIT_EXCEEDED',
          message: 'Too many requests.',
        },
      },
      {
        status: 429,
        statusText: 'Too Many Requests',
        headers: { 'Retry-After': 'Wed, 09 Dec 2026 08:36:00 GMT' },
      },
    );
    await expect(p429Date).rejects.toBeTruthy();
    expect(notifications.notifications()[0].message).toBe(
      'Too many requests. Please retry in 60 seconds.',
    );
  });

  it('clears session and redirects on 403 ACCOUNT_DEACTIVATED', async () => {
    const loginPromise = firstValueFrom(
      authService.login({ email: mockUser.email, password: 'Password123!' }),
    );
    httpMock
      .expectOne(`${apiBase}/auth/login`)
      .flush({ data: { access_token: 'jwt-1', user: mockUser } });
    await loginPromise;

    const navSpy = vi.spyOn(router, 'navigate').mockResolvedValue(true);

    const p = firstValueFrom(http.get(`${apiBase}/auth/me`));
    httpMock.expectOne(`${apiBase}/auth/me`).flush(
      {
        error: {
          code: 'ACCOUNT_DEACTIVATED',
          message: 'Your account has been deactivated',
        },
      },
      { status: 403, statusText: 'Forbidden' },
    );
    await expect(p).rejects.toBeTruthy();

    expect(authService.isAuthenticated()).toBe(false);
    expect(navSpy).toHaveBeenCalledWith(['/auth/login']);
  });

  it('suppresses global toast when SKIP_GLOBAL_ERROR_TOAST is set', async () => {
    const p = firstValueFrom(
      http.get(`${apiBase}/admin/users`, {
        context: new HttpContext().set(SKIP_GLOBAL_ERROR_TOAST, true),
      }),
    );
    httpMock.expectOne(`${apiBase}/admin/users`).flush(
      { error: { code: 'INTERNAL_ERROR', message: 'Suppressed error' } },
      { status: 500, statusText: 'Internal Server Error' },
    );
    await expect(p).rejects.toBeTruthy();

    expect(notifications.notifications().length).toBe(0);
  });
});
