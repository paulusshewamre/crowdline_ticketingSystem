import { HttpClient, HttpParams } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { map, Observable } from 'rxjs';

import { environment } from '../../../environments/environment';
import { ApiSuccessResponse } from '../models/api-response.model';
import {
  AdminDashboardResponse,
  DashboardDateQuery,
  OrganizerDashboardResponse,
} from '../models/dashboard.model';

@Injectable({ providedIn: 'root' })
export class DashboardService {
  private readonly http = inject(HttpClient);
  private readonly baseUrl = environment.apiBaseUrl.replace(/\/+$/, '');

  getOrganizerDashboard(
    query: DashboardDateQuery = {},
  ): Observable<OrganizerDashboardResponse> {
    return this.http
      .get<ApiSuccessResponse<OrganizerDashboardResponse>>(
        `${this.baseUrl}/organizer/dashboard`,
        { params: this.buildDateParams(query) },
      )
      .pipe(map((res) => res.data));
  }

  getAdminDashboard(
    query: DashboardDateQuery = {},
  ): Observable<AdminDashboardResponse> {
    return this.http
      .get<ApiSuccessResponse<AdminDashboardResponse>>(
        `${this.baseUrl}/admin/dashboard`,
        { params: this.buildDateParams(query) },
      )
      .pipe(map((res) => res.data));
  }

  private buildDateParams(query: DashboardDateQuery): HttpParams {
    let params = new HttpParams();
    if (query.from && query.from.trim() !== '') {
      params = params.set('from', query.from.trim());
    }
    if (query.to && query.to.trim() !== '') {
      params = params.set('to', query.to.trim());
    }
    return params;
  }
}
