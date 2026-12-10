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
  CreateEventRequest,
  CreateTicketCategoryRequest,
  EventDocument,
  EventImage,
  OrganizerEvent,
  OrganizerEventsQuery,
  TicketCategory,
  UpdateEventRequest,
  UpdateTicketCategoryRequest,
} from '../../../core/models/event.model';

/**
 * Approved-organizer event management API client (FR-05, FR-08, BR-01).
 * Paginated list methods unwrap `{ data, pagination }` into `PaginatedResult<T>`;
 * detail and mutation methods unwrap `res.data`; binary downloads return `HttpResponse<Blob>`.
 */
@Injectable({ providedIn: 'root' })
export class OrganizerEventsService {
  private readonly http = inject(HttpClient);
  private readonly apiBase = environment.apiBaseUrl.replace(/\/+$/, '');
  private readonly organizerEventsUrl = `${this.apiBase}/organizer/events`;
  private readonly eventsUrl = `${this.apiBase}/events`;

  listMyEvents(
    query: OrganizerEventsQuery = {},
  ): Observable<PaginatedResult<OrganizerEvent>> {
    let params = new HttpParams();

    if (query.status) {
      params = params.set('status', query.status);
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
      .get<ApiSuccessResponse<OrganizerEvent[]>>(this.organizerEventsUrl, {
        params,
      })
      .pipe(
        map((res) =>
          toPaginatedResult(res, query.page ?? 1, query.limit ?? 20),
        ),
      );
  }

  getMyEvent(eventId: string): Observable<OrganizerEvent> {
    return this.http
      .get<ApiSuccessResponse<OrganizerEvent>>(
        `${this.organizerEventsUrl}/${encodeURIComponent(eventId)}`,
      )
      .pipe(map((res) => res.data));
  }

  createEvent(payload: CreateEventRequest): Observable<OrganizerEvent> {
    return this.http
      .post<ApiSuccessResponse<OrganizerEvent>>(this.eventsUrl, payload)
      .pipe(map((res) => res.data));
  }

  updateEvent(
    eventId: string,
    payload: UpdateEventRequest,
  ): Observable<OrganizerEvent> {
    return this.http
      .patch<ApiSuccessResponse<OrganizerEvent>>(
        `${this.eventsUrl}/${encodeURIComponent(eventId)}`,
        payload,
      )
      .pipe(map((res) => res.data));
  }

  submitEvent(eventId: string): Observable<OrganizerEvent> {
    return this.http
      .post<ApiSuccessResponse<OrganizerEvent>>(
        `${this.eventsUrl}/${encodeURIComponent(eventId)}/submit`,
        {},
      )
      .pipe(map((res) => res.data));
  }

  createTicketCategory(
    eventId: string,
    payload: CreateTicketCategoryRequest,
  ): Observable<TicketCategory> {
    return this.http
      .post<ApiSuccessResponse<TicketCategory>>(
        `${this.eventsUrl}/${encodeURIComponent(eventId)}/ticket-categories`,
        payload,
      )
      .pipe(map((res) => res.data));
  }

  updateTicketCategory(
    eventId: string,
    categoryId: string,
    payload: UpdateTicketCategoryRequest,
  ): Observable<TicketCategory> {
    return this.http
      .patch<ApiSuccessResponse<TicketCategory>>(
        `${this.eventsUrl}/${encodeURIComponent(eventId)}/ticket-categories/${encodeURIComponent(categoryId)}`,
        payload,
      )
      .pipe(map((res) => res.data));
  }

  deleteTicketCategory(eventId: string, categoryId: string): Observable<void> {
    return this.http.delete<void>(
      `${this.eventsUrl}/${encodeURIComponent(eventId)}/ticket-categories/${encodeURIComponent(categoryId)}`,
    );
  }

  uploadImage(
    eventId: string,
    file: File,
    isPrimary = false,
  ): Observable<EventImage> {
    const formData = new FormData();
    formData.append('file', file, file.name);
    if (isPrimary) {
      formData.append('is_primary', 'true');
    }

    return this.http
      .post<ApiSuccessResponse<EventImage>>(
        `${this.eventsUrl}/${encodeURIComponent(eventId)}/images`,
        formData,
      )
      .pipe(map((res) => res.data));
  }

  setPrimaryImage(eventId: string, imageId: string): Observable<EventImage> {
    return this.http
      .patch<ApiSuccessResponse<EventImage>>(
        `${this.eventsUrl}/${encodeURIComponent(eventId)}/images/${encodeURIComponent(imageId)}/primary`,
        {},
      )
      .pipe(map((res) => res.data));
  }

  deleteImage(eventId: string, imageId: string): Observable<void> {
    return this.http.delete<void>(
      `${this.eventsUrl}/${encodeURIComponent(eventId)}/images/${encodeURIComponent(imageId)}`,
    );
  }

  uploadDocument(
    eventId: string,
    documentType: string,
    file: File,
  ): Observable<EventDocument> {
    const formData = new FormData();
    formData.append('document_type', documentType);
    formData.append('file', file, file.name);

    return this.http
      .post<ApiSuccessResponse<EventDocument>>(
        `${this.eventsUrl}/${encodeURIComponent(eventId)}/documents`,
        formData,
      )
      .pipe(map((res) => res.data));
  }

  downloadDocument(
    eventId: string,
    docId: string,
  ): Observable<HttpResponse<Blob>> {
    return this.http.get(
      `${this.eventsUrl}/${encodeURIComponent(eventId)}/documents/${encodeURIComponent(docId)}`,
      {
        responseType: 'blob',
        observe: 'response',
      },
    );
  }

  getImageBlob(eventId: string, imageId: string): Observable<Blob> {
    return this.http.get(
      `${this.eventsUrl}/${encodeURIComponent(eventId)}/images/${encodeURIComponent(imageId)}`,
      {
        responseType: 'blob',
        context: new HttpContext().set(REQUIRE_AUTH_HEADER, true),
      },
    );
  }

  deleteDocument(eventId: string, docId: string): Observable<void> {
    return this.http.delete<void>(
      `${this.eventsUrl}/${encodeURIComponent(eventId)}/documents/${encodeURIComponent(docId)}`,
    );
  }
}
