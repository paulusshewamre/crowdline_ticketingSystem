import {
  HttpErrorResponse,
  HttpInterceptorFn,
  HttpRequest,
} from '@angular/common/http';
import { inject } from '@angular/core';
import { Router } from '@angular/router';
import { catchError, switchMap, throwError } from 'rxjs';

import { environment } from '../../../environments/environment';
import { AuthService } from '../services/auth.service';
import {
  IS_RETRY_AFTER_REFRESH,
  PUBLIC_API_ENDPOINT,
  REQUIRE_AUTH_HEADER,
  SKIP_AUTH_REFRESH,
} from './http-context.tokens';

const CREDENTIAL_AUTH_PATHS = [
  `${environment.apiBaseUrl}/auth/login`,
  `${environment.apiBaseUrl}/auth/register`,
  `${environment.apiBaseUrl}/auth/refresh`,
];

const LOGOUT_PATH = `${environment.apiBaseUrl}/auth/logout`;

const PUBLIC_GET_PREFIXES = [
  `${environment.apiBaseUrl}/events`,
  `${environment.apiBaseUrl}/categories`,
  `${environment.apiBaseUrl}/venues`,
];

function stripQueryAndHash(url: string): string {
  const queryIdx = url.indexOf('?');
  const hashIdx = url.indexOf('#');
  let end = url.length;
  if (queryIdx !== -1 && queryIdx < end) {
    end = queryIdx;
  }
  if (hashIdx !== -1 && hashIdx < end) {
    end = hashIdx;
  }
  return url.slice(0, end);
}

function matchesExactEndpoint(url: string, endpointPath: string): boolean {
  const normalizedBase = endpointPath.replace(/\/+$/, '');
  return stripQueryAndHash(url) === normalizedBase;
}

function matchesPathOrPrefix(url: string, basePath: string): boolean {
  const normalizedBase = basePath.replace(/\/+$/, '');
  const cleanPath = stripQueryAndHash(url);
  return (
    cleanPath === normalizedBase || cleanPath.startsWith(`${normalizedBase}/`)
  );
}

/**
 * Verifies that `url` targets the configured `apiBaseUrl` on an exact origin
 * and path-segment boundary (preventing `/api/v10` or protocol-relative URLs
 * from matching `/api/v1`).
 */
export function isApiRequest(
  url: string,
  apiBaseUrl: string = environment.apiBaseUrl,
): boolean {
  const normalizedBase = apiBaseUrl.replace(/\/+$/, '');
  if (!normalizedBase) {
    return false;
  }

  if (normalizedBase.startsWith('/')) {
    if (url.startsWith('//') || /^[a-zA-Z][a-zA-Z\d+.-]*:/.test(url)) {
      return false;
    }
    const cleanPath = stripQueryAndHash(url);
    return (
      cleanPath === normalizedBase ||
      cleanPath.startsWith(`${normalizedBase}/`)
    );
  }

  try {
    const parsedBase = new URL(normalizedBase);
    const parsedTarget = new URL(url, parsedBase.origin);
    if (parsedTarget.origin !== parsedBase.origin) {
      return false;
    }
    const basePathname = parsedBase.pathname.replace(/\/+$/, '');
    return (
      parsedTarget.pathname === basePathname ||
      parsedTarget.pathname.startsWith(`${basePathname}/`)
    );
  } catch {
    return false;
  }
}

function isCredentialAuthEndpoint(url: string): boolean {
  return CREDENTIAL_AUTH_PATHS.some((path) => matchesExactEndpoint(url, path));
}

function isLogoutEndpoint(url: string): boolean {
  return matchesExactEndpoint(url, LOGOUT_PATH);
}

const PRIVATE_EVENT_DOC_PATTERN = /\/events\/[^/]+\/documents\/[^/]+$/;

function isPublicEndpoint(req: HttpRequest<unknown>): boolean {
  if (req.context.get(REQUIRE_AUTH_HEADER)) {
    return false;
  }

  if (req.context.get(PUBLIC_API_ENDPOINT)) {
    return true;
  }

  if (isCredentialAuthEndpoint(req.url)) {
    return true;
  }

  if (req.method.toUpperCase() === 'GET') {
    const cleanPath = stripQueryAndHash(req.url);
    if (PRIVATE_EVENT_DOC_PATTERN.test(cleanPath)) {
      return false;
    }
    return PUBLIC_GET_PREFIXES.some((prefix) =>
      matchesPathOrPrefix(req.url, prefix),
    );
  }

  return false;
}

function withBearerToken(
  req: HttpRequest<unknown>,
  token: string,
): HttpRequest<unknown> {
  return req.clone({
    setHeaders: {
      Authorization: `Bearer ${token}`,
    },
  });
}

function clearSessionAndRedirectToLogin(
  authService: AuthService,
  router: Router,
): void {
  authService.clearSession();
  const currentUrl = router.url;
  if (!currentUrl.startsWith('/auth')) {
    void router.navigate(['/auth/login'], {
      queryParams:
        currentUrl && currentUrl !== '/'
          ? { returnUrl: currentUrl }
          : undefined,
    });
  }
}

export const authInterceptor: HttpInterceptorFn = (req, next) => {
  if (!isApiRequest(req.url)) {
    return next(req);
  }

  const authService = inject(AuthService);
  const router = inject(Router);

  const publicRequest = isPublicEndpoint(req);
  const token = authService.accessToken();
  const shouldAttachBearer =
    !publicRequest &&
    token !== null &&
    !req.headers.has('Authorization');

  const outboundReq = shouldAttachBearer ? withBearerToken(req, token) : req;

  return next(outboundReq).pipe(
    catchError((error: unknown) => {
      if (
        !(error instanceof HttpErrorResponse) ||
        error.status !== 401 ||
        publicRequest ||
        isLogoutEndpoint(req.url) ||
        req.context.get(SKIP_AUTH_REFRESH) ||
        req.context.get(IS_RETRY_AFTER_REFRESH)
      ) {
        return throwError(() => error);
      }

      return authService.refreshToken().pipe(
        catchError((refreshError: unknown) => {
          clearSessionAndRedirectToLogin(authService, router);
          return throwError(() => refreshError);
        }),
        switchMap((newAccessToken) => {
          const retriedReq = withBearerToken(req, newAccessToken).clone({
            context: req.context.set(IS_RETRY_AFTER_REFRESH, true),
          });

          return next(retriedReq).pipe(
            catchError((retryError: unknown) => {
              if (
                retryError instanceof HttpErrorResponse &&
                retryError.status === 401
              ) {
                clearSessionAndRedirectToLogin(authService, router);
              }
              return throwError(() => retryError);
            }),
          );
        }),
      );
    }),
  );
};
