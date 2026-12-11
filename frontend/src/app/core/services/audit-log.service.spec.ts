import { provideHttpClient } from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
} from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';

import { environment } from '../../../environments/environment';
import { AuditLogService } from './audit-log.service';

describe('AuditLogService', () => {
  let service: AuditLogService;
  let httpMock: HttpTestingController;
  const baseUrl = `${environment.apiBaseUrl.replace(/\/+$/, '')}/admin/audit-logs`;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
    service = TestBed.inject(AuditLogService);
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.verify();
  });

  it('requests filtered audit logs with normalized pagination', () => {
    service
      .listAuditLogs({
        entity_type: 'commission_rule',
        action: 'COMMISSION_RULE_CREATED',
        from: '2026-12-01',
        page: 1,
        limit: 20,
      })
      .subscribe((res) => {
        expect(res.items.length).toBe(1);
        expect(res.items[0].action).toBe('COMMISSION_RULE_CREATED');
      });

    const req = httpMock.expectOne(
      `${baseUrl}?page=1&limit=20&entity_type=commission_rule&action=COMMISSION_RULE_CREATED&from=2026-12-01`,
    );
    expect(req.request.method).toBe('GET');
    req.flush({
      data: [
        {
          id: 'audit-1',
          action: 'COMMISSION_RULE_CREATED',
          entity_type: 'commission_rule',
          details: { new_rate: '5.00' },
          created_at: '2026-12-11T00:00:00Z',
        },
      ],
      pagination: { page: 1, limit: 20, total: 1, total_pages: 1 },
    });
  });
});
