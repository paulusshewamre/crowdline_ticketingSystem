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
  Order,
  OrderListFilter,
  ResolveRefundPayload,
} from '../models/order.model';

@Injectable({ providedIn: 'root' })
export class OrderService {
  private readonly http = inject(HttpClient);
  private readonly baseUrl = environment.apiBaseUrl.replace(/\/+$/, '');

  checkoutReservation(reservationId: string): Observable<Order> {
    return this.http
      .post<ApiSuccessResponse<Order>>(
        `${this.baseUrl}/reservations/${encodeURIComponent(reservationId)}/checkout`,
        {},
      )
      .pipe(map((res) => res.data));
  }

  listOrders(filter: OrderListFilter = {}): Observable<PaginatedResult<Order>> {
    const page = filter.page ?? 1;
    const limit = filter.limit ?? 20;
    let params = new HttpParams()
      .set('page', String(page))
      .set('limit', String(limit));

    if (filter.status && filter.status !== 'ALL') {
      params = params.set('status', filter.status);
    }
    if (filter.event_id) {
      params = params.set('event_id', filter.event_id);
    }

    return this.http
      .get<ApiSuccessResponse<Order[]>>(`${this.baseUrl}/orders`, { params })
      .pipe(map((res) => toPaginatedResult(res, page, limit)));
  }

  getOrder(orderId: string): Observable<Order> {
    return this.http
      .get<ApiSuccessResponse<Order>>(
        `${this.baseUrl}/orders/${encodeURIComponent(orderId)}`,
      )
      .pipe(map((res) => res.data));
  }

  listAdminOrders(
    filter: OrderListFilter = {},
  ): Observable<PaginatedResult<Order>> {
    const page = filter.page ?? 1;
    const limit = filter.limit ?? 20;
    let params = new HttpParams()
      .set('page', String(page))
      .set('limit', String(limit));

    if (filter.status && filter.status !== 'ALL') {
      params = params.set('status', filter.status);
    }
    if (filter.event_id) {
      params = params.set('event_id', filter.event_id);
    }

    return this.http
      .get<ApiSuccessResponse<Order[]>>(`${this.baseUrl}/admin/orders`, {
        params,
      })
      .pipe(map((res) => toPaginatedResult(res, page, limit)));
  }

  resolveManualRefund(
    orderId: string,
    payload: ResolveRefundPayload,
  ): Observable<Order> {
    return this.http
      .post<ApiSuccessResponse<Order>>(
        `${this.baseUrl}/admin/orders/${encodeURIComponent(orderId)}/resolve-refund`,
        payload,
      )
      .pipe(map((res) => res.data));
  }
}
