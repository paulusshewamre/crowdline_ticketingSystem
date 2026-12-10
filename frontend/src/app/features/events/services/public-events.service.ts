import { HttpClient, HttpParams } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';

import { environment } from '../../../../environments/environment';
import {
  ApiSuccessResponse,
  PaginatedResult,
  toPaginatedResult,
} from '../../../core/models/api-response.model';
import {
  PublicEventDetail,
  PublicEventsQuery,
  PublicEventSummary,
  TicketCategory,
} from '../../../core/models/event.model';

/**
 * Public discovery API client (FR-07).
 * Paginated list methods unwrap `{ data, pagination }` into `PaginatedResult<T>`;
 * detail and unpaginated list methods unwrap `res.data`.
 */
@Injectable({ providedIn: 'root' })
export class PublicEventsService {
  private readonly http = inject(HttpClient);
  private readonly apiBase = environment.apiBaseUrl.replace(/\/+$/, '');
  private readonly baseUrl = `${this.apiBase}/events`;

  listEvents(
    query: PublicEventsQuery = {},
  ): Observable<PaginatedResult<PublicEventSummary>> {
    let params = new HttpParams();

    if (query.q && query.q.trim() !== '') {
      params = params.set('q', query.q.trim());
    }
    if (query.category) {
      params = params.set('category', query.category);
    }
    if (query.date_from && query.date_from.trim() !== '') {
      params = params.set('date_from', query.date_from.trim());
    }
    if (query.date_to && query.date_to.trim() !== '') {
      params = params.set('date_to', query.date_to.trim());
    }
    if (query.location && query.location.trim() !== '') {
      params = params.set('location', query.location.trim());
    }
    if (query.page !== undefined && query.page !== null) {
      params = params.set('page', String(query.page));
    }
    if (query.limit !== undefined && query.limit !== null) {
      params = params.set('limit', String(query.limit));
    }

    return this.http
      .get<ApiSuccessResponse<PublicEventSummary[]>>(this.baseUrl, { params })
      .pipe(
        map((res) =>
          toPaginatedResult(res, query.page ?? 1, query.limit ?? 20),
        ),
      );
  }

  getEvent(eventId: string): Observable<PublicEventDetail> {
    return this.http
      .get<ApiSuccessResponse<PublicEventDetail>>(
        `${this.baseUrl}/${encodeURIComponent(eventId)}`,
      )
      .pipe(map((res) => res.data));
  }

  listTicketCategories(eventId: string): Observable<TicketCategory[]> {
    return this.http
      .get<ApiSuccessResponse<TicketCategory[]>>(
        `${this.baseUrl}/${encodeURIComponent(eventId)}/ticket-categories`,
      )
      .pipe(map((res) => res.data));
  }
}
