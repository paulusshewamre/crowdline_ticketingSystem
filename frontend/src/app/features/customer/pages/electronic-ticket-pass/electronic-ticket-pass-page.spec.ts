import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { ActivatedRoute, convertToParamMap, provideRouter } from '@angular/router';
import QRCode from 'qrcode';
import { of } from 'rxjs';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { Ticket } from '../../../../core/models/ticket.model';
import { NotificationService } from '../../../../core/services/notification.service';
import { TicketService } from '../../../../core/services/ticket.service';
import { ElectronicTicketPassPage } from './electronic-ticket-pass-page';

describe('ElectronicTicketPassPage', () => {
  const sampleTicket: Ticket = {
    id: 'tkt-1',
    ticket_number: 'TKT-PASS123456',
    order_id: 'ord-1',
    order_number: 'ORD-2026-9999',
    order_status: 'CONFIRMED',
    event_id: 'ev-1',
    event_name: 'Addis Tech Summit',
    event_start_date: '2026-12-25T09:00:00Z',
    event_location: 'Millennium Hall',
    ticket_category_id: 'cat-1',
    ticket_category: 'VIP',
    ticket_sequence: 1,
    unit_price: '1200.00',
    currency: 'ETB',
    qr_payload: 'v1.TKT-PASS123456.signature',
    status: 'VALID',
    issued_at: '2026-12-11T10:00:00Z',
  };

  const mockTicketService = {
    getMyTicket: vi.fn(),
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
      imports: [ElectronicTicketPassPage],
      providers: [
        provideRouter([]),
        {
          provide: ActivatedRoute,
          useValue: {
            snapshot: { paramMap: convertToParamMap({ id: 'tkt-1' }) },
            paramMap: of(convertToParamMap({ id: 'tkt-1' })),
          },
        },
        { provide: TicketService, useValue: mockTicketService },
        { provide: NotificationService, useValue: mockToastService },
      ],
    });
  });

  it('renders electronic ticket pass and QR code data URL', async () => {
    const qrSpy = vi
      .spyOn(QRCode, 'toDataURL')
      .mockResolvedValue('data:image/png;base64,FAKEQR' as never);
    mockTicketService.getMyTicket.mockReturnValue(of(sampleTicket));

    const fixture = TestBed.createComponent(ElectronicTicketPassPage);
    fixture.detectChanges();
    await Promise.resolve();
    await Promise.resolve();
    fixture.detectChanges();

    expect(mockTicketService.getMyTicket).toHaveBeenCalledWith('tkt-1');
    expect(qrSpy).toHaveBeenCalled();

    const numEl: HTMLElement = fixture.nativeElement.querySelector(
      '[data-testid="ticket-number-display"]',
    );
    expect(numEl.textContent?.trim()).toBe('TKT-PASS123456');

    const imgEl: HTMLImageElement = fixture.nativeElement.querySelector(
      '[data-testid="ticket-qr-image"]',
    );
    expect(imgEl).not.toBeNull();
    expect(imgEl.src).toContain('data:image/png');

    qrSpy.mockRestore();
  });

  it('displays suspended banner and disables PDF download for suspended ticket', async () => {
    const qrSpy = vi
      .spyOn(QRCode, 'toDataURL')
      .mockResolvedValue('data:image/png;base64,FAKEQR' as never);
    mockTicketService.getMyTicket.mockReturnValue(
      of({ ...sampleTicket, status: 'SUSPENDED' }),
    );

    const fixture = TestBed.createComponent(ElectronicTicketPassPage);
    fixture.detectChanges();
    await Promise.resolve();
    fixture.detectChanges();

    expect(
      fixture.nativeElement.querySelector('[data-testid="ticket-invalid-banner"]'),
    ).not.toBeNull();
    const dlBtn: HTMLButtonElement = fixture.nativeElement.querySelector(
      '[data-testid="pass-download-pdf-btn"]',
    );
    expect(dlBtn.disabled).toBe(true);

    qrSpy.mockRestore();
  });
});
