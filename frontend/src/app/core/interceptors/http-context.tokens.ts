import { HttpContextToken } from '@angular/common/http';

/** Opts a request out of the global LoadingService request counter. */
export const SKIP_GLOBAL_LOADING = new HttpContextToken<boolean>(() => false);

/** Opts a request out of automatic errorInterceptor toast notifications. */
export const SKIP_GLOBAL_ERROR_TOAST = new HttpContextToken<boolean>(
  () => false,
);

/**
 * Marks an API request as public (e.g. anonymous event browsing).
 * Public requests do not receive automatic Bearer headers and do not
 * trigger 401 refresh-token recovery or login redirection.
 */
export const PUBLIC_API_ENDPOINT = new HttpContextToken<boolean>(() => false);

/**
 * Opts a request out of automatic 401 refresh-and-retry recovery
 * (for example, when sending a custom one-off Authorization header).
 */
export const SKIP_AUTH_REFRESH = new HttpContextToken<boolean>(() => false);

/** Marks a request that has already been retried after a 401 token refresh. */
export const IS_RETRY_AFTER_REFRESH = new HttpContextToken<boolean>(
  () => false,
);

/**
 * Forces attachment of the authenticated Bearer token (and 401 refresh recovery)
 * even on routes that share a prefix with public GET endpoints (e.g. non-APPROVED
 * event image previews via OptionalJWTAuth).
 */
export const REQUIRE_AUTH_HEADER = new HttpContextToken<boolean>(() => false);
