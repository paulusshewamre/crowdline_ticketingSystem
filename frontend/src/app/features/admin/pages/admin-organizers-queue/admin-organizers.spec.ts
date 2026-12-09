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
import { BehaviorSubject } from 'rxjs';
import { vi } from 'vitest';

import { environment } from '../../../../../environments/environment';
import { OrganizerProfile } from '../../../../core/models/organizer.model';
import { AdminOrganizerReviewPage } from '../admin-organizer-review/admin-organizer-review-page';
import { AdminOrganizersPage } from './admin-organizers-page';

describe('Admin Organizer Queue & Review Detail Pages (Stage C4)', () => {
  let httpMock: HttpTestingController;
  const apiBase = environment.apiBaseUrl;

  const sampleOrganizer: OrganizerProfile = {
    id: '22222222-2222-2222-2222-222222222222',
    user_id: '11111111-1111-1111-1111-111111111111',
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
    documents: [
      {
        id: '33333333-3333-3333-3333-333333333333',
        organizer_id: '22222222-2222-2222-2222-222222222222',
        document_type: 'Commercial Registration License',
        file_name: 'commercial-license.pdf',
        mime_type: 'application/pdf',
        file_size: 2048,
        uploaded_at: '2026-12-09T10:15:00Z',
      },
    ],
    document_count: 1,
    owner: {
      id: '11111111-1111-1111-1111-111111111111',
      full_name: 'Dawit Mekonnen',
      email: 'dawit@abebeevents.et',
    },
  };

  afterEach(() => {
    vi.restoreAllMocks();
    httpMock.verify();
  });

  describe('AdminOrganizersPage (/admin/organizers)', () => {
    beforeEach(async () => {
      await TestBed.configureTestingModule({
        imports: [AdminOrganizersPage],
        providers: [
          provideRouter([]),
          provideHttpClient(),
          provideHttpClientTesting(),
        ],
      }).compileComponents();

      httpMock = TestBed.inject(HttpTestingController);
    });

    it('renders organizer applications table and filters by status tab and search query', () => {
      const fixture = TestBed.createComponent(AdminOrganizersPage);
      fixture.detectChanges();

      const initialReq = httpMock.expectOne(
        (r) =>
          r.url === `${apiBase}/admin/organizers` &&
          r.params.get('page') === '1' &&
          r.params.get('limit') === '20',
      );
      initialReq.flush({
        data: [sampleOrganizer],
        pagination: { page: 1, limit: 20, total: 1, total_pages: 1 },
      });
      fixture.detectChanges();

      const host = fixture.nativeElement as HTMLElement;
      expect(host.textContent).toContain('Abebe Events PLC');
      expect(host.textContent).toContain('Dawit Mekonnen');
      expect(host.textContent).toContain('ET-AA-CR-2026-88412');

      // Filter by PENDING tab
      const pendingTab = host.querySelector(
        '[data-testid="status-tab-PENDING"]',
      ) as HTMLButtonElement;
      pendingTab.click();
      fixture.detectChanges();

      const filteredReq = httpMock.expectOne(
        (r) =>
          r.url === `${apiBase}/admin/organizers` &&
          r.params.get('status') === 'PENDING',
      );
      filteredReq.flush({
        data: [sampleOrganizer],
        pagination: { page: 1, limit: 20, total: 1, total_pages: 1 },
      });
      fixture.detectChanges();

      // Search query
      const searchInput = host.querySelector(
        '#organizer-search',
      ) as HTMLInputElement;
      searchInput.value = 'Abebe';
      searchInput.dispatchEvent(new Event('input'));
      fixture.detectChanges();

      const searchBtn = host.querySelector(
        '[data-testid="search-submit-btn"]',
      ) as HTMLButtonElement;
      searchBtn.click();

      const searchReq = httpMock.expectOne(
        (r) =>
          r.url === `${apiBase}/admin/organizers` &&
          r.params.get('status') === 'PENDING' &&
          r.params.get('q') === 'Abebe',
      );
      searchReq.flush({
        data: [],
        pagination: { page: 1, limit: 20, total: 0, total_pages: 1 },
      });
      fixture.detectChanges();

      expect(host.textContent).toContain('No organizer applications found');
    });
  });

  describe('AdminOrganizerReviewPage (/admin/organizers/:id)', () => {
    let paramMap$: BehaviorSubject<ReturnType<typeof convertToParamMap>>;

    beforeEach(async () => {
      paramMap$ = new BehaviorSubject(
        convertToParamMap({ id: sampleOrganizer.id }),
      );

      await TestBed.configureTestingModule({
        imports: [AdminOrganizerReviewPage],
        providers: [
          provideRouter([]),
          provideHttpClient(),
          provideHttpClientTesting(),
          {
            provide: ActivatedRoute,
            useValue: { paramMap: paramMap$.asObservable() },
          },
        ],
      }).compileComponents();

      httpMock = TestBed.inject(HttpTestingController);
    });

    it('downloads private legal document Blob and approves pending organizer with comments', () => {
      const fixture = TestBed.createComponent(AdminOrganizerReviewPage);
      fixture.detectChanges();

      httpMock
        .expectOne(`${apiBase}/admin/organizers/${sampleOrganizer.id}`)
        .flush({ data: sampleOrganizer });
      fixture.detectChanges();

      const host = fixture.nativeElement as HTMLElement;
      expect(host.textContent).toContain('Abebe Events PLC');
      expect(host.textContent).toContain('commercial-license.pdf');

      // 1. Download legal document Blob
      const createUrlSpy = vi
        .spyOn(URL, 'createObjectURL')
        .mockReturnValue('blob:admin-doc-url');
      vi.spyOn(URL, 'revokeObjectURL').mockImplementation(() => {});

      const dlBtn = host.querySelector(
        'button[aria-label="Download commercial-license.pdf"]',
      ) as HTMLButtonElement;
      dlBtn.click();

      const dlReq = httpMock.expectOne(
        `${apiBase}/admin/organizers/${sampleOrganizer.id}/documents/33333333-3333-3333-3333-333333333333`,
      );
      expect(dlReq.request.responseType).toBe('blob');
      dlReq.flush(new Blob(['%PDF-1.7\n'], { type: 'application/pdf' }));
      expect(createUrlSpy).toHaveBeenCalled();

      // 2. Open Approve modal, enter optional comments, and confirm
      const openApproveBtn = host.querySelector(
        '[data-testid="open-approve-modal-btn"]',
      ) as HTMLButtonElement;
      openApproveBtn.click();
      fixture.detectChanges();

      const commentsInput = host.querySelector(
        '#approve-comments',
      ) as HTMLTextAreaElement;
      commentsInput.value = 'License and TIN verified.';
      commentsInput.dispatchEvent(new Event('input'));
      fixture.detectChanges();

      const confirmApproveBtn = host.querySelector(
        '[data-testid="confirm-approve-btn"]',
      ) as HTMLButtonElement;
      confirmApproveBtn.click();

      const approveReq = httpMock.expectOne(
        `${apiBase}/admin/organizers/${sampleOrganizer.id}/approve`,
      );
      expect(approveReq.request.method).toBe('PATCH');
      expect(approveReq.request.body).toEqual({
        comments: 'License and TIN verified.',
      });
      approveReq.flush({
        data: {
          ...sampleOrganizer,
          approval_status: 'APPROVED',
          reviewed_at: '2026-12-09T13:00:00Z',
        },
      });
      fixture.detectChanges();

      expect(
        host.querySelector('[data-testid="decision-summary-approved"]'),
      ).toBeTruthy();
      expect(
        host.querySelector('[data-testid="open-approve-modal-btn"]'),
      ).toBeNull();
    });

    it('requires mandatory reason (>= 3 chars) to reject and supports Escape closing', async () => {
      const fixture = TestBed.createComponent(AdminOrganizerReviewPage);
      fixture.detectChanges();

      httpMock
        .expectOne(`${apiBase}/admin/organizers/${sampleOrganizer.id}`)
        .flush({ data: sampleOrganizer });
      fixture.detectChanges();

      const host = fixture.nativeElement as HTMLElement;
      const openRejectBtn = host.querySelector(
        '[data-testid="open-reject-modal-btn"]',
      ) as HTMLButtonElement;
      openRejectBtn.focus();
      openRejectBtn.click();
      fixture.detectChanges();
      await Promise.resolve();

      const dialog = host.querySelector('[role="dialog"]') as HTMLElement;
      expect(dialog).toBeTruthy();

      const confirmRejectBtn = host.querySelector(
        '[data-testid="confirm-reject-btn"]',
      ) as HTMLButtonElement;
      expect(confirmRejectBtn.disabled).toBe(true);

      // Escape closes modal
      dialog.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }),
      );
      fixture.detectChanges();
      expect(host.querySelector('[role="dialog"]')).toBeNull();

      // Re-open and submit valid rejection reason
      openRejectBtn.click();
      fixture.detectChanges();

      const reasonInput = host.querySelector(
        '#reject-reason',
      ) as HTMLTextAreaElement;
      reasonInput.value = 'TIN certificate is expired.';
      reasonInput.dispatchEvent(new Event('input'));
      fixture.detectChanges();

      const enabledRejectBtn = host.querySelector(
        '[data-testid="confirm-reject-btn"]',
      ) as HTMLButtonElement;
      expect(enabledRejectBtn.disabled).toBe(false);
      enabledRejectBtn.click();

      const rejectReq = httpMock.expectOne(
        `${apiBase}/admin/organizers/${sampleOrganizer.id}/reject`,
      );
      expect(rejectReq.request.method).toBe('PATCH');
      expect(rejectReq.request.body).toEqual({
        reason: 'TIN certificate is expired.',
      });
      rejectReq.flush({
        data: {
          ...sampleOrganizer,
          approval_status: 'REJECTED',
          rejection_reason: 'TIN certificate is expired.',
        },
      });
      fixture.detectChanges();

      const summary = host.querySelector(
        '[data-testid="decision-summary-rejected"]',
      );
      expect(summary?.textContent).toContain('TIN certificate is expired.');
    });
  });
});
