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
  AdminPaymentListItem,
  AdminPaymentListQuery,
} from '../models/dashboard.model';
import {
  InitiatePaymentRequest,
  InitiatePaymentResponse,
  Payment,
  PaymentVerifyResponse,
} from '../models/payment.model';

@Injectable({ providedIn: 'root' })
export class PaymentService {
  private readonly http = inject(HttpClient);
  private readonly apiBase = environment.apiBaseUrl.replace(/\/+$/, '');
  private readonly baseUrl = `${this.apiBase}/payments`;

  initiatePayment(
    payload: InitiatePaymentRequest,
  ): Observable<InitiatePaymentResponse> {
    return this.http
      .post<ApiSuccessResponse<InitiatePaymentResponse>>(this.baseUrl, payload)
      .pipe(map((res) => res.data));
  }

  getPayment(paymentId: string): Observable<Payment> {
    return this.http
      .get<ApiSuccessResponse<Payment>>(
        `${this.baseUrl}/${encodeURIComponent(paymentId)}`,
      )
      .pipe(map((res) => res.data));
  }

  verifyPayment(paymentId: string): Observable<PaymentVerifyResponse> {
    return this.http
      .post<ApiSuccessResponse<PaymentVerifyResponse>>(
        `${this.baseUrl}/${encodeURIComponent(paymentId)}/verify`,
        {},
      )
      .pipe(map((res) => res.data));
  }

  mockCompletePayment(
    paymentId: string,
    status: 'SUCCESS' | 'FAILED' | 'CANCELLED',
    failureReason?: string,
  ): Observable<PaymentVerifyResponse> {
    return this.http
      .post<ApiSuccessResponse<PaymentVerifyResponse>>(
        `${this.baseUrl}/${encodeURIComponent(paymentId)}/mock-complete`,
        {
          status,
          ...(failureReason ? { failure_reason: failureReason } : {}),
        },
      )
      .pipe(map((res) => res.data));
  }

  listAdminPayments(
    query: AdminPaymentListQuery = {},
  ): Observable<PaginatedResult<AdminPaymentListItem>> {
    const page = query.page ?? 1;
    const limit = query.limit ?? 20;
    let params = new HttpParams()
      .set('page', String(page))
      .set('limit', String(limit));

    if (query.status && query.status !== 'ALL') {
      params = params.set('status', query.status);
    }
    if (query.order_id && query.order_id.trim() !== '') {
      params = params.set('order_id', query.order_id.trim());
    }
    if (query.q && query.q.trim() !== '') {
      params = params.set('q', query.q.trim());
    }
    if (query.from && query.from.trim() !== '') {
      params = params.set('from', query.from.trim());
    }
    if (query.to && query.to.trim() !== '') {
      params = params.set('to', query.to.trim());
    }

    return this.http
      .get<ApiSuccessResponse<AdminPaymentListItem[]>>(
        `${this.apiBase}/admin/payments`,
        { params },
      )
      .pipe(map((res) => toPaginatedResult(res, page, limit)));
  }
}
