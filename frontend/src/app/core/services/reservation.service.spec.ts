import { provideHttpClient } from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
} from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { environment } from '../../../environments/environment';
import { Reservation } from '../models/reservation.model';
import { ReservationService } from './reservation.service';

describe('ReservationService', () => {
  let service: ReservationService;
  let httpMock: HttpTestingController;
  const apiBase = environment.apiBaseUrl.replace(/\/+$/, '');

  const sampleReservation: Reservation = {
    id: 'd21a0000-0000-0000-0000-000000000001',
    customer_id: 'u1230000-0000-0000-0000-000000000002',
    event_id: '9a1f0000-0000-0000-0000-000000000003',
    event_name: 'Ethio Symphony Night',
    event_start_date: '2026-12-20T18:00:00Z',
    event_location: 'National Theatre, Addis Ababa',
    status: 'ACTIVE',
    is_expired: false,
    currency: 'ETB',
    total_amount: '1500.00',
    expires_at: '2026-12-10T16:47:52Z',
    created_at: '2026-12-10T16:37:52Z',
    items: [
      {
        id: 'ri010000-0000-0000-0000-000000000004',
        ticket_category_id: '3c4b0000-0000-0000-0000-000000000005',
        ticket_category_name: 'VIP',
        quantity: 2,
        unit_price: '750.00',
        line_total: '1500.00',
      },
    ],
  };

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
    service = TestBed.inject(ReservationService);
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.verify();
  });

  it('creates a reservation hold via POST /api/v1/reservations', () => {
    let result: Reservation | undefined;

    service
      .createReservation({
        event_id: sampleReservation.event_id,
        items: [
          {
            ticket_category_id: '3c4b0000-0000-0000-0000-000000000005',
            quantity: 2,
          },
        ],
      })
      .subscribe((res) => {
        result = res;
      });

    const req = httpMock.expectOne(`${apiBase}/reservations`);
    expect(req.request.method).toBe('POST');
    expect(req.request.body).toEqual({
      event_id: sampleReservation.event_id,
      items: [
        {
          ticket_category_id: '3c4b0000-0000-0000-0000-000000000005',
          quantity: 2,
        },
      ],
    });
    req.flush({ data: sampleReservation });

    expect(result).toEqual(sampleReservation);
  });

  it('fetches an owned reservation via GET /api/v1/reservations/:id', () => {
    let result: Reservation | undefined;

    service.getReservation(sampleReservation.id).subscribe((res) => {
      result = res;
    });

    const req = httpMock.expectOne(
      `${apiBase}/reservations/${sampleReservation.id}`,
    );
    expect(req.request.method).toBe('GET');
    req.flush({ data: sampleReservation });

    expect(result).toEqual(sampleReservation);
  });

  it('cancels an active reservation via DELETE /api/v1/reservations/:id', () => {
    let completed = false;

    service.cancelReservation(sampleReservation.id).subscribe(() => {
      completed = true;
    });

    const req = httpMock.expectOne(
      `${apiBase}/reservations/${sampleReservation.id}`,
    );
    expect(req.request.method).toBe('DELETE');
    req.flush(null, { status: 204, statusText: 'No Content' });

    expect(completed).toBe(true);
  });
});
