import {
  HttpClient,
  HttpContext,
  HttpErrorResponse,
  HttpHeaders,
} from '@angular/common/http';
import { computed, inject, Injectable, signal } from '@angular/core';
import {
  catchError,
  finalize,
  firstValueFrom,
  map,
  Observable,
  of,
  shareReplay,
  switchMap,
  tap,
  throwError,
} from 'rxjs';

import { environment } from '../../../environments/environment';
import {
  SKIP_AUTH_REFRESH,
  SKIP_GLOBAL_ERROR_TOAST,
} from '../interceptors/http-context.tokens';
import { ApiSuccessResponse } from '../models/api-response.model';
import {
  LoginRequest,
  LoginResponseData,
  RefreshResponseData,
  RegisterRequest,
  UpdateMeRequest,
} from '../models/auth.model';
import { User, UserRole } from '../models/user.model';

export interface AuthRequestOptions {
  skipGlobalErrorToast?: boolean;
}

export class LogoutRevocationError extends Error {
  constructor(
    message = 'Signed out locally, but server-side session revocation could not be confirmed.',
    public readonly causeError?: unknown,
  ) {
    super(message);
    this.name = 'LogoutRevocationError';
  }
}

@Injectable({ providedIn: 'root' })
export class AuthService {
  private readonly http = inject(HttpClient);
  private readonly authBaseUrl = `${environment.apiBaseUrl}/auth`;

  private readonly accessTokenSignal = signal<string | null>(null);
  private readonly currentUserSignal = signal<User | null>(null);
  private readonly initializedSignal = signal<boolean>(false);

  private refreshInFlight$: Observable<string> | null = null;
  private initPromise: Promise<void> | null = null;

  readonly accessToken = this.accessTokenSignal.asReadonly();
  readonly currentUser = this.currentUserSignal.asReadonly();
  readonly initialized = this.initializedSignal.asReadonly();

  readonly isAuthenticated = computed(
    () => this.accessTokenSignal() !== null && this.currentUserSignal() !== null,
  );
  readonly userRole = computed<UserRole | null>(
    () => this.currentUserSignal()?.role ?? null,
  );
  readonly isAdmin = computed(() => this.userRole() === 'ADMIN');
  readonly isOrganizer = computed(() => this.userRole() === 'ORGANIZER');
  readonly isCustomer = computed(() => this.userRole() === 'CUSTOMER');

  initializeSession(): Promise<void> {
    if (this.initializedSignal() || this.isAuthenticated()) {
      this.initializedSignal.set(true);
      return Promise.resolve();
    }
    if (this.initPromise) {
      return this.initPromise;
    }

    this.initPromise = (async () => {
      try {
        await firstValueFrom(
          this.refreshToken().pipe(
            switchMap((token) => this.fetchMe(token)),
            catchError(() => {
              this.clearSession();
              return of(null);
            }),
          ),
        );
      } finally {
        this.initializedSignal.set(true);
        this.initPromise = null;
      }
    })();

    return this.initPromise;
  }

  register(
    payload: RegisterRequest,
    options?: AuthRequestOptions,
  ): Observable<User> {
    const context = options?.skipGlobalErrorToast
      ? new HttpContext().set(SKIP_GLOBAL_ERROR_TOAST, true)
      : undefined;

    return this.http
      .post<ApiSuccessResponse<User>>(`${this.authBaseUrl}/register`, payload, {
        context,
      })
      .pipe(map((res) => res.data));
  }

  login(
    payload: LoginRequest,
    options?: AuthRequestOptions,
  ): Observable<User> {
    // Login forms display inline error banners; suppress duplicate global toasts by default.
    const skipToast = options?.skipGlobalErrorToast ?? true;
    const context = skipToast
      ? new HttpContext().set(SKIP_GLOBAL_ERROR_TOAST, true)
      : undefined;

    return this.http
      .post<ApiSuccessResponse<LoginResponseData>>(
        `${this.authBaseUrl}/login`,
        payload,
        { withCredentials: true, context },
      )
      .pipe(
        tap((res) => {
          this.accessTokenSignal.set(res.data.access_token);
          this.currentUserSignal.set(res.data.user);
          this.initializedSignal.set(true);
        }),
        map((res) => res.data.user),
      );
  }

  refreshToken(): Observable<string> {
    if (this.refreshInFlight$) {
      return this.refreshInFlight$;
    }

    this.refreshInFlight$ = this.http
      .post<ApiSuccessResponse<RefreshResponseData>>(
        `${this.authBaseUrl}/refresh`,
        {},
        { withCredentials: true },
      )
      .pipe(
        map((res) => res.data.access_token),
        tap((token) => {
          this.accessTokenSignal.set(token);
        }),
        catchError((error: unknown) => {
          this.clearSession();
          return throwError(() => error);
        }),
        finalize(() => {
          this.refreshInFlight$ = null;
        }),
        shareReplay({ bufferSize: 1, refCount: false }),
      );

    return this.refreshInFlight$;
  }

  fetchMe(accessTokenOverride?: string): Observable<User> {
    const token = accessTokenOverride ?? this.accessTokenSignal();
    const headers = token
      ? new HttpHeaders({ Authorization: `Bearer ${token}` })
      : undefined;
    const context = accessTokenOverride
      ? new HttpContext().set(SKIP_AUTH_REFRESH, true)
      : undefined;

    return this.http
      .get<ApiSuccessResponse<User>>(`${this.authBaseUrl}/me`, {
        headers,
        context,
      })
      .pipe(
        map((res) => res.data),
        tap((user) => {
          this.currentUserSignal.set(user);
        }),
      );
  }

  updateMe(
    payload: UpdateMeRequest,
    options?: AuthRequestOptions,
  ): Observable<User> {
    const isPasswordChange =
      typeof payload.new_password === 'string' &&
      payload.new_password.length > 0;
    const context = options?.skipGlobalErrorToast
      ? new HttpContext().set(SKIP_GLOBAL_ERROR_TOAST, true)
      : undefined;

    return this.http
      .patch<ApiSuccessResponse<User>>(`${this.authBaseUrl}/me`, payload, {
        context,
      })
      .pipe(
        map((res) => res.data),
        tap((updatedUser) => {
          if (isPasswordChange) {
            this.clearSession();
          } else {
            this.currentUserSignal.set(updatedUser);
          }
        }),
      );
  }

  logout(): Observable<void> {
    return this.http
      .post<void>(
        `${this.authBaseUrl}/logout`,
        {},
        { withCredentials: true },
      )
      .pipe(
        tap(() => {
          this.clearSession();
        }),
        map(() => undefined),
        catchError((error: unknown) => {
          this.clearSession();
          if (error instanceof HttpErrorResponse && error.status === 401) {
            return of(undefined);
          }
          return throwError(
            () => new LogoutRevocationError(undefined, error),
          );
        }),
      );
  }

  clearSession(): void {
    this.accessTokenSignal.set(null);
    this.currentUserSignal.set(null);
  }

  hasRole(allowedRoles: readonly UserRole[]): boolean {
    const role = this.userRole();
    return role !== null && allowedRoles.includes(role);
  }
}
