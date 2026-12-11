import { HttpClient } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { map, Observable } from 'rxjs';

import { environment } from '../../../environments/environment';
import { ApiSuccessResponse } from '../models/api-response.model';
import {
  InitiatePaymentRequest,
  InitiatePaymentResponse,
  Payment,
  PaymentVerifyResponse,
} from '../models/payment.model';

@Injectable({ providedIn: 'root' })
export class PaymentService {
  private readonly http = inject(HttpClient);
  private readonly baseUrl = `${environment.apiBaseUrl.replace(/\/+$/, '')}/payments`;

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
}
