import { HttpClient, HttpParams, HttpResponse } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';

import { environment } from '../../../../environments/environment';
import { ApiSuccessResponse } from '../../../core/models/api-response.model';
import {
  AdminOrganizersQuery,
  ApproveOrganizerRequest,
  OrganizerProfile,
  RejectOrganizerRequest,
} from '../../../core/models/organizer.model';

@Injectable({ providedIn: 'root' })
export class AdminOrganizersService {
  private readonly http = inject(HttpClient);
  private readonly baseUrl = `${environment.apiBaseUrl}/admin/organizers`;

  listOrganizers(
    query: AdminOrganizersQuery = {},
  ): Observable<ApiSuccessResponse<OrganizerProfile[]>> {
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

    return this.http.get<ApiSuccessResponse<OrganizerProfile[]>>(this.baseUrl, {
      params,
    });
  }

  getOrganizer(organizerId: string): Observable<OrganizerProfile> {
    return this.http
      .get<ApiSuccessResponse<OrganizerProfile>>(
        `${this.baseUrl}/${encodeURIComponent(organizerId)}`,
      )
      .pipe(map((res) => res.data));
  }

  downloadDocument(
    organizerId: string,
    docId: string,
  ): Observable<HttpResponse<Blob>> {
    return this.http.get(
      `${this.baseUrl}/${encodeURIComponent(organizerId)}/documents/${encodeURIComponent(docId)}`,
      {
        responseType: 'blob',
        observe: 'response',
      },
    );
  }

  approveOrganizer(
    organizerId: string,
    payload: ApproveOrganizerRequest = {},
  ): Observable<OrganizerProfile> {
    return this.http
      .patch<ApiSuccessResponse<OrganizerProfile>>(
        `${this.baseUrl}/${encodeURIComponent(organizerId)}/approve`,
        payload,
      )
      .pipe(map((res) => res.data));
  }

  rejectOrganizer(
    organizerId: string,
    payload: RejectOrganizerRequest,
  ): Observable<OrganizerProfile> {
    return this.http
      .patch<ApiSuccessResponse<OrganizerProfile>>(
        `${this.baseUrl}/${encodeURIComponent(organizerId)}/reject`,
        payload,
      )
      .pipe(map((res) => res.data));
  }
}
