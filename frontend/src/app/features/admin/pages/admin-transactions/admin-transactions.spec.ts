import { ComponentFixture, TestBed } from '@angular/core/testing';
import { of } from 'rxjs';

import { NotificationService } from '../../../../core/services/notification.service';
import { OrderService } from '../../../../core/services/order.service';
import { PaymentService } from '../../../../core/services/payment.service';
import { AdminTransactionsPage } from './admin-transactions';

describe('AdminTransactionsPage', () => {
  let fixture: ComponentFixture<AdminTransactionsPage>;

  const resolveManualRefund = vi.fn().mockReturnValue(
    of({
      id: 'ord-1',
      order_number: 'ORD-2026-00412',
      status: 'REFUNDED',
      total_amount: '1500.00',
      currency: 'ETB',
    }),
  );

  const verifyPayment = vi.fn().mockReturnValue(
    of({
      payment: { id: 'pay-1', status: 'SUCCESS' },
      order_status: 'CONFIRMED',
      tickets_issued: 2,
      refund_required: false,
    }),
  );

  beforeEach(async () => {
    resolveManualRefund.mockClear();
    verifyPayment.mockClear();

    await TestBed.configureTestingModule({
      imports: [AdminTransactionsPage],
      providers: [
        {
          provide: OrderService,
          useValue: {
            listAdminOrders: vi.fn().mockReturnValue(
              of({
                items: [
                  {
                    id: 'ord-1',
                    order_number: 'ORD-2026-00412',
                    customer_id: 'cust-1',
                    event_id: 'ev-1',
                    reservation_id: 'res-1',
                    total_amount: '1500.00',
                    currency: 'ETB',
                    status: 'REFUND_REQUIRED',
                    created_at: '2026-12-11T10:00:00Z',
                    updated_at: '2026-12-11T10:00:00Z',
                    payments: [
                      {
                        id: 'pay-1',
                        order_id: 'ord-1',
                        provider: 'SKYPAY',
                        payment_reference: 'PAY-2026-9F2A',
                        idempotency_key: 'idem-1',
                        amount: '1500.00',
                        currency: 'ETB',
                        status: 'SUCCESS',
                        created_at: '2026-12-11T10:00:00Z',
                      },
                    ],
                  },
                ],
                pagination: { page: 1, limit: 20, total: 1, total_pages: 1 },
              }),
            ),
            resolveManualRefund,
          },
        },
        {
          provide: PaymentService,
          useValue: {
            listAdminPayments: vi.fn().mockReturnValue(
              of({
                items: [
                  {
                    id: 'pay-2',
                    order_id: 'ord-2',
                    order_number: 'ORD-2026-00413',
                    order_status: 'PENDING',
                    event_id: 'ev-1',
                    event_name: 'Addis Jazz',
                    provider: 'SKYPAY',
                    payment_reference: 'PAY-2026-8888',
                    amount: '500.00',
                    currency: 'ETB',
                    status: 'INITIATION_UNKNOWN',
                    created_at: '2026-12-11T10:00:00Z',
                  },
                ],
                pagination: { page: 1, limit: 20, total: 1, total_pages: 1 },
              }),
            ),
            verifyPayment,
          },
        },
        {
          provide: NotificationService,
          useValue: { success: vi.fn(), error: vi.fn() },
        },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(AdminTransactionsPage);
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
  });

  it('opens manual refund modal, requires resolution notes, and invokes resolveManualRefund', async () => {
    const buttons = Array.from(
      fixture.nativeElement.querySelectorAll('button'),
    ) as HTMLButtonElement[];
    const refundBtn = buttons.find((b) =>
      b.textContent?.includes('Record Manual Refund'),
    );
    refundBtn!.click();
    fixture.detectChanges();

    const textarea = fixture.nativeElement.querySelector(
      '#refund-resolution-notes',
    ) as HTMLTextAreaElement;
    textarea.value = 'Settled manually via SkyPay portal';
    textarea.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    const modalButtons = Array.from(
      fixture.nativeElement.querySelectorAll('button'),
    ) as HTMLButtonElement[];
    const confirmBtn = modalButtons.find((b) =>
      b.textContent?.includes('Confirm Manual Refund'),
    );
    confirmBtn!.click();
    await fixture.whenStable();

    expect(resolveManualRefund).toHaveBeenCalledWith('ord-1', {
      resolution_notes: 'Settled manually via SkyPay portal',
    });
  });

  it('switches to SkyPay Payment Monitor tab and triggers Verify Payment Status', async () => {
    const tabs = Array.from(
      fixture.nativeElement.querySelectorAll('[role="tab"]'),
    ) as HTMLButtonElement[];
    tabs[1].click();
    fixture.detectChanges();

    const buttons = Array.from(
      fixture.nativeElement.querySelectorAll('button'),
    ) as HTMLButtonElement[];
    const verifyBtn = buttons.find((b) =>
      b.textContent?.includes('Verify Payment Status'),
    );
    expect(verifyBtn).toBeTruthy();
    verifyBtn!.click();
    await fixture.whenStable();

    expect(verifyPayment).toHaveBeenCalledWith('pay-2');
  });
});
