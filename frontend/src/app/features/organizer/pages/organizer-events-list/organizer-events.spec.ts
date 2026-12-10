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
  Router,
} from '@angular/router';
import { BehaviorSubject } from 'rxjs';
import { vi } from 'vitest';

import { environment } from '../../../../../environments/environment';
import { OrganizerEvent } from '../../../../core/models/event.model';
import { OrganizerEventBuilderPage } from '../organizer-event-builder/organizer-event-builder-page';
import { OrganizerEventsListPage } from './organizer-events-list-page';

describe('Organizer Events List & Unified Builder (Stage C4)', () => {
  let httpMock: HttpTestingController;
  const apiBase = environment.apiBaseUrl;
  const eventId = '11111111-1111-1111-1111-111111111111';
  const eventIdB = '99999999-9999-9999-9999-999999999999';

  const baseDraftEvent: OrganizerEvent = {
    id: eventId,
    organizer_id: '22222222-2222-2222-2222-222222222222',
    name: 'Ethio Cultural Night',
    category: 'CONCERT',
    description: 'Traditional and contemporary Ethiopian music showcase.',
    start_date: '2026-12-28T18:00:00Z',
    end_date: null,
    location: 'Ethiopian Skylight Hotel, Addis Ababa',
    capacity: 200,
    status: 'DRAFT',
    review_comments: null,
    reviewed_at: null,
    published_at: null,
    suspended_at: null,
    suspension_reason: null,
    allocated_quantity: 0,
    has_sales_or_holds: false,
    ticket_categories: [],
    images: [],
    documents: [],
    created_at: '2026-12-10T10:00:00Z',
    updated_at: '2026-12-10T10:00:00Z',
  };

  beforeEach(() => {
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {});
  });

  afterEach(() => {
    vi.restoreAllMocks();
    httpMock.verify();
  });

  it('OrganizerEventsListPage filters by status tab, searches, and paginates', async () => {
    TestBed.resetTestingModule();
    await TestBed.configureTestingModule({
      imports: [OrganizerEventsListPage],
      providers: [
        provideRouter([]),
        provideHttpClient(),
        provideHttpClientTesting(),
      ],
    }).compileComponents();
    httpMock = TestBed.inject(HttpTestingController);

    const fixture = TestBed.createComponent(OrganizerEventsListPage);
    fixture.detectChanges();

    httpMock.expectOne(`${apiBase}/organizer/events?page=1&limit=20`).flush({
      data: [
        {
          ...baseDraftEvent,
          status: 'CHANGES_REQUESTED',
          review_comments: 'Please clarify VIP gate entry schedule.',
        },
      ],
      pagination: { page: 1, limit: 20, total: 25, total_pages: 2 },
    });
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    expect(host.textContent).toContain('Ethio Cultural Night');
    expect(host.textContent).toContain('Please clarify VIP gate entry schedule.');

    // Paginate to Page 2
    const nextBtn = host.querySelector(
      '[data-testid="org-events-next-page-btn"]',
    ) as HTMLButtonElement;
    expect(nextBtn.disabled).toBe(false);
    nextBtn.click();
    fixture.detectChanges();

    httpMock.expectOne(`${apiBase}/organizer/events?page=2&limit=20`).flush({
      data: [baseDraftEvent],
      pagination: { page: 2, limit: 20, total: 25, total_pages: 2 },
    });
    fixture.detectChanges();
    expect(host.textContent).toContain('Page 2 of 2');

    // Filter by APPROVED tab -> resets to page 1
    const approvedTab = host.querySelector(
      '[data-testid="org-events-tab-APPROVED"]',
    ) as HTMLButtonElement;
    approvedTab.click();
    fixture.detectChanges();

    httpMock
      .expectOne(`${apiBase}/organizer/events?status=APPROVED&page=1&limit=20`)
      .flush({
        data: [],
        pagination: { page: 1, limit: 20, total: 0, total_pages: 0 },
      });
    fixture.detectChanges();

    expect(host.textContent).toContain('No events found');
  });

  it('OrganizerEventBuilderPage creates a new draft event and navigates to edit view', async () => {
    const paramMap$ = new BehaviorSubject(convertToParamMap({}));

    TestBed.resetTestingModule();
    await TestBed.configureTestingModule({
      imports: [OrganizerEventBuilderPage],
      providers: [
        provideRouter([]),
        provideHttpClient(),
        provideHttpClientTesting(),
        {
          provide: ActivatedRoute,
          useValue: {
            get snapshot() {
              return { paramMap: paramMap$.value };
            },
            paramMap: paramMap$.asObservable(),
          },
        },
      ],
    }).compileComponents();
    httpMock = TestBed.inject(HttpTestingController);
    const router = TestBed.inject(Router);
    const navSpy = vi.spyOn(router, 'navigate').mockResolvedValue(true);

    const fixture = TestBed.createComponent(OrganizerEventBuilderPage);
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    const setInput = (selector: string, val: string) => {
      const el = host.querySelector(selector) as HTMLInputElement | HTMLTextAreaElement;
      el.value = val;
      el.dispatchEvent(new Event('input'));
    };

    setInput('#ev-name', 'Addis Innovation Summit');
    setInput('#ev-start-date', '2026-12-30T09:00');
    setInput('#ev-location', 'Science Museum Hall, Addis Ababa');
    setInput('#ev-capacity', '300');
    setInput('#ev-description', 'Annual Ethiopian technology and startup conference.');
    fixture.detectChanges();

    (
      host.querySelector('[data-testid="save-event-details-btn"]') as HTMLButtonElement
    ).click();
    fixture.detectChanges();

    const createReq = httpMock.expectOne(`${apiBase}/events`);
    expect(createReq.request.method).toBe('POST');
    expect(createReq.request.body.name).toBe('Addis Innovation Summit');
    createReq.flush({
      data: {
        ...baseDraftEvent,
        id: eventId,
        name: 'Addis Innovation Summit',
        capacity: 300,
      },
    });
    fixture.detectChanges();

    expect(navSpy).toHaveBeenCalledWith(['/organizer/events', eventId, 'edit']);
  });

  it('OrganizerEventBuilderPage enforces readiness checklist, manages categories/media/permits, and submits for review', async () => {
    const paramMap$ = new BehaviorSubject(convertToParamMap({ id: eventId }));

    TestBed.resetTestingModule();
    await TestBed.configureTestingModule({
      imports: [OrganizerEventBuilderPage],
      providers: [
        provideRouter([]),
        provideHttpClient(),
        provideHttpClientTesting(),
        {
          provide: ActivatedRoute,
          useValue: {
            get snapshot() {
              return { paramMap: paramMap$.value };
            },
            paramMap: paramMap$.asObservable(),
          },
        },
      ],
    }).compileComponents();
    httpMock = TestBed.inject(HttpTestingController);

    const fixture = TestBed.createComponent(OrganizerEventBuilderPage);
    fixture.detectChanges();

    const catId = '33333333-3333-3333-3333-333333333333';
    const withCategory: OrganizerEvent = {
      ...baseDraftEvent,
      allocated_quantity: 50,
      ticket_categories: [
        {
          id: catId,
          event_id: eventId,
          name: 'General Admission',
          description: 'Main hall access',
          price: '800.00',
          currency: 'ETB',
          total_quantity: 50,
          sold_quantity: 0,
          reserved_quantity: 0,
          available_quantity: 50,
          is_active: true,
          created_at: '2026-12-10T10:05:00Z',
          updated_at: '2026-12-10T10:05:00Z',
        },
      ],
    };

    httpMock.expectOne(`${apiBase}/organizer/events/${eventId}`).flush({
      data: withCategory,
    });
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    const submitBtn = host.querySelector(
      '[data-testid="submit-event-review-btn"]',
    ) as HTMLButtonElement;
    // Disabled until at least 1 legal permit document is uploaded
    expect(submitBtn.disabled).toBe(true);

    // Switch to Promotional Images tab and upload PNG
    (
      host.querySelector('[data-testid="builder-tab-images"]') as HTMLButtonElement
    ).click();
    fixture.detectChanges();

    const imgInput = host.querySelector(
      '[data-testid="event-image-file-input"]',
    ) as HTMLInputElement;
    const pngFile = new File(['png'], 'poster.png', { type: 'image/png' });
    Object.defineProperty(imgInput, 'files', { value: [pngFile] });
    imgInput.dispatchEvent(new Event('change'));
    fixture.detectChanges();

    const imgUploadReq = httpMock.expectOne(`${apiBase}/events/${eventId}/images`);
    expect(imgUploadReq.request.method).toBe('POST');
    imgUploadReq.flush({
      data: {
        id: '55555555-5555-5555-5555-555555555555',
        event_id: eventId,
        file_name: 'poster.png',
        mime_type: 'image/png',
        file_size: 3,
        is_primary: true,
        url: `/api/v1/events/${eventId}/images/55555555-5555-5555-5555-555555555555`,
        uploaded_at: '2026-12-10T10:08:00Z',
      },
    });
    httpMock.expectOne(`${apiBase}/organizer/events/${eventId}`).flush({
      data: withCategory,
    });
    fixture.detectChanges();

    // Switch to Legal Permits tab and upload PDF
    (
      host.querySelector('[data-testid="builder-tab-documents"]') as HTMLButtonElement
    ).click();
    fixture.detectChanges();

    const fileInput = host.querySelector(
      '[data-testid="event-doc-file-input"]',
    ) as HTMLInputElement;
    const pdfFile = new File(['%PDF-1.7\n'], 'permit.pdf', {
      type: 'application/pdf',
    });
    Object.defineProperty(fileInput, 'files', { value: [pdfFile] });
    fileInput.dispatchEvent(new Event('change'));
    fixture.detectChanges();

    const uploadReq = httpMock.expectOne(`${apiBase}/events/${eventId}/documents`);
    expect(uploadReq.request.method).toBe('POST');
    uploadReq.flush({
      data: {
        id: '44444444-4444-4444-4444-444444444444',
        event_id: eventId,
        document_type: 'Event Permit',
        file_name: 'permit.pdf',
        mime_type: 'application/pdf',
        file_size: 9,
        uploaded_at: '2026-12-10T10:10:00Z',
      },
    });

    // Reloads event after upload with 1 permit
    httpMock.expectOne(`${apiBase}/organizer/events/${eventId}`).flush({
      data: {
        ...withCategory,
        documents: [
          {
            id: '44444444-4444-4444-4444-444444444444',
            event_id: eventId,
            document_type: 'Event Permit',
            file_name: 'permit.pdf',
            mime_type: 'application/pdf',
            file_size: 9,
            uploaded_at: '2026-12-10T10:10:00Z',
          },
        ],
      },
    });
    fixture.detectChanges();

    // Now Submit for Review is enabled
    expect(submitBtn.disabled).toBe(false);
    submitBtn.click();
    fixture.detectChanges();

    const submitReq = httpMock.expectOne(`${apiBase}/events/${eventId}/submit`);
    expect(submitReq.request.method).toBe('POST');
    submitReq.flush({
      data: {
        ...withCategory,
        status: 'PENDING_REVIEW',
      },
    });
    fixture.detectChanges();

    expect(
      host.querySelector('[data-testid="pending-review-lock-banner"]'),
    ).toBeTruthy();
  });

  it('locks core verified fields on APPROVED events with sales/holds (DEC-19) and cancels stale requests via switchMap', async () => {
    const paramMap$ = new BehaviorSubject(convertToParamMap({ id: eventId }));

    TestBed.resetTestingModule();
    await TestBed.configureTestingModule({
      imports: [OrganizerEventBuilderPage],
      providers: [
        provideRouter([]),
        provideHttpClient(),
        provideHttpClientTesting(),
        {
          provide: ActivatedRoute,
          useValue: {
            get snapshot() {
              return { paramMap: paramMap$.value };
            },
            paramMap: paramMap$.asObservable(),
          },
        },
      ],
    }).compileComponents();
    httpMock = TestBed.inject(HttpTestingController);

    const fixture = TestBed.createComponent(OrganizerEventBuilderPage);
    fixture.detectChanges();

    // Simulate rapid route switch from eventId to eventIdB -> cancels first request
    const reqA = httpMock.expectOne(`${apiBase}/organizer/events/${eventId}`);
    expect(reqA.cancelled).toBe(false);

    paramMap$.next(convertToParamMap({ id: eventIdB }));
    fixture.detectChanges();
    expect(reqA.cancelled).toBe(true);

    httpMock.expectOne(`${apiBase}/organizer/events/${eventIdB}`).flush({
      data: {
        ...baseDraftEvent,
        id: eventIdB,
        status: 'APPROVED',
        has_sales_or_holds: true,
      },
    });
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    expect(host.querySelector('[data-testid="post-sales-lock-banner"]')).toBeTruthy();
    expect((host.querySelector('#ev-name') as HTMLInputElement).disabled).toBe(true);
    expect((host.querySelector('#ev-capacity') as HTMLInputElement).disabled).toBe(true);
    expect((host.querySelector('#ev-description') as HTMLTextAreaElement).disabled).toBe(false);
  });

  it('allows setting total_quantity=0 on inactive categories (DEC-31) and fetches unapproved image blobs with auth', async () => {
    const paramMap$ = new BehaviorSubject(convertToParamMap({ id: eventId }));

    TestBed.resetTestingModule();
    await TestBed.configureTestingModule({
      imports: [OrganizerEventBuilderPage],
      providers: [
        provideRouter([]),
        provideHttpClient(),
        provideHttpClientTesting(),
        {
          provide: ActivatedRoute,
          useValue: {
            get snapshot() {
              return { paramMap: paramMap$.value };
            },
            paramMap: paramMap$.asObservable(),
          },
        },
      ],
    }).compileComponents();
    httpMock = TestBed.inject(HttpTestingController);

    const fixture = TestBed.createComponent(OrganizerEventBuilderPage);
    fixture.detectChanges();

    const inactiveCatId = '66666666-6666-6666-6666-666666666666';
    const imgId = '77777777-7777-7777-7777-777777777777';
    const draftWithInactiveAndImg: OrganizerEvent = {
      ...baseDraftEvent,
      allocated_quantity: 10,
      images: [
        {
          id: imgId,
          event_id: eventId,
          file_name: 'draft-cover.png',
          mime_type: 'image/png',
          file_size: 128,
          is_primary: true,
          url: `/api/v1/events/${eventId}/images/${imgId}`,
          uploaded_at: '2026-12-10T10:05:00Z',
        },
      ],
      ticket_categories: [
        {
          id: inactiveCatId,
          event_id: eventId,
          name: 'Early Bird',
          description: 'Closed tier',
          price: '500.00',
          currency: 'ETB',
          total_quantity: 10,
          sold_quantity: 0,
          reserved_quantity: 0,
          available_quantity: 10,
          is_active: false,
          created_at: '2026-12-10T10:00:00Z',
          updated_at: '2026-12-10T10:00:00Z',
        },
      ],
    };

    httpMock.expectOne(`${apiBase}/organizer/events/${eventId}`).flush({
      data: draftWithInactiveAndImg,
    });
    fixture.detectChanges();

    // Unapproved DRAFT image preview is fetched via HttpClient blob (so OptionalJWTAuth receives Bearer)
    const imgReq = httpMock.expectOne(`${apiBase}/events/${eventId}/images/${imgId}`);
    expect(imgReq.request.responseType).toBe('blob');
    imgReq.flush(new Blob(['png'], { type: 'image/png' }));
    fixture.detectChanges();

    // Switch to Ticket Categories tab and edit the inactive category down to 0
    const host = fixture.nativeElement as HTMLElement;
    (
      host.querySelector('[data-testid="builder-tab-categories"]') as HTMLButtonElement
    ).click();
    fixture.detectChanges();

    (
      host.querySelector(`[data-testid="edit-cat-${inactiveCatId}"]`) as HTMLButtonElement
    ).click();
    fixture.detectChanges();

    const qtyInput = host.querySelector('#cat-qty') as HTMLInputElement;
    qtyInput.value = '0';
    qtyInput.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    (
      host.querySelector('[data-testid="add-ticket-category-btn"]') as HTMLButtonElement
    ).click();
    fixture.detectChanges();

    const patchReq = httpMock.expectOne(
      `${apiBase}/events/${eventId}/ticket-categories/${inactiveCatId}`,
    );
    expect(patchReq.request.method).toBe('PATCH');
    expect(patchReq.request.body.total_quantity).toBe(0);
    patchReq.flush({
      data: {
        ...draftWithInactiveAndImg.ticket_categories[0],
        total_quantity: 0,
        available_quantity: 0,
      },
    });
    httpMock.expectOne(`${apiBase}/organizer/events/${eventId}`).flush({
      data: { ...draftWithInactiveAndImg, images: [], allocated_quantity: 0 },
    });
    fixture.detectChanges();
  });
});
