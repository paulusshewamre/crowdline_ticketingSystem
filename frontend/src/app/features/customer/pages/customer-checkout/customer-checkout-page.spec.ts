import { HttpErrorResponse } from '@angular/common/http';
import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import {
  ActivatedRoute,
  convertToParamMap,
  provideRouter,
} from '@angular/router';
import { of, throwError } from 'rxjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { Order } from '../../../../core/models/order.model';
import { Reservation } from '../../../../core/models/reservation.model';
import { NotificationService } from '../../../../core/services/notification.service';
import { OrderService } from '../../../../core/services/order.service';
import { PaymentService } from '../../../../core/services/payment.service';
import { ReservationService } from '../../../../core/services/reservation.service';
import { CustomerCheckoutPage } from './customer-checkout-page';

describe('CustomerCheckoutPage', () => {
  const resId = 'd21a0000-0000-0000-0000-000000000001';
  const eventId = '9a1f0000-0000-0000-0000-000000000003';
  const orderId = 'o44a0000-0000-0000-0000-000000000004';
  const payId = 'p81a0000-0000-0000-0000-000000000005';

  const mockReservationService = {
    getReservation: vi.fn(),
    cancelReservation: vi.fn(),
  };

  const mockOrderService = {
    checkoutReservation: vi.fn(),
    getOrder: vi.fn(),
  };

  const mockPaymentService = {
    initiatePayment: vi.fn(),
    getPayment: vi.fn(),
    verifyPayment: vi.fn(),
    mockCompletePayment: vi.fn(),
  };

  const mockToastService = {
    toasts: signal([]),
    show: vi.fn(),
    success: vi.fn(),
    error: vi.fn(),
    warning: vi.fn(),
    dismiss: vi.fn(),
    clear: vi.fn(),
  };

  function makeReservation(overrides: Partial<Reservation> = {}): Reservation {
    return {
      id: resId,
      customer_id: 'cust-1',
      event_id: eventId,
      event_name: 'Ethio Jazz Gala',
      event_start_date: '2026-12-20T18:00:00Z',
      event_location: 'Millennium Hall',
      status: 'ACTIVE',
      is_expired: false,
      currency: 'ETB',
      total_amount: '1500.00',
      expires_at: new Date(Date.now() + 8 * 60 * 1000).toISOString(),
      created_at: new Date().toISOString(),
      items: [
        {
          id: 'item-1',
          ticket_category_id: 'cat-1',
          ticket_category_name: 'VIP',
          quantity: 2,
          unit_price: '750.00',
          line_total: '1500.00',
        },
      ],
      ...overrides,
    };
  }

  function makeOrder(overrides: Partial<Order> = {}): Order {
    return {
      id: orderId,
      order_number: 'ORD-2026-00001234',
      customer_id: 'cust-1',
      event_id: eventId,
      reservation_id: resId,
      total_amount: '1500.00',
      currency: 'ETB',
      status: 'PENDING',
      created_at: new Date().toISOString(),
      updated_at: new Date().toISOString(),
      ...overrides,
    };
  }

  beforeEach(() => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date('2026-12-10T18:00:00.000Z'));
    vi.clearAllMocks();

    TestBed.configureTestingModule({
      imports: [CustomerCheckoutPage],
      providers: [
        provideRouter([]),
        {
          provide: ActivatedRoute,
          useValue: {
            snapshot: {
              paramMap: convertToParamMap({ reservationId: resId }),
              queryParamMap: convertToParamMap({}),
            },
            paramMap: of(convertToParamMap({ reservationId: resId })),
          },
        },
        { provide: ReservationService, useValue: mockReservationService },
        { provide: OrderService, useValue: mockOrderService },
        { provide: PaymentService, useValue: mockPaymentService },
        { provide: NotificationService, useValue: mockToastService },
      ],
    });
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it('renders countdown timer in normal band (>2:00) and transitions to warning band (<=2:00) with aria-live announcement', () => {
    mockReservationService.getReservation.mockReturnValue(
      of(
        makeReservation({
          expires_at: '2026-12-10T18:02:02.000Z',
        }),
      ),
    );

    const fixture = TestBed.createComponent(CustomerCheckoutPage);
    fixture.detectChanges();

    const banner: HTMLElement = fixture.nativeElement.querySelector(
      '[data-testid="countdown-banner"]',
    );
    const display: HTMLElement = fixture.nativeElement.querySelector(
      '[data-testid="countdown-display"]',
    );
    expect(display.textContent?.trim()).toBe('02:02');
    expect(banner.className).toContain('bg-teal-500/10');

    vi.advanceTimersByTime(2000);
    fixture.detectChanges();

    expect(display.textContent?.trim()).toBe('02:00');
    expect(banner.className).toContain('bg-amber-400/10');

    const liveRegion: HTMLElement = fixture.nativeElement.querySelector(
      '[data-testid="countdown-aria-live"]',
    );
    expect(liveRegion.textContent).toContain('2 minutes remaining');
  });

  it('renders expired state when hold has expired or backend reports is_expired', () => {
    mockReservationService.getReservation.mockReturnValue(
      of(
        makeReservation({
          status: 'ACTIVE',
          is_expired: true,
          expires_at: '2026-12-10T17:55:00.000Z',
        }),
      ),
    );

    const fixture = TestBed.createComponent(CustomerCheckoutPage);
    fixture.detectChanges();

    const display: HTMLElement = fixture.nativeElement.querySelector(
      '[data-testid="countdown-display"]',
    );
    expect(display.textContent?.trim()).toBe('00:00');
    const badge: HTMLElement = fixture.nativeElement.querySelector(
      '[data-testid="reservation-status-badge"]',
    );
    expect(badge.textContent?.trim()).toBe('EXPIRED');
    const heading: HTMLElement = fixture.nativeElement.querySelector(
      '[data-testid="countdown-banner-heading"]',
    );
    expect(heading.textContent?.trim()).toBe('Hold Expired');
    expect(
      fixture.nativeElement.querySelector('[data-testid="cancel-reservation-btn"]'),
    ).toBeNull();
  });

  it('cancels an active hold via DELETE /api/v1/reservations/:id and updates status and banner to CANCELLED', () => {
    mockReservationService.getReservation.mockReturnValue(
      of(makeReservation({ expires_at: '2026-12-10T18:10:00.000Z' })),
    );
    mockReservationService.cancelReservation.mockReturnValue(of(undefined));

    const fixture = TestBed.createComponent(CustomerCheckoutPage);
    fixture.detectChanges();

    const cancelBtn: HTMLButtonElement = fixture.nativeElement.querySelector(
      '[data-testid="cancel-reservation-btn"]',
    );
    cancelBtn.click();
    fixture.detectChanges();

    expect(mockReservationService.cancelReservation).toHaveBeenCalledWith(resId);
    const badge: HTMLElement = fixture.nativeElement.querySelector(
      '[data-testid="reservation-status-badge"]',
    );
    expect(badge.textContent?.trim()).toBe('CANCELLED');
    const heading: HTMLElement = fixture.nativeElement.querySelector(
      '[data-testid="countdown-banner-heading"]',
    );
    expect(heading.textContent?.trim()).toBe('Hold Cancelled');
    expect(mockToastService.success).toHaveBeenCalled();
  });

  it('displays error banner and reloads on 409 cancellation conflict', () => {
    mockReservationService.getReservation.mockReturnValue(
      of(makeReservation({ expires_at: '2026-12-10T18:10:00.000Z' })),
    );
    const conflictErr = new HttpErrorResponse({
      status: 409,
      statusText: 'Conflict',
      error: {
        error: {
          code: 'RESERVATION_EXPIRED',
          message: 'Reservation has already expired',
        },
      },
    });
    mockReservationService.cancelReservation.mockReturnValue(
      throwError(() => conflictErr),
    );

    const fixture = TestBed.createComponent(CustomerCheckoutPage);
    fixture.detectChanges();

    const cancelBtn: HTMLButtonElement = fixture.nativeElement.querySelector(
      '[data-testid="cancel-reservation-btn"]',
    );
    cancelBtn.click();
    fixture.detectChanges();

    const alertEl: HTMLElement = fixture.nativeElement.querySelector(
      '[data-testid="checkout-action-error"]',
    );
    expect(alertEl.textContent).toContain('Reservation has already expired');
    expect(mockReservationService.getReservation).toHaveBeenCalledTimes(2);
  });

  it('creates order, initiates SkyPay payment, and verifies confirmation', () => {
    mockReservationService.getReservation.mockReturnValue(
      of(makeReservation({ expires_at: '2026-12-10T18:10:00.000Z' })),
    );
    mockOrderService.checkoutReservation.mockReturnValue(of(makeOrder()));
    mockPaymentService.initiatePayment.mockReturnValue(
      of({
        payment: {
          id: payId,
          order_id: orderId,
          provider: 'SKYPAY',
          payment_reference: 'PAY-2026-ABCDEF12',
          idempotency_key: 'idem-1',
          amount: '1500.00',
          currency: 'ETB',
          status: 'PENDING',
          created_at: new Date().toISOString(),
        },
        checkout_url:
          'http://localhost:4200/customer/checkout?mock_ref=PAY-2026-ABCDEF12',
        order_status: 'PENDING',
      }),
    );
    mockPaymentService.verifyPayment.mockReturnValue(
      of({
        payment: {
          id: payId,
          order_id: orderId,
          provider: 'SKYPAY',
          payment_reference: 'PAY-2026-ABCDEF12',
          idempotency_key: 'idem-1',
          amount: '1500.00',
          currency: 'ETB',
          status: 'SUCCESS',
          created_at: new Date().toISOString(),
        },
        order_status: 'CONFIRMED',
        tickets_issued: 2,
        refund_required: false,
      }),
    );

    const fixture = TestBed.createComponent(CustomerCheckoutPage);
    fixture.detectChanges();

    const payBtn: HTMLButtonElement = fixture.nativeElement.querySelector(
      '[data-testid="pay-with-skypay-btn"]',
    );
    payBtn.click();
    fixture.detectChanges();

    expect(mockOrderService.checkoutReservation).toHaveBeenCalledWith(resId);
    expect(mockPaymentService.initiatePayment).toHaveBeenCalled();
    expect(
      fixture.nativeElement.querySelector('[data-testid="skypay-pending-panel"]'),
    ).not.toBeNull();

    const verifyBtn: HTMLButtonElement = fixture.nativeElement.querySelector(
      '[data-testid="verify-payment-btn"]',
    );
    verifyBtn.click();
    fixture.detectChanges();

    expect(mockPaymentService.verifyPayment).toHaveBeenCalledWith(payId);
    expect(
      fixture.nativeElement.querySelector('[data-testid="payment-confirmed-panel"]'),
    ).not.toBeNull();
  });
});
