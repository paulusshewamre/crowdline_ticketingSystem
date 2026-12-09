import {
  HttpClient,
  HttpContext,
  HttpResponse,
} from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';

import { environment } from '../../../../environments/environment';
import { SKIP_GLOBAL_ERROR_TOAST } from '../../../core/interceptors/http-context.tokens';
import { ApiSuccessResponse } from '../../../core/models/api-response.model';
import {
  OrganizerDocument,
  OrganizerProfile,
  OrganizerProfileRequest,
} from '../../../core/models/organizer.model';

@Injectable({ providedIn: 'root' })
export class OrganizerProfileService {
  private readonly http = inject(HttpClient);
  private readonly baseUrl = `${environment.apiBaseUrl}/organizers`;

  getMyProfile(options?: {
    suppressErrorToast?: boolean;
  }): Observable<OrganizerProfile> {
    const context =
      options?.suppressErrorToast === false
        ? undefined
        : new HttpContext().set(SKIP_GLOBAL_ERROR_TOAST, true);

    return this.http
      .get<ApiSuccessResponse<OrganizerProfile>>(`${this.baseUrl}/me`, {
        context,
      })
      .pipe(map((res) => res.data));
  }

  createProfile(
    payload: OrganizerProfileRequest,
  ): Observable<OrganizerProfile> {
    return this.http
      .post<ApiSuccessResponse<OrganizerProfile>>(this.baseUrl, payload)
      .pipe(map((res) => res.data));
  }

  updateProfile(
    payload: OrganizerProfileRequest,
  ): Observable<OrganizerProfile> {
    return this.http
      .put<ApiSuccessResponse<OrganizerProfile>>(`${this.baseUrl}/me`, payload)
      .pipe(map((res) => res.data));
  }

  uploadDocument(
    documentType: string,
    file: File,
  ): Observable<OrganizerDocument> {
    const formData = new FormData();
    formData.append('document_type', documentType);
    formData.append('file', file, file.name);

    return this.http
      .post<ApiSuccessResponse<OrganizerDocument>>(
        `${this.baseUrl}/me/documents`,
        formData,
      )
      .pipe(map((res) => res.data));
  }

  downloadDocument(docId: string): Observable<HttpResponse<Blob>> {
    return this.http.get(
      `${this.baseUrl}/me/documents/${encodeURIComponent(docId)}`,
      {
        responseType: 'blob',
        observe: 'response',
      },
    );
  }

  deleteDocument(docId: string): Observable<void> {
    return this.http.delete<void>(
      `${this.baseUrl}/me/documents/${encodeURIComponent(docId)}`,
    );
  }
}
