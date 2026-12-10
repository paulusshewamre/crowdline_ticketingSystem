import { provideHttpClient } from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
} from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { environment } from '../../../../../environments/environment';
import { PublicEventSummary } from '../../../../core/models/event.model';
import { EventsLanding } from './events-landing';

describe('EventsLanding (/events — Stage C3)', () => {
  let httpMock: HttpTestingController;
  const apiBase = environment.apiBaseUrl;

  const sampleEvent: PublicEventSummary = {
    id: '11111111-1111-1111-1111-111111111111',
    name: 'Addis Jazz & Soul Night',
    category: 'CONCERT',
    description: 'Live Ethiopian jazz ensemble at Ghion Hotel Grounds.',
    start_date: '2026-12-20T18:00:00Z',
    end_date: null,
    location: 'Ghion Hotel Grounds, Addis Ababa',
    capacity: 500,
    status: 'APPROVED',
    published_at: '2026-12-10T10:00:00Z',
    is_purchasable: true,
    starting_price: '1500.00',
    currency: 'ETB',
    available_tickets: 120,
    primary_image_id: 'img-1',
    primary_image_url: '/api/v1/events/11111111-1111-1111-1111-111111111111/images/img-1',
    organizer: {
      id: '22222222-2222-2222-2222-222222222222',
      organization_name: 'Abebe Events PLC',
    },
  };

  beforeEach(async () => {
    TestBed.resetTestingModule();
    await TestBed.configureTestingModule({
      imports: [EventsLanding],
      providers: [
        provideRouter([]),
        provideHttpClient(),
        provideHttpClientTesting(),
      ],
    }).compileComponents();

    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.verify();
  });

  it('renders approved event cards, falls back on image error, and handles empty search results', () => {
    const fixture = TestBed.createComponent(EventsLanding);
    fixture.detectChanges();

    const initReq = httpMock.expectOne(`${apiBase}/events?page=1&limit=12`);
    initReq.flush({
      data: [sampleEvent],
      pagination: { page: 1, limit: 12, total: 1, total_pages: 1 },
    });
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    expect(host.textContent).toContain('Addis Jazz & Soul Night');
    expect(host.textContent).toContain('From ETB 1,500.00');
    expect(host.textContent).toContain('120 available');

    // Simulate broken cover image -> falls back to branded placeholder
    const cardImg = host.querySelector('img') as HTMLImageElement;
    expect(cardImg).toBeTruthy();
    cardImg.dispatchEvent(new Event('error'));
    fixture.detectChanges();
    expect(
      host.querySelector(`[data-testid="event-card-fallback-${sampleEvent.id}"]`),
    ).toBeTruthy();

    // Search query returning empty state
    const searchInput = host.querySelector('#events-search-q') as HTMLInputElement;
    searchInput.value = 'Jazz';
    searchInput.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    const submitBtn = host.querySelector(
      '[data-testid="events-apply-filters-btn"]',
    ) as HTMLButtonElement;
    submitBtn.click();
    fixture.detectChanges();

    const filteredReq = httpMock.expectOne(
      `${apiBase}/events?q=Jazz&page=1&limit=12`,
    );
    filteredReq.flush({
      data: [],
      pagination: { page: 1, limit: 12, total: 0, total_pages: 0 },
    });
    fixture.detectChanges();

    expect(host.textContent).toContain('No events found');
  });

  it('applies category, location, and complete date_from/date_to range filters and resets cleanly', () => {
    const fixture = TestBed.createComponent(EventsLanding);
    fixture.detectChanges();

    httpMock.expectOne(`${apiBase}/events?page=1&limit=12`).flush({
      data: [sampleEvent],
      pagination: { page: 1, limit: 12, total: 1, total_pages: 1 },
    });
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;

    const categorySelect = host.querySelector(
      '#events-filter-category',
    ) as HTMLSelectElement;
    categorySelect.value = 'CONFERENCE';
    categorySelect.dispatchEvent(new Event('change'));

    const locationInput = host.querySelector(
      '#events-filter-location',
    ) as HTMLInputElement;
    locationInput.value = 'Millennium Hall';
    locationInput.dispatchEvent(new Event('input'));

    const fromInput = host.querySelector(
      '#events-filter-from',
    ) as HTMLInputElement;
    fromInput.value = '2026-12-15';
    fromInput.dispatchEvent(new Event('input'));

    const toInput = host.querySelector('#events-filter-to') as HTMLInputElement;
    toInput.value = '2026-12-31';
    toInput.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    (
      host.querySelector(
        '[data-testid="events-apply-filters-btn"]',
      ) as HTMLButtonElement
    ).click();
    fixture.detectChanges();

    const filterReq = httpMock.expectOne(
      (req) =>
        req.url === `${apiBase}/events` &&
        req.params.get('category') === 'CONFERENCE' &&
        req.params.get('location') === 'Millennium Hall' &&
        req.params.get('date_from') === '2026-12-15' &&
        req.params.get('date_to') === '2026-12-31' &&
        req.params.get('page') === '1',
    );
    filterReq.flush({
      data: [sampleEvent],
      pagination: { page: 1, limit: 12, total: 1, total_pages: 1 },
    });
    fixture.detectChanges();

    // Reset clears all filters
    const resetBtn = host.querySelector(
      '[data-testid="events-reset-filters-btn"]',
    ) as HTMLButtonElement;
    expect(resetBtn).toBeTruthy();
    resetBtn.click();
    fixture.detectChanges();

    httpMock.expectOne(`${apiBase}/events?page=1&limit=12`).flush({
      data: [sampleEvent],
      pagination: { page: 1, limit: 12, total: 1, total_pages: 1 },
    });
    fixture.detectChanges();
  });

  it('paginates across pages using Next and Previous buttons', () => {
    const fixture = TestBed.createComponent(EventsLanding);
    fixture.detectChanges();

    httpMock.expectOne(`${apiBase}/events?page=1&limit=12`).flush({
      data: [sampleEvent],
      pagination: { page: 1, limit: 12, total: 24, total_pages: 2 },
    });
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    const nextBtn = host.querySelector(
      '[data-testid="events-next-page-btn"]',
    ) as HTMLButtonElement;
    expect(nextBtn.disabled).toBe(false);
    nextBtn.click();
    fixture.detectChanges();

    httpMock.expectOne(`${apiBase}/events?page=2&limit=12`).flush({
      data: [sampleEvent],
      pagination: { page: 2, limit: 12, total: 24, total_pages: 2 },
    });
    fixture.detectChanges();
    expect(host.textContent).toContain('Page 2 of 2');

    const prevBtn = host.querySelector(
      '[data-testid="events-prev-page-btn"]',
    ) as HTMLButtonElement;
    prevBtn.click();
    fixture.detectChanges();

    httpMock.expectOne(`${apiBase}/events?page=1&limit=12`).flush({
      data: [sampleEvent],
      pagination: { page: 1, limit: 12, total: 24, total_pages: 2 },
    });
    fixture.detectChanges();
    expect(host.textContent).toContain('Page 1 of 2');
  });

  it('blocks inverted date_to < date_from client-side without sending an invalid request', () => {
    const fixture = TestBed.createComponent(EventsLanding);
    fixture.detectChanges();

    httpMock.expectOne(`${apiBase}/events?page=1&limit=12`).flush({
      data: [sampleEvent],
      pagination: { page: 1, limit: 12, total: 1, total_pages: 1 },
    });
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    const fromInput = host.querySelector('#events-filter-from') as HTMLInputElement;
    const toInput = host.querySelector('#events-filter-to') as HTMLInputElement;
    fromInput.value = '2026-12-31';
    fromInput.dispatchEvent(new Event('input'));
    toInput.value = '2026-12-10';
    toInput.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    (
      host.querySelector(
        '[data-testid="events-apply-filters-btn"]',
      ) as HTMLButtonElement
    ).click();
    fixture.detectChanges();

    httpMock.expectNone((req) => req.url === `${apiBase}/events`);
    expect(host.textContent).toContain('To Date must be on or after From Date.');
  });
});
