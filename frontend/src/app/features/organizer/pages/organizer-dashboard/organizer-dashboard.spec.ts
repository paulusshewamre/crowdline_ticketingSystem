import { signal } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of } from 'rxjs';

import { DashboardService } from '../../../../core/services/dashboard.service';
import { NotificationCenterService } from '../../../../core/services/notification-center.service';
import { OrganizerContextService } from '../../../../core/services/organizer-context.service';
import { OrganizerDashboard } from './organizer-dashboard';

describe('OrganizerDashboard', () => {
  let fixture: ComponentFixture<OrganizerDashboard>;
  const approvalSignal = signal<'PENDING' | 'APPROVED' | 'REJECTED' | null>('APPROVED');
  const getOrganizerDashboard = vi.fn().mockReturnValue(
    of({
      approval_status: 'APPROVED',
      organization_name: 'Abebe Events PLC',
      currency: 'ETB',
      filter: {},
      event_counts: {
        total: 4,
        draft: 1,
        pending_review: 1,
        changes_requested: 0,
        approved: 2,
        rejected: 0,
        suspended: 0,
      },
      ticket_metrics: {
        total_sold: 45,
        total_available: 155,
        total_reserved: 2,
        total_checked_in: 30,
      },
      financials: {
        successful_transactions: 15,
        gross_sales_amount: '45000.00',
        platform_commission_amount: '2250.00',
        net_organizer_revenue: '42750.00',
      },
      sales_by_category: [
        {
          category_name: 'VIP',
          tickets_sold: 15,
          gross_amount: '30000.00',
          percentage: '66.67',
        },
      ],
      event_performance: [
        {
          event_id: 'ev-1',
          event_name: 'Addis Jazz Night',
          status: 'APPROVED',
          capacity: 200,
          sold_quantity: 45,
          checked_in_quantity: 30,
          available_quantity: 155,
          net_revenue: '42750.00',
        },
      ],
      recent_transactions: [
        {
          order_id: 'ord-1',
          order_number: 'ORD-2026-00412',
          payment_reference: 'PAY-2026-9F2A',
          event_id: 'ev-1',
          event_name: 'Addis Jazz Night',
          category_summary: 'VIP',
          status: 'CONFIRMED',
          gross_amount: '3000.00',
          commission_amount: '150.00',
          net_amount: '2850.00',
          created_at: '2026-12-11T10:00:00Z',
        },
      ],
    }),
  );

  beforeEach(async () => {
    getOrganizerDashboard.mockClear();
    approvalSignal.set('APPROVED');

    await TestBed.configureTestingModule({
      imports: [OrganizerDashboard],
      providers: [
        provideRouter([]),
        {
          provide: OrganizerContextService,
          useValue: {
            approvalStatus: approvalSignal,
            profile: signal({ organization_name: 'Abebe Events PLC' }),
            isApproved: () => approvalSignal() === 'APPROVED',
            ensureApprovalStatus: vi.fn().mockResolvedValue(undefined),
          },
        },
        {
          provide: NotificationCenterService,
          useValue: { unreadCount: signal(2) },
        },
        {
          provide: DashboardService,
          useValue: { getOrganizerDashboard },
        },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(OrganizerDashboard);
    fixture.detectChanges();
    await new Promise((resolve) => setTimeout(resolve, 0));
    await fixture.whenStable();
    fixture.detectChanges();
  });

  it('renders organizer KPIs, ETB split, event performance, and recent transactions', () => {
    const text = (fixture.nativeElement as HTMLElement).textContent ?? '';
    expect(getOrganizerDashboard).toHaveBeenCalledTimes(1);
    expect(text).toContain('ETB 45,000.00');
    expect(text).toContain('ETB 42,750.00');
    expect(text).toContain('Addis Jazz Night');
    expect(text).toContain('ORD-2026-00412');
    expect(text).toContain('Abebe Events PLC');
    expect(
      (fixture.nativeElement as HTMLElement).querySelector('[data-testid="approval-banner-approved"]'),
    ).toBeTruthy();
  });

  it('skips dashboard API call and shows onboarding gate when profile is missing', async () => {
    getOrganizerDashboard.mockClear();
    approvalSignal.set(null);
    const f2 = TestBed.createComponent(OrganizerDashboard);
    f2.detectChanges();
    await new Promise((resolve) => setTimeout(resolve, 0));
    await f2.whenStable();
    f2.detectChanges();

    expect(getOrganizerDashboard).not.toHaveBeenCalled();
    expect(
      (f2.nativeElement as HTMLElement).querySelector('[data-testid="approval-banner-missing"]'),
    ).toBeTruthy();
  });
});
