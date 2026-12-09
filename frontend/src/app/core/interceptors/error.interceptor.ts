import { HttpErrorResponse, HttpInterceptorFn } from '@angular/common/http';
import { inject } from '@angular/core';
import { Router } from '@angular/router';
import { catchError, throwError } from 'rxjs';

import {
  extractApiError,
  parseRetryAfterSeconds,
} from '../models/api-error.model';
import { AuthService } from '../services/auth.service';
import { NotificationService } from '../services/notification.service';
import { SKIP_GLOBAL_ERROR_TOAST } from './http-context.tokens';

function formatRetryAfterSuffix(retryAfterHeader: string | null): string {
  const seconds = parseRetryAfterSeconds(retryAfterHeader);
  if (seconds === null) {
    return '';
  }
  if (seconds === 0) {
    return ' Please retry shortly.';
  }
  if (seconds === 1) {
    return ' Please retry in 1 second.';
  }
  return ` Please retry in ${seconds} seconds.`;
}

export const errorInterceptor: HttpInterceptorFn = (req, next) => {
  const notifications = inject(NotificationService);
  const authService = inject(AuthService);
  const router = inject(Router);

  return next(req).pipe(
    catchError((error: unknown) => {
      if (!(error instanceof HttpErrorResponse)) {
        return throwError(() => error);
      }

      const apiError = extractApiError(error);

      // Immediate session termination when an admin deactivates the active account.
      if (
        error.status === 403 &&
        apiError.code === 'ACCOUNT_DEACTIVATED'
      ) {
        authService.clearSession();
        notifications.error(
          'Account Deactivated',
          apiError.message,
          apiError.requestId,
        );
        if (!router.url.startsWith('/auth')) {
          void router.navigate(['/auth/login']);
        }
        return throwError(() => error);
      }

      if (req.context.get(SKIP_GLOBAL_ERROR_TOAST)) {
        return throwError(() => error);
      }

      if (error.status === 0) {
        notifications.error(
          'Connection Error',
          apiError.message,
          apiError.requestId,
        );
      } else if (error.status === 429) {
        const suffix = formatRetryAfterSuffix(
          error.headers.get('Retry-After'),
        );
        notifications.warning(
          'Too Many Requests',
          `${apiError.message}${suffix}`,
        );
      } else if (error.status >= 500) {
        notifications.error(
          'Server Error',
          apiError.message,
          apiError.requestId,
        );
      }

      return throwError(() => error);
    }),
  );
};
