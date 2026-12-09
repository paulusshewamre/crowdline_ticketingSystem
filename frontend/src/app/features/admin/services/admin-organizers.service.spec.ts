import { provideHttpClient } from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
} from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { firstValueFrom } from 'rxjs';

import { environment } from '../../../../environments/environment';
import { OrganizerProfile } from '../../../core/models/organizer.model';
import { AdminOrganizersService } from './admin-organizers.service';

describe('AdminOrganizersService', () => {
  let service: AdminOrganizersService;
  let httpMock: HttpTestingController;

  const apiBase = environment.apiBaseUrl;
  const mockOrganizer: OrganizerProfile = {
    id: '22222222-2222-2222-2222-222222222222',
    user_id: '11111111-1111-1111-1111-111111111111',
    organization_name: 'Abebe Events PLC',
    organization_type: 'PLC',
    registration_number: 'ET-REG-1001',
    contact_email: 'contact@abebeevents.et',
    contact_phone: '+251911456789',
    address: 'Bole, Addis Ababa',
    approval_status: 'PENDING',
    rejection_reason: null,
    reviewed_by: null,
    reviewed_at: null,
    created_at: '2026-12-09T10:00:00Z',
    updated_at: '2026-12-09T10:00:00Z',
    documents: [],
    document_count: 1,
    owner: {
      id: '11111111-1111-1111-1111-111111111111',
      full_name: 'Dawit Mekonnen',
      email: 'dawit@abebeevents.et',
    },
  };

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });

    service = TestBed.inject(AdminOrganizersService);
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.verify();
  });

  it('lists organizers with status, search, and pagination query parameters', async () => {
    const p = firstValueFrom(
      service.listOrganizers({
        status: 'PENDING',
        q: 'Abebe',
        page: 1,
        limit: 20,
      }),
    );

    const req = httpMock.expectOne(
      (r) =>
        r.url === `${apiBase}/admin/organizers` &&
        r.params.get('status') === 'PENDING' &&
        r.params.get('q') === 'Abebe' &&
        r.params.get('page') === '1' &&
        r.params.get('limit') === '20',
    );
    req.flush({
      data: [mockOrganizer],
      pagination: { page: 1, limit: 20, total: 1, total_pages: 1 },
    });

    const res = await p;
    expect(res.data.length).toBe(1);
    expect(res.data[0].organization_name).toBe('Abebe Events PLC');
  });

  it('fetches detail, downloads private document Blob, approves, and rejects organizer', async () => {
    const detailPromise = firstValueFrom(service.getOrganizer(mockOrganizer.id));
    httpMock
      .expectOne(`${apiBase}/admin/organizers/${mockOrganizer.id}`)
      .flush({ data: mockOrganizer });
    await expect(detailPromise).resolves.toEqual(mockOrganizer);

    const docId = '33333333-3333-3333-3333-333333333333';
    const dlPromise = firstValueFrom(
      service.downloadDocument(mockOrganizer.id, docId),
    );
    const dlReq = httpMock.expectOne(
      `${apiBase}/admin/organizers/${mockOrganizer.id}/documents/${docId}`,
    );
    expect(dlReq.request.responseType).toBe('blob');
    dlReq.flush(new Blob(['%PDF-1.7\n'], { type: 'application/pdf' }));
    const dlRes = await dlPromise;
    expect(dlRes.body instanceof Blob).toBe(true);

    const approvePromise = firstValueFrom(
      service.approveOrganizer(mockOrganizer.id, { comments: 'Looks great' }),
    );
    const approveReq = httpMock.expectOne(
      `${apiBase}/admin/organizers/${mockOrganizer.id}/approve`,
    );
    expect(approveReq.request.method).toBe('PATCH');
    expect(approveReq.request.body).toEqual({ comments: 'Looks great' });
    approveReq.flush({
      data: { ...mockOrganizer, approval_status: 'APPROVED' },
    });
    const approved = await approvePromise;
    expect(approved.approval_status).toBe('APPROVED');

    const rejectPromise = firstValueFrom(
      service.rejectOrganizer(mockOrganizer.id, {
        reason: 'Missing TIN document',
      }),
    );
    const rejectReq = httpMock.expectOne(
      `${apiBase}/admin/organizers/${mockOrganizer.id}/reject`,
    );
    expect(rejectReq.request.method).toBe('PATCH');
    expect(rejectReq.request.body).toEqual({
      reason: 'Missing TIN document',
    });
    rejectReq.flush({
      data: {
        ...mockOrganizer,
        approval_status: 'REJECTED',
        rejection_reason: 'Missing TIN document',
      },
    });
    const rejected = await rejectPromise;
    expect(rejected.approval_status).toBe('REJECTED');
    expect(rejected.rejection_reason).toBe('Missing TIN document');
  });
});
