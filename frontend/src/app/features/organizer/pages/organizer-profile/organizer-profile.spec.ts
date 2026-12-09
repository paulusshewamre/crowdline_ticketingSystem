import { provideHttpClient } from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
} from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import {
  ActivatedRoute,
  convertToParamMap,
  provideRouter,
} from '@angular/router';
import { BehaviorSubject, firstValueFrom } from 'rxjs';
import { vi } from 'vitest';

import { environment } from '../../../../../environments/environment';
import { OrganizerProfile } from '../../../../core/models/organizer.model';
import { User } from '../../../../core/models/user.model';
import { AuthService } from '../../../../core/services/auth.service';
import { OrganizerContextService } from '../../../../core/services/organizer-context.service';
import { OrganizerProfilePage } from './organizer-profile-page';

describe('OrganizerProfilePage (/organizer/profile)', () => {
  let authService: AuthService;
  let organizerContext: OrganizerContextService;
  let httpMock: HttpTestingController;
  let queryParams$: BehaviorSubject<ReturnType<typeof convertToParamMap>>;

  const apiBase = environment.apiBaseUrl;
  const organizerUser: User = {
    id: '11111111-1111-1111-1111-111111111111',
    full_name: 'Dawit Mekonnen',
    email: 'dawit@abebeevents.et',
    phone: '+251911456789',
    role: 'ORGANIZER',
    is_active: true,
    created_at: '2026-12-09T10:00:00Z',
    updated_at: '2026-12-09T10:00:00Z',
  };

  const baseProfile: OrganizerProfile = {
    id: '22222222-2222-2222-2222-222222222222',
    user_id: organizerUser.id,
    organization_name: 'Abebe Events PLC',
    organization_type: 'PLC',
    registration_number: 'ET-AA-CR-2026-88412',
    contact_email: 'info@abebeevents.et',
    contact_phone: '+251911456789',
    address: 'Bole Sub-City, Addis Ababa',
    approval_status: 'PENDING',
    rejection_reason: null,
    reviewed_by: null,
    reviewed_at: null,
    created_at: '2026-12-09T10:00:00Z',
    updated_at: '2026-12-09T10:00:00Z',
    documents: [],
    document_count: 0,
  };

  beforeEach(async () => {
    queryParams$ = new BehaviorSubject(convertToParamMap({}));

    await TestBed.configureTestingModule({
      imports: [OrganizerProfilePage],
      providers: [
        provideRouter([]),
        provideHttpClient(),
        provideHttpClientTesting(),
        {
          provide: ActivatedRoute,
          useValue: { queryParamMap: queryParams$.asObservable() },
        },
      ],
    }).compileComponents();

    authService = TestBed.inject(AuthService);
    organizerContext = TestBed.inject(OrganizerContextService);
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    vi.restoreAllMocks();
    httpMock.verify();
  });

  async function signInOrganizer(): Promise<void> {
    const p = firstValueFrom(
      authService.login({
        email: organizerUser.email,
        password: 'Password123!',
      }),
    );
    httpMock.expectOne(`${apiBase}/auth/login`).flush({
      data: { access_token: 'jwt-org', user: organizerUser },
    });
    await p;
    TestBed.flushEffects();
  }

  it('enters first-time onboarding mode on 404, submits POST /organizers, and syncs OrganizerContextService', async () => {
    await signInOrganizer();
    queryParams$.next(convertToParamMap({ approvalRequired: '1' }));

    const fixture = TestBed.createComponent(OrganizerProfilePage);
    fixture.detectChanges();

    httpMock
      .expectOne(`${apiBase}/organizers/me`)
      .flush(
        { error: { code: 'ORGANIZER_PROFILE_NOT_FOUND', message: 'Not found' } },
        { status: 404, statusText: 'Not Found' },
      );
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    expect(
      host.querySelector('[data-testid="approval-required-notice"]'),
    ).toBeTruthy();
    expect(host.querySelector('[data-testid="onboarding-banner"]')).toBeTruthy();
    expect(
      host.querySelector('[data-testid="upload-onboarding-hint"]'),
    ).toBeTruthy();

    // Fill onboarding form and submit POST /organizers
    const nameInput = host.querySelector('#org-name') as HTMLInputElement;
    const emailInput = host.querySelector('#contact-email') as HTMLInputElement;
    const phoneInput = host.querySelector('#contact-phone') as HTMLInputElement;

    nameInput.value = 'Abebe Events PLC';
    nameInput.dispatchEvent(new Event('input'));
    emailInput.value = 'INFO@AbebeEvents.ET';
    emailInput.dispatchEvent(new Event('input'));
    phoneInput.value = '+251911456789';
    phoneInput.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    const submitBtn = host.querySelector(
      '[data-testid="submit-profile-btn"]',
    ) as HTMLButtonElement;
    submitBtn.click();

    const postReq = httpMock.expectOne(`${apiBase}/organizers`);
    expect(postReq.request.method).toBe('POST');
    expect(postReq.request.body).toMatchObject({
      organization_name: 'Abebe Events PLC',
      contact_email: 'info@abebeevents.et',
      contact_phone: '+251911456789',
    });
    postReq.flush({ data: baseProfile });
    fixture.detectChanges();

    expect(organizerContext.approvalStatus()).toBe('PENDING');
    expect(
      host.querySelector('[data-testid="status-banner-pending"]'),
    ).toBeTruthy();
  });

  it('renders REJECTED banner with rejection_reason and resubmits via PUT /organizers/me', async () => {
    await signInOrganizer();

    const fixture = TestBed.createComponent(OrganizerProfilePage);
    fixture.detectChanges();

    httpMock.expectOne(`${apiBase}/organizers/me`).flush({
      data: {
        ...baseProfile,
        approval_status: 'REJECTED',
        rejection_reason: 'Commercial license scan was cropped.',
      },
    });
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    const alertBanner = host.querySelector(
      '[data-testid="status-banner-rejected"]',
    );
    expect(alertBanner).toBeTruthy();
    expect(alertBanner?.textContent).toContain(
      'Commercial license scan was cropped.',
    );

    const submitBtn = host.querySelector(
      '[data-testid="submit-profile-btn"]',
    ) as HTMLButtonElement;
    expect(submitBtn.textContent).toContain('Update & Resubmit for Approval');

    submitBtn.click();

    const putReq = httpMock.expectOne(`${apiBase}/organizers/me`);
    expect(putReq.request.method).toBe('PUT');
    putReq.flush({
      data: {
        ...baseProfile,
        approval_status: 'PENDING',
        rejection_reason: null,
      },
    });
    fixture.detectChanges();

    expect(organizerContext.approvalStatus()).toBe('PENDING');
    expect(
      host.querySelector('[data-testid="status-banner-pending"]'),
    ).toBeTruthy();
  });

  it('rejects invalid file extensions/sizes client-side, uploads valid PDF, downloads Blob, and deletes document', async () => {
    await signInOrganizer();

    const fixture = TestBed.createComponent(OrganizerProfilePage);
    fixture.detectChanges();

    httpMock.expectOne(`${apiBase}/organizers/me`).flush({
      data: baseProfile,
    });
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    const fileInput = host.querySelector('#file-upload') as HTMLInputElement;

    // 1. Client-side invalid extension (.exe) blocked without HTTP request
    const badFile = new File(['MZ'], 'malware.exe', {
      type: 'application/x-msdownload',
    });
    Object.defineProperty(fileInput, 'files', {
      value: [badFile],
      configurable: true,
    });
    fileInput.dispatchEvent(new Event('change'));
    fixture.detectChanges();

    expect(
      host.querySelector('[data-testid="upload-error-banner"]')?.textContent,
    ).toContain('Unsupported file format');
    httpMock.expectNone(`${apiBase}/organizers/me/documents`);

    // 2. Valid PDF upload -> POST /organizers/me/documents
    const validFile = new File(['%PDF-1.7\n'], 'commercial-license.pdf', {
      type: 'application/pdf',
    });
    Object.defineProperty(fileInput, 'files', {
      value: [validFile],
      configurable: true,
    });
    fileInput.dispatchEvent(new Event('change'));

    const docId = '33333333-3333-3333-3333-333333333333';
    const uploadReq = httpMock.expectOne(`${apiBase}/organizers/me/documents`);
    expect(uploadReq.request.method).toBe('POST');
    uploadReq.flush({
      data: {
        id: docId,
        organizer_id: baseProfile.id,
        document_type: 'Commercial Registration License',
        file_name: 'commercial-license.pdf',
        mime_type: 'application/pdf',
        file_size: 2048,
        uploaded_at: '2026-12-09T12:00:00Z',
      },
    });
    fixture.detectChanges();

    const docsList = host.querySelector(
      '[data-testid="uploaded-documents-list"]',
    );
    expect(docsList?.textContent).toContain('commercial-license.pdf');

    // 3. Authenticated Blob download
    const createUrlSpy = vi
      .spyOn(URL, 'createObjectURL')
      .mockReturnValue('blob:mock-doc-url');
    vi.spyOn(URL, 'revokeObjectURL').mockImplementation(() => {});

    const dlBtn = host.querySelector(
      'button[aria-label="Download commercial-license.pdf"]',
    ) as HTMLButtonElement;
    dlBtn.click();

    const dlReq = httpMock.expectOne(
      `${apiBase}/organizers/me/documents/${docId}`,
    );
    expect(dlReq.request.responseType).toBe('blob');
    dlReq.flush(new Blob(['%PDF-1.7\n'], { type: 'application/pdf' }));
    expect(createUrlSpy).toHaveBeenCalled();

    // 4. Delete document -> DELETE /organizers/me/documents/:docId
    const delBtn = host.querySelector(
      'button[aria-label="Delete commercial-license.pdf"]',
    ) as HTMLButtonElement;
    delBtn.click();

    const delReq = httpMock.expectOne(
      `${apiBase}/organizers/me/documents/${docId}`,
    );
    expect(delReq.request.method).toBe('DELETE');
    delReq.flush(null, { status: 204, statusText: 'No Content' });
    fixture.detectChanges();

    expect(
      host.querySelector('[data-testid="uploaded-documents-list"]'),
    ).toBeNull();
  });

  it('locks form inputs, upload dropzone, and document delete buttons when APPROVED', async () => {
    await signInOrganizer();

    const fixture = TestBed.createComponent(OrganizerProfilePage);
    fixture.detectChanges();

    httpMock.expectOne(`${apiBase}/organizers/me`).flush({
      data: {
        ...baseProfile,
        approval_status: 'APPROVED',
        documents: [
          {
            id: '33333333-3333-3333-3333-333333333333',
            organizer_id: baseProfile.id,
            document_type: 'Commercial Registration License',
            file_name: 'verified-license.pdf',
            mime_type: 'application/pdf',
            file_size: 4096,
            uploaded_at: '2026-12-09T12:00:00Z',
          },
        ],
        document_count: 1,
      },
    });
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    expect(
      host.querySelector('[data-testid="status-banner-approved"]'),
    ).toBeTruthy();

    const nameInput = host.querySelector('#org-name') as HTMLInputElement;
    expect(nameInput.disabled).toBe(true);
    expect(host.querySelector('[data-testid="submit-profile-btn"]')).toBeNull();
    expect(host.querySelector('#file-upload')).toBeNull();
    expect(
      host.querySelector('button[aria-label="Download verified-license.pdf"]'),
    ).toBeTruthy();
    expect(
      host.querySelector('button[aria-label="Delete verified-license.pdf"]'),
    ).toBeNull();
  });
});
