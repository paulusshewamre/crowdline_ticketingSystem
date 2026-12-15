import { provideHttpClient } from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
} from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { firstValueFrom } from 'rxjs';

import { environment } from '../environments/environment';
import { App } from './app';
import { User } from './core/models/user.model';
import { AuthService } from './core/services/auth.service';
import { NotificationService } from './core/services/notification.service';

describe('App Navigation Shell', () => {
  let authService: AuthService;
  let notifications: NotificationService;
  let httpMock: HttpTestingController;
  const authUrl = `${environment.apiBaseUrl}/auth`;
  const notificationsUrl = `${environment.apiBaseUrl}/notifications`;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [App],
      providers: [
        provideRouter([]),
        provideHttpClient(),
        provideHttpClientTesting(),
      ],
    }).compileComponents();

    authService = TestBed.inject(AuthService);
    notifications = TestBed.inject(NotificationService);
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.verify();
  });

  it('renders Sign In and Create Account links for unauthenticated visitors', () => {
    const fixture = TestBed.createComponent(App);
    fixture.detectChanges();

    const text = (fixture.nativeElement as HTMLElement).textContent ?? '';
    expect(text).toContain('Crowdline');
    expect(text).toContain('Browse Events');
    expect(text).toContain('Sign In');
    expect(text).toContain('Create Account');
    expect(
      (fixture.nativeElement as HTMLElement).querySelector('router-outlet'),
    ).toBeTruthy();
  });

  it('renders Customer navigation links, refreshes unread badge, and clears badge on logout', async () => {
    const customer: User = {
      id: '55555555-5555-5555-5555-555555555555',
      full_name: 'Selamawit Tadesse',
      email: 'selamawit@crowdline.et',
      phone: null,
      role: 'CUSTOMER',
      is_active: true,
      created_at: '2026-12-09T08:00:00Z',
      updated_at: '2026-12-09T08:00:00Z',
    };

    const p = firstValueFrom(
      authService.login({ email: customer.email, password: 'Password123!' }),
    );
    httpMock.expectOne(`${authUrl}/login`).flush({
      data: { access_token: 'jwt-customer', user: customer },
    });
    await p;

    const fixture = TestBed.createComponent(App);
    fixture.detectChanges();

    // App shell automatically fetches unread count for authenticated session
    const notifReq = httpMock.expectOne(
      (r) =>
        r.url === notificationsUrl &&
        r.params.get('is_read') === 'false' &&
        r.params.get('limit') === '1',
    );
    notifReq.flush({
      data: { notifications: [], unread_count: 4 },
      pagination: { page: 1, limit: 1, total: 4, total_pages: 4 },
    });
    await Promise.resolve();
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    const text = host.textContent ?? '';
    expect(text).toContain('My Orders');
    expect(text).toContain('My Tickets');
    expect(text).toContain('Selamawit Tadesse');
    expect(text).not.toContain('Create Account');

    const badge = host.querySelector('[data-testid="unread-notifications-badge"]');
    expect(badge?.textContent?.trim()).toBe('4');

    // Clearing session hides the unread badge immediately
    authService.clearSession();
    TestBed.flushEffects();
    fixture.detectChanges();
    expect(
      host.querySelector('[data-testid="unread-notifications-badge"]'),
    ).toBeNull();
  });

  it('uses role="alert" for errors and role="status" for success/info toasts', () => {
    const fixture = TestBed.createComponent(App);
    notifications.success('Saved', 'Profile updated.');
    notifications.error('Failed', 'Server error.', 'req-123');
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    const statusBanner = host.querySelector('[role="status"]');
    const alertBanner = host.querySelector('[role="alert"]');

    expect(statusBanner?.textContent).toContain('Profile updated.');
    expect(alertBanner?.textContent).toContain('Server error.');
  });

  it('opens mobile navigation drawer with dialog semantics and closes on Escape', async () => {
    const fixture = TestBed.createComponent(App);
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    const toggleBtn = host.querySelector(
      'button[aria-controls="mobile-nav-drawer"]',
    ) as HTMLButtonElement;
    expect(toggleBtn).toBeTruthy();

    toggleBtn.focus();
    toggleBtn.click();
    fixture.detectChanges();
    await Promise.resolve();

    const drawer = host.querySelector('#mobile-nav-drawer') as HTMLElement;
    expect(drawer).toBeTruthy();
    expect(drawer.getAttribute('role')).toBe('dialog');
    expect(drawer.getAttribute('aria-modal')).toBe('true');

    drawer.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }),
    );
    fixture.detectChanges();
    await Promise.resolve();

    expect(host.querySelector('#mobile-nav-drawer')).toBeNull();
  });

  it('renders global theme toggle in navigation shell and toggles Light/Dark root state without reload', () => {
    const fixture = TestBed.createComponent(App);
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    const toggleBtn = host.querySelector(
      '[data-testid="theme-toggle-btn"]',
    ) as HTMLButtonElement;
    expect(toggleBtn).toBeTruthy();

    const initialDark = document.documentElement.classList.contains('dark');
    toggleBtn.click();
    fixture.detectChanges();

    expect(document.documentElement.classList.contains('dark')).toBe(
      !initialDark,
    );
    expect(document.documentElement.getAttribute('data-theme')).toBe(
      !initialDark ? 'dark' : 'light',
    );
  });
});
