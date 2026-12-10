import { HttpClient, HttpContext, HttpParams, HttpResponse } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';

import { environment } from '../../../../environments/environment';
import { REQUIRE_AUTH_HEADER } from '../../../core/interceptors/http-context.tokens';
import {
  ApiSuccessResponse,
  PaginatedResult,
  toPaginatedResult,
} from '../../../core/models/api-response.model';
import {
  AdminEvent,
  AdminEventsQuery,
  ApproveEventRequest,
  RejectEventRequest,
  RequestEventChangesRequest,
  SuspendEventRequest,
  UnsuspendEventRequest,
} from '../../../core/models/event.model';

/**
 * Admin event moderation API client (FR-06).
 * Paginated list methods unwrap `{ data, pagination }` into `PaginatedResult<T>`;
 * detail and moderation methods unwrap `res.data`; binary downloads return `HttpResponse<Blob>`.
 */
@Injectable({ providedIn: 'root' })
export class AdminEventsService {
  private readonly http = inject(HttpClient);
  private readonly apiBase = environment.apiBaseUrl.replace(/\/+$/, '');
  private readonly baseUrl = `${this.apiBase}/admin/events`;
  private readonly eventsBaseUrl = `${this.apiBase}/events`;

  listEvents(
    query: AdminEventsQuery = {},
  ): Observable<PaginatedResult<AdminEvent>> {
    let params = new HttpParams();

    if (query.status) {
      params = params.set('status', query.status);
    }
    if (query.organizer_id && query.organizer_id.trim() !== '') {
      params = params.set('organizer_id', query.organizer_id.trim());
    }
    if (query.category) {
      params = params.set('category', query.category);
    }
    if (query.q && query.q.trim() !== '') {
      params = params.set('q', query.q.trim());
    }
    if (query.page !== undefined && query.page !== null) {
      params = params.set('page', String(query.page));
    }
    if (query.limit !== undefined && query.limit !== null) {
      params = params.set('limit', String(query.limit));
    }

    return this.http
      .get<ApiSuccessResponse<AdminEvent[]>>(this.baseUrl, { params })
      .pipe(
        map((res) =>
          toPaginatedResult(res, query.page ?? 1, query.limit ?? 20),
        ),
      );
  }

  getEvent(eventId: string): Observable<AdminEvent> {
    return this.http
      .get<ApiSuccessResponse<AdminEvent>>(
        `${this.baseUrl}/${encodeURIComponent(eventId)}`,
      )
      .pipe(map((res) => res.data));
  }

  downloadDocument(
    eventId: string,
    docId: string,
  ): Observable<HttpResponse<Blob>> {
    return this.http.get(
      `${this.eventsBaseUrl}/${encodeURIComponent(eventId)}/documents/${encodeURIComponent(docId)}`,
      {
        responseType: 'blob',
        observe: 'response',
      },
    );
  }

  getImageBlob(eventId: string, imageId: string): Observable<Blob> {
    return this.http.get(
      `${this.eventsBaseUrl}/${encodeURIComponent(eventId)}/images/${encodeURIComponent(imageId)}`,
      {
        responseType: 'blob',
        context: new HttpContext().set(REQUIRE_AUTH_HEADER, true),
      },
    );
  }

  approveEvent(
    eventId: string,
    payload: ApproveEventRequest = {},
  ): Observable<AdminEvent> {
    return this.http
      .patch<ApiSuccessResponse<AdminEvent>>(
        `${this.baseUrl}/${encodeURIComponent(eventId)}/approve`,
        payload,
      )
      .pipe(map((res) => res.data));
  }

  requestChanges(
    eventId: string,
    payload: RequestEventChangesRequest,
  ): Observable<AdminEvent> {
    return this.http
      .patch<ApiSuccessResponse<AdminEvent>>(
        `${this.baseUrl}/${encodeURIComponent(eventId)}/request-changes`,
        payload,
      )
      .pipe(map((res) => res.data));
  }

  rejectEvent(
    eventId: string,
    payload: RejectEventRequest,
  ): Observable<AdminEvent> {
    return this.http
      .patch<ApiSuccessResponse<AdminEvent>>(
        `${this.baseUrl}/${encodeURIComponent(eventId)}/reject`,
        payload,
      )
      .pipe(map((res) => res.data));
  }

  suspendEvent(
    eventId: string,
    payload: SuspendEventRequest,
  ): Observable<AdminEvent> {
    return this.http
      .patch<ApiSuccessResponse<AdminEvent>>(
        `${this.baseUrl}/${encodeURIComponent(eventId)}/suspend`,
        payload,
      )
      .pipe(map((res) => res.data));
  }

  unsuspendEvent(
    eventId: string,
    payload: UnsuspendEventRequest = {},
  ): Observable<AdminEvent> {
    return this.http
      .patch<ApiSuccessResponse<AdminEvent>>(
        `${this.baseUrl}/${encodeURIComponent(eventId)}/unsuspend`,
        payload,
      )
      .pipe(map((res) => res.data));
  }
}
