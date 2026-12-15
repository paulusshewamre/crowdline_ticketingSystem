import { HttpErrorResponse } from '@angular/common/http';

import { ApiErrorResponse } from './api-response.model';

export interface ApiError {
  code: string;
  message: string;
  details?: unknown;
  requestId: string | null;
  status: number;
}

/**
 * Parses an HTTP Retry-After header per RFC 9110 §10.2.3.
 * Supports both non-negative integer delay-seconds (e.g. "45")
 * and HTTP-date timestamps (e.g. "Wed, 09 Dec 2026 08:40:00 GMT").
 * Returns remaining whole seconds (>= 0), or null if absent/unparseable.
 */
export function parseRetryAfterSeconds(
  headerValue: string | null,
  nowMs: number = Date.now(),
): number | null {
  if (!headerValue) {
    return null;
  }

  const trimmed = headerValue.trim();
  if (trimmed === '') {
    return null;
  }

  if (/^\d+$/.test(trimmed)) {
    const seconds = Number.parseInt(trimmed, 10);
    return Number.isSafeInteger(seconds) && seconds >= 0 ? seconds : null;
  }

  const targetMs = Date.parse(trimmed);
  if (Number.isNaN(targetMs)) {
    return null;
  }

  const deltaSeconds = Math.ceil((targetMs - nowMs) / 1000);
  return Math.max(0, deltaSeconds);
}

/**
 * Normalizes an unknown HTTP or runtime error into a structured ApiError
 * matching the Go backend's ErrorResponse envelope.
 */
export function extractApiError(error: unknown): ApiError {
  if (error instanceof HttpErrorResponse) {
    const body = error.error as ApiErrorResponse | null;
    const apiBody = body?.error;

    if (error.status === 0) {
      return {
        code: apiBody?.code ?? 'NETWORK_ERROR',
        message:
          apiBody?.message ??
          'Unable to connect to the Crowdline server. Please check your connection.',
        details: apiBody?.details,
        requestId: body?.request_id ?? null,
        status: 0,
      };
    }

    return {
      code: apiBody?.code ?? `HTTP_${error.status}`,
      message:
        apiBody?.message ??
        'The request could not be completed. Please try again.',
      details: apiBody?.details,
      requestId: body?.request_id ?? null,
      status: error.status,
    };
  }

  if (error instanceof Error) {
    return {
      code: error.name || 'CLIENT_ERROR',
      message: error.message || 'An unexpected error occurred.',
      requestId: null,
      status: 0,
    };
  }

  return {
    code: 'UNKNOWN_ERROR',
    message: 'An unexpected error occurred.',
    requestId: null,
    status: 0,
  };
}
