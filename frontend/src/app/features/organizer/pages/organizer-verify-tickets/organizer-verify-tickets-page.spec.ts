import { HttpErrorResponse } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { of, throwError } from 'rxjs';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { TicketService } from '../../../../core/services/ticket.service';
import { OrganizerEventsService } from '../../services/organizer-events.service';
import { OrganizerVerifyTicketsPage } from './organizer-verify-tickets-page';

describe('OrganizerVerifyTicketsPage', () => {
  const mockEventsService = {
    listMyEvents: vi.fn(),
  };

  const mockTicketService = {
    verifyEntranceTicket: vi.fn(),
  };

  beforeEach(() => {
    vi.clearAllMocks();
    TestBed.configureTestingModule({
      imports: [OrganizerVerifyTicketsPage],
      providers: [
        { provide: OrganizerEventsService, useValue: mockEventsService },
        { provide: TicketService, useValue: mockTicketService },
      ],
    });
  });

  it('verifies QR payload cleanly and renders ALREADY USED error banner on 409 conflict', () => {
    mockEventsService.listMyEvents.mockReturnValue(
      of({
        items: [
          {
            id: 'ev-1',
            organizer_id: 'org-1',
            name: 'Addis Tech Summit',
            category: 'CONFERENCE',
            description: 'Tech',
            start_date: '2026-12-25T09:00:00Z',
            end_date: null,
            location: 'Millennium Hall',
            capacity: 200,
            status: 'APPROVED',
            review_comments: null,
            reviewed_at: null,
            published_at: null,
            suspended_at: null,
            suspension_reason: null,
            allocated_quantity: 100,
            has_sales_or_holds: true,
            ticket_categories: [],
            images: [],
            documents: [],
            created_at: '2026-12-01T00:00:00Z',
            updated_at: '2026-12-01T00:00:00Z',
          },
        ],
        pagination: { page: 1, limit: 100, total: 1, total_pages: 1 },
      }),
    );

    mockTicketService.verifyEntranceTicket.mockReturnValueOnce(
      of({
        checked_in: true,
        ticket: {
          id: 'tkt-1',
          ticket_number: 'TKT-111222',
          order_id: 'ord-1',
          order_number: 'ORD-2026-1',
          order_status: 'CONFIRMED',
          event_id: 'ev-1',
          event_name: 'Addis Tech Summit',
          event_start_date: '2026-12-25T09:00:00Z',
          event_location: 'Millennium Hall',
          ticket_category_id: 'cat-1',
          ticket_category: 'VIP',
          ticket_sequence: 1,
          unit_price: '500.00',
          currency: 'ETB',
          qr_payload: 'v1.TKT-111222.sig',
          status: 'USED',
          issued_at: '2026-12-10T00:00:00Z',
          checked_in_at: '2026-12-11T10:00:00Z',
        },
      }),
    );

    const fixture = TestBed.createComponent(OrganizerVerifyTicketsPage);
    fixture.detectChanges();

    const comp = fixture.componentInstance as unknown as {
      ticketCode: string;
      onVerifySubmit: () => void;
    };
    comp.ticketCode = 'v1.TKT-111222.sig';
    comp.onVerifySubmit();
    fixture.detectChanges();

    expect(mockTicketService.verifyEntranceTicket).toHaveBeenCalledWith('ev-1', {
      qr_payload: 'v1.TKT-111222.sig',
    });
    expect(
      fixture.nativeElement.querySelector('[data-testid="verify-success-banner"]'),
    ).not.toBeNull();

    // Second scan returns 409 TICKET_ALREADY_USED
    mockTicketService.verifyEntranceTicket.mockReturnValueOnce(
      throwError(
        () =>
          new HttpErrorResponse({
            status: 409,
            statusText: 'Conflict',
            error: {
              error: {
                code: 'TICKET_ALREADY_USED',
                message: 'Ticket has already been used for entrance check-in',
              },
            },
          }),
      ),
    );

    comp.ticketCode = 'TKT-111222';
    comp.onVerifySubmit();
    fixture.detectChanges();

    expect(mockTicketService.verifyEntranceTicket).toHaveBeenLastCalledWith(
      'ev-1',
      { ticket_number: 'TKT-111222' },
    );
    const errBanner: HTMLElement = fixture.nativeElement.querySelector(
      '[data-testid="verify-error-banner"]',
    );
    expect(errBanner.textContent).toContain('ALREADY USED');
  });
});
