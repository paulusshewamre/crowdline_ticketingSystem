import { HttpClient, HttpParams, HttpResponse } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { map, Observable } from 'rxjs';

import { environment } from '../../../environments/environment';
import { parseContentDispositionFilename } from '../../shared/utils/event-format.util';
import { ApiSuccessResponse, PaginationMeta } from '../models/api-response.model';
import {
  ReportPageResult,
  ReportQuery,
  ReportResponse,
  ReportType,
} from '../models/report.model';

export interface DownloadedReportFile {
  blob: Blob;
  filename: string;
  contentType: string;
}

@Injectable({ providedIn: 'root' })
export class ReportService {
  private readonly http = inject(HttpClient);
  private readonly baseUrl = environment.apiBaseUrl.replace(/\/+$/, '');

  getOrganizerReport(
    reportType: ReportType,
    query: ReportQuery = {},
  ): Observable<ReportPageResult> {
    const page = query.page ?? 1;
    const limit = query.limit ?? 20;
    const params = this.buildParams({ ...query, format: 'json', page, limit });

    return this.http
      .get<ApiSuccessResponse<ReportResponse>>(
        `${this.baseUrl}/organizer/reports/${encodeURIComponent(reportType)}`,
        { params },
      )
      .pipe(map((res) => this.normalizePageResult(res, page, limit)));
  }

  getAdminReport(
    reportType: ReportType,
    query: ReportQuery = {},
  ): Observable<ReportPageResult> {
    const page = query.page ?? 1;
    const limit = query.limit ?? 20;
    const params = this.buildParams({ ...query, format: 'json', page, limit });

    return this.http
      .get<ApiSuccessResponse<ReportResponse>>(
        `${this.baseUrl}/admin/reports/${encodeURIComponent(reportType)}`,
        { params },
      )
      .pipe(map((res) => this.normalizePageResult(res, page, limit)));
  }

  downloadReport(
    portal: 'organizer' | 'admin',
    reportType: ReportType,
    format: 'pdf' | 'xlsx',
    query: ReportQuery = {},
  ): Observable<DownloadedReportFile> {
    const params = this.buildParams({ ...query, format });
    const endpoint =
      portal === 'admin'
        ? `${this.baseUrl}/admin/reports/${encodeURIComponent(reportType)}`
        : `${this.baseUrl}/organizer/reports/${encodeURIComponent(reportType)}`;

    const today = new Date().toISOString().slice(0, 10);
    const fallbackFilename = `${reportType}-${today}.${format}`;
    const fallbackMime =
      format === 'pdf'
        ? 'application/pdf'
        : 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet';

    return this.http
      .get(endpoint, {
        params,
        responseType: 'blob',
        observe: 'response',
      })
      .pipe(
        map((resp: HttpResponse<Blob>) => ({
          blob: resp.body ?? new Blob([], { type: fallbackMime }),
          filename: parseContentDispositionFilename(
            resp.headers.get('Content-Disposition'),
            fallbackFilename,
          ),
          contentType: resp.headers.get('Content-Type') ?? fallbackMime,
        })),
      );
  }

  private normalizePageResult(
    res: ApiSuccessResponse<ReportResponse>,
    fallbackPage: number,
    fallbackLimit: number,
  ): ReportPageResult {
    const pagination: PaginationMeta = res.pagination ?? {
      page: fallbackPage,
      limit: fallbackLimit,
      total: res.data.rows.length,
      total_pages: res.data.rows.length > 0 ? 1 : 0,
    };
    return {
      report: {
        ...res.data,
        columns: Array.isArray(res.data.columns) ? res.data.columns : [],
        rows: Array.isArray(res.data.rows) ? res.data.rows : [],
      },
      pagination,
    };
  }

  private buildParams(query: ReportQuery): HttpParams {
    let params = new HttpParams();
    if (query.from && query.from.trim() !== '') {
      params = params.set('from', query.from.trim());
    }
    if (query.to && query.to.trim() !== '') {
      params = params.set('to', query.to.trim());
    }
    if (query.organizer_id && query.organizer_id.trim() !== '') {
      params = params.set('organizer_id', query.organizer_id.trim());
    }
    if (query.event_id && query.event_id.trim() !== '') {
      params = params.set('event_id', query.event_id.trim());
    }
    if (query.format) {
      params = params.set('format', query.format);
    }
    if (query.page !== undefined) {
      params = params.set('page', String(query.page));
    }
    if (query.limit !== undefined) {
      params = params.set('limit', String(query.limit));
    }
    return params;
  }
}
