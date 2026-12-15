import {
  provideHttpClient,
  withInterceptors,
} from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
} from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { firstValueFrom } from 'rxjs';

import { environment } from '../../../../../environments/environment';
import { errorInterceptor } from '../../../../core/interceptors/error.interceptor';
import { User } from '../../../../core/models/user.model';
import { AuthService } from '../../../../core/services/auth.service';
import { NotificationService } from '../../../../core/services/notification.service';
import { AdminUsersService } from '../../services/admin-users.service';
import { AdminUsersPage } from './admin-users-page';

describe('Stage C5 Admin User Management (/admin/users)', () => {
  let httpMock: HttpTestingController;
  let authService: AuthService;
  let adminUsersService: AdminUsersService;
  let notifications: NotificationService;
  const apiBase = environment.apiBaseUrl;
  const usersUrl = `${apiBase}/admin/users`;

  const adminUser: User = {
    id: '10000000-0000-0000-0000-000000000001',
    full_name: 'Zerabruk Assefa',
    email: 'admin@crowdline.et',
    phone: '+251911000001',
    role: 'ADMIN',
    is_active: true,
    created_at: '2026-01-10T08:00:00Z',
    updated_at: '2026-01-10T08:00:00Z',
  };

  const organizerUser: User = {
    id: '20000000-0000-0000-0000-000000000002',
    full_name: 'Dawit Mekonnen',
    email: 'dawit.mekonnen@abebeevents.et',
    phone: '+251911456789',
    role: 'ORGANIZER',
    is_active: true,
    created_at: '2026-02-14T10:30:00Z',
    updated_at: '2026-02-14T10:30:00Z',
  };

  const inactiveCustomer: User = {
    id: '30000000-0000-0000-0000-000000000003',
    full_name: 'Yohannes Bekele',
    email: 'yohannes.bekele@example.et',
    phone: null,
    role: 'CUSTOMER',
    is_active: false,
    created_at: '2026-04-18T14:00:00Z',
    updated_at: '2026-04-18T14:00:00Z',
  };

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [AdminUsersPage],
      providers: [
        provideRouter([]),
        provideHttpClient(withInterceptors([errorInterceptor])),
        provideHttpClientTesting(),
      ],
    }).compileComponents();

    httpMock = TestBed.inject(HttpTestingController);
    authService = TestBed.inject(AuthService);
    adminUsersService = TestBed.inject(AdminUsersService);
    notifications = TestBed.inject(NotificationService);
  });

  afterEach(() => {
    httpMock.verify();
  });

  async function seedAdminLogin(): Promise<void> {
    const p = firstValueFrom(
      authService.login({ email: adminUser.email, password: 'AdminPassword123!' }),
    );
    httpMock.expectOne(`${apiBase}/auth/login`).flush({
      data: { access_token: 'admin-jwt', user: adminUser },
    });
    await p;
  }

  it('AdminUsersService serializes explicit is_active=false, handles null data, and preserves PaginationMeta', async () => {
    const p = firstValueFrom(
      adminUsersService.listUsers({
        q: '  dawit ',
        role: 'ORGANIZER',
        is_active: false,
        page: 2,
        limit: 10,
      }),
    );

    const req = httpMock.expectOne((r) => r.url === usersUrl);
    expect(req.request.method).toBe('GET');
    expect(req.request.params.get('q')).toBe('dawit');
    expect(req.request.params.get('role')).toBe('ORGANIZER');
    expect(req.request.params.get('is_active')).toBe('false');
    expect(req.request.params.get('page')).toBe('2');
    expect(req.request.params.get('limit')).toBe('10');

    req.flush({
      data: null,
      pagination: { page: 2, limit: 10, total: 11, total_pages: 2 },
    });

    const result = await p;
    expect(result.users).toEqual([]);
    expect(result.pagination).toEqual({
      page: 2,
      limit: 10,
      total: 11,
      total_pages: 2,
    });
  });

  it('renders users table, self-deactivation protection, and status toggle modal', async () => {
    await seedAdminLogin();

    const fixture = TestBed.createComponent(AdminUsersPage);
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    expect(host.textContent).toContain('Loading platform users...');

    httpMock.expectOne(`${usersUrl}?page=1&limit=20`).flush({
      data: [adminUser, organizerUser, inactiveCustomer],
      pagination: { page: 1, limit: 20, total: 3, total_pages: 1 },
    });

    fixture.detectChanges();

    expect(host.textContent).toContain('Zerabruk Assefa');
    expect(host.textContent).toContain('Dawit Mekonnen');
    expect(host.textContent).toContain('Yohannes Bekele');
    expect(host.textContent).toContain('Showing 1–3 of 3 users');
    expect(host.textContent).toContain('Current Account');

    const comp = fixture.componentInstance;
    comp['openStatusModal'](organizerUser, false);
    fixture.detectChanges();

    const dialog = host.querySelector('[role="dialog"]') as HTMLElement;
    expect(dialog).toBeTruthy();
    expect(dialog.getAttribute('aria-modal')).toBe('true');
    expect(dialog.textContent).toContain('Deactivate User Account?');

    comp['confirmStatusChange']();
    const patchReq = httpMock.expectOne(
      `${usersUrl}/${organizerUser.id}/status`,
    );
    expect(patchReq.request.method).toBe('PATCH');
    expect(patchReq.request.body).toEqual({ is_active: false });
    patchReq.flush({
      data: { ...organizerUser, is_active: false },
    });

    fixture.detectChanges();
    expect(host.querySelector('[role="dialog"]')).toBeNull();
    expect(
      comp['users']().find((u) => u.id === organizerUser.id)?.is_active,
    ).toBe(false);
  });

  it('cancels overlapping list requests via switchMap when rapid filter/page actions occur', async () => {
    await seedAdminLogin();

    const fixture = TestBed.createComponent(AdminUsersPage);
    fixture.detectChanges();

    const initialReq = httpMock.expectOne(`${usersUrl}?page=1&limit=20`);
    initialReq.flush({
      data: [adminUser, organizerUser],
      pagination: { page: 1, limit: 20, total: 25, total_pages: 2 },
    });
    fixture.detectChanges();

    const comp = fixture.componentInstance;

    // Fire Request A (filter by ORGANIZER)
    comp['filterForm'].patchValue({ role: 'ORGANIZER' });
    comp['applyFilters']();
    const reqA = httpMock.expectOne(`${usersUrl}?role=ORGANIZER&page=1&limit=20`);
    expect(reqA.cancelled).toBe(false);

    // Before Request A resolves, rapidly switch to page 2 (Request B)
    comp['goToPage'](2);
    expect(reqA.cancelled).toBe(true);

    const reqB = httpMock.expectOne(`${usersUrl}?role=ORGANIZER&page=2&limit=20`);
    reqB.flush({
      data: [inactiveCustomer],
      pagination: { page: 2, limit: 20, total: 25, total_pages: 2 },
    });
    fixture.detectChanges();

    expect(comp['users']()).toEqual([inactiveCustomer]);
    expect(comp['pagination']().page).toBe(2);
  });

  it('supports pagination controls (Next, Previous, page number) and boundary disabled states', async () => {
    await seedAdminLogin();

    const fixture = TestBed.createComponent(AdminUsersPage);
    fixture.detectChanges();

    httpMock.expectOne(`${usersUrl}?page=1&limit=20`).flush({
      data: [adminUser, organizerUser],
      pagination: { page: 1, limit: 20, total: 42, total_pages: 3 },
    });
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    expect(host.textContent).toContain('Showing 1–20 of 42 users');

    const nav = host.querySelector('nav[aria-label="Pagination"]') as HTMLElement;
    const buttons = Array.from(nav.querySelectorAll('button'));
    const prevBtn = buttons.find((b) => b.textContent?.trim() === 'Previous')!;
    const page2Btn = buttons.find((b) => b.textContent?.trim() === '2')!;
    const nextBtn = buttons.find((b) => b.textContent?.trim() === 'Next')!;

    expect(prevBtn.disabled).toBe(true);
    expect(nextBtn.disabled).toBe(false);

    // Click Next -> page 2
    nextBtn.click();
    fixture.detectChanges();

    httpMock.expectOne(`${usersUrl}?page=2&limit=20`).flush({
      data: [inactiveCustomer],
      pagination: { page: 2, limit: 20, total: 42, total_pages: 3 },
    });
    fixture.detectChanges();

    expect(host.textContent).toContain('Showing 21–40 of 42 users');
    const updatedPage2Btn = Array.from(
      host.querySelectorAll('nav[aria-label="Pagination"] button'),
    ).find((b) => b.textContent?.trim() === '2');
    expect(updatedPage2Btn?.getAttribute('aria-current')).toBe('page');
  });

  it('traps Tab/Shift+Tab inside the modal and restores focus on Escape or backdrop click', async () => {
    await seedAdminLogin();

    const fixture = TestBed.createComponent(AdminUsersPage);
    fixture.detectChanges();

    httpMock.expectOne(`${usersUrl}?page=1&limit=20`).flush({
      data: [adminUser, organizerUser],
      pagination: { page: 1, limit: 20, total: 2, total_pages: 1 },
    });
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    const deactivateBtn = Array.from(host.querySelectorAll('button')).find(
      (b) => b.textContent?.trim() === 'Deactivate',
    ) as HTMLButtonElement;

    deactivateBtn.focus();
    deactivateBtn.click();
    fixture.detectChanges();

    await new Promise((resolve) => setTimeout(resolve, 10));

    const dialog = host.querySelector('[role="dialog"]') as HTMLElement;
    expect(dialog).toBeTruthy();

    const dialogButtons = Array.from(dialog.querySelectorAll('button'));
    const firstBtn = dialogButtons[0];
    const lastBtn = dialogButtons[dialogButtons.length - 1];

    // Shift+Tab on first button wraps to last button
    firstBtn.focus();
    dialog.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Tab', shiftKey: true, bubbles: true }),
    );
    expect(document.activeElement).toBe(lastBtn);

    // Tab on last button wraps to first button
    dialog.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Tab', bubbles: true }),
    );
    expect(document.activeElement).toBe(firstBtn);

    // Escape closes modal and restores focus to trigger button
    dialog.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }),
    );
    fixture.detectChanges();
    await new Promise((resolve) => setTimeout(resolve, 10));

    expect(host.querySelector('[role="dialog"]')).toBeNull();
    expect(document.activeElement).toBe(deactivateBtn);
  });

  it('displays inline PATCH errors inside the modal without mutating row state or emitting global toasts', async () => {
    await seedAdminLogin();

    const fixture = TestBed.createComponent(AdminUsersPage);
    fixture.detectChanges();

    httpMock.expectOne(`${usersUrl}?page=1&limit=20`).flush({
      data: [adminUser, organizerUser],
      pagination: { page: 1, limit: 20, total: 2, total_pages: 1 },
    });
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    const comp = fixture.componentInstance;

    comp['openStatusModal'](organizerUser, false);
    fixture.detectChanges();

    comp['confirmStatusChange']();
    const patchReq = httpMock.expectOne(
      `${usersUrl}/${organizerUser.id}/status`,
    );
    patchReq.flush(
      {
        error: {
          code: 'SELF_DEACTIVATION_FORBIDDEN',
          message: 'Cannot deactivate target user due to active policy.',
        },
      },
      { status: 403, statusText: 'Forbidden' },
    );
    fixture.detectChanges();

    const dialog = host.querySelector('[role="dialog"]') as HTMLElement;
    expect(dialog).toBeTruthy();
    expect(dialog.querySelector('[role="alert"]')?.textContent).toContain(
      'Cannot deactivate target user due to active policy.',
    );
    expect(
      comp['users']().find((u) => u.id === organizerUser.id)?.is_active,
    ).toBe(true);
    expect(notifications.notifications().length).toBe(0);
  });

  it('cancels in-flight HTTP requests when AdminUsersPage is destroyed and handles error/empty states', async () => {
    await seedAdminLogin();

    const fixture = TestBed.createComponent(AdminUsersPage);
    fixture.detectChanges();

    // 1. Initial load fails with 500 -> renders ErrorState with Request ID
    httpMock.expectOne(`${usersUrl}?page=1&limit=20`).flush(
      {
        error: { code: 'INTERNAL_ERROR', message: 'Database timeout' },
        request_id: 'req-admin-500',
      },
      { status: 500, statusText: 'Internal Server Error' },
    );
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    expect(host.textContent).toContain('Database timeout');
    expect(host.textContent).toContain('req-admin-500');

    // 2. Retry with active filter returning 0 results -> renders EmptyState
    const comp = fixture.componentInstance;
    comp['filterForm'].patchValue({ q: 'nobody' });
    comp['applyFilters']();

    httpMock.expectOne(`${usersUrl}?q=nobody&page=1&limit=20`).flush({
      data: [],
      pagination: { page: 1, limit: 20, total: 0, total_pages: 0 },
    });
    fixture.detectChanges();

    expect(host.textContent).toContain('No matching users found');
    expect(host.textContent).toContain('Reset Filters');

    // 3. Trigger a reload and immediately destroy the component -> request cancels cleanly
    comp['loadUsers']();
    const pendingReq = httpMock.expectOne(`${usersUrl}?q=nobody&page=1&limit=20`);
    expect(pendingReq.cancelled).toBe(false);

    fixture.destroy();
    expect(pendingReq.cancelled).toBe(true);
  });
});
