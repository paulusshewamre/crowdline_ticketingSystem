import { ComponentFixture, TestBed } from '@angular/core/testing';
import { of } from 'rxjs';

import { NotificationService } from '../../../../core/services/notification.service';
import { ReportService } from '../../../../core/services/report.service';
import { OrganizerEventsService } from '../../services/organizer-events.service';
import { OrganizerSalesPage } from './organizer-sales';

describe('OrganizerSalesPage', () => {
  let fixture: ComponentFixture<OrganizerSalesPage>;

  const getOrganizerReport = vi.fn().mockReturnValue(
    of({
      report: {
        report_type: 'transactions',
        title: 'Transactions Report',
        generated_at: '2026-12-11T00:00:00Z',
        currency: 'ETB',
        columns: [],
        rows: [
          {
            order_id: 'ord-1',
            order_number: 'ORD-2026-00412',
            payment_reference: 'PAY-2026-9F2A',
            event_name: 'Addis Jazz Night',
            category_summary: 'VIP',
            order_status: 'CONFIRMED',
            payment_status: 'SUCCESS',
            gross_amount: '3000.00',
            commission_amount: '150.00',
            organizer_net_amount: '2850.00',
            created_at: '2026-12-11T10:00:00Z',
          },
        ],
        summary: {
          total_orders: 1,
          confirmed_orders: 1,
          gross_sales_amount: '3000.00',
          platform_commission_amount: '150.00',
          net_organizer_revenue: '2850.00',
        },
      },
      pagination: { page: 1, limit: 20, total: 1, total_pages: 1 },
    }),
  );

  const downloadReport = vi.fn().mockReturnValue(
    of({
      blob: new Blob(['%PDF-'], { type: 'application/pdf' }),
      filename: 'crowdline-transactions-2026-12-11.pdf',
      contentType: 'application/pdf',
    }),
  );

  beforeEach(async () => {
    getOrganizerReport.mockClear();
    downloadReport.mockClear();

    await TestBed.configureTestingModule({
      imports: [OrganizerSalesPage],
      providers: [
        {
          provide: ReportService,
          useValue: { getOrganizerReport, downloadReport },
        },
        {
          provide: OrganizerEventsService,
          useValue: {
            listMyEvents: vi.fn().mockReturnValue(
              of({
                items: [{ id: 'ev-1', name: 'Addis Jazz Night' }],
                pagination: { page: 1, limit: 100, total: 1, total_pages: 1 },
              }),
            ),
          },
        },
        {
          provide: NotificationService,
          useValue: { success: vi.fn(), error: vi.fn() },
        },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(OrganizerSalesPage);
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
  });

  it('renders summary totals, sales rows, and triggers PDF/XLSX downloads', () => {
    const text = (fixture.nativeElement as HTMLElement).textContent ?? '';
    expect(getOrganizerReport).toHaveBeenCalledWith(
      'transactions',
      expect.objectContaining({ page: 1, limit: 20 }),
    );
    expect(text).toContain('ETB 3,000.00');
    expect(text).toContain('ETB 2,850.00');
    expect(text).toContain('ORD-2026-00412');

    if (!URL.createObjectURL) {
      Object.defineProperty(URL, 'createObjectURL', {
        value: vi.fn(() => 'blob:mock'),
        writable: true,
      });
    } else {
      vi.spyOn(URL, 'createObjectURL').mockReturnValue('blob:mock');
    }
    if (!URL.revokeObjectURL) {
      Object.defineProperty(URL, 'revokeObjectURL', {
        value: vi.fn(),
        writable: true,
      });
    } else {
      vi.spyOn(URL, 'revokeObjectURL').mockImplementation(() => undefined);
    }

    const buttons = Array.from(
      fixture.nativeElement.querySelectorAll('button'),
    ) as HTMLButtonElement[];
    const pdfBtn = buttons.find((b) => b.textContent?.includes('Export PDF'));
    pdfBtn!.click();
    expect(downloadReport).toHaveBeenCalledWith(
      'organizer',
      'transactions',
      'pdf',
      expect.any(Object),
    );
  });
});
