import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of } from 'rxjs';

import { DashboardService } from '../../../../core/services/dashboard.service';
import { AdminDashboard } from './admin-dashboard';

describe('AdminDashboard', () => {
  let fixture: ComponentFixture<AdminDashboard>;
  const getAdminDashboard = vi.fn().mockReturnValue(
    of({
      currency: 'ETB',
      filter: {},
      organizer_counts: { total: 42, approved: 34, pending: 4, rejected: 4 },
      event_counts: {
        total: 18,
        draft: 2,
        pending_review: 3,
        changes_requested: 1,
        approved: 11,
        rejected: 0,
        suspended: 1,
      },
      customer_and_ticket_metrics: {
        total_customers: 450,
        active_customers: 440,
        total_tickets_sold: 1200,
        total_tickets_used: 850,
      },
      payment_and_financial_metrics: {
        successful_payments: 500,
        failed_payments: 12,
        pending_or_unknown_payments: 2,
        refund_required_orders: 3,
        gross_transaction_volume: '250000.00',
        total_platform_commission: '12500.00',
        net_organizer_payout_liability: '237500.00',
      },
      volume_series: [
        {
          date: '2026-12-10',
          gross_volume: '150000.00',
          commission_amount: '7500.00',
          successful_count: 300,
        },
      ],
      top_organizers: [
        {
          organizer_id: 'org-1',
          organization_name: 'Abebe Events PLC',
          approved_events: 5,
          tickets_sold: 600,
          gross_volume: '180000.00',
          commission_amount: '9000.00',
        },
      ],
      top_events: [
        {
          event_id: 'ev-1',
          event_name: 'Millennium Expo',
          location: 'Millennium Hall',
          organization_name: 'Abebe Events PLC',
          status: 'APPROVED',
          sold_quantity: 400,
          capacity: 500,
          checked_in_quantity: 350,
          gross_volume: '120000.00',
        },
      ],
    }),
  );

  beforeEach(async () => {
    getAdminDashboard.mockClear();

    await TestBed.configureTestingModule({
      imports: [AdminDashboard],
      providers: [
        provideRouter([]),
        {
          provide: DashboardService,
          useValue: { getAdminDashboard },
        },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(AdminDashboard);
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
  });

  it('renders platform KPIs, queue counters, top organizers, and top events in ETB', () => {
    const text = (fixture.nativeElement as HTMLElement).textContent ?? '';
    expect(getAdminDashboard).toHaveBeenCalledTimes(1);
    expect(text).toContain('ETB 250,000.00');
    expect(text).toContain('Abebe Events PLC');
    expect(text).toContain('Millennium Expo');
    expect(text).toContain('Refund Required Orders');
  });
});
