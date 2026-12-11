import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of } from 'rxjs';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { Order } from '../../../../core/models/order.model';
import { NotificationService } from '../../../../core/services/notification.service';
import { OrderService } from '../../../../core/services/order.service';
import { PaymentService } from '../../../../core/services/payment.service';
import { CustomerOrdersPage } from './customer-orders-page';

describe('CustomerOrdersPage', () => {
  const sampleOrder: Order = {
    id: 'ord-1',
    order_number: 'ORD-2026-AABBCCDD',
    customer_id: 'cust-1',
    event_id: 'ev-1',
    reservation_id: 'res-1',
    total_amount: '1500.00',
    currency: 'ETB',
    status: 'PENDING',
    created_at: '2026-12-11T10:00:00Z',
    updated_at: '2026-12-11T10:00:00Z',
    items: [
      {
        id: 'oi-1',
        ticket_category_id: 'cat-1',
        ticket_category_name: 'VIP',
        quantity: 2,
        unit_price: '750.00',
        line_total: '1500.00',
      },
    ],
    payments: [
      {
        id: 'pay-1',
        order_id: 'ord-1',
        provider: 'SKYPAY',
        payment_reference: 'PAY-2026-11223344',
        idempotency_key: 'idem-1',
        amount: '1500.00',
        currency: 'ETB',
        status: 'PENDING',
        created_at: '2026-12-11T10:01:00Z',
      },
    ],
  };

  const mockOrderService = {
    listOrders: vi.fn(),
    getOrder: vi.fn(),
  };

  const mockPaymentService = {
    verifyPayment: vi.fn(),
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

  beforeEach(() => {
    vi.clearAllMocks();
    TestBed.configureTestingModule({
      imports: [CustomerOrdersPage],
      providers: [
        provideRouter([]),
        { provide: OrderService, useValue: mockOrderService },
        { provide: PaymentService, useValue: mockPaymentService },
        { provide: NotificationService, useValue: mockToastService },
      ],
    });
  });

  it('lists orders, opens order detail drawer, and verifies pending payment attempt', () => {
    mockOrderService.listOrders.mockReturnValue(
      of({
        items: [sampleOrder],
        pagination: { page: 1, limit: 20, total: 1, total_pages: 1 },
      }),
    );
    mockOrderService.getOrder.mockReturnValue(of(sampleOrder));
    mockPaymentService.verifyPayment.mockReturnValue(
      of({
        payment: { ...sampleOrder.payments![0], status: 'SUCCESS' },
        order_status: 'CONFIRMED',
        tickets_issued: 2,
        refund_required: false,
      }),
    );

    const fixture = TestBed.createComponent(CustomerOrdersPage);
    fixture.detectChanges();

    const rows = fixture.nativeElement.querySelectorAll(
      '[data-testid="order-row"]',
    );
    expect(rows.length).toBe(1);
    expect(rows[0].textContent).toContain('ORD-2026-AABBCCDD');

    const detailBtn: HTMLButtonElement = fixture.nativeElement.querySelector(
      '[data-testid="view-order-detail-btn"]',
    );
    detailBtn.click();
    fixture.detectChanges();

    const drawer: HTMLElement = fixture.nativeElement.querySelector(
      '[data-testid="order-detail-drawer"]',
    );
    expect(drawer).not.toBeNull();
    expect(drawer.textContent).toContain('PAY-2026-11223344');

    const verifyBtn: HTMLButtonElement = fixture.nativeElement.querySelector(
      '[data-testid="drawer-verify-payment-btn"]',
    );
    verifyBtn.click();
    fixture.detectChanges();

    expect(mockPaymentService.verifyPayment).toHaveBeenCalledWith('pay-1');
  });
});
