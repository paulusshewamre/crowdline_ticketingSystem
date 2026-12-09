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
import { AuthService } from './auth.service';

export type OrganizerApprovalStatus = 'PENDING' | 'APPROVED' | 'REJECTED';

export interface OrganizerProfileSummary {
  id: string;
  user_id: string;
  organization_name: string;
  approval_status: OrganizerApprovalStatus;
  rejection_reason?: string | null;
}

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
      if (userId !== loadedUserId) {
        this.reset();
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

    if (this.inFlightCheck) {
      return this.inFlightCheck;
    }

    const targetUserId = user.id;
    const context = new HttpContext()
      .set(SKIP_GLOBAL_LOADING, true)
      .set(SKIP_GLOBAL_ERROR_TOAST, true);

    this.inFlightCheck = firstValueFrom(
      this.http
        .get<ApiSuccessResponse<OrganizerProfileSummary>>(
          `${this.organizersBaseUrl}/me`,
          { context },
        )
        .pipe(
          map((res) => res.data),
          tap((profile) => {
            if (this.authService.currentUser()?.id === targetUserId) {
              this.profileSignal.set(profile);
              this.loadedForUserIdSignal.set(targetUserId);
            }
          }),
          map((profile) => profile.approval_status),
          catchError(() => {
            if (this.authService.currentUser()?.id === targetUserId) {
              this.profileSignal.set(null);
              this.loadedForUserIdSignal.set(targetUserId);
            }
            return of(null);
          }),
        ),
    ).finally(() => {
      this.inFlightCheck = null;
    });

    return this.inFlightCheck;
  }

  reset(): void {
    this.profileSignal.set(null);
    this.loadedForUserIdSignal.set(null);
    this.inFlightCheck = null;
  }
}
