import { provideHttpClient } from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
} from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';

import { environment } from '../../../environments/environment';
import { OrderService } from './order.service';
import { PaymentService } from './payment.service';
import { TicketService } from './ticket.service';

describe('Phase 7 Core HTTP Services', () => {
  let orderService: OrderService;
  let paymentService: PaymentService;
  let ticketService: TicketService;
  let httpMock: HttpTestingController;
  const apiBase = environment.apiBaseUrl.replace(/\/+$/, '');

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
    orderService = TestBed.inject(OrderService);
    paymentService = TestBed.inject(PaymentService);
    ticketService = TestBed.inject(TicketService);
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.verify();
  });

  it('calls checkout, listOrders, getOrder, initiatePayment, getPayment, verifyPayment, and ticket endpoints', () => {
    orderService.checkoutReservation('res-1').subscribe((ord) => {
      expect(ord.id).toBe('ord-1');
    });
    const checkoutReq = httpMock.expectOne(
      `${apiBase}/reservations/res-1/checkout`,
    );
    expect(checkoutReq.request.method).toBe('POST');
    checkoutReq.flush({
      data: {
        id: 'ord-1',
        order_number: 'ORD-2026-1',
        customer_id: 'cust-1',
        event_id: 'ev-1',
        reservation_id: 'res-1',
        total_amount: '500.00',
        currency: 'ETB',
        status: 'PENDING',
        created_at: '2026-12-11T00:00:00Z',
        updated_at: '2026-12-11T00:00:00Z',
      },
    });

    orderService
      .listOrders({ status: 'CONFIRMED', page: 1, limit: 10 })
      .subscribe((res) => {
        expect(res.items).toEqual([]);
      });
    const ordersReq = httpMock.expectOne(
      (r) =>
        r.url === `${apiBase}/orders` &&
        r.params.get('status') === 'CONFIRMED' &&
        r.params.get('page') === '1',
    );
    expect(ordersReq.request.method).toBe('GET');
    ordersReq.flush({ data: [] });

    orderService.getOrder('ord-1').subscribe((ord) => {
      expect(ord.order_number).toBe('ORD-2026-1');
    });
    const orderGetReq = httpMock.expectOne(`${apiBase}/orders/ord-1`);
    expect(orderGetReq.request.method).toBe('GET');
    orderGetReq.flush({
      data: {
        id: 'ord-1',
        order_number: 'ORD-2026-1',
        customer_id: 'cust-1',
        event_id: 'ev-1',
        reservation_id: 'res-1',
        total_amount: '500.00',
        currency: 'ETB',
        status: 'PENDING',
        created_at: '2026-12-11T00:00:00Z',
        updated_at: '2026-12-11T00:00:00Z',
      },
    });

    paymentService
      .initiatePayment({ order_id: 'ord-1', idempotency_key: 'idem-123456' })
      .subscribe((init) => {
        expect(init.payment.id).toBe('pay-1');
      });
    const initReq = httpMock.expectOne(`${apiBase}/payments`);
    expect(initReq.request.method).toBe('POST');
    initReq.flush({
      data: {
        payment: {
          id: 'pay-1',
          order_id: 'ord-1',
          provider: 'SKYPAY',
          payment_reference: 'PAY-2026-1',
          idempotency_key: 'idem-123456',
          amount: '500.00',
          currency: 'ETB',
          status: 'PENDING',
          created_at: '2026-12-11T00:00:00Z',
        },
        order_status: 'PENDING',
      },
    });

    paymentService.getPayment('pay-1').subscribe((pay) => {
      expect(pay.payment_reference).toBe('PAY-2026-1');
    });
    const payGetReq = httpMock.expectOne(`${apiBase}/payments/pay-1`);
    expect(payGetReq.request.method).toBe('GET');
    payGetReq.flush({
      data: {
        id: 'pay-1',
        order_id: 'ord-1',
        provider: 'SKYPAY',
        payment_reference: 'PAY-2026-1',
        idempotency_key: 'idem-123456',
        amount: '500.00',
        currency: 'ETB',
        status: 'PENDING',
        created_at: '2026-12-11T00:00:00Z',
      },
    });

    paymentService.verifyPayment('pay-1').subscribe((ver) => {
      expect(ver.order_status).toBe('CONFIRMED');
    });
    const verReq = httpMock.expectOne(`${apiBase}/payments/pay-1/verify`);
    expect(verReq.request.method).toBe('POST');
    verReq.flush({
      data: {
        payment: {
          id: 'pay-1',
          order_id: 'ord-1',
          provider: 'SKYPAY',
          payment_reference: 'PAY-2026-1',
          idempotency_key: 'idem-123456',
          amount: '500.00',
          currency: 'ETB',
          status: 'SUCCESS',
          created_at: '2026-12-11T00:00:00Z',
        },
        order_status: 'CONFIRMED',
        tickets_issued: 1,
        refund_required: false,
      },
    });

    ticketService.listMyTickets().subscribe((res) => {
      expect(res.items).toEqual([]);
    });
    const tktListReq = httpMock.expectOne(
      (r) => r.url === `${apiBase}/my-tickets` && r.params.get('page') === '1',
    );
    expect(tktListReq.request.method).toBe('GET');
    tktListReq.flush({ data: [] });

    ticketService.downloadTicketPdf('tkt-1').subscribe((blob) => {
      expect(blob.size).toBe(5);
    });
    const pdfReq = httpMock.expectOne(`${apiBase}/my-tickets/tkt-1/download`);
    expect(pdfReq.request.method).toBe('GET');
    expect(pdfReq.request.responseType).toBe('blob');
    pdfReq.flush(new Blob(['%PDF-'], { type: 'application/pdf' }));

    ticketService
      .verifyEntranceTicket('ev-1', { ticket_number: 'TKT-123' })
      .subscribe((res) => {
        expect(res.checked_in).toBe(true);
      });
    const verifyTktReq = httpMock.expectOne(
      `${apiBase}/organizer/events/ev-1/tickets/verify`,
    );
    expect(verifyTktReq.request.method).toBe('POST');
    verifyTktReq.flush({
      data: {
        checked_in: true,
        ticket: {
          id: 'tkt-1',
          ticket_number: 'TKT-123',
          order_id: 'ord-1',
          order_number: 'ORD-2026-1',
          order_status: 'CONFIRMED',
          event_id: 'ev-1',
          event_name: 'Concert',
          event_start_date: '2026-12-20T18:00:00Z',
          event_location: 'Addis',
          ticket_category_id: 'cat-1',
          ticket_category: 'VIP',
          ticket_sequence: 1,
          unit_price: '500.00',
          currency: 'ETB',
          qr_payload: 'v1.TKT-123.sig',
          status: 'USED',
          issued_at: '2026-12-11T00:00:00Z',
        },
      },
    });
  });
});
