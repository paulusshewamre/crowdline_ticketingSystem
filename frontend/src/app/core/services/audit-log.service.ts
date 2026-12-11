import { HttpClient, HttpParams } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { map, Observable } from 'rxjs';

import { environment } from '../../../environments/environment';
import {
  ApiSuccessResponse,
  PaginatedResult,
  toPaginatedResult,
} from '../models/api-response.model';
import { AuditLogEntry, AuditLogListQuery } from '../models/audit-log.model';

@Injectable({ providedIn: 'root' })
export class AuditLogService {
  private readonly http = inject(HttpClient);
  private readonly baseUrl = `${environment.apiBaseUrl.replace(/\/+$/, '')}/admin/audit-logs`;

  listAuditLogs(
    query: AuditLogListQuery = {},
  ): Observable<PaginatedResult<AuditLogEntry>> {
    const page = query.page ?? 1;
    const limit = query.limit ?? 20;
    let params = new HttpParams()
      .set('page', String(page))
      .set('limit', String(limit));

    if (query.entity_type && query.entity_type.trim() !== '') {
      params = params.set('entity_type', query.entity_type.trim());
    }
    if (query.action && query.action.trim() !== '') {
      params = params.set('action', query.action.trim());
    }
    if (query.user_id && query.user_id.trim() !== '') {
      params = params.set('user_id', query.user_id.trim());
    }
    if (query.from && query.from.trim() !== '') {
      params = params.set('from', query.from.trim());
    }
    if (query.to && query.to.trim() !== '') {
      params = params.set('to', query.to.trim());
    }

    return this.http
      .get<ApiSuccessResponse<AuditLogEntry[]>>(this.baseUrl, { params })
      .pipe(map((res) => toPaginatedResult(res, page, limit)));
  }
}
