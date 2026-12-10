import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import {
  ActivatedRoute,
  convertToParamMap,
  provideRouter,
  Router,
} from '@angular/router';
import { of, throwError } from 'rxjs';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { HttpErrorResponse } from '@angular/common/http';
import { PublicEventDetail } from '../../../../core/models/event.model';
import { AuthService } from '../../../../core/services/auth.service';
import { NotificationService } from '../../../../core/services/notification.service';
import { ReservationService } from '../../../../core/services/reservation.service';
import { PublicEventsService } from '../../services/public-events.service';
import { PublicEventDetailPage } from './public-event-detail-page';

describe('PublicEventDetailPage reservation creation', () => {
  const eventId = '9a1f0000-0000-0000-0000-000000000003';
  const catId = '3c4b0000-0000-0000-0000-000000000005';

  const sampleEvent: PublicEventDetail = {
    id: eventId,
    name: 'Addis Jazz Night',
    category: 'CONCERT',
    description: 'Live concert in Addis Ababa.',
    start_date: '2026-12-20T18:00:00Z',
    end_date: '2026-12-20T22:00:00Z',
    location: 'Millennium Hall',
    capacity: 200,
    status: 'APPROVED',
    published_at: '2026-12-01T12:00:00Z',
    is_purchasable: true,
    currency: 'ETB',
    starting_price: '500.00',
    available_tickets: 10,
    primary_image_id: null,
    primary_image_url: null,
    organizer: {
      id: 'org-1',
      organization_name: 'Addis Events PLC',
    },
    images: [],
    ticket_categories: [
      {
        id: catId,
        event_id: eventId,
        name: 'VIP',
        description: 'Front section',
        price: '500.00',
        currency: 'ETB',
        total_quantity: 10,
        sold_quantity: 0,
        reserved_quantity: 0,
        available_quantity: 10,
        is_active: true,
        created_at: '2026-12-01T00:00:00Z',
        updated_at: '2026-12-01T00:00:00Z',
      },
    ],
  };

  const mockPublicEventsService = {
    getEvent: vi.fn(),
  };

  const mockReservationService = {
    createReservation: vi.fn(),
  };

  const mockAuthService = {
    isAuthenticated: signal(true),
    isCustomer: signal(true),
  };

  const mockToastService = {
    toasts: signal([]),
    success: vi.fn(),
    error: vi.fn(),
    warning: vi.fn(),
    info: vi.fn(),
    dismiss: vi.fn(),
    clear: vi.fn(),
  };

  beforeEach(() => {
    vi.clearAllMocks();
    mockAuthService.isAuthenticated.set(true);
    mockAuthService.isCustomer.set(true);
    mockPublicEventsService.getEvent.mockReturnValue(of(sampleEvent));

    TestBed.configureTestingModule({
      imports: [PublicEventDetailPage],
      providers: [
        provideRouter([]),
        {
          provide: ActivatedRoute,
          useValue: {
            snapshot: { paramMap: convertToParamMap({ id: eventId }) },
            paramMap: of(convertToParamMap({ id: eventId })),
          },
        },
        { provide: PublicEventsService, useValue: mockPublicEventsService },
        { provide: ReservationService, useValue: mockReservationService },
        { provide: AuthService, useValue: mockAuthService },
        { provide: NotificationService, useValue: mockToastService },
      ],
    });
  });

  it('creates a reservation hold and navigates to /customer/checkout/:id', () => {
    const router = TestBed.inject(Router);
    const navSpy = vi.spyOn(router, 'navigate').mockResolvedValue(true);

    mockReservationService.createReservation.mockReturnValue(
      of({
        id: 'res-999',
        customer_id: 'cust-1',
        event_id: eventId,
        event_name: sampleEvent.name,
        event_start_date: sampleEvent.start_date,
        event_location: sampleEvent.location,
        status: 'ACTIVE',
        is_expired: false,
        currency: 'ETB',
        total_amount: '1000.00',
        expires_at: '2026-12-10T18:10:00Z',
        created_at: '2026-12-10T18:00:00Z',
        items: [],
      }),
    );

    const fixture = TestBed.createComponent(PublicEventDetailPage);
    fixture.detectChanges();

    const incBtn: HTMLButtonElement = fixture.nativeElement.querySelector(
      `[data-testid="increment-cat-${catId}"]`,
    );
    incBtn.click();
    incBtn.click();
    fixture.detectChanges();

    const reserveBtn: HTMLButtonElement = fixture.nativeElement.querySelector(
      '[data-testid="reserve-tickets-btn"]',
    );
    reserveBtn.click();
    fixture.detectChanges();

    expect(mockReservationService.createReservation).toHaveBeenCalledWith({
      event_id: eventId,
      items: [{ ticket_category_id: catId, quantity: 2 }],
    });
    expect(navSpy).toHaveBeenCalledWith(['/customer/checkout', 'res-999']);
  });

  it('shows 409 conflict alert and refreshes event inventory on INSUFFICIENT_INVENTORY', () => {
    const conflictErr = new HttpErrorResponse({
      status: 409,
      statusText: 'Conflict',
      error: {
        error: {
          code: 'INSUFFICIENT_INVENTORY',
          message: 'Insufficient available tickets for "VIP"',
        },
      },
    });
    mockReservationService.createReservation.mockReturnValue(
      throwError(() => conflictErr),
    );

    const fixture = TestBed.createComponent(PublicEventDetailPage);
    fixture.detectChanges();

    const incBtn: HTMLButtonElement = fixture.nativeElement.querySelector(
      `[data-testid="increment-cat-${catId}"]`,
    );
    incBtn.click();
    fixture.detectChanges();

    const reserveBtn: HTMLButtonElement = fixture.nativeElement.querySelector(
      '[data-testid="reserve-tickets-btn"]',
    );
    reserveBtn.click();
    fixture.detectChanges();

    const alertEl: HTMLElement = fixture.nativeElement.querySelector(
      '[data-testid="reservation-conflict-alert"]',
    );
    expect(alertEl.textContent).toContain(
      'Insufficient available tickets for "VIP"',
    );
    expect(mockPublicEventsService.getEvent).toHaveBeenCalledTimes(2);
  });

  it('redirects unauthenticated visitors to /auth/login with returnUrl without calling createReservation', () => {
    const router = TestBed.inject(Router);
    const navSpy = vi.spyOn(router, 'navigate').mockResolvedValue(true);
    mockAuthService.isAuthenticated.set(false);
    mockAuthService.isCustomer.set(false);

    const fixture = TestBed.createComponent(PublicEventDetailPage);
    fixture.detectChanges();

    const incBtn: HTMLButtonElement = fixture.nativeElement.querySelector(
      `[data-testid="increment-cat-${catId}"]`,
    );
    incBtn.click();
    fixture.detectChanges();

    const reserveBtn: HTMLButtonElement = fixture.nativeElement.querySelector(
      '[data-testid="reserve-tickets-btn"]',
    );
    reserveBtn.click();
    fixture.detectChanges();

    expect(mockReservationService.createReservation).not.toHaveBeenCalled();
    expect(navSpy).toHaveBeenCalledWith(['/auth/login'], {
      queryParams: { returnUrl: `/events/${eventId}` },
    });
  });

  it('blocks non-customer authenticated roles with warning toast', () => {
    mockAuthService.isAuthenticated.set(true);
    mockAuthService.isCustomer.set(false);

    const fixture = TestBed.createComponent(PublicEventDetailPage);
    fixture.detectChanges();

    const incBtn: HTMLButtonElement = fixture.nativeElement.querySelector(
      `[data-testid="increment-cat-${catId}"]`,
    );
    incBtn.click();
    fixture.detectChanges();

    const reserveBtn: HTMLButtonElement = fixture.nativeElement.querySelector(
      '[data-testid="reserve-tickets-btn"]',
    );
    reserveBtn.click();
    fixture.detectChanges();

    expect(mockReservationService.createReservation).not.toHaveBeenCalled();
    expect(mockToastService.warning).toHaveBeenCalled();
  });
});
