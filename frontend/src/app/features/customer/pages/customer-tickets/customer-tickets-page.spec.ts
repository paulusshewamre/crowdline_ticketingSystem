import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { ActivatedRoute, convertToParamMap, provideRouter } from '@angular/router';
import { of } from 'rxjs';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { Ticket } from '../../../../core/models/ticket.model';
import { NotificationService } from '../../../../core/services/notification.service';
import { TicketService } from '../../../../core/services/ticket.service';
import { CustomerTicketsPage } from './customer-tickets-page';

describe('CustomerTicketsPage', () => {
  const sampleTicket: Ticket = {
    id: 'tkt-1',
    ticket_number: 'TKT-AABBCC112233',
    order_id: 'ord-1',
    order_number: 'ORD-2026-1',
    order_status: 'CONFIRMED',
    event_id: 'ev-1',
    event_name: 'Ethio Jazz Gala',
    event_start_date: '2026-12-20T18:00:00Z',
    event_location: 'Millennium Hall',
    ticket_category_id: 'cat-1',
    ticket_category: 'VIP',
    ticket_sequence: 1,
    unit_price: '750.00',
    currency: 'ETB',
    qr_payload: 'v1.TKT-AABBCC112233.sig',
    status: 'VALID',
    issued_at: '2026-12-11T10:00:00Z',
  };

  const mockTicketService = {
    listMyTickets: vi.fn(),
    downloadTicketPdf: vi.fn(),
  };

  const mockToastService = {
    toasts: signal([]),
    show: vi.fn(),
    success: vi.fn(),
    error: vi.fn(),
    warning: vi.fn(),
    dismiss: vi.fn(),
    clear: vi.fn(),
  };

  beforeEach(() => {
    vi.clearAllMocks();
    TestBed.configureTestingModule({
      imports: [CustomerTicketsPage],
      providers: [
        provideRouter([]),
        {
          provide: ActivatedRoute,
          useValue: {
            snapshot: { queryParamMap: convertToParamMap({}) },
          },
        },
        { provide: TicketService, useValue: mockTicketService },
        { provide: NotificationService, useValue: mockToastService },
      ],
    });
  });

  it('renders ticket cards and triggers PDF blob download', () => {
    mockTicketService.listMyTickets.mockReturnValue(
      of({
        items: [sampleTicket],
        pagination: { page: 1, limit: 20, total: 1, total_pages: 1 },
      }),
    );
    mockTicketService.downloadTicketPdf.mockReturnValue(
      of(new Blob(['%PDF-1.4'], { type: 'application/pdf' })),
    );

    const createObjSpy = vi
      .spyOn(URL, 'createObjectURL')
      .mockReturnValue('blob:mock-url');
    const revokeObjSpy = vi
      .spyOn(URL, 'revokeObjectURL')
      .mockImplementation(() => {});

    const fixture = TestBed.createComponent(CustomerTicketsPage);
    fixture.detectChanges();

    const cards = fixture.nativeElement.querySelectorAll(
      '[data-testid="ticket-card"]',
    );
    expect(cards.length).toBe(1);
    expect(cards[0].textContent).toContain('TKT-AABBCC112233');

    const dlBtn: HTMLButtonElement = fixture.nativeElement.querySelector(
      '[data-testid="download-ticket-pdf-btn"]',
    );
    dlBtn.click();
    fixture.detectChanges();

    expect(mockTicketService.downloadTicketPdf).toHaveBeenCalledWith('tkt-1');
    expect(createObjSpy).toHaveBeenCalled();
    expect(revokeObjSpy).toHaveBeenCalledWith('blob:mock-url');

    createObjSpy.mockRestore();
    revokeObjSpy.mockRestore();
  });
});
