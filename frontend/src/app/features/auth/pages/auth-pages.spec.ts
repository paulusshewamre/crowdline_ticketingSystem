import {
  provideHttpClient,
  withInterceptors,
} from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
} from '@angular/common/http/testing';
import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import {
  ActivatedRoute,
  convertToParamMap,
  provideRouter,
  Router,
} from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { vi } from 'vitest';

import { environment } from '../../../../environments/environment';
import { errorInterceptor } from '../../../core/interceptors/error.interceptor';
import { User } from '../../../core/models/user.model';
import { AuthService } from '../../../core/services/auth.service';
import { NotificationService } from '../../../core/services/notification.service';
import { AccountProfilePage } from '../../../shared/pages/account-profile/account-profile-page';
import { LoginPage, resolveSafeReturnUrl } from './login-page/login-page';
import { RegisterPage } from './register-page/register-page';

describe('Stage C4 Auth & Account Profile Pages', () => {
  let httpMock: HttpTestingController;
  let router: Router;
  let authService: AuthService;
  let notifications: NotificationService;
  let queryParams: Record<string, string>;
  const authUrl = `${environment.apiBaseUrl}/auth`;

  const mockCustomer: User = {
    id: '66666666-6666-6666-6666-666666666666',
    full_name: 'Selamawit Tadesse',
    email: 'selamawit.tadesse@example.et',
    phone: '+251911234567',
    role: 'CUSTOMER',
    is_active: true,
    created_at: '2026-12-09T09:00:00Z',
    updated_at: '2026-12-09T09:00:00Z',
  };

  beforeEach(async () => {
    queryParams = { returnUrl: '/customer/orders' };

    await TestBed.configureTestingModule({
      imports: [LoginPage, RegisterPage, AccountProfilePage],
      providers: [
        provideHttpClient(withInterceptors([errorInterceptor])),
        provideHttpClientTesting(),
        provideRouter([]),
        {
          provide: ActivatedRoute,
          useFactory: () => ({
            snapshot: {
              queryParamMap: convertToParamMap(queryParams),
            },
          }),
        },
      ],
    }).compileComponents();

    httpMock = TestBed.inject(HttpTestingController);
    router = TestBed.inject(Router);
    authService = TestBed.inject(AuthService);
    notifications = TestBed.inject(NotificationService);
  });

  afterEach(() => {
    httpMock.verify();
  });

  it('validates returnUrl against open redirects, auth loops, and role permissions', () => {
    expect(resolveSafeReturnUrl('/customer/orders?tab=upcoming', 'CUSTOMER')).toBe(
      '/customer/orders?tab=upcoming',
    );
    expect(resolveSafeReturnUrl('/events/123', 'CUSTOMER')).toBe('/events/123');
    expect(resolveSafeReturnUrl('/admin/dashboard', 'CUSTOMER')).toBe('/events');
    expect(resolveSafeReturnUrl('/organizer/events', 'CUSTOMER')).toBe('/events');
    expect(resolveSafeReturnUrl('/admin/users', 'ADMIN')).toBe('/admin/users');
    expect(resolveSafeReturnUrl('/customer/orders', 'ADMIN')).toBe(
      '/admin/dashboard',
    );
    expect(resolveSafeReturnUrl('//evil.example.com/phish', 'ADMIN')).toBe(
      '/admin/dashboard',
    );
    expect(resolveSafeReturnUrl('/\\evil.example.com', 'ORGANIZER')).toBe(
      '/organizer/dashboard',
    );
    expect(resolveSafeReturnUrl('/auth/register', 'ORGANIZER')).toBe(
      '/organizer/dashboard',
    );
  });

  it('LoginPage redirects to safe returnUrl on success and blocks cross-role returnUrl', async () => {
    queryParams = { returnUrl: '/admin/dashboard' };
    const navSpy = vi.spyOn(router, 'navigateByUrl').mockResolvedValue(true);
    const fixture = TestBed.createComponent(LoginPage);
    fixture.detectChanges();

    const comp = fixture.componentInstance;
    comp['form'].setValue({
      email: 'Selamawit.Tadesse@Example.ET',
      password: 'SecurePassword123!',
    });
    comp['onSubmit']();

    const req = httpMock.expectOne(`${authUrl}/login`);
    expect(req.request.body).toEqual({
      email: 'selamawit.tadesse@example.et',
      password: 'SecurePassword123!',
    });
    req.flush({
      data: { access_token: 'jwt-customer-1', user: mockCustomer },
    });

    await Promise.resolve();
    expect(authService.isAuthenticated()).toBe(true);
    // CUSTOMER must not be sent to /admin/dashboard
    expect(navSpy).toHaveBeenCalledWith('/events');
  });

  it('LoginPage renders inline errors for 401, 403, and 429 without duplicate global toasts', async () => {
    const fixture = TestBed.createComponent(LoginPage);
    fixture.detectChanges();
    const host = fixture.nativeElement as HTMLElement;
    const comp = fixture.componentInstance;

    const cases = [
      {
        status: 401,
        code: 'INVALID_CREDENTIALS',
        message: 'Invalid email or password.',
      },
      {
        status: 403,
        code: 'ACCOUNT_FORBIDDEN',
        message: 'Your account is suspended.',
      },
      {
        status: 429,
        code: 'RATE_LIMIT_EXCEEDED',
        message: 'Too many login attempts.',
      },
    ];

    for (const testCase of cases) {
      comp['form'].setValue({
        email: 'user@crowdline.et',
        password: 'WrongPassword123!',
      });
      comp['onSubmit']();

      const req = httpMock.expectOne(`${authUrl}/login`);
      req.flush(
        { error: { code: testCase.code, message: testCase.message } },
        { status: testCase.status, statusText: 'Error' },
      );

      await Promise.resolve();
      fixture.detectChanges();

      expect(host.querySelector('[role="alert"]')?.textContent).toContain(
        testCase.message,
      );
      expect(notifications.notifications().length).toBe(0);
    }
  });

  it('RegisterPage enforces 8-72 UTF-8 byte boundaries, excludes ADMIN role, and registers ORGANIZER', async () => {
    const navSpy = vi.spyOn(router, 'navigate').mockResolvedValue(true);
    const fixture = TestBed.createComponent(RegisterPage);
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    expect(host.textContent).not.toContain('ADMIN');

    const comp = fixture.componentInstance;
    comp['selectRole']('ORGANIZER');

    // 19 emojis = 76 UTF-8 bytes -> fails passwordMaxBytes
    comp['form'].patchValue({
      full_name: 'Dawit Mekonnen',
      email: 'dawit@crowdline-events.et',
      phone: '',
      password: '😀'.repeat(19),
    });
    expect(
      comp['form'].controls.password.errors?.['passwordMaxBytes'],
    ).toBeTruthy();

    // 2 emojis = 8 UTF-8 bytes -> valid minimum boundary
    comp['form'].patchValue({
      password: '😀😀',
    });
    expect(comp['form'].controls.password.valid).toBe(true);

    comp['onSubmit']();

    const req = httpMock.expectOne(`${authUrl}/register`);
    expect(req.request.body).toEqual({
      role: 'ORGANIZER',
      full_name: 'Dawit Mekonnen',
      email: 'dawit@crowdline-events.et',
      phone: null,
      password: '😀😀',
    });
    req.flush({
      data: {
        ...mockCustomer,
        role: 'ORGANIZER',
        email: 'dawit@crowdline-events.et',
      },
    });

    await Promise.resolve();
    expect(navSpy).toHaveBeenCalledWith(['/auth/login'], {
      queryParams: { registered: '1', email: 'dawit@crowdline-events.et' },
    });
  });

  it('AccountProfilePage preserves dirty edits, renders inactive status, rejects password mismatch, and clears session on password change', async () => {
    const inactiveUser: User = { ...mockCustomer, is_active: false };
    const loginP = firstValueFrom(
      authService.login({
        email: inactiveUser.email,
        password: 'OldPassword123!',
      }),
    );
    httpMock.expectOne(`${authUrl}/login`).flush({
      data: { access_token: 'jwt-prof', user: inactiveUser },
    });
    await loginP;

    const navSpy = vi.spyOn(router, 'navigate').mockResolvedValue(true);
    const fixture = TestBed.createComponent(AccountProfilePage);
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    const comp = fixture.componentInstance;

    // 1. Inactive account status badge renders accurately
    expect(host.textContent).toContain('Inactive');

    // 2. Dirty edits are preserved if currentUser signal updates mid-edit
    comp['profileForm'].controls.full_name.setValue('Unsaved Local Name');
    comp['profileForm'].controls.full_name.markAsDirty();
    expect(comp['profileForm'].dirty).toBe(true);

    // Simulate external user signal refresh while form is dirty
    const internalUserSig = authService['currentUserSignal'] as ReturnType<
      typeof signal<User | null>
    >;
    internalUserSig.set({ ...inactiveUser, phone: '+251999999999' });
    fixture.detectChanges();
    expect(comp['profileForm'].controls.full_name.value).toBe(
      'Unsaved Local Name',
    );

    // 3. Password mismatch prevents submission
    comp['passwordForm'].setValue({
      current_password: 'OldPassword123!',
      new_password: 'NewStrongPassword123!',
      confirm_new_password: 'MismatchedPassword123!',
    });
    comp['updatePassword']();
    httpMock.expectNone(`${authUrl}/me`);
    expect(comp['passwordForm'].errors?.['passwordMismatch']).toBe(true);

    // 4. Valid password change clears session and redirects to /auth/login?passwordChanged=1
    comp['passwordForm'].setValue({
      current_password: 'OldPassword123!',
      new_password: 'NewStrongPassword123!',
      confirm_new_password: 'NewStrongPassword123!',
    });
    comp['updatePassword']();

    const patchPwdReq = httpMock.expectOne(`${authUrl}/me`);
    expect(patchPwdReq.request.body).toEqual({
      current_password: 'OldPassword123!',
      new_password: 'NewStrongPassword123!',
    });
    patchPwdReq.flush({ data: inactiveUser });

    await Promise.resolve();
    expect(authService.isAuthenticated()).toBe(false);
    expect(authService.accessToken()).toBeNull();
    expect(authService.currentUser()).toBeNull();
    expect(navSpy).toHaveBeenCalledWith(['/auth/login'], {
      queryParams: { passwordChanged: '1' },
    });
  });
});
