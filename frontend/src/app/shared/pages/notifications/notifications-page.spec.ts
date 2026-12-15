import { provideHttpClient } from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
} from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { ActivatedRoute, provideRouter } from '@angular/router';
import { firstValueFrom } from 'rxjs';

import { environment } from '../../../../environments/environment';
import { UserNotification } from '../../../core/models/notification.model';
import { User } from '../../../core/models/user.model';
import { AuthService } from '../../../core/services/auth.service';
import { NotificationCenterService } from '../../../core/services/notification-center.service';
import { NotificationsPage } from './notifications-page';

describe('NotificationsPage (/*/notifications — Stage C5)', () => {
  let authService: AuthService;
  let notificationCenter: NotificationCenterService;
  let httpMock: HttpTestingController;

  const apiBase = environment.apiBaseUrl;
  const organizerUser: User = {
    id: '11111111-1111-1111-1111-111111111111',
    full_name: 'Dawit Mekonnen',
    email: 'dawit@abebeevents.et',
    phone: '+251911456789',
    role: 'ORGANIZER',
    is_active: true,
    created_at: '2026-12-09T10:00:00Z',
    updated_at: '2026-12-09T10:00:00Z',
  };

  const unreadNotif: UserNotification = {
    id: 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',
    title: 'Organizer Application Approved',
    message: 'Your organization Abebe Events PLC is now verified.',
    type: 'ORGANIZER_APPROVED',
    is_read: false,
    created_at: '2026-12-09T12:30:00Z',
  };

  const readNotif: UserNotification = {
    id: 'bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb',
    title: 'Welcome to Crowdline',
    message: 'Complete your organization profile to get started.',
    type: 'SYSTEM',
    is_read: true,
    created_at: '2026-12-09T10:05:00Z',
  };

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [NotificationsPage],
      providers: [
        provideRouter([]),
        provideHttpClient(),
        provideHttpClientTesting(),
        {
          provide: ActivatedRoute,
          useValue: { snapshot: { data: { portal: 'Organizer Studio' } } },
        },
      ],
    }).compileComponents();

    authService = TestBed.inject(AuthService);
    notificationCenter = TestBed.inject(NotificationCenterService);
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.verify();
  });

  async function signInOrganizer(): Promise<void> {
    const p = firstValueFrom(
      authService.login({
        email: organizerUser.email,
        password: 'Password123!',
      }),
    );
    httpMock.expectOne(`${apiBase}/auth/login`).flush({
      data: { access_token: 'jwt-org', user: organizerUser },
    });
    await p;
    TestBed.flushEffects();
  }

  it('loads notifications, filters by Unread/Read tabs, and marks items as read', async () => {
    await signInOrganizer();

    const fixture = TestBed.createComponent(NotificationsPage);
    fixture.detectChanges();

    const initialReq = httpMock.expectOne(
      (r) =>
        r.url === `${apiBase}/notifications` &&
        !r.params.has('is_read') &&
        r.params.get('page') === '1',
    );
    initialReq.flush({
      data: {
        notifications: [unreadNotif, readNotif],
        unread_count: 1,
      },
      pagination: { page: 1, limit: 20, total: 2, total_pages: 1 },
    });
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    expect(host.textContent).toContain('Organizer Studio');
    expect(host.textContent).toContain('Organizer Application Approved');
    expect(host.textContent).toContain('Welcome to Crowdline');
    expect(
      host.querySelector('[data-testid="notifications-unread-pill"]')?.textContent,
    ).toContain('1 unread');

    // Mark unread notification as read
    const markBtn = host.querySelector(
      `[data-testid="mark-read-btn-${unreadNotif.id}"]`,
    ) as HTMLButtonElement;
    expect(markBtn).toBeTruthy();
    markBtn.click();

    const patchReq = httpMock.expectOne(
      `${apiBase}/notifications/${unreadNotif.id}/read`,
    );
    expect(patchReq.request.method).toBe('PATCH');
    patchReq.flush({
      data: { ...unreadNotif, is_read: true },
    });
    fixture.detectChanges();

    expect(notificationCenter.unreadCount()).toBe(0);
    expect(
      host.querySelector(`[data-testid="mark-read-btn-${unreadNotif.id}"]`),
    ).toBeNull();
    expect(
      host.querySelector('[data-testid="notifications-unread-pill"]')?.textContent,
    ).toContain('0 unread');

    // Switch to Unread tab -> sends is_read=false and renders empty state
    const unreadTab = host.querySelector(
      '[data-testid="notif-tab-UNREAD"]',
    ) as HTMLButtonElement;
    unreadTab.click();
    fixture.detectChanges();

    const unreadReq = httpMock.expectOne(
      (r) =>
        r.url === `${apiBase}/notifications` &&
        r.params.get('is_read') === 'false',
    );
    unreadReq.flush({
      data: { notifications: [], unread_count: 0 },
      pagination: { page: 1, limit: 20, total: 0, total_pages: 1 },
    });
    fixture.detectChanges();

    expect(host.textContent).toContain('No unread notifications');
  });

  it('paginates across pages and renders ErrorState with retry support on failure', async () => {
    await signInOrganizer();

    const fixture = TestBed.createComponent(NotificationsPage);
    fixture.detectChanges();

    // First load fails with 500
    httpMock.expectOne(`${apiBase}/notifications?page=1&limit=20`).flush(
      {
        error: {
          code: 'INTERNAL_ERROR',
          message: 'Database unavailable',
        },
        request_id: 'req-notif-500',
      },
      { status: 500, statusText: 'Internal Server Error' },
    );
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    expect(host.textContent).toContain('Unable to load notifications');
    expect(host.textContent).toContain('req-notif-500');

    // Retry succeeds with 2 pages
    const retryBtn = host.querySelector('button') as HTMLButtonElement;
    retryBtn.click();
    fixture.detectChanges();

    httpMock.expectOne(`${apiBase}/notifications?page=1&limit=20`).flush({
      data: { notifications: [unreadNotif], unread_count: 2 },
      pagination: { page: 1, limit: 20, total: 25, total_pages: 2 },
    });
    fixture.detectChanges();

    const nextBtn = host.querySelector(
      '[data-testid="notif-next-page-btn"]',
    ) as HTMLButtonElement;
    expect(nextBtn.disabled).toBe(false);
    nextBtn.click();
    fixture.detectChanges();

    httpMock.expectOne(`${apiBase}/notifications?page=2&limit=20`).flush({
      data: { notifications: [readNotif], unread_count: 2 },
      pagination: { page: 2, limit: 20, total: 25, total_pages: 2 },
    });
    fixture.detectChanges();

    expect(host.textContent).toContain('Page 2 of 2');
  });

  it('recomputes total_pages and steps back to page 1 when marking the last unread item on page 2', async () => {
    await signInOrganizer();

    const fixture = TestBed.createComponent(NotificationsPage);
    fixture.detectChanges();

    httpMock.expectOne(`${apiBase}/notifications?page=1&limit=20`).flush({
      data: { notifications: [unreadNotif], unread_count: 21 },
      pagination: { page: 1, limit: 20, total: 21, total_pages: 2 },
    });
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    (host.querySelector('[data-testid="notif-tab-UNREAD"]') as HTMLButtonElement).click();
    fixture.detectChanges();

    httpMock
      .expectOne(`${apiBase}/notifications?is_read=false&page=1&limit=20`)
      .flush({
        data: { notifications: [unreadNotif], unread_count: 21 },
        pagination: { page: 1, limit: 20, total: 21, total_pages: 2 },
      });
    fixture.detectChanges();

    (host.querySelector('[data-testid="notif-next-page-btn"]') as HTMLButtonElement).click();
    fixture.detectChanges();

    const page2Unread: UserNotification = {
      ...unreadNotif,
      id: 'cccccccc-cccc-cccc-cccc-cccccccccccc',
    };
    httpMock
      .expectOne(`${apiBase}/notifications?is_read=false&page=2&limit=20`)
      .flush({
        data: { notifications: [page2Unread], unread_count: 21 },
        pagination: { page: 2, limit: 20, total: 21, total_pages: 2 },
      });
    fixture.detectChanges();

    (
      host.querySelector(
        `[data-testid="mark-read-btn-${page2Unread.id}"]`,
      ) as HTMLButtonElement
    ).click();

    httpMock
      .expectOne(`${apiBase}/notifications/${page2Unread.id}/read`)
      .flush({ data: { ...page2Unread, is_read: true } });

    // Automatically falls back to page 1 of UNREAD when page 2 empties
    httpMock
      .expectOne(`${apiBase}/notifications?is_read=false&page=1&limit=20`)
      .flush({
        data: { notifications: [unreadNotif], unread_count: 20 },
        pagination: { page: 1, limit: 20, total: 20, total_pages: 1 },
      });
    fixture.detectChanges();

    expect(host.textContent).toContain('Page 1 of 1');
  });

  it('resolves role-specific deep-links for event lifecycle notifications', async () => {
    await signInOrganizer();

    const fixture = TestBed.createComponent(NotificationsPage);
    fixture.detectChanges();

    const eventChangesNotif: UserNotification = {
      id: 'dddddddd-dddd-dddd-dddd-dddddddddddd',
      title: 'Changes Requested for Event',
      message: 'Please attach a venue safety clearance.',
      type: 'EVENT_CHANGES_REQUESTED',
      entity_id: '11111111-1111-1111-1111-111111111111',
      is_read: false,
      created_at: '2026-12-10T09:00:00Z',
    };
    const eventApprovedNotif: UserNotification = {
      id: 'eeeeeeee-eeee-eeee-eeee-eeeeeeeeeeee',
      title: 'Event Approved',
      message: 'Your event is now live.',
      type: 'EVENT_APPROVED',
      is_read: true,
      created_at: '2026-12-10T09:05:00Z',
    };

    httpMock.expectOne(`${apiBase}/notifications?page=1&limit=20`).flush({
      data: {
        notifications: [eventChangesNotif, eventApprovedNotif],
        unread_count: 1,
      },
      pagination: { page: 1, limit: 20, total: 2, total_pages: 1 },
    });
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    expect(host.textContent).toContain('Update & Resubmit Event');
    expect(host.textContent).toContain('View My Events');
    const links = Array.from(host.querySelectorAll('a')).map((a) =>
      a.getAttribute('href'),
    );
    expect(links).toContain(
      '/organizer/events/11111111-1111-1111-1111-111111111111/edit',
    );
    expect(links).toContain('/organizer/events');

    // Customer sees /customer/tickets deep-link on EVENT_SUSPENDED
    const customerUser: User = {
      ...organizerUser,
      id: '99999999-9999-9999-9999-999999999999',
      role: 'CUSTOMER',
    };
    const custLogin = firstValueFrom(
      authService.login({ email: 'cust@crowdline.et', password: 'Password123!' }),
    );
    httpMock.expectOne(`${apiBase}/auth/login`).flush({
      data: { access_token: 'jwt-cust', user: customerUser },
    });
    await custLogin;

    const custFixture = TestBed.createComponent(NotificationsPage);
    custFixture.detectChanges();
    httpMock.expectOne(`${apiBase}/notifications?page=1&limit=20`).flush({
      data: {
        notifications: [
          {
            id: 'ffffffff-ffff-ffff-ffff-ffffffffffff',
            title: 'Event Suspended',
            message: 'An event you purchased tickets for was suspended.',
            type: 'EVENT_SUSPENDED',
            is_read: false,
            created_at: '2026-12-10T09:10:00Z',
          },
        ],
        unread_count: 1,
      },
      pagination: { page: 1, limit: 20, total: 1, total_pages: 1 },
    });
    custFixture.detectChanges();

    const custHost = custFixture.nativeElement as HTMLElement;
    expect(custHost.textContent).toContain('View Affected Tickets');
    const custLinks = Array.from(custHost.querySelectorAll('a')).map((a) =>
      a.getAttribute('href'),
    );
    expect(custLinks).toContain('/customer/tickets');
  });
});
