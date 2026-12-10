import { HttpClient } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { Observable, map } from 'rxjs';
import { environment } from '../../../environments/environment';
import { ApiSuccessResponse } from '../models/api-response.model';
import {
  CreateReservationRequest,
  Reservation,
} from '../models/reservation.model';

@Injectable({ providedIn: 'root' })
export class ReservationService {
  private readonly http = inject(HttpClient);
  private readonly baseUrl = `${environment.apiBaseUrl.replace(/\/+$/, '')}/reservations`;

  createReservation(req: CreateReservationRequest): Observable<Reservation> {
    return this.http
      .post<ApiSuccessResponse<Reservation>>(this.baseUrl, req)
      .pipe(map((res) => res.data));
  }

  getReservation(id: string): Observable<Reservation> {
    return this.http
      .get<ApiSuccessResponse<Reservation>>(
        `${this.baseUrl}/${encodeURIComponent(id)}`,
      )
      .pipe(map((res) => res.data));
  }

  cancelReservation(id: string): Observable<void> {
    return this.http.delete<void>(
      `${this.baseUrl}/${encodeURIComponent(id)}`,
    );
  }
}
