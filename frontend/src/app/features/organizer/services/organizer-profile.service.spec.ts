import { provideHttpClient } from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
} from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { firstValueFrom } from 'rxjs';

import { environment } from '../../../../environments/environment';
import { SKIP_GLOBAL_ERROR_TOAST } from '../../../core/interceptors/http-context.tokens';
import { OrganizerProfile } from '../../../core/models/organizer.model';
import { OrganizerProfileService } from './organizer-profile.service';

describe('OrganizerProfileService', () => {
  let service: OrganizerProfileService;
  let httpMock: HttpTestingController;

  const apiBase = environment.apiBaseUrl;
  const mockProfile: OrganizerProfile = {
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
    document_count: 0,
  };

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });

    service = TestBed.inject(OrganizerProfileService);
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.verify();
  });

  it('suppresses global error toast on 404 first-time profile check', async () => {
    const p = firstValueFrom(service.getMyProfile());
    const req = httpMock.expectOne(`${apiBase}/organizers/me`);
    expect(req.request.context.get(SKIP_GLOBAL_ERROR_TOAST)).toBe(true);
    req.flush(
      {
        error: {
          code: 'ORGANIZER_PROFILE_NOT_FOUND',
          message: 'Organizer profile not found',
        },
      },
      { status: 404, statusText: 'Not Found' },
    );

    await expect(p).rejects.toBeTruthy();
  });

  it('creates and updates organizer profile via POST and PUT', async () => {
    const createPromise = firstValueFrom(
      service.createProfile({
        organization_name: 'Abebe Events PLC',
        contact_email: 'contact@abebeevents.et',
        contact_phone: '+251911456789',
      }),
    );
    const createReq = httpMock.expectOne(`${apiBase}/organizers`);
    expect(createReq.request.method).toBe('POST');
    createReq.flush({ data: mockProfile });
    await expect(createPromise).resolves.toEqual(mockProfile);

    const updatePromise = firstValueFrom(
      service.updateProfile({
        organization_name: 'Abebe Events & Media PLC',
        contact_email: 'contact@abebeevents.et',
        contact_phone: '+251911456789',
      }),
    );
    const updateReq = httpMock.expectOne(`${apiBase}/organizers/me`);
    expect(updateReq.request.method).toBe('PUT');
    updateReq.flush({
      data: { ...mockProfile, organization_name: 'Abebe Events & Media PLC' },
    });
    const updated = await updatePromise;
    expect(updated.organization_name).toBe('Abebe Events & Media PLC');
  });

  it('uploads multipart FormData, downloads Blob, and deletes documents', async () => {
    const file = new File(['%PDF-1.7\n'], 'license.pdf', {
      type: 'application/pdf',
    });
    const uploadPromise = firstValueFrom(
      service.uploadDocument('Commercial Registration License', file),
    );
    const uploadReq = httpMock.expectOne(`${apiBase}/organizers/me/documents`);
    expect(uploadReq.request.method).toBe('POST');
    expect(uploadReq.request.body instanceof FormData).toBe(true);
    const fd = uploadReq.request.body as FormData;
    expect(fd.get('document_type')).toBe('Commercial Registration License');
    expect((fd.get('file') as File).name).toBe('license.pdf');

    const docId = '33333333-3333-3333-3333-333333333333';
    uploadReq.flush({
      data: {
        id: docId,
        organizer_id: mockProfile.id,
        document_type: 'Commercial Registration License',
        file_name: 'license.pdf',
        mime_type: 'application/pdf',
        file_size: 9,
        uploaded_at: '2026-12-09T11:00:00Z',
      },
    });
    const doc = await uploadPromise;
    expect(doc.id).toBe(docId);

    const downloadPromise = firstValueFrom(service.downloadDocument(docId));
    const dlReq = httpMock.expectOne(
      `${apiBase}/organizers/me/documents/${docId}`,
    );
    expect(dlReq.request.responseType).toBe('blob');
    dlReq.flush(new Blob(['%PDF-1.7\n'], { type: 'application/pdf' }));
    const dlRes = await downloadPromise;
    expect(dlRes.body instanceof Blob).toBe(true);

    const delPromise = firstValueFrom(service.deleteDocument(docId));
    const delReq = httpMock.expectOne(
      `${apiBase}/organizers/me/documents/${docId}`,
    );
    expect(delReq.request.method).toBe('DELETE');
    delReq.flush(null, { status: 204, statusText: 'No Content' });
    await expect(delPromise).resolves.toBeNull();
  });
});
