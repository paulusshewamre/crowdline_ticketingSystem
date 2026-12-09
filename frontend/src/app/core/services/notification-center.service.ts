import { HttpClient, HttpContext, HttpParams } from '@angular/common/http';
import {
  computed,
  effect,
  inject,
  Injectable,
  signal,
  untracked,
} from '@angular/core';
import { firstValueFrom, map, Observable, tap } from 'rxjs';

import { environment } from '../../../environments/environment';
import {
  SKIP_GLOBAL_ERROR_TOAST,
  SKIP_GLOBAL_LOADING,
} from '../interceptors/http-context.tokens';
import { ApiSuccessResponse } from '../models/api-response.model';
import {
  NotificationsListData,
  NotificationsQuery,
  UserNotification,
} from '../models/notification.model';
import { AuthService } from './auth.service';

/**
 * Signal-backed store for user-scoped in-app notifications (`GET /api/v1/notifications`,
 * `PATCH /api/v1/notifications/:id/read`) and the shell unread badge counter.
 * Guards against duplicate read-decrement drift and stale cross-session responses.
 */
@Injectable({ providedIn: 'root' })
export class NotificationCenterService {
  private readonly http = inject(HttpClient);
  private readonly authService = inject(AuthService);
  private readonly baseUrl = `${environment.apiBaseUrl}/notifications`;

  private readonly unreadCountSignal = signal<number>(0);
  private readonly knownUnreadIds = new Set<string>();
  private readonly knownReadIds = new Set<string>();
  private trackedUserId: string | null = null;
  private sessionGeneration = 0;

  readonly unreadCount = this.unreadCountSignal.asReadonly();
  readonly hasUnread = computed(() => this.unreadCountSignal() > 0);

  constructor() {
    effect(() => {
      const user = this.authService.currentUser();
      const userId = user?.id ?? null;
      if (userId !== this.trackedUserId) {
        this.trackedUserId = userId;
        untracked(() => this.reset());
      }
    });
  }

  listNotifications(
    query: NotificationsQuery = {},
    options?: { silent?: boolean },
  ): Observable<ApiSuccessResponse<NotificationsListData>> {
    const targetUserId = this.syncSessionState();
    const generation = this.sessionGeneration;

    let params = new HttpParams();

    if (typeof query.is_read === 'boolean') {
      params = params.set('is_read', String(query.is_read));
    }
    if (query.page !== undefined && query.page !== null) {
      params = params.set('page', String(query.page));
    }
    if (query.limit !== undefined && query.limit !== null) {
      params = params.set('limit', String(query.limit));
    }

    const context = options?.silent
      ? new HttpContext()
          .set(SKIP_GLOBAL_LOADING, true)
          .set(SKIP_GLOBAL_ERROR_TOAST, true)
      : undefined;

    return this.http
      .get<ApiSuccessResponse<NotificationsListData>>(this.baseUrl, {
        params,
        context,
      })
      .pipe(
        tap((res) => {
          if (
            !targetUserId ||
            this.sessionGeneration !== generation ||
            this.authService.currentUser()?.id !== targetUserId
          ) {
            return;
          }

          for (const item of res.data?.notifications ?? []) {
            if (item.is_read) {
              this.knownReadIds.add(item.id);
              this.knownUnreadIds.delete(item.id);
            } else {
              this.knownUnreadIds.add(item.id);
              this.knownReadIds.delete(item.id);
            }
          }

          if (typeof res.data?.unread_count === 'number') {
            this.unreadCountSignal.set(Math.max(0, res.data.unread_count));
          }
        }),
      );
  }

  async refreshUnreadCount(): Promise<number> {
    const targetUserId = this.syncSessionState();
    if (!this.authService.isAuthenticated() || !targetUserId) {
      this.reset();
      return 0;
    }

    const generation = this.sessionGeneration;
    try {
      const res = await firstValueFrom(
        this.listNotifications(
          { is_read: false, page: 1, limit: 1 },
          { silent: true },
        ),
      );
      if (
        this.sessionGeneration !== generation ||
        this.authService.currentUser()?.id !== targetUserId
      ) {
        return this.unreadCountSignal();
      }
      return res.data.unread_count;
    } catch {
      return this.unreadCountSignal();
    }
  }

  markAsRead(
    notificationId: string,
    options?: { knownUnread?: boolean },
  ): Observable<UserNotification> {
    const targetUserId = this.syncSessionState();
    const generation = this.sessionGeneration;

    return this.http
      .patch<ApiSuccessResponse<UserNotification>>(
        `${this.baseUrl}/${encodeURIComponent(notificationId)}/read`,
        {},
      )
      .pipe(
        map((res) => res.data),
        tap(() => {
          if (
            !targetUserId ||
            this.sessionGeneration !== generation ||
            this.authService.currentUser()?.id !== targetUserId
          ) {
            return;
          }

          if (this.knownReadIds.has(notificationId)) {
            return;
          }

          const wasKnownUnread =
            options?.knownUnread === true ||
            this.knownUnreadIds.has(notificationId);

          this.knownUnreadIds.delete(notificationId);
          this.knownReadIds.add(notificationId);

          if (wasKnownUnread) {
            this.unreadCountSignal.update((current) =>
              Math.max(0, current - 1),
            );
          } else {
            // Prior read status was not cached locally; reconcile count authoritatively.
            void this.refreshUnreadCount();
          }
        }),
      );
  }

  reset(): void {
    this.sessionGeneration++;
    this.unreadCountSignal.set(0);
    this.knownUnreadIds.clear();
    this.knownReadIds.clear();
  }

  private syncSessionState(): string | null {
    const userId = this.authService.currentUser()?.id ?? null;
    if (userId !== this.trackedUserId) {
      this.trackedUserId = userId;
      this.reset();
    }
    return userId;
  }
}
