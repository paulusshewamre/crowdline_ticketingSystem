import { provideHttpClient } from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
} from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { firstValueFrom, forkJoin } from 'rxjs';

import { environment } from '../../../environments/environment';
import { User } from '../models/user.model';
import { AuthService, LogoutRevocationError } from './auth.service';

describe('AuthService', () => {
  let service: AuthService;
  let httpMock: HttpTestingController;
  const authUrl = `${environment.apiBaseUrl}/auth`;

  const mockUser: User = {
    id: '11111111-1111-1111-1111-111111111111',
    full_name: 'Birtukan Bekele',
    email: 'birtukan@crowdline.et',
    phone: '+251911234567',
    role: 'CUSTOMER',
    is_active: true,
    created_at: '2026-12-08T10:00:00Z',
    updated_at: '2026-12-08T10:00:00Z',
  };

  beforeEach(() => {
    localStorage.clear();
    sessionStorage.clear();

    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });

    service = TestBed.inject(AuthService);
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.verify();
  });

  it('registers a customer or organizer without mutating session state', async () => {
    const promise = firstValueFrom(
      service.register({
        full_name: mockUser.full_name,
        email: mockUser.email,
        password: 'StrongPassword123!',
        role: 'CUSTOMER',
      }),
    );

    const req = httpMock.expectOne(`${authUrl}/register`);
    expect(req.request.method).toBe('POST');
    expect(req.request.withCredentials).toBe(false);
    req.flush({ data: mockUser });

    await expect(promise).resolves.toEqual(mockUser);
    expect(service.isAuthenticated()).toBe(false);
    expect(service.accessToken()).toBeNull();
  });

  it('stores access_token and user in memory signals on login with credentials', async () => {
    const loginPromise = firstValueFrom(
      service.login({
        email: mockUser.email,
        password: 'StrongPassword123!',
      }),
    );

    const req = httpMock.expectOne(`${authUrl}/login`);
    expect(req.request.method).toBe('POST');
    expect(req.request.withCredentials).toBe(true);
    req.flush({
      data: {
        access_token: 'jwt-access-token-1',
        user: mockUser,
      },
    });

    const user = await loginPromise;
    expect(user).toEqual(mockUser);
    expect(service.accessToken()).toBe('jwt-access-token-1');
    expect(service.currentUser()).toEqual(mockUser);
    expect(service.isAuthenticated()).toBe(true);
    expect(service.isCustomer()).toBe(true);
    expect(service.hasRole(['CUSTOMER', 'ORGANIZER'])).toBe(true);
    expect(service.hasRole(['ADMIN'])).toBe(false);
    expect(localStorage.length).toBe(0);
    expect(sessionStorage.length).toBe(0);
  });

  it('attaches Authorization Bearer header on fetchMe()', async () => {
    const loginPromise = firstValueFrom(
      service.login({ email: mockUser.email, password: 'StrongPassword123!' }),
    );
    httpMock
      .expectOne(`${authUrl}/login`)
      .flush({ data: { access_token: 'jwt-for-me', user: mockUser } });
    await loginPromise;

    const updatedUser: User = { ...mockUser, full_name: 'Birtukan B.' };
    const mePromise = firstValueFrom(service.fetchMe());

    const meReq = httpMock.expectOne(`${authUrl}/me`);
    expect(meReq.request.method).toBe('GET');
    expect(meReq.request.headers.get('Authorization')).toBe(
      'Bearer jwt-for-me',
    );
    meReq.flush({ data: updatedUser });

    await expect(mePromise).resolves.toEqual(updatedUser);
    expect(service.currentUser()).toEqual(updatedUser);
  });

  it('deduplicates concurrent refreshToken() calls into a single HTTP request', async () => {
    const resultsPromise = firstValueFrom(
      forkJoin([
        service.refreshToken(),
        service.refreshToken(),
        service.refreshToken(),
      ]),
    );

    const req = httpMock.expectOne(`${authUrl}/refresh`);
    expect(req.request.method).toBe('POST');
    expect(req.request.withCredentials).toBe(true);
    req.flush({ data: { access_token: 'rotated-jwt-token' } });

    const tokens = await resultsPromise;
    expect(tokens).toEqual([
      'rotated-jwt-token',
      'rotated-jwt-token',
      'rotated-jwt-token',
    ]);
    expect(service.accessToken()).toBe('rotated-jwt-token');
  });

  it('clears in-memory session when refreshToken() fails with 401', async () => {
    const loginPromise = firstValueFrom(
      service.login({ email: mockUser.email, password: 'StrongPassword123!' }),
    );
    httpMock
      .expectOne(`${authUrl}/login`)
      .flush({ data: { access_token: 'initial-jwt', user: mockUser } });
    await loginPromise;

    const refreshPromise = firstValueFrom(service.refreshToken());
    httpMock.expectOne(`${authUrl}/refresh`).flush(
      {
        error: {
          code: 'REFRESH_TOKEN_REUSE_DETECTED',
          message: 'Refresh token reuse detected',
        },
      },
      { status: 401, statusText: 'Unauthorized' },
    );

    await expect(refreshPromise).rejects.toBeTruthy();
    expect(service.accessToken()).toBeNull();
    expect(service.currentUser()).toBeNull();
    expect(service.isAuthenticated()).toBe(false);
  });

  it('deduplicates concurrent initializeSession() calls into one refresh and one /me request', async () => {
    const p1 = service.initializeSession();
    const p2 = service.initializeSession();
    const p3 = service.initializeSession();

    const refreshReq = httpMock.expectOne(`${authUrl}/refresh`);
    expect(refreshReq.request.withCredentials).toBe(true);
    refreshReq.flush({ data: { access_token: 'bootstrapped-jwt' } });

    await Promise.resolve();

    const meReq = httpMock.expectOne(`${authUrl}/me`);
    expect(meReq.request.method).toBe('GET');
    expect(meReq.request.headers.get('Authorization')).toBe(
      'Bearer bootstrapped-jwt',
    );
    meReq.flush({ data: mockUser });

    await Promise.all([p1, p2, p3]);

    expect(service.initialized()).toBe(true);
    expect(service.accessToken()).toBe('bootstrapped-jwt');
    expect(service.currentUser()).toEqual(mockUser);
    expect(service.isAuthenticated()).toBe(true);
  });

  it('resolves initializeSession() cleanly for anonymous visitors without a refresh cookie', async () => {
    const initPromise = service.initializeSession();

    const refreshReq = httpMock.expectOne(`${authUrl}/refresh`);
    refreshReq.flush(
      { error: { code: 'INVALID_REFRESH_TOKEN', message: 'Missing cookie' } },
      { status: 401, statusText: 'Unauthorized' },
    );

    await initPromise;

    expect(service.initialized()).toBe(true);
    expect(service.isAuthenticated()).toBe(false);
    expect(service.accessToken()).toBeNull();
  });

  it('keeps session on profile-only updateMe() and clears session on password change', async () => {
    const loginPromise = firstValueFrom(
      service.login({ email: mockUser.email, password: 'OldPassword123!' }),
    );
    httpMock
      .expectOne(`${authUrl}/login`)
      .flush({ data: { access_token: 'jwt-active', user: mockUser } });
    await loginPromise;

    // 1. Profile-only update keeps session active
    const renamedUser: User = { ...mockUser, full_name: 'Birtukan Updated' };
    const profilePromise = firstValueFrom(
      service.updateMe({ full_name: 'Birtukan Updated' }),
    );
    const profileReq = httpMock.expectOne(`${authUrl}/me`);
    expect(profileReq.request.method).toBe('PATCH');
    profileReq.flush({ data: renamedUser });
    await profilePromise;

    expect(service.isAuthenticated()).toBe(true);
    expect(service.accessToken()).toBe('jwt-active');
    expect(service.currentUser()).toEqual(renamedUser);

    // 2. Password change invalidates session per backend token_version bump
    const updatePwdPromise = firstValueFrom(
      service.updateMe({
        current_password: 'OldPassword123!',
        new_password: 'NewStrongPassword123!',
      }),
    );
    const pwdReq = httpMock.expectOne(`${authUrl}/me`);
    expect(pwdReq.request.method).toBe('PATCH');
    pwdReq.flush({ data: renamedUser });
    await updatePwdPromise;

    expect(service.isAuthenticated()).toBe(false);
    expect(service.accessToken()).toBeNull();
    expect(service.currentUser()).toBeNull();
  });

  it('handles logout cleanly on 204/401 and surfaces LogoutRevocationError on server/network failure', async () => {
    // 1. Clean 204 logout
    const login1 = firstValueFrom(
      service.login({ email: mockUser.email, password: 'StrongPassword123!' }),
    );
    httpMock
      .expectOne(`${authUrl}/login`)
      .flush({ data: { access_token: 'jwt-1', user: mockUser } });
    await login1;

    const logout204 = firstValueFrom(service.logout());
    const req204 = httpMock.expectOne(`${authUrl}/logout`);
    expect(req204.request.withCredentials).toBe(true);
    req204.flush(null, { status: 204, statusText: 'No Content' });
    await expect(logout204).resolves.toBeUndefined();
    expect(service.isAuthenticated()).toBe(false);

    // 2. Already-expired 401 logout still resolves cleanly
    const login2 = firstValueFrom(
      service.login({ email: mockUser.email, password: 'StrongPassword123!' }),
    );
    httpMock
      .expectOne(`${authUrl}/login`)
      .flush({ data: { access_token: 'jwt-2', user: mockUser } });
    await login2;

    const logout401 = firstValueFrom(service.logout());
    httpMock
      .expectOne(`${authUrl}/logout`)
      .flush(null, { status: 401, statusText: 'Unauthorized' });
    await expect(logout401).resolves.toBeUndefined();
    expect(service.isAuthenticated()).toBe(false);

    // 3. Server 500 failure clears local state AND rejects with LogoutRevocationError
    const login3 = firstValueFrom(
      service.login({ email: mockUser.email, password: 'StrongPassword123!' }),
    );
    httpMock
      .expectOne(`${authUrl}/login`)
      .flush({ data: { access_token: 'jwt-3', user: mockUser } });
    await login3;

    const logout500 = firstValueFrom(service.logout());
    httpMock.expectOne(`${authUrl}/logout`).flush(
      { error: { code: 'INTERNAL_ERROR', message: 'Database unavailable' } },
      { status: 500, statusText: 'Internal Server Error' },
    );
    await expect(logout500).rejects.toBeInstanceOf(LogoutRevocationError);
    expect(service.isAuthenticated()).toBe(false);
    expect(service.accessToken()).toBeNull();
  });
});
