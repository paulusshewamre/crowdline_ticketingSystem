import { HttpHeaders, provideHttpClient } from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
} from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';

import { environment } from '../../../environments/environment';
import { ReportService } from './report.service';

describe('ReportService', () => {
  let service: ReportService;
  let httpMock: HttpTestingController;
  const apiBase = environment.apiBaseUrl.replace(/\/+$/, '');

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
    service = TestBed.inject(ReportService);
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.verify();
  });

  it('fetches paginated JSON reports and extracts safe filenames on blob downloads', () => {
    service
      .getOrganizerReport('transactions', {
        event_id: 'ev-1',
        from: '2026-12-01',
        page: 1,
        limit: 20,
      })
      .subscribe((res) => {
        expect(res.report.report_type).toBe('transactions');
        expect(res.pagination.total).toBe(1);
      });

    const jsonReq = httpMock.expectOne(
      `${apiBase}/organizer/reports/transactions?from=2026-12-01&event_id=ev-1&format=json&page=1&limit=20`,
    );
    expect(jsonReq.request.method).toBe('GET');
    jsonReq.flush({
      data: {
        report_type: 'transactions',
        title: 'Transactions Report',
        generated_at: '2026-12-11T00:00:00Z',
        currency: 'ETB',
        columns: [{ key: 'order_number', label: 'Order #', type: 'text' }],
        rows: [{ order_number: 'ORD-1' }],
        summary: { total_orders: 1 },
      },
      pagination: { page: 1, limit: 20, total: 1, total_pages: 1 },
    });

    service
      .downloadReport('admin', 'organizers', 'xlsx', { organizer_id: 'org-1' })
      .subscribe((file) => {
        expect(file.filename).toBe('crowdline-organizers-2026-12-11.xlsx');
        expect(file.contentType).toContain('spreadsheetml');
      });

    const blobReq = httpMock.expectOne(
      `${apiBase}/admin/reports/organizers?organizer_id=org-1&format=xlsx`,
    );
    expect(blobReq.request.method).toBe('GET');
    expect(blobReq.request.responseType).toBe('blob');
    blobReq.flush(new Blob(['xlsx-bytes'], { type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' }), {
      headers: new HttpHeaders({
        'Content-Type':
          'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
        'Content-Disposition':
          'attachment; filename="crowdline-organizers-2026-12-11.xlsx"',
      }),
    });
  });
});
