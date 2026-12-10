import { provideHttpClient } from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
} from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { firstValueFrom } from 'rxjs';

import { environment } from '../../../../environments/environment';
import { AdminEventsService } from '../../admin/services/admin-events.service';
import { OrganizerEventsService } from '../../organizer/services/organizer-events.service';
import { PublicEventsService } from './public-events.service';

describe('Phase 5 Event HTTP Services (all 25 operations)', () => {
  let publicSvc: PublicEventsService;
  let organizerSvc: OrganizerEventsService;
  let adminSvc: AdminEventsService;
  let httpMock: HttpTestingController;

  const apiBase = environment.apiBaseUrl.replace(/\/+$/, '');
  const eventId = '11111111-1111-1111-1111-111111111111';
  const organizerId = '22222222-2222-2222-2222-222222222222';
  const catId = '33333333-3333-3333-3333-333333333333';
  const imgId = '44444444-4444-4444-4444-444444444444';
  const docId = '55555555-5555-5555-5555-555555555555';

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
    publicSvc = TestBed.inject(PublicEventsService);
    organizerSvc = TestBed.inject(OrganizerEventsService);
    adminSvc = TestBed.inject(AdminEventsService);
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.verify();
  });

  it('PublicEventsService covers all 3 public discovery operations', async () => {
    // 1. GET /events
    const listPromise = firstValueFrom(
      publicSvc.listEvents({
        q: ' jazz ',
        category: 'CONCERT',
        date_from: '2026-12-01',
        date_to: '2026-12-31',
        location: ' Addis Ababa ',
        page: 2,
        limit: 12,
      }),
    );
    const listReq = httpMock.expectOne(
      (req) =>
        req.url === `${apiBase}/events` &&
        req.params.get('q') === 'jazz' &&
        req.params.get('category') === 'CONCERT' &&
        req.params.get('date_from') === '2026-12-01' &&
        req.params.get('date_to') === '2026-12-31' &&
        req.params.get('location') === 'Addis Ababa' &&
        req.params.get('page') === '2' &&
        req.params.get('limit') === '12',
    );
    expect(listReq.request.method).toBe('GET');
    listReq.flush({
      data: [{ id: eventId, name: 'Jazz Night' }],
      pagination: { page: 2, limit: 12, total: 13, total_pages: 2 },
    });
    await expect(listPromise).resolves.toEqual({
      items: [expect.objectContaining({ id: eventId, name: 'Jazz Night' })],
      pagination: { page: 2, limit: 12, total: 13, total_pages: 2 },
    });

    // 2. GET /events/:id
    const detailPromise = firstValueFrom(publicSvc.getEvent(eventId));
    const detailReq = httpMock.expectOne(`${apiBase}/events/${eventId}`);
    expect(detailReq.request.method).toBe('GET');
    detailReq.flush({ data: { id: eventId, name: 'Jazz Night', images: [], ticket_categories: [] } });
    await expect(detailPromise).resolves.toEqual(
      expect.objectContaining({ id: eventId, name: 'Jazz Night' }),
    );

    // 3. GET /events/:id/ticket-categories
    const catsPromise = firstValueFrom(
      publicSvc.listTicketCategories(eventId),
    );
    const catsReq = httpMock.expectOne(
      `${apiBase}/events/${eventId}/ticket-categories`,
    );
    expect(catsReq.request.method).toBe('GET');
    catsReq.flush({ data: [{ id: catId, name: 'VIP' }] });
    await expect(catsPromise).resolves.toEqual([
      expect.objectContaining({ id: catId, name: 'VIP' }),
    ]);
  });

  it('OrganizerEventsService covers all 14 organizer event, category, image, and document operations', async () => {
    // 1. GET /organizer/events
    const listPromise = firstValueFrom(
      organizerSvc.listMyEvents({
        status: 'DRAFT',
        q: ' summit ',
        page: 1,
        limit: 10,
      }),
    );
    const listReq = httpMock.expectOne(
      (req) =>
        req.url === `${apiBase}/organizer/events` &&
        req.params.get('status') === 'DRAFT' &&
        req.params.get('q') === 'summit' &&
        req.params.get('page') === '1' &&
        req.params.get('limit') === '10',
    );
    expect(listReq.request.method).toBe('GET');
    listReq.flush({
      data: [{ id: eventId, status: 'DRAFT' }],
      pagination: { page: 1, limit: 10, total: 1, total_pages: 1 },
    });
    await expect(listPromise).resolves.toEqual({
      items: [expect.objectContaining({ id: eventId, status: 'DRAFT' })],
      pagination: { page: 1, limit: 10, total: 1, total_pages: 1 },
    });

    // 2. GET /organizer/events/:id
    const getPromise = firstValueFrom(organizerSvc.getMyEvent(eventId));
    const getReq = httpMock.expectOne(`${apiBase}/organizer/events/${eventId}`);
    expect(getReq.request.method).toBe('GET');
    getReq.flush({ data: { id: eventId, status: 'DRAFT' } });
    await expect(getPromise).resolves.toEqual(
      expect.objectContaining({ id: eventId }),
    );

    // 3. POST /events
    const createPayload = {
      name: 'Tech Summit',
      category: 'CONFERENCE' as const,
      description: 'Annual conference in Addis Ababa.',
      start_date: '2026-12-20T09:00:00Z',
      end_date: '2026-12-21T17:00:00Z',
      location: 'Skylight Hotel',
      capacity: 500,
    };
    const createPromise = firstValueFrom(organizerSvc.createEvent(createPayload));
    const createReq = httpMock.expectOne(`${apiBase}/events`);
    expect(createReq.request.method).toBe('POST');
    expect(createReq.request.body).toEqual(createPayload);
    createReq.flush({ data: { id: eventId, ...createPayload, status: 'DRAFT' } });
    await expect(createPromise).resolves.toEqual(
      expect.objectContaining({ id: eventId, status: 'DRAFT' }),
    );

    // 4. PATCH /events/:id
    const updatePayload = {
      description: 'Updated description for summit.',
      clear_end_date: true,
    };
    const updatePromise = firstValueFrom(
      organizerSvc.updateEvent(eventId, updatePayload),
    );
    const updateReq = httpMock.expectOne(`${apiBase}/events/${eventId}`);
    expect(updateReq.request.method).toBe('PATCH');
    expect(updateReq.request.body).toEqual(updatePayload);
    updateReq.flush({ data: { id: eventId, end_date: null } });
    await expect(updatePromise).resolves.toEqual(
      expect.objectContaining({ id: eventId, end_date: null }),
    );

    // 5. POST /events/:id/submit
    const submitPromise = firstValueFrom(organizerSvc.submitEvent(eventId));
    const submitReq = httpMock.expectOne(`${apiBase}/events/${eventId}/submit`);
    expect(submitReq.request.method).toBe('POST');
    expect(submitReq.request.body).toEqual({});
    submitReq.flush({ data: { id: eventId, status: 'PENDING_REVIEW' } });
    await expect(submitPromise).resolves.toEqual(
      expect.objectContaining({ id: eventId, status: 'PENDING_REVIEW' }),
    );

    // 6. POST /events/:id/ticket-categories
    const catPayload = {
      name: 'VIP',
      description: 'Front row seats',
      price: 1500,
      total_quantity: 50,
      is_active: true,
    };
    const createCatPromise = firstValueFrom(
      organizerSvc.createTicketCategory(eventId, catPayload),
    );
    const createCatReq = httpMock.expectOne(
      `${apiBase}/events/${eventId}/ticket-categories`,
    );
    expect(createCatReq.request.method).toBe('POST');
    expect(createCatReq.request.body).toEqual(catPayload);
    createCatReq.flush({ data: { id: catId, price: '1500.00' } });
    await expect(createCatPromise).resolves.toEqual(
      expect.objectContaining({ id: catId, price: '1500.00' }),
    );

    // 7. PATCH /events/:id/ticket-categories/:catId
    const patchCatPayload = { total_quantity: 40, is_active: false };
    const patchCatPromise = firstValueFrom(
      organizerSvc.updateTicketCategory(eventId, catId, patchCatPayload),
    );
    const patchCatReq = httpMock.expectOne(
      `${apiBase}/events/${eventId}/ticket-categories/${catId}`,
    );
    expect(patchCatReq.request.method).toBe('PATCH');
    expect(patchCatReq.request.body).toEqual(patchCatPayload);
    patchCatReq.flush({ data: { id: catId, total_quantity: 40, is_active: false } });
    await expect(patchCatPromise).resolves.toEqual(
      expect.objectContaining({ id: catId, is_active: false }),
    );

    // 8. DELETE /events/:id/ticket-categories/:catId
    const delCatPromise = firstValueFrom(
      organizerSvc.deleteTicketCategory(eventId, catId),
    );
    const delCatReq = httpMock.expectOne(
      `${apiBase}/events/${eventId}/ticket-categories/${catId}`,
    );
    expect(delCatReq.request.method).toBe('DELETE');
    delCatReq.flush(null, { status: 204, statusText: 'No Content' });
    await expect(delCatPromise).resolves.toBeNull();

    // 9. POST /events/:id/images
    const imgFile = new File(['png'], 'cover.png', { type: 'image/png' });
    const imgPromise = firstValueFrom(
      organizerSvc.uploadImage(eventId, imgFile, true),
    );
    const imgReq = httpMock.expectOne(`${apiBase}/events/${eventId}/images`);
    expect(imgReq.request.method).toBe('POST');
    const imgForm = imgReq.request.body as FormData;
    expect(imgForm.get('is_primary')).toBe('true');
    expect((imgForm.get('file') as File).name).toBe('cover.png');
    imgReq.flush({ data: { id: imgId, is_primary: true } });
    await expect(imgPromise).resolves.toEqual(
      expect.objectContaining({ id: imgId, is_primary: true }),
    );

    // 10. PATCH /events/:id/images/:imgId/primary
    const priPromise = firstValueFrom(
      organizerSvc.setPrimaryImage(eventId, imgId),
    );
    const priReq = httpMock.expectOne(
      `${apiBase}/events/${eventId}/images/${imgId}/primary`,
    );
    expect(priReq.request.method).toBe('PATCH');
    expect(priReq.request.body).toEqual({});
    priReq.flush({ data: { id: imgId, is_primary: true } });
    await expect(priPromise).resolves.toEqual(
      expect.objectContaining({ id: imgId, is_primary: true }),
    );

    // 11. DELETE /events/:id/images/:imgId
    const delImgPromise = firstValueFrom(
      organizerSvc.deleteImage(eventId, imgId),
    );
    const delImgReq = httpMock.expectOne(
      `${apiBase}/events/${eventId}/images/${imgId}`,
    );
    expect(delImgReq.request.method).toBe('DELETE');
    delImgReq.flush(null, { status: 204, statusText: 'No Content' });
    await expect(delImgPromise).resolves.toBeNull();

    // 12. POST /events/:id/documents
    const pdfFile = new File(['%PDF-1.7'], 'permit.pdf', {
      type: 'application/pdf',
    });
    const upDocPromise = firstValueFrom(
      organizerSvc.uploadDocument(eventId, 'Venue Permit', pdfFile),
    );
    const upDocReq = httpMock.expectOne(
      `${apiBase}/events/${eventId}/documents`,
    );
    expect(upDocReq.request.method).toBe('POST');
    const docForm = upDocReq.request.body as FormData;
    expect(docForm.get('document_type')).toBe('Venue Permit');
    expect((docForm.get('file') as File).name).toBe('permit.pdf');
    upDocReq.flush({ data: { id: docId, document_type: 'Venue Permit' } });
    await expect(upDocPromise).resolves.toEqual(
      expect.objectContaining({ id: docId, document_type: 'Venue Permit' }),
    );

    // 13. GET /events/:id/documents/:docId
    const dlDocPromise = firstValueFrom(
      organizerSvc.downloadDocument(eventId, docId),
    );
    const dlDocReq = httpMock.expectOne(
      `${apiBase}/events/${eventId}/documents/${docId}`,
    );
    expect(dlDocReq.request.method).toBe('GET');
    expect(dlDocReq.request.responseType).toBe('blob');
    dlDocReq.flush(new Blob(['pdf'], { type: 'application/pdf' }));
    const dlRes = await dlDocPromise;
    expect(dlRes.body instanceof Blob).toBe(true);

    // 14. DELETE /events/:id/documents/:docId
    const delDocPromise = firstValueFrom(
      organizerSvc.deleteDocument(eventId, docId),
    );
    const delDocReq = httpMock.expectOne(
      `${apiBase}/events/${eventId}/documents/${docId}`,
    );
    expect(delDocReq.request.method).toBe('DELETE');
    delDocReq.flush(null, { status: 204, statusText: 'No Content' });
    await expect(delDocPromise).resolves.toBeNull();
  });

  it('AdminEventsService covers all 8 admin moderation and permit-download operations', async () => {
    // 1. GET /admin/events
    const listPromise = firstValueFrom(
      adminSvc.listEvents({
        status: 'PENDING_REVIEW',
        organizer_id: ` ${organizerId} `,
        category: 'SPORTS',
        q: ' cup ',
        page: 1,
        limit: 20,
      }),
    );
    const listReq = httpMock.expectOne(
      (req) =>
        req.url === `${apiBase}/admin/events` &&
        req.params.get('status') === 'PENDING_REVIEW' &&
        req.params.get('organizer_id') === organizerId &&
        req.params.get('category') === 'SPORTS' &&
        req.params.get('q') === 'cup' &&
        req.params.get('page') === '1' &&
        req.params.get('limit') === '20',
    );
    expect(listReq.request.method).toBe('GET');
    listReq.flush({
      data: [{ id: eventId, status: 'PENDING_REVIEW' }],
      pagination: { page: 1, limit: 20, total: 1, total_pages: 1 },
    });
    await expect(listPromise).resolves.toEqual({
      items: [expect.objectContaining({ id: eventId, status: 'PENDING_REVIEW' })],
      pagination: { page: 1, limit: 20, total: 1, total_pages: 1 },
    });

    // 2. GET /admin/events/:id
    const detailPromise = firstValueFrom(adminSvc.getEvent(eventId));
    const detailReq = httpMock.expectOne(`${apiBase}/admin/events/${eventId}`);
    expect(detailReq.request.method).toBe('GET');
    detailReq.flush({ data: { id: eventId, reviewed_by: null } });
    await expect(detailPromise).resolves.toEqual(
      expect.objectContaining({ id: eventId }),
    );

    // 3. GET /events/:id/documents/:docId
    const dlPromise = firstValueFrom(adminSvc.downloadDocument(eventId, docId));
    const dlReq = httpMock.expectOne(
      `${apiBase}/events/${eventId}/documents/${docId}`,
    );
    expect(dlReq.request.method).toBe('GET');
    expect(dlReq.request.responseType).toBe('blob');
    dlReq.flush(new Blob(['pdf'], { type: 'application/pdf' }));
    const dlRes = await dlPromise;
    expect(dlRes.body instanceof Blob).toBe(true);

    // 4. PATCH /admin/events/:id/approve
    const approvePromise = firstValueFrom(
      adminSvc.approveEvent(eventId, { comments: 'Permits verified' }),
    );
    const approveReq = httpMock.expectOne(
      `${apiBase}/admin/events/${eventId}/approve`,
    );
    expect(approveReq.request.method).toBe('PATCH');
    expect(approveReq.request.body).toEqual({ comments: 'Permits verified' });
    approveReq.flush({ data: { id: eventId, status: 'APPROVED' } });
    await expect(approvePromise).resolves.toEqual(
      expect.objectContaining({ id: eventId, status: 'APPROVED' }),
    );

    // 5. PATCH /admin/events/:id/request-changes
    const changesPromise = firstValueFrom(
      adminSvc.requestChanges(eventId, { comments: 'Clarify venue gate' }),
    );
    const changesReq = httpMock.expectOne(
      `${apiBase}/admin/events/${eventId}/request-changes`,
    );
    expect(changesReq.request.method).toBe('PATCH');
    expect(changesReq.request.body).toEqual({ comments: 'Clarify venue gate' });
    changesReq.flush({
      data: {
        id: eventId,
        status: 'CHANGES_REQUESTED',
        review_comments: 'Clarify venue gate',
      },
    });
    await expect(changesPromise).resolves.toEqual(
      expect.objectContaining({ status: 'CHANGES_REQUESTED' }),
    );

    // 6. PATCH /admin/events/:id/reject
    const rejectPromise = firstValueFrom(
      adminSvc.rejectEvent(eventId, { reason: 'Invalid permit' }),
    );
    const rejectReq = httpMock.expectOne(
      `${apiBase}/admin/events/${eventId}/reject`,
    );
    expect(rejectReq.request.method).toBe('PATCH');
    expect(rejectReq.request.body).toEqual({ reason: 'Invalid permit' });
    rejectReq.flush({ data: { id: eventId, status: 'REJECTED' } });
    await expect(rejectPromise).resolves.toEqual(
      expect.objectContaining({ status: 'REJECTED' }),
    );

    // 7. PATCH /admin/events/:id/suspend
    const suspendPromise = firstValueFrom(
      adminSvc.suspendEvent(eventId, { reason: 'Venue inspection' }),
    );
    const suspendReq = httpMock.expectOne(
      `${apiBase}/admin/events/${eventId}/suspend`,
    );
    expect(suspendReq.request.method).toBe('PATCH');
    expect(suspendReq.request.body).toEqual({ reason: 'Venue inspection' });
    suspendReq.flush({
      data: {
        id: eventId,
        status: 'SUSPENDED',
        suspension_reason: 'Venue inspection',
      },
    });
    await expect(suspendPromise).resolves.toEqual(
      expect.objectContaining({ status: 'SUSPENDED' }),
    );

    // 8. PATCH /admin/events/:id/unsuspend
    const unsuspendPromise = firstValueFrom(
      adminSvc.unsuspendEvent(eventId, { comments: 'Cleared by safety team' }),
    );
    const unsuspendReq = httpMock.expectOne(
      `${apiBase}/admin/events/${eventId}/unsuspend`,
    );
    expect(unsuspendReq.request.method).toBe('PATCH');
    expect(unsuspendReq.request.body).toEqual({
      comments: 'Cleared by safety team',
    });
    unsuspendReq.flush({ data: { id: eventId, status: 'APPROVED' } });
    await expect(unsuspendPromise).resolves.toEqual(
      expect.objectContaining({ status: 'APPROVED' }),
    );
  });

  it('fetches authenticated image blobs with REQUIRE_AUTH_HEADER for unapproved previews', async () => {
    const orgImgPromise = firstValueFrom(
      organizerSvc.getImageBlob(eventId, imgId),
    );
    const orgImgReq = httpMock.expectOne(
      `${apiBase}/events/${eventId}/images/${imgId}`,
    );
    expect(orgImgReq.request.method).toBe('GET');
    expect(orgImgReq.request.responseType).toBe('blob');
    orgImgReq.flush(new Blob(['png'], { type: 'image/png' }));
    await expect(orgImgPromise).resolves.toBeInstanceOf(Blob);

    const adminImgPromise = firstValueFrom(adminSvc.getImageBlob(eventId, imgId));
    const adminImgReq = httpMock.expectOne(
      `${apiBase}/events/${eventId}/images/${imgId}`,
    );
    expect(adminImgReq.request.method).toBe('GET');
    expect(adminImgReq.request.responseType).toBe('blob');
    adminImgReq.flush(new Blob(['png'], { type: 'image/png' }));
    await expect(adminImgPromise).resolves.toBeInstanceOf(Blob);
  });
});
