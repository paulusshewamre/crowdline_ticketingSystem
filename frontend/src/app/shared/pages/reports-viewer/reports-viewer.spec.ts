import { signal } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { ActivatedRoute } from '@angular/router';
import { of } from 'rxjs';

import { NotificationService } from '../../../core/services/notification.service';
import { ReportService } from '../../../core/services/report.service';
import { AdminEventsService } from '../../../features/admin/services/admin-events.service';
import { AdminOrganizersService } from '../../../features/admin/services/admin-organizers.service';
import { OrganizerEventsService } from '../../../features/organizer/services/organizer-events.service';
import { ReportsViewerPage } from './reports-viewer';

describe('ReportsViewerPage', () => {
  const portalData = signal<'organizer' | 'admin'>('organizer');

  const getOrganizerReport = vi.fn().mockReturnValue(
    of({
      report: {
        report_type: 'events',
        title: 'Events Report',
        generated_at: '2026-12-11T00:00:00Z',
        currency: 'ETB',
        columns: [
          { key: 'event_name', label: 'Event Name', type: 'text' },
          { key: 'gross_revenue', label: 'Gross Revenue (ETB)', type: 'currency' },
        ],
        rows: [{ event_name: 'Addis Jazz Night', gross_revenue: '45000.00' }],
        summary: { total_events: 1, gross_revenue_amount: '45000.00' },
      },
      pagination: { page: 1, limit: 20, total: 1, total_pages: 1 },
    }),
  );

  const getAdminReport = vi.fn().mockReturnValue(
    of({
      report: {
        report_type: 'organizers',
        title: 'Organizers Report',
        generated_at: '2026-12-11T00:00:00Z',
        currency: 'ETB',
        columns: [
          { key: 'organization_name', label: 'Organization', type: 'text' },
          { key: 'gross_sales', label: 'Gross Sales (ETB)', type: 'currency' },
        ],
        rows: [{ organization_name: 'Abebe Events PLC', gross_sales: '90000.00' }],
        summary: { total_organizers: 1, gross_sales_amount: '90000.00' },
      },
      pagination: { page: 1, limit: 20, total: 1, total_pages: 1 },
    }),
  );

  const downloadReport = vi.fn().mockReturnValue(
    of({
      blob: new Blob(['xlsx'], { type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' }),
      filename: 'crowdline-organizers-2026-12-11.xlsx',
      contentType: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
    }),
  );

  async function createForPortal(portal: 'organizer' | 'admin'): Promise<ComponentFixture<ReportsViewerPage>> {
    portalData.set(portal);
    getOrganizerReport.mockClear();
    getAdminReport.mockClear();
    downloadReport.mockClear();

    await TestBed.configureTestingModule({
      imports: [ReportsViewerPage],
      providers: [
        {
          provide: ActivatedRoute,
          useValue: { snapshot: { data: { portal: portalData() } } },
        },
        {
          provide: ReportService,
          useValue: { getOrganizerReport, getAdminReport, downloadReport },
        },
        {
          provide: OrganizerEventsService,
          useValue: { listMyEvents: vi.fn().mockReturnValue(of({ items: [] })) },
        },
        {
          provide: AdminEventsService,
          useValue: { listEvents: vi.fn().mockReturnValue(of({ items: [] })) },
        },
        {
          provide: AdminOrganizersService,
          useValue: { listOrganizers: vi.fn().mockReturnValue(of({ data: [] })) },
        },
        {
          provide: NotificationService,
          useValue: { success: vi.fn(), error: vi.fn() },
        },
      ],
    }).compileComponents();

    const fixture = TestBed.createComponent(ReportsViewerPage);
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
    return fixture;
  }

  afterEach(() => {
    TestBed.resetTestingModule();
  });

  it('shows 7 report tabs for organizer portal and hides organizer selector', async () => {
    const fixture = await createForPortal('organizer');
    const tabs = fixture.nativeElement.querySelectorAll('[role="tab"]');
    expect(tabs.length).toBe(7);
    expect(
      fixture.nativeElement.querySelector('#report-organizer-filter'),
    ).toBeNull();
    expect(getOrganizerReport).toHaveBeenCalledWith('events', expect.any(Object));
    expect((fixture.nativeElement as HTMLElement).textContent).toContain('ETB 45,000.00');
  });

  it('shows all 8 report tabs and organizer filter for admin portal and exports xlsx', async () => {
    const fixture = await createForPortal('admin');
    const tabs = fixture.nativeElement.querySelectorAll('[role="tab"]');
    expect(tabs.length).toBe(8);
    expect(
      fixture.nativeElement.querySelector('#report-organizer-filter'),
    ).toBeTruthy();
    expect(getAdminReport).toHaveBeenCalledWith('organizers', expect.any(Object));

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

    const xlsxBtn = Array.from(
      fixture.nativeElement.querySelectorAll('button'),
    ).find((b) => (b as HTMLButtonElement).textContent?.includes('Export Excel')) as HTMLButtonElement;
    xlsxBtn.click();
    expect(downloadReport).toHaveBeenCalledWith(
      'admin',
      'organizers',
      'xlsx',
      expect.any(Object),
    );
  });
});
