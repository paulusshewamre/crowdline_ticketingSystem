import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { inject, Service } from '@angular/core';
import { catchError, Observable, throwError } from 'rxjs';

import {
  ApiErrorResponse,
  ApiSuccessResponse,
  HealthStatusData,
} from '../models/api-response.model';

export class SystemHealthError extends Error {
  constructor(
    public readonly code: string,
    message: string,
    public readonly requestId: string | null,
    public readonly status: number,
  ) {
    super(message);
    this.name = 'SystemHealthError';
  }
}

@Service()
export class SystemHealth {
  private readonly http = inject(HttpClient);

  checkHealth(): Observable<ApiSuccessResponse<HealthStatusData>> {
    return this.http
      .get<ApiSuccessResponse<HealthStatusData>>('/health')
      .pipe(catchError((error: unknown) => this.handleError(error)));
  }

  private handleError(error: unknown): Observable<never> {
    if (error instanceof HttpErrorResponse) {
      const body = error.error as ApiErrorResponse | null;
      const apiError = body?.error;

      const code =
        apiError?.code ??
        (error.status === 0 ? 'NETWORK_ERROR' : 'HTTP_ERROR');

      const message =
        apiError?.message ??
        (error.status === 0
          ? 'Unable to connect to the Crowdline backend.'
          : 'The request could not be completed.');

      return throwError(
        () =>
          new SystemHealthError(
            code,
            message,
            body?.request_id ?? null,
            error.status,
          ),
      );
    }

    return throwError(
      () =>
        new SystemHealthError(
          'UNKNOWN_ERROR',
          'An unexpected error occurred.',
          null,
          0,
        ),
    );
  }
}