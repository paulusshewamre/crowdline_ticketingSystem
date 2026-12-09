import { HttpClient, HttpContext } from '@angular/common/http';
import {
  computed,
  effect,
  inject,
  Injectable,
  signal,
  untracked,
} from '@angular/core';
import { catchError, firstValueFrom, map, of, tap } from 'rxjs';

import { environment } from '../../../environments/environment';
import {
  SKIP_GLOBAL_ERROR_TOAST,
  SKIP_GLOBAL_LOADING,
} from '../interceptors/http-context.tokens';
import { ApiSuccessResponse } from '../models/api-response.model';
import {
  OrganizerApprovalStatus,
  OrganizerProfileSummary,
} from '../models/organizer.model';
import { AuthService } from './auth.service';

export type {
  OrganizerApprovalStatus,
  OrganizerProfileSummary,
} from '../models/organizer.model';

/**
 * Tracks the authenticated organizer's authoritative backend approval status
 * (`GET /api/v1/organizers/me`) for `approvedOrganizerGuard` and portal navigation.
 * Automatically resets whenever the authenticated user changes or logs out.
 */
@Injectable({ providedIn: 'root' })
export class OrganizerContextService {
  private readonly http = inject(HttpClient);
  private readonly authService = inject(AuthService);
  private readonly organizersBaseUrl = `${environment.apiBaseUrl}/organizers`;

  private readonly profileSignal = signal<OrganizerProfileSummary | null>(null);
  private readonly loadedForUserIdSignal = signal<string | null>(null);
  private inFlightCheck: Promise<OrganizerApprovalStatus | null> | null = null;
  private inFlightUserId: string | null = null;
  private checkGeneration = 0;

  readonly profile = this.profileSignal.asReadonly();
  readonly approvalStatus = computed<OrganizerApprovalStatus | null>(
    () => this.profileSignal()?.approval_status ?? null,
  );
  readonly isApproved = computed(
    () => this.approvalStatus() === 'APPROVED',
  );

  constructor() {
    effect(() => {
      const user = this.authService.currentUser();
      const userId = user?.id ?? null;
      const loadedUserId = untracked(() => this.loadedForUserIdSignal());

      if (!userId || user?.role !== 'ORGANIZER') {
        if (
          loadedUserId !== null ||
          this.inFlightUserId !== null ||
          untracked(() => this.profileSignal()) !== null
        ) {
          this.reset();
        }
        return;
      }

      if (loadedUserId !== null && loadedUserId !== userId) {
        this.profileSignal.set(null);
        this.loadedForUserIdSignal.set(null);
      }

      if (this.inFlightUserId !== null && this.inFlightUserId !== userId) {
        this.checkGeneration++;
        this.inFlightCheck = null;
        this.inFlightUserId = null;
      }
    });
  }

  /**
   * Resolves the current organizer's authoritative approval status from the backend.
   * Deduplicates concurrent checks while in flight and caches the result for the
   * active user session.
   */
  async ensureApprovalStatus(
    forceRefresh = false,
  ): Promise<OrganizerApprovalStatus | null> {
    const user = this.authService.currentUser();
    if (!user || user.role !== 'ORGANIZER') {
      this.reset();
      return null;
    }

    if (!forceRefresh && this.loadedForUserIdSignal() === user.id) {
      return this.approvalStatus();
    }

    if (
      !forceRefresh &&
      this.inFlightCheck &&
      this.inFlightUserId === user.id
    ) {
      return this.inFlightCheck;
    }

    const targetUserId = user.id;
    const generation = ++this.checkGeneration;
    this.inFlightUserId = targetUserId;

    const context = new HttpContext()
      .set(SKIP_GLOBAL_LOADING, true)
      .set(SKIP_GLOBAL_ERROR_TOAST, true);

    const requestPromise = firstValueFrom(
      this.http
        .get<ApiSuccessResponse<OrganizerProfileSummary>>(
          `${this.organizersBaseUrl}/me`,
          { context },
        )
        .pipe(
          map((res) => res.data),
          tap((profile) => {
            if (
              this.checkGeneration === generation &&
              this.authService.currentUser()?.id === targetUserId
            ) {
              this.profileSignal.set(profile);
              this.loadedForUserIdSignal.set(targetUserId);
            }
          }),
          map((profile) => profile.approval_status),
          catchError(() => {
            if (
              this.checkGeneration === generation &&
              this.authService.currentUser()?.id === targetUserId
            ) {
              this.profileSignal.set(null);
              this.loadedForUserIdSignal.set(targetUserId);
            }
            return of(null);
          }),
        ),
    ).finally(() => {
      if (this.checkGeneration === generation) {
        this.inFlightCheck = null;
        this.inFlightUserId = null;
      }
    });

    this.inFlightCheck = requestPromise;
    return requestPromise;
  }

  /**
   * Synchronizes locally fetched or updated organizer profile data into the shared context.
   */
  syncProfile(profile: OrganizerProfileSummary | null): void {
    const user = this.authService.currentUser();
    if (!user || user.role !== 'ORGANIZER') {
      this.reset();
      return;
    }
    this.checkGeneration++;
    this.inFlightCheck = null;
    this.inFlightUserId = null;
    this.profileSignal.set(profile);
    this.loadedForUserIdSignal.set(user.id);
  }

  reset(): void {
    this.checkGeneration++;
    this.profileSignal.set(null);
    this.loadedForUserIdSignal.set(null);
    this.inFlightCheck = null;
    this.inFlightUserId = null;
  }
}
