import { provideHttpClient } from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
} from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { ActivatedRoute, convertToParamMap, provideRouter } from '@angular/router';
import { BehaviorSubject } from 'rxjs';
import { vi } from 'vitest';

import { environment } from '../../../../../environments/environment';
import { AdminEvent } from '../../../../core/models/event.model';
import { AdminEventReviewPage } from '../admin-event-review/admin-event-review-page';
import { AdminEventsQueuePage } from './admin-events-queue-page';

describe('Admin Events Queue & Split-Panel Review Detail (Stage C5)', () => {
  let httpMock: HttpTestingController;
  const apiBase = environment.apiBaseUrl;
  const eventId = '11111111-1111-1111-1111-111111111111';
  const eventIdB = '99999999-9999-9999-9999-999999999999';
  const docId = '44444444-4444-4444-4444-444444444444';

  const pendingEventFixture: AdminEvent = {
    id: eventId,
    organizer_id: '22222222-2222-2222-2222-222222222222',
    name: 'Addis Jazz & Soul Night',
    category: 'CONCERT',
    description: 'Live concert at Millennium Hall.',
    start_date: '2026-12-28T18:00:00Z',
    end_date: null,
    location: 'Millennium Hall, Addis Ababa',
    capacity: 500,
    status: 'PENDING_REVIEW',
    review_comments: null,
    reviewed_by: null,
    reviewed_at: null,
    published_at: null,
    suspended_by: null,
    suspended_at: null,
    suspension_reason: null,
    allocated_quantity: 200,
    has_sales_or_holds: false,
    organizer: {
      id: '22222222-2222-2222-2222-222222222222',
      user_id: '55555555-5555-5555-5555-555555555555',
      organization_name: 'Abebe Events PLC',
      approval_status: 'APPROVED',
      contact_email: 'contact@abebeevents.et',
    },
    ticket_categories: [
      {
        id: '33333333-3333-3333-3333-333333333333',
        event_id: eventId,
        name: 'General Admission',
        description: 'Standard entry pass',
        price: '1000.00',
        currency: 'ETB',
        total_quantity: 200,
        sold_quantity: 0,
        reserved_quantity: 0,
        available_quantity: 200,
        is_active: true,
        created_at: '2026-12-10T10:00:00Z',
        updated_at: '2026-12-10T10:00:00Z',
      },
    ],
    images: [],
    documents: [
      {
        id: docId,
        event_id: eventId,
        document_type: 'Event Permit',
        file_name: 'addis-permit.pdf',
        mime_type: 'application/pdf',
        file_size: 4096,
        uploaded_at: '2026-12-10T10:05:00Z',
      },
    ],
    created_at: '2026-12-10T10:00:00Z',
    updated_at: '2026-12-10T10:05:00Z',
  };

  beforeEach(() => {
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {});
  });

  afterEach(() => {
    vi.restoreAllMocks();
    httpMock.verify();
  });

  it('AdminEventsQueuePage filters by status tab, category, and search query', async () => {
    TestBed.resetTestingModule();
    await TestBed.configureTestingModule({
      imports: [AdminEventsQueuePage],
      providers: [
        provideRouter([]),
        provideHttpClient(),
        provideHttpClientTesting(),
      ],
    }).compileComponents();
    httpMock = TestBed.inject(HttpTestingController);

    const fixture = TestBed.createComponent(AdminEventsQueuePage);
    fixture.detectChanges();

    httpMock.expectOne(`${apiBase}/admin/events?page=1&limit=20`).flush({
      data: [pendingEventFixture],
      pagination: { page: 1, limit: 20, total: 1, total_pages: 1 },
    });
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    expect(host.textContent).toContain('Addis Jazz & Soul Night');
    expect(host.textContent).toContain('Abebe Events PLC');

    // Switch to PENDING_REVIEW tab
    (
      host.querySelector(
        '[data-testid="admin-events-tab-PENDING_REVIEW"]',
      ) as HTMLButtonElement
    ).click();
    fixture.detectChanges();

    httpMock
      .expectOne(
        `${apiBase}/admin/events?status=PENDING_REVIEW&page=1&limit=20`,
      )
      .flush({
        data: [pendingEventFixture],
        pagination: { page: 1, limit: 20, total: 1, total_pages: 1 },
      });
    fixture.detectChanges();

    // Filter by category and search query
    const catSelect = host.querySelector(
      '#admin-events-category',
    ) as HTMLSelectElement;
    catSelect.value = 'SPORTS';
    catSelect.dispatchEvent(new Event('change'));

    const searchInput = host.querySelector(
      '#admin-events-search',
    ) as HTMLInputElement;
    searchInput.value = 'Derby';
    searchInput.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    (
      host.querySelector(
        '[data-testid="admin-events-apply-btn"]',
      ) as HTMLButtonElement
    ).click();
    fixture.detectChanges();

    httpMock
      .expectOne(
        `${apiBase}/admin/events?status=PENDING_REVIEW&category=SPORTS&q=Derby&page=1&limit=20`,
      )
      .flush({
        data: [],
        pagination: { page: 1, limit: 20, total: 0, total_pages: 0 },
      });
    fixture.detectChanges();

    expect(host.textContent).toContain('No events in this view');
  });

  it('AdminEventReviewPage downloads private permit Blob, validates mandatory notes, and executes Approve/Suspend/Unsuspend', async () => {
    const paramMap$ = new BehaviorSubject(convertToParamMap({ id: eventId }));

    TestBed.resetTestingModule();
    await TestBed.configureTestingModule({
      imports: [AdminEventReviewPage],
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

    const fixture = TestBed.createComponent(AdminEventReviewPage);
    fixture.detectChanges();

    httpMock.expectOne(`${apiBase}/admin/events/${eventId}`).flush({
      data: pendingEventFixture,
    });
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    expect(host.textContent).toContain('Addis Jazz & Soul Night');
    expect(host.textContent).toContain('addis-permit.pdf');

    // 1. Download private permit Blob
    (
      host.querySelector(
        `[data-testid="admin-download-doc-${docId}"]`,
      ) as HTMLButtonElement
    ).click();
    fixture.detectChanges();

    const dlReq = httpMock.expectOne(
      `${apiBase}/events/${eventId}/documents/${docId}`,
    );
    expect(dlReq.request.responseType).toBe('blob');
    dlReq.flush(new Blob(['%PDF-1.7'], { type: 'application/pdf' }));
    fixture.detectChanges();

    // 2. Open Request Changes modal -> confirm button disabled until >= 3 chars entered; Escape closes
    (
      host.querySelector(
        '[data-testid="open-request-changes-modal-btn"]',
      ) as HTMLButtonElement
    ).click();
    fixture.detectChanges();

    const confirmBtn = () =>
      host.querySelector(
        '[data-testid="confirm-moderation-modal-btn"]',
      ) as HTMLButtonElement;
    expect(confirmBtn().disabled).toBe(true);

    const noteArea = host.querySelector(
      '[data-testid="moderation-note-input"]',
    ) as HTMLTextAreaElement;
    noteArea.value = 'Attach signed municipal permit.';
    noteArea.dispatchEvent(new Event('input'));
    fixture.detectChanges();
    expect(confirmBtn().disabled).toBe(false);

    // Close modal via Escape key
    const rootDiv = host.firstElementChild as HTMLElement;
    rootDiv.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
    fixture.detectChanges();
    expect(host.querySelector('[role="dialog"]')).toBeNull();

    // 3. Approve event
    (
      host.querySelector(
        '[data-testid="open-approve-event-modal-btn"]',
      ) as HTMLButtonElement
    ).click();
    fixture.detectChanges();

    confirmBtn().click();
    fixture.detectChanges();

    const approveReq = httpMock.expectOne(
      `${apiBase}/admin/events/${eventId}/approve`,
    );
    expect(approveReq.request.method).toBe('PATCH');
    approveReq.flush({
      data: { ...pendingEventFixture, status: 'APPROVED' },
    });
    fixture.detectChanges();

    // Now APPROVED -> Suspend button is visible
    (
      host.querySelector(
        '[data-testid="open-suspend-event-modal-btn"]',
      ) as HTMLButtonElement
    ).click();
    fixture.detectChanges();

    const suspendInput = host.querySelector(
      '[data-testid="moderation-note-input"]',
    ) as HTMLTextAreaElement;
    suspendInput.value = 'Emergency venue maintenance';
    suspendInput.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    confirmBtn().click();
    fixture.detectChanges();

    const suspendReq = httpMock.expectOne(
      `${apiBase}/admin/events/${eventId}/suspend`,
    );
    expect(suspendReq.request.method).toBe('PATCH');
    expect(suspendReq.request.body).toEqual({
      reason: 'Emergency venue maintenance',
    });
    suspendReq.flush({
      data: {
        ...pendingEventFixture,
        status: 'SUSPENDED',
        suspension_reason: 'Emergency venue maintenance',
      },
    });
    fixture.detectChanges();

    // Now SUSPENDED -> Unsuspend button is visible
    (
      host.querySelector(
        '[data-testid="open-unsuspend-event-modal-btn"]',
      ) as HTMLButtonElement
    ).click();
    fixture.detectChanges();

    confirmBtn().click();
    fixture.detectChanges();

    const unsuspendReq = httpMock.expectOne(
      `${apiBase}/admin/events/${eventId}/unsuspend`,
    );
    expect(unsuspendReq.request.method).toBe('PATCH');
    unsuspendReq.flush({
      data: {
        ...pendingEventFixture,
        status: 'APPROVED',
        suspension_reason: null,
      },
    });
    fixture.detectChanges();
  });

  it('AdminEventReviewPage cancels stale requests via switchMap when navigating between events', async () => {
    const paramMap$ = new BehaviorSubject(convertToParamMap({ id: eventId }));

    TestBed.resetTestingModule();
    await TestBed.configureTestingModule({
      imports: [AdminEventReviewPage],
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

    const fixture = TestBed.createComponent(AdminEventReviewPage);
    fixture.detectChanges();

    const reqA = httpMock.expectOne(`${apiBase}/admin/events/${eventId}`);
    expect(reqA.cancelled).toBe(false);

    paramMap$.next(convertToParamMap({ id: eventIdB }));
    fixture.detectChanges();
    expect(reqA.cancelled).toBe(true);

    httpMock.expectOne(`${apiBase}/admin/events/${eventIdB}`).flush({
      data: {
        ...pendingEventFixture,
        id: eventIdB,
        name: 'Second Admin Event',
      },
    });
    fixture.detectChanges();

    expect((fixture.nativeElement as HTMLElement).textContent).toContain(
      'Second Admin Event',
    );
  });

  it('AdminEventReviewPage traps Tab focus inside the moderation modal and loads unapproved image blobs', async () => {
    const paramMap$ = new BehaviorSubject(convertToParamMap({ id: eventId }));

    TestBed.resetTestingModule();
    await TestBed.configureTestingModule({
      imports: [AdminEventReviewPage],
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

    const fixture = TestBed.createComponent(AdminEventReviewPage);
    fixture.detectChanges();

    const imgId = '77777777-7777-7777-7777-777777777777';
    httpMock.expectOne(`${apiBase}/admin/events/${eventId}`).flush({
      data: {
        ...pendingEventFixture,
        images: [
          {
            id: imgId,
            event_id: eventId,
            file_name: 'pending-cover.png',
            mime_type: 'image/png',
            file_size: 256,
            is_primary: true,
            url: `/api/v1/events/${eventId}/images/${imgId}`,
            uploaded_at: '2026-12-10T10:05:00Z',
          },
        ],
      },
    });
    fixture.detectChanges();

    const imgReq = httpMock.expectOne(`${apiBase}/events/${eventId}/images/${imgId}`);
    expect(imgReq.request.responseType).toBe('blob');
    imgReq.flush(new Blob(['png'], { type: 'image/png' }));
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    (
      host.querySelector(
        '[data-testid="open-reject-event-modal-btn"]',
      ) as HTMLButtonElement
    ).click();
    fixture.detectChanges();

    const noteInput = host.querySelector(
      '[data-testid="moderation-note-input"]',
    ) as HTMLTextAreaElement;
    const cancelBtn = host.querySelector(
      '[data-testid="cancel-moderation-modal-btn"]',
    ) as HTMLButtonElement;
    const rootDiv = host.firstElementChild as HTMLElement;

    // Shift+Tab from first focusable element wraps to last enabled focusable element (Cancel while Confirm is disabled)
    noteInput.focus();
    const shiftTabEvt = new KeyboardEvent('keydown', {
      key: 'Tab',
      shiftKey: true,
      cancelable: true,
    });
    rootDiv.dispatchEvent(shiftTabEvt);
    expect(shiftTabEvt.defaultPrevented).toBe(true);
    expect(document.activeElement).toBe(cancelBtn);

    // Tab from last enabled focusable element wraps back to textarea
    const tabEvt = new KeyboardEvent('keydown', {
      key: 'Tab',
      cancelable: true,
    });
    rootDiv.dispatchEvent(tabEvt);
    expect(tabEvt.defaultPrevented).toBe(true);
    expect(document.activeElement).toBe(noteInput);
  });
});
