import { provideHttpClient } from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
} from '@angular/common/http/testing';
import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router, UrlTree } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { vi } from 'vitest';

import { environment } from '../../../environments/environment';
import { routes as appRoutes } from '../../app.routes';
import { isApiRequest } from '../interceptors/auth.interceptor';
import { User, UserRole } from '../models/user.model';
import { AuthService } from '../services/auth.service';
import {
  OrganizerApprovalStatus,
  OrganizerContextService,
} from '../services/organizer-context.service';
import { approvedOrganizerGuard } from './approved-organizer.guard';
import { authGuard } from './auth.guard';
import { guestGuard } from './guest.guard';
import { roleGuard } from './role.guard';

@Component({ standalone: true, template: '<p>Dummy</p>' })
class DummyComponent {}

describe('Route Guards & URL Boundary Checks', () => {
  let router: Router;
  let authService: AuthService;
  let organizerContext: OrganizerContextService;
  let httpMock: HttpTestingController;
  const apiBase = environment.apiBaseUrl;
  const authUrl = `${apiBase}/auth`;

  function buildUser(role: UserRole): User {
    return {
      id: `44444444-4444-4444-4444-${role.padEnd(12, '0').slice(0, 12)}`,
      full_name: `Test ${role}`,
      email: `${role.toLowerCase()}@crowdline.et`,
      phone: null,
      role,
      is_active: true,
      created_at: '2026-12-09T08:00:00Z',
      updated_at: '2026-12-09T08:00:00Z',
    };
  }

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideRouter([
          { path: 'auth/login', canActivate: [guestGuard], component: DummyComponent },
          { path: 'events', component: DummyComponent },
          { path: 'customer/orders', canActivate: [authGuard, roleGuard('CUSTOMER')], component: DummyComponent },
          { path: 'organizer/dashboard', canActivate: [authGuard, roleGuard('ORGANIZER')], component: DummyComponent },
          { path: 'organizer/profile', canActivate: [authGuard, roleGuard('ORGANIZER')], component: DummyComponent },
          {
            path: 'organizer/events/new',
            canActivate: [authGuard, roleGuard('ORGANIZER'), approvedOrganizerGuard],
            component: DummyComponent,
          },
          { path: 'admin/dashboard', canActivate: [authGuard, roleGuard('ADMIN')], component: DummyComponent },
          { path: 'admin/users', canActivate: [authGuard, roleGuard('ADMIN')], component: DummyComponent },
        ]),
      ],
    });

    router = TestBed.inject(Router);
    authService = TestBed.inject(AuthService);
    organizerContext = TestBed.inject(OrganizerContextService);
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.verify();
  });

  async function seedAuthenticatedUser(role: UserRole): Promise<User> {
    const user = buildUser(role);
    const p = firstValueFrom(
      authService.login({ email: user.email, password: 'Password123!' }),
    );
    httpMock.expectOne(`${authUrl}/login`).flush({
      data: { access_token: `jwt-${role}`, user },
    });
    await p;
    return user;
  }

  it('enforces strict path-segment and origin boundaries in isApiRequest()', () => {
    expect(isApiRequest('/api/v1/auth/me', '/api/v1')).toBe(true);
    expect(isApiRequest('/api/v1?foo=bar', '/api/v1')).toBe(true);
    expect(isApiRequest('/api/v10/users', '/api/v1')).toBe(false);
    expect(isApiRequest('/api/v1-legacy/users', '/api/v1')).toBe(false);
    expect(isApiRequest('//evil.example.com/api/v1/auth/me', '/api/v1')).toBe(false);
    expect(isApiRequest('https://evil.example.com/api/v1/auth/me', '/api/v1')).toBe(false);

    expect(
      isApiRequest(
        'https://api.crowdline.et/api/v1/events',
        'https://api.crowdline.et/api/v1',
      ),
    ).toBe(true);
    expect(
      isApiRequest(
        'https://api.crowdline.et/api/v10/events',
        'https://api.crowdline.et/api/v1',
      ),
    ).toBe(false);
    expect(
      isApiRequest(
        'https://api.crowdline.et.attacker.com/api/v1/events',
        'https://api.crowdline.et/api/v1',
      ),
    ).toBe(false);
  });

  it('redirects unauthenticated visitors to /auth/login with returnUrl using a single refresh attempt', async () => {
    const navPromise = router.navigateByUrl('/admin/users');

    let refreshReqs = httpMock.match(`${authUrl}/refresh`);
    await vi.waitFor(() => {
      refreshReqs = httpMock.match(`${authUrl}/refresh`);
      expect(refreshReqs.length).toBe(1);
    });
    refreshReqs[0].flush(null, { status: 401, statusText: 'Unauthorized' });

    await navPromise;
    expect(router.url).toBe('/auth/login?returnUrl=%2Fadmin%2Fusers');
  });

  it('fails closed when roleGuard() is invoked with empty allowed roles', async () => {
    await seedAuthenticatedUser('CUSTOMER');

    const result = await TestBed.runInInjectionContext(() =>
      roleGuard()({ data: {} } as never, { url: '/secret' } as never),
    );
    expect(result instanceof UrlTree).toBe(true);
    expect(router.serializeUrl(result as UrlTree)).toBe('/events');
  });

  it('blocks PENDING/REJECTED organizers from /organizer/events/new and redirects to /organizer/profile', async () => {
    const orgUser = await seedAuthenticatedUser('ORGANIZER');

    const navPromise = router.navigateByUrl('/organizer/events/new');

    const profileReq = await vi.waitFor(() =>
      httpMock.expectOne(`${apiBase}/organizers/me`),
    );
    expect(profileReq.request.method).toBe('GET');
    profileReq.flush({
      data: {
        id: '99999999-9999-9999-9999-999999999999',
        user_id: orgUser.id,
        organization_name: 'Abebe Events PLC',
        approval_status: 'PENDING' satisfies OrganizerApprovalStatus,
      },
    });

    await navPromise;
    expect(router.url).toBe('/organizer/profile?approvalRequired=1');
    expect(organizerContext.isApproved()).toBe(false);
  });

  it('allows APPROVED organizers into /organizer/events/new', async () => {
    const orgUser = await seedAuthenticatedUser('ORGANIZER');

    const navPromise = router.navigateByUrl('/organizer/events/new');

    const profileReq = await vi.waitFor(() =>
      httpMock.expectOne(`${apiBase}/organizers/me`),
    );
    profileReq.flush({
      data: {
        id: '99999999-9999-9999-9999-999999999999',
        user_id: orgUser.id,
        organization_name: 'Abebe Events PLC',
        approval_status: 'APPROVED' satisfies OrganizerApprovalStatus,
      },
    });

    await navPromise;
    expect(router.url).toBe('/organizer/events/new');
    expect(organizerContext.isApproved()).toBe(true);
  });

  it('enforces cross-role redirects across CUSTOMER, ORGANIZER, and ADMIN', async () => {
    await seedAuthenticatedUser('CUSTOMER');
    await router.navigateByUrl('/admin/users');
    expect(router.url).toBe('/events');

    await seedAuthenticatedUser('ADMIN');
    await router.navigateByUrl('/admin/users');
    expect(router.url).toBe('/admin/users');

    await router.navigateByUrl('/auth/login');
    expect(router.url).toBe('/admin/dashboard');
  });
});

describe('Real Application Route Configuration (app.routes.ts)', () => {
  let router: Router;
  let authService: AuthService;
  let httpMock: HttpTestingController;
  const apiBase = environment.apiBaseUrl;
  const authUrl = `${apiBase}/auth`;

  function buildUser(role: UserRole): User {
    return {
      id: `55555555-5555-5555-5555-${role.padEnd(12, '0').slice(0, 12)}`,
      full_name: `AppRoute ${role}`,
      email: `${role.toLowerCase()}@crowdline.et`,
      phone: null,
      role,
      is_active: true,
      created_at: '2026-12-09T08:00:00Z',
      updated_at: '2026-12-09T08:00:00Z',
    };
  }

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideRouter(appRoutes),
      ],
    });

    router = TestBed.inject(Router);
    authService = TestBed.inject(AuthService);
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.verify();
  });

  async function loginAs(role: UserRole): Promise<void> {
    const user = buildUser(role);
    const p = firstValueFrom(
      authService.login({ email: user.email, password: 'Password123!' }),
    );
    httpMock.expectOne(`${authUrl}/login`).flush({
      data: { access_token: `jwt-${role}`, user },
    });
    await p;
  }

  it('redirects unauthenticated requests for protected portals to /auth/login', async () => {
    const navPromise = router.navigateByUrl('/admin/users');
    const refreshReq = await vi.waitFor(() =>
      httpMock.expectOne(`${authUrl}/refresh`),
    );
    refreshReq.flush(null, { status: 401, statusText: 'Unauthorized' });

    await navPromise;
    expect(router.url).toBe('/auth/login?returnUrl=%2Fadmin%2Fusers');
  });

  it('enforces guestGuard and roleGuard across real portal routes', async () => {
    await loginAs('CUSTOMER');

    // guestGuard blocks /auth/login for authenticated CUSTOMER
    await router.navigateByUrl('/auth/login');
    expect(router.url).toBe('/events');

    // roleGuard blocks /admin/users and /organizer/dashboard for CUSTOMER
    await router.navigateByUrl('/admin/users');
    expect(router.url).toBe('/events');

    await router.navigateByUrl('/organizer/dashboard');
    expect(router.url).toBe('/events');

    // roleGuard allows CUSTOMER into /customer/profile
    await router.navigateByUrl('/customer/profile');
    expect(router.url).toBe('/customer/profile');
  });
});
