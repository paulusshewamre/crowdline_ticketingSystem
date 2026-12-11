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
  CommissionRule,
  CommissionRuleListQuery,
  CreateCommissionRuleRequest,
  UpdateCommissionRuleRequest,
} from '../models/commission.model';

@Injectable({ providedIn: 'root' })
export class CommissionAdminService {
  private readonly http = inject(HttpClient);
  private readonly baseUrl = `${environment.apiBaseUrl.replace(/\/+$/, '')}/admin/commission-rules`;

  listRules(
    query: CommissionRuleListQuery = {},
  ): Observable<PaginatedResult<CommissionRule>> {
    const page = query.page ?? 1;
    const limit = query.limit ?? 20;
    let params = new HttpParams()
      .set('page', String(page))
      .set('limit', String(limit));

    if (query.scope_type) {
      params = params.set('scope_type', query.scope_type);
    }
    if (query.is_active !== undefined && query.is_active !== '') {
      params = params.set('is_active', String(query.is_active));
    }

    return this.http
      .get<ApiSuccessResponse<CommissionRule[]>>(this.baseUrl, { params })
      .pipe(map((res) => toPaginatedResult(res, page, limit)));
  }

  createRule(payload: CreateCommissionRuleRequest): Observable<CommissionRule> {
    return this.http
      .post<ApiSuccessResponse<CommissionRule>>(this.baseUrl, payload)
      .pipe(map((res) => res.data));
  }

  updateRule(
    ruleId: string,
    payload: UpdateCommissionRuleRequest,
  ): Observable<CommissionRule> {
    return this.http
      .patch<ApiSuccessResponse<CommissionRule>>(
        `${this.baseUrl}/${encodeURIComponent(ruleId)}`,
        payload,
      )
      .pipe(map((res) => res.data));
  }
}
