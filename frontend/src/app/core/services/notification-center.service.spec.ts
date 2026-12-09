import { provideHttpClient } from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
} from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { firstValueFrom } from 'rxjs';

import { environment } from '../../../environments/environment';
import { SKIP_GLOBAL_LOADING } from '../interceptors/http-context.tokens';
import { UserNotification } from '../models/notification.model';
import { User } from '../models/user.model';
import { AuthService } from './auth.service';
import { NotificationCenterService } from './notification-center.service';

describe('NotificationCenterService', () => {
  let service: NotificationCenterService;
  let authService: AuthService;
  let httpMock: HttpTestingController;

  const apiBase = environment.apiBaseUrl;
  const mockUser: User = {
    id: '11111111-1111-1111-1111-111111111111',
    full_name: 'Dawit Mekonnen',
    email: 'dawit@abebeevents.et',
    phone: '+251911456789',
    role: 'ORGANIZER',
    is_active: true,
    created_at: '2026-12-09T10:00:00Z',
    updated_at: '2026-12-09T10:00:00Z',
  };

  const otherUser: User = {
    ...mockUser,
    id: '99999999-9999-9999-9999-999999999999',
    email: 'selam@shegerlive.et',
  };

  const sampleNotification: UserNotification = {
    id: 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',
    title: 'Organizer Application Approved',
    message: 'Your organizer profile has been approved.',
    type: 'ORGANIZER_APPROVED',
    is_read: false,
    created_at: '2026-12-09T12:00:00Z',
  };

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        provideHttpClient(),
        provideHttpClientTesting(),
      ],
    });

    service = TestBed.inject(NotificationCenterService);
    authService = TestBed.inject(AuthService);
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.verify();
  });

  async function signIn(user: User = mockUser): Promise<void> {
    const p = firstValueFrom(
      authService.login({ email: user.email, password: 'Password123!' }),
    );
    httpMock
      .expectOne(`${apiBase}/auth/login`)
      .flush({ data: { access_token: 'jwt-org', user } });
    await p;
    TestBed.flushEffects();
  }

  it('lists notifications with query params and updates unreadCount signal', async () => {
    await signIn();

    const listPromise = firstValueFrom(
      service.listNotifications({ is_read: false, page: 2, limit: 10 }),
    );

    const req = httpMock.expectOne(
      (r) =>
        r.url === `${apiBase}/notifications` &&
        r.params.get('is_read') === 'false' &&
        r.params.get('page') === '2' &&
        r.params.get('limit') === '10',
    );
    expect(req.request.method).toBe('GET');

    req.flush({
      data: {
        notifications: [sampleNotification],
        unread_count: 3,
      },
      pagination: { page: 2, limit: 10, total: 13, total_pages: 2 },
    });

    const res = await listPromise;
    expect(res.data.notifications.length).toBe(1);
    expect(service.unreadCount()).toBe(3);
    expect(service.hasUnread()).toBe(true);
  });

  it('prevents double-decrement when markAsRead() is called twice on the same notification', async () => {
    await signIn();

    const refreshPromise = service.refreshUnreadCount();
    const bgReq = httpMock.expectOne(
      (r) =>
        r.url === `${apiBase}/notifications` &&
        r.params.get('is_read') === 'false' &&
        r.params.get('limit') === '1',
    );
    expect(bgReq.request.context.get(SKIP_GLOBAL_LOADING)).toBe(true);
    bgReq.flush({
      data: { notifications: [sampleNotification], unread_count: 2 },
      pagination: { page: 1, limit: 1, total: 2, total_pages: 2 },
    });

    await expect(refreshPromise).resolves.toBe(2);
    expect(service.unreadCount()).toBe(2);

    // First markAsRead decrements from 2 -> 1
    const firstMark = firstValueFrom(service.markAsRead(sampleNotification.id));
    httpMock
      .expectOne(`${apiBase}/notifications/${sampleNotification.id}/read`)
      .flush({ data: { ...sampleNotification, is_read: true } });
    await firstMark;
    expect(service.unreadCount()).toBe(1);

    // Second markAsRead on already-read item does NOT decrement again
    const secondMark = firstValueFrom(
      service.markAsRead(sampleNotification.id),
    );
    httpMock
      .expectOne(`${apiBase}/notifications/${sampleNotification.id}/read`)
      .flush({ data: { ...sampleNotification, is_read: true } });
    await secondMark;
    expect(service.unreadCount()).toBe(1);
  });

  it('reconciles unreadCount from backend when markAsRead() is called for an uncached ID', async () => {
    await signIn();

    const unknownId = 'bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb';
    const markPromise = firstValueFrom(service.markAsRead(unknownId));
    httpMock
      .expectOne(`${apiBase}/notifications/${unknownId}/read`)
      .flush({
        data: { ...sampleNotification, id: unknownId, is_read: true },
      });
    await markPromise;

    // Triggered background reconciliation fetch
    const reconcileReq = httpMock.expectOne(
      (r) =>
        r.url === `${apiBase}/notifications` &&
        r.params.get('is_read') === 'false' &&
        r.params.get('limit') === '1',
    );
    reconcileReq.flush({
      data: { notifications: [], unread_count: 4 },
      pagination: { page: 1, limit: 1, total: 4, total_pages: 4 },
    });
    await Promise.resolve();
    expect(service.unreadCount()).toBe(4);
  });

  it('ignores delayed responses from a previous user session after switching users', async () => {
    await signIn(mockUser);

    const staleListPromise = firstValueFrom(service.listNotifications());
    const staleReq = httpMock.expectOne(`${apiBase}/notifications`);

    // Switch to another user before staleReq completes
    await signIn(otherUser);
    expect(service.unreadCount()).toBe(0);

    // Delayed response for mockUser arrives; must NOT overwrite otherUser's unreadCount
    staleReq.flush({
      data: { notifications: [sampleNotification], unread_count: 5 },
      pagination: { page: 1, limit: 20, total: 5, total_pages: 1 },
    });
    await staleListPromise;
    expect(service.unreadCount()).toBe(0);
  });

  it('preserves new user responses when switching sessions before effects flush', async () => {
    await signIn(mockUser);

    // Switch directly to otherUser WITHOUT calling TestBed.flushEffects() first
    const loginPromise = firstValueFrom(
      authService.login({ email: otherUser.email, password: 'Password123!' }),
    );
    httpMock
      .expectOne(`${apiBase}/auth/login`)
      .flush({ data: { access_token: 'jwt-other', user: otherUser } });
    await loginPromise;

    const listPromise = firstValueFrom(service.listNotifications());
    TestBed.flushEffects();

    httpMock.expectOne(`${apiBase}/notifications`).flush({
      data: { notifications: [sampleNotification], unread_count: 7 },
      pagination: { page: 1, limit: 20, total: 7, total_pages: 1 },
    });

    await listPromise;
    expect(service.unreadCount()).toBe(7);
  });
});
