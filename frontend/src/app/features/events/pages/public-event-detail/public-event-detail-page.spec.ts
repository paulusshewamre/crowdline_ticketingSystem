import { provideHttpClient } from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
} from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import {
  ActivatedRoute,
  convertToParamMap,
  provideRouter,
  Router,
} from '@angular/router';
import { BehaviorSubject, firstValueFrom } from 'rxjs';
import { vi } from 'vitest';

import { environment } from '../../../../../environments/environment';
import { PublicEventDetail } from '../../../../core/models/event.model';
import { User } from '../../../../core/models/user.model';
import { AuthService } from '../../../../core/services/auth.service';
import { NotificationService } from '../../../../core/services/notification.service';
import { PublicEventDetailPage } from './public-event-detail-page';

describe('PublicEventDetailPage (/events/:id — Stage C3)', () => {
  let httpMock: HttpTestingController;
  let paramMap$: BehaviorSubject<ReturnType<typeof convertToParamMap>>;
  let router: Router;
  let authService: AuthService;
  let toastService: NotificationService;

  const apiBase = environment.apiBaseUrl;
  const eventId = '11111111-1111-1111-1111-111111111111';
  const eventIdB = '99999999-9999-9999-9999-999999999999';
  const catId = '33333333-3333-3333-3333-333333333333';

  const detailFixture: PublicEventDetail = {
    id: eventId,
    name: 'Millennium Tech Expo',
    category: 'CONFERENCE',
    description: 'Two-day technology summit and startup showcase.',
    start_date: '2026-12-25T09:00:00Z',
    end_date: '2026-12-26T17:00:00Z',
    location: 'Millennium Hall, Addis Ababa',
    capacity: 1000,
    status: 'APPROVED',
    published_at: '2026-12-10T08:00:00Z',
    is_purchasable: true,
    starting_price: '19.99',
    currency: 'ETB',
    available_tickets: 3,
    primary_image_id: 'img-1',
    primary_image_url: `/api/v1/events/${eventId}/images/img-1`,
    organizer: {
      id: '22222222-2222-2222-2222-222222222222',
      organization_name: 'Abebe Events PLC',
    },
    images: [
      {
        id: 'img-1',
        event_id: eventId,
        file_name: 'cover.png',
        mime_type: 'image/png',
        file_size: 2048,
        is_primary: true,
        url: `/api/v1/events/${eventId}/images/img-1`,
        uploaded_at: '2026-12-10T08:00:00Z',
      },
      {
        id: 'img-2',
        event_id: eventId,
        file_name: 'stage.png',
        mime_type: 'image/png',
        file_size: 2048,
        is_primary: false,
        url: `/api/v1/events/${eventId}/images/img-2`,
        uploaded_at: '2026-12-10T08:01:00Z',
      },
    ],
    ticket_categories: [
      {
        id: catId,
        event_id: eventId,
        name: 'VIP Pass',
        description: 'Front-row seating and VIP lounge access',
        price: '19.99',
        currency: 'ETB',
        total_quantity: 50,
        sold_quantity: 47,
        reserved_quantity: 0,
        available_quantity: 3,
        is_active: true,
        created_at: '2026-12-10T08:00:00Z',
        updated_at: '2026-12-10T08:00:00Z',
      },
    ],
  };

  beforeEach(async () => {
    paramMap$ = new BehaviorSubject(convertToParamMap({ id: eventId }));

    TestBed.resetTestingModule();
    await TestBed.configureTestingModule({
      imports: [PublicEventDetailPage],
      providers: [
        provideRouter([]),
        provideHttpClient(),
        provideHttpClientTesting(),
        {
          provide: ActivatedRoute,
          useValue: {
            get snapshot() {
              return { paramMap: paramMap$.value };
            },
            paramMap: paramMap$.asObservable(),
          },
        },
      ],
    }).compileComponents();

    httpMock = TestBed.inject(HttpTestingController);
    router = TestBed.inject(Router);
    authService = TestBed.inject(AuthService);
    toastService = TestBed.inject(NotificationService);
  });

  afterEach(() => {
    vi.restoreAllMocks();
    httpMock.verify();
  });

  it('bounds quantity steppers, computes exact minor-unit totals without float drift, and redirects unauthenticated visitors to login', () => {
    const navigateSpy = vi.spyOn(router, 'navigate').mockResolvedValue(true);

    const fixture = TestBed.createComponent(PublicEventDetailPage);
    fixture.detectChanges();

    httpMock.expectOne(`${apiBase}/events/${eventId}`).flush({
      data: detailFixture,
    });
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    expect(host.textContent).toContain('Millennium Tech Expo');
    expect(host.textContent).toContain('Front-row seating and VIP lounge access');

    const incBtn = host.querySelector(
      `[data-testid="increment-cat-${catId}"]`,
    ) as HTMLButtonElement;
    incBtn.click();
    incBtn.click();
    incBtn.click();
    incBtn.click(); // capped at available_quantity = 3
    fixture.detectChanges();

    expect(
      host.querySelector(`[data-testid="qty-cat-${catId}"]`)?.textContent?.trim(),
    ).toBe('3');
    // 19.99 * 3 = 59.97 exact (avoids JS float 59.970000000000006)
    expect(
      host.querySelector('[data-testid="selected-total-amount"]')?.textContent?.trim(),
    ).toBe('ETB 59.97');

    // Unauthenticated click redirects to /auth/login with safe internal returnUrl
    const reserveBtn = host.querySelector(
      '[data-testid="reserve-tickets-btn"]',
    ) as HTMLButtonElement;
    reserveBtn.click();

    expect(navigateSpy).toHaveBeenCalledWith(['/auth/login'], {
      queryParams: { returnUrl: `/events/${eventId}` },
    });
  });

  it('switches gallery thumbnails, falls back on image errors, and uses primary_image_url when images array is empty', () => {
    const fixture = TestBed.createComponent(PublicEventDetailPage);
    fixture.detectChanges();

    httpMock.expectOne(`${apiBase}/events/${eventId}`).flush({
      data: detailFixture,
    });
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    const heroImg = () =>
      host.querySelector('[data-testid="event-detail-hero-img"]') as HTMLImageElement;
    expect(heroImg().src).toContain('/images/img-1');

    // Switch to thumbnail 2
    const thumb2 = host.querySelector(
      '[data-testid="gallery-thumb-img-2"]',
    ) as HTMLButtonElement;
    thumb2.click();
    fixture.detectChanges();
    expect(heroImg().src).toContain('/images/img-2');

    // Simulate img-2 load error -> falls back to img-1
    heroImg().dispatchEvent(new Event('error'));
    fixture.detectChanges();
    expect(heroImg().src).toContain('/images/img-1');

    // Simulate img-1 error too -> falls back to primary_image_url fallback
    heroImg().dispatchEvent(new Event('error'));
    fixture.detectChanges();
    expect(heroImg()).toBeTruthy();

    // Primary fallback error -> renders branded gradient placeholder
    heroImg().dispatchEvent(new Event('error'));
    fixture.detectChanges();
    expect(
      host.querySelector('[data-testid="event-detail-hero-fallback"]'),
    ).toBeTruthy();

    // Navigate to Event B with empty images array but valid primary_image_url
    paramMap$.next(convertToParamMap({ id: eventIdB }));
    fixture.detectChanges();

    httpMock.expectOne(`${apiBase}/events/${eventIdB}`).flush({
      data: {
        ...detailFixture,
        id: eventIdB,
        name: 'Primary URL Only Event',
        images: [],
        primary_image_url: `/api/v1/events/${eventIdB}/images/cover`,
      },
    });
    fixture.detectChanges();

    expect(heroImg()).toBeTruthy();
    expect(heroImg().src).toContain(`/events/${eventIdB}/images/cover`);
  });

  it('cancels in-flight Event A request via switchMap when navigating quickly to Event B', () => {
    const fixture = TestBed.createComponent(PublicEventDetailPage);
    fixture.detectChanges();

    // Request for Event A starts
    const reqA = httpMock.expectOne(`${apiBase}/events/${eventId}`);
    expect(reqA.cancelled).toBe(false);

    // User immediately navigates to Event B before Event A resolves
    paramMap$.next(convertToParamMap({ id: eventIdB }));
    fixture.detectChanges();

    expect(reqA.cancelled).toBe(true);

    const reqB = httpMock.expectOne(`${apiBase}/events/${eventIdB}`);
    reqB.flush({
      data: {
        ...detailFixture,
        id: eventIdB,
        name: 'Second Event Wins',
      },
    });
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    expect(host.textContent).toContain('Second Event Wins');
  });

  it('warns non-customer authenticated users (ORGANIZER) when attempting to reserve tickets', async () => {
    const orgUser: User = {
      id: '44444444-4444-4444-4444-444444444444',
      full_name: 'Dawit Organizer',
      email: 'dawit@daftech.et',
      phone: null,
      role: 'ORGANIZER',
      is_active: true,
      created_at: '2026-12-10T08:00:00Z',
      updated_at: '2026-12-10T08:00:00Z',
    };
    const loginPromise = firstValueFrom(
      authService.login({ email: orgUser.email, password: 'Password123!' }),
    );
    httpMock.expectOne(`${apiBase}/auth/login`).flush({
      data: { access_token: 'jwt-org', user: orgUser },
    });
    await loginPromise;

    const warnSpy = vi.spyOn(toastService, 'warning');

    const fixture = TestBed.createComponent(PublicEventDetailPage);
    fixture.detectChanges();

    httpMock.expectOne(`${apiBase}/events/${eventId}`).flush({
      data: detailFixture,
    });
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    (
      host.querySelector(`[data-testid="increment-cat-${catId}"]`) as HTMLButtonElement
    ).click();
    fixture.detectChanges();

    (
      host.querySelector('[data-testid="reserve-tickets-btn"]') as HTMLButtonElement
    ).click();

    expect(warnSpy).toHaveBeenCalledWith(
      'Customer Account Required',
      expect.stringContaining('customer accounts'),
    );
  });

  it('enforces BR-02 sales cutoff lock when is_purchasable is false', () => {
    const fixture = TestBed.createComponent(PublicEventDetailPage);
    fixture.detectChanges();

    httpMock.expectOne(`${apiBase}/events/${eventId}`).flush({
      data: { ...detailFixture, is_purchasable: false },
    });
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    expect(host.querySelector('[data-testid="sales-closed-banner"]')).toBeTruthy();

    const incBtn = host.querySelector(
      `[data-testid="increment-cat-${catId}"]`,
    ) as HTMLButtonElement;
    const reserveBtn = host.querySelector(
      '[data-testid="reserve-tickets-btn"]',
    ) as HTMLButtonElement;
    expect(incBtn.disabled).toBe(true);
    expect(reserveBtn.disabled).toBe(true);
  });
});
