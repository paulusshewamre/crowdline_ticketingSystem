import { provideHttpClient } from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
} from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';

import { environment } from '../../../environments/environment';
import { DashboardService } from './dashboard.service';
import { PaymentService } from './payment.service';

describe('DashboardService and PaymentService.listAdminPayments', () => {
  let dashboardService: DashboardService;
  let paymentService: PaymentService;
  let httpMock: HttpTestingController;
  const apiBase = environment.apiBaseUrl.replace(/\/+$/, '');

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
    dashboardService = TestBed.inject(DashboardService);
    paymentService = TestBed.inject(PaymentService);
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.verify();
  });

  it('requests organizer and admin dashboards with date parameters and admin payments list', () => {
    dashboardService
      .getOrganizerDashboard({ from: '2026-12-01', to: '2026-12-11' })
      .subscribe((res) => {
        expect(res.currency).toBe('ETB');
      });

    const orgReq = httpMock.expectOne(
      `${apiBase}/organizer/dashboard?from=2026-12-01&to=2026-12-11`,
    );
    expect(orgReq.request.method).toBe('GET');
    orgReq.flush({
      data: {
        approval_status: 'APPROVED',
        organization_name: 'Abebe Events PLC',
        currency: 'ETB',
        filter: {},
        event_counts: {
          total: 1,
          draft: 0,
          pending_review: 0,
          changes_requested: 0,
          approved: 1,
          rejected: 0,
          suspended: 0,
        },
        ticket_metrics: {
          total_sold: 10,
          total_available: 90,
          total_reserved: 0,
          total_checked_in: 8,
        },
        financials: {
          successful_transactions: 5,
          gross_sales_amount: '5000.00',
          platform_commission_amount: '250.00',
          net_organizer_revenue: '4750.00',
        },
        sales_by_category: [],
        event_performance: [],
        recent_transactions: [],
      },
    });

    dashboardService.getAdminDashboard().subscribe((res) => {
      expect(res.organizer_counts.total).toBe(4);
    });
    const adminReq = httpMock.expectOne(`${apiBase}/admin/dashboard`);
    expect(adminReq.request.method).toBe('GET');
    adminReq.flush({
      data: {
        currency: 'ETB',
        filter: {},
        organizer_counts: { total: 4, approved: 3, pending: 1, rejected: 0 },
        event_counts: {
          total: 5,
          draft: 0,
          pending_review: 1,
          changes_requested: 0,
          approved: 4,
          rejected: 0,
          suspended: 0,
        },
        customer_and_ticket_metrics: {
          total_customers: 20,
          active_customers: 19,
          total_tickets_sold: 100,
          total_tickets_used: 50,
        },
        payment_and_financial_metrics: {
          successful_payments: 40,
          failed_payments: 2,
          pending_or_unknown_payments: 1,
          refund_required_orders: 1,
          gross_transaction_volume: '20000.00',
          total_platform_commission: '1000.00',
          net_organizer_payout_liability: '19000.00',
        },
        volume_series: [],
        top_organizers: [],
        top_events: [],
      },
    });

    paymentService
      .listAdminPayments({ status: 'INITIATION_UNKNOWN', q: 'PAY-2026', page: 1, limit: 20 })
      .subscribe((res) => {
        expect(res.items.length).toBe(1);
        expect(res.items[0].payment_reference).toBe('PAY-2026-1');
      });
    const payReq = httpMock.expectOne(
      `${apiBase}/admin/payments?page=1&limit=20&status=INITIATION_UNKNOWN&q=PAY-2026`,
    );
    expect(payReq.request.method).toBe('GET');
    payReq.flush({
      data: [
        {
          id: 'pay-1',
          order_id: 'ord-1',
          order_number: 'ORD-2026-1',
          order_status: 'PENDING',
          event_id: 'ev-1',
          event_name: 'Addis Jazz',
          provider: 'SKYPAY',
          payment_reference: 'PAY-2026-1',
          amount: '1500.00',
          currency: 'ETB',
          status: 'INITIATION_UNKNOWN',
          created_at: '2026-12-11T00:00:00Z',
        },
      ],
      pagination: { page: 1, limit: 20, total: 1, total_pages: 1 },
    });
  });
});
