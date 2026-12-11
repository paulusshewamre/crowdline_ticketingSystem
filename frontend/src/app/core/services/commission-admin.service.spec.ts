import { provideHttpClient } from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
} from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';

import { environment } from '../../../environments/environment';
import { CommissionAdminService } from './commission-admin.service';

describe('CommissionAdminService', () => {
  let service: CommissionAdminService;
  let httpMock: HttpTestingController;
  const baseUrl = `${environment.apiBaseUrl.replace(/\/+$/, '')}/admin/commission-rules`;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
    service = TestBed.inject(CommissionAdminService);
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.verify();
  });

  it('lists, creates, and updates commission rules with query normalization', () => {
    service
      .listRules({ scope_type: 'ORGANIZER', is_active: true, page: 2, limit: 10 })
      .subscribe((res) => {
        expect(res.items.length).toBe(1);
        expect(res.pagination.page).toBe(2);
      });

    const listReq = httpMock.expectOne(
      `${baseUrl}?page=2&limit=10&scope_type=ORGANIZER&is_active=true`,
    );
    expect(listReq.request.method).toBe('GET');
    listReq.flush({
      data: [
        {
          id: 'rule-1',
          scope_type: 'ORGANIZER',
          organizer_id: 'org-1',
          target_name: 'Abebe Events PLC',
          rate: '7.50',
          is_active: true,
          created_at: '2026-12-11T00:00:00Z',
          updated_at: '2026-12-11T00:00:00Z',
        },
      ],
      pagination: { page: 2, limit: 10, total: 11, total_pages: 2 },
    });

    service
      .createRule({ scope_type: 'GLOBAL', rate: '6.00' })
      .subscribe((rule) => {
        expect(rule.rate).toBe('6.00');
      });
    const postReq = httpMock.expectOne(baseUrl);
    expect(postReq.request.method).toBe('POST');
    expect(postReq.request.body).toEqual({ scope_type: 'GLOBAL', rate: '6.00' });
    postReq.flush({
      data: {
        id: 'rule-2',
        scope_type: 'GLOBAL',
        target_name: 'Platform Global',
        rate: '6.00',
        is_active: true,
        created_at: '2026-12-11T00:00:00Z',
        updated_at: '2026-12-11T00:00:00Z',
      },
    });

    service
      .updateRule('rule-2', { rate: '5.50', is_active: true })
      .subscribe((rule) => {
        expect(rule.rate).toBe('5.50');
      });
    const patchReq = httpMock.expectOne(`${baseUrl}/rule-2`);
    expect(patchReq.request.method).toBe('PATCH');
    patchReq.flush({
      data: {
        id: 'rule-2',
        scope_type: 'GLOBAL',
        target_name: 'Platform Global',
        rate: '5.50',
        is_active: true,
        created_at: '2026-12-11T00:00:00Z',
        updated_at: '2026-12-11T00:00:00Z',
      },
    });
  });
});
