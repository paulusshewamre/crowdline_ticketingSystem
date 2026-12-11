import { HttpClient, HttpParams } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { map, Observable } from 'rxjs';

import { environment } from '../../../environments/environment';
import {
  ApiSuccessResponse,
  PaginatedResult,
  toPaginatedResult,
} from '../models/api-response.model';
import {
  Ticket,
  TicketListFilter,
  VerifyTicketRequest,
  VerifyTicketResponse,
} from '../models/ticket.model';

@Injectable({ providedIn: 'root' })
export class TicketService {
  private readonly http = inject(HttpClient);
  private readonly baseUrl = environment.apiBaseUrl.replace(/\/+$/, '');

  listMyTickets(
    filter: TicketListFilter = {},
  ): Observable<PaginatedResult<Ticket>> {
    const page = filter.page ?? 1;
    const limit = filter.limit ?? 20;
    let params = new HttpParams()
      .set('page', String(page))
      .set('limit', String(limit));

    if (filter.event_id) {
      params = params.set('event_id', filter.event_id);
    }

    return this.http
      .get<ApiSuccessResponse<Ticket[]>>(`${this.baseUrl}/my-tickets`, {
        params,
      })
      .pipe(map((res) => toPaginatedResult(res, page, limit)));
  }

  getMyTicket(ticketId: string): Observable<Ticket> {
    return this.http
      .get<ApiSuccessResponse<Ticket>>(
        `${this.baseUrl}/my-tickets/${encodeURIComponent(ticketId)}`,
      )
      .pipe(map((res) => res.data));
  }

  downloadTicketPdf(ticketId: string): Observable<Blob> {
    return this.http.get(
      `${this.baseUrl}/my-tickets/${encodeURIComponent(ticketId)}/download`,
      {
        responseType: 'blob',
      },
    );
  }

  verifyEntranceTicket(
    eventId: string,
    payload: VerifyTicketRequest,
  ): Observable<VerifyTicketResponse> {
    return this.http
      .post<ApiSuccessResponse<VerifyTicketResponse>>(
        `${this.baseUrl}/organizer/events/${encodeURIComponent(eventId)}/tickets/verify`,
        payload,
      )
      .pipe(map((res) => res.data));
  }
}
