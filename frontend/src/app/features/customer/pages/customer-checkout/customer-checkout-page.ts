import { DatePipe } from '@angular/common';
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  DestroyRef,
  inject,
  OnInit,
  signal,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { ActivatedRoute, RouterLink } from '@angular/router';
import {
  catchError,
  distinctUntilChanged,
  EMPTY,
  finalize,
  interval,
  map,
  merge,
  Subject,
  switchMap,
  tap,
} from 'rxjs';

import {
  ApiError,
  extractApiError,
} from '../../../../core/models/api-error.model';
import {
  Reservation,
  ReservationStatus,
} from '../../../../core/models/reservation.model';
import { NotificationService } from '../../../../core/services/notification.service';
import { ReservationService } from '../../../../core/services/reservation.service';
import { ErrorState } from '../../../../shared/components/error-state/error-state';
import { LoadingState } from '../../../../shared/components/loading-state/loading-state';
import { formatEtbCurrency } from '../../../../shared/utils/event-format.util';

@Component({
  selector: 'app-customer-checkout-page',
  standalone: true,
  imports: [DatePipe, RouterLink, LoadingState, ErrorState],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="mx-auto max-w-4xl space-y-6 pb-12">
      <!-- Breadcrumb -->
      <nav aria-label="Breadcrumb" class="flex items-center gap-2 text-xs text-text-secondary">
        <a
          routerLink="/events"
          class="font-medium text-brand-action hover:underline focus-visible:ring-2 focus-visible:ring-brand-action focus-visible:outline-none"
        >
          Events
        </a>
        @if (reservation(); as evRes) {
          <span aria-hidden="true">/</span>
          <a
            [routerLink]="['/events', evRes.event_id]"
            class="max-w-48 truncate font-medium text-brand-action hover:underline focus-visible:ring-2 focus-visible:ring-brand-action focus-visible:outline-none"
          >
            {{ evRes.event_name }}
          </a>
        }
        <span aria-hidden="true">/</span>
        <span class="font-medium text-text-primary">Reservation Checkout</span>
      </nav>

      <!-- Polite screen-reader milestone announcements -->
      <div
        data-testid="countdown-aria-live"
        aria-live="polite"
        aria-atomic="true"
        class="sr-only"
      >
        {{ milestoneAnnouncement() }}
      </div>

      @if (loading()) {
        <app-loading-state message="Loading your reserved ticket hold..." />
      } @else if (loadError(); as err) {
        <app-error-state
          title="Unable to load reservation"
          [message]="err.message"
          [requestId]="err.requestId"
          (retry)="reloadReservation()"
        />
      } @else if (reservation(); as res) {
        <!-- Countdown / Status Banner -->
        <section
          data-testid="countdown-banner"
          aria-label="Reservation hold timer"
          class="rounded-xl border p-5 shadow-xs transition-colors"
          [class.border-teal-300]="bannerState() === 'normal'"
          [class.bg-teal-50]="bannerState() === 'normal'"
          [class.text-teal-950]="bannerState() === 'normal'"
          [class.border-amber-300]="bannerState() === 'warning'"
          [class.bg-amber-50]="bannerState() === 'warning'"
          [class.text-amber-950]="bannerState() === 'warning'"
          [class.border-red-300]="bannerState() === 'expired'"
          [class.bg-red-50]="bannerState() === 'expired'"
          [class.text-red-950]="bannerState() === 'expired'"
          [class.border-slate-300]="bannerState() === 'cancelled'"
          [class.bg-slate-50]="bannerState() === 'cancelled'"
          [class.text-slate-900]="bannerState() === 'cancelled'"
          [class.border-emerald-300]="bannerState() === 'confirmed'"
          [class.bg-emerald-50]="bannerState() === 'confirmed'"
          [class.text-emerald-950]="bannerState() === 'confirmed'"
        >
          <div class="flex flex-col justify-between gap-4 sm:flex-row sm:items-center">
            <div>
              <p
                data-testid="countdown-banner-heading"
                class="text-xs font-semibold tracking-wider uppercase opacity-80"
              >
                @switch (bannerState()) {
                  @case ('cancelled') {
                    Hold Cancelled
                  }
                  @case ('confirmed') {
                    Reservation Confirmed
                  }
                  @case ('expired') {
                    Hold Expired
                  }
                  @default {
                    Temporary Ticket Hold
                  }
                }
              </p>
              <p class="mt-1 text-sm font-medium">
                @switch (bannerState()) {
                  @case ('cancelled') {
                    You cancelled this reservation hold. Reserved tickets have been returned to available inventory.
                  }
                  @case ('confirmed') {
                    Your ticket reservation has been confirmed.
                  }
                  @case ('expired') {
                    Your reservation window has ended and held tickets have been released.
                  }
                  @default {
                    Complete payment before the countdown reaches 00:00 to keep your seats.
                  }
                }
              </p>
            </div>

            <div class="text-left sm:text-right">
              <span class="block text-xs font-medium opacity-80">Time Remaining</span>
              <span
                data-testid="countdown-display"
                class="mt-0.5 inline-block font-mono text-3xl font-bold tracking-tight tabular-nums"
              >
                {{ formattedCountdown() }}
              </span>
            </div>
          </div>
        </section>

        @if (actionError(); as actErr) {
          <div
            role="alert"
            data-testid="checkout-action-error"
            class="rounded-xl border border-red-200 bg-red-50 p-4 text-sm text-red-900"
          >
            {{ actErr }}
          </div>
        }

        <div class="grid grid-cols-1 gap-6 lg:grid-cols-12">
          <!-- Event & Line Items -->
          <section class="space-y-4 rounded-xl border border-border-subtle bg-white p-6 shadow-xs lg:col-span-7">
            <div class="border-b border-divider pb-4">
              <span
                data-testid="reservation-status-badge"
                class="inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-xs font-semibold whitespace-nowrap"
                [class.border-[#A5F3FC]]="effectiveStatus() === 'ACTIVE'"
                [class.bg-[#ECFEFF]]="effectiveStatus() === 'ACTIVE'"
                [class.text-[#0E7490]]="effectiveStatus() === 'ACTIVE'"
                [class.border-[#BBF7D0]]="effectiveStatus() === 'CONFIRMED'"
                [class.bg-[#F0FDF4]]="effectiveStatus() === 'CONFIRMED'"
                [class.text-[#166534]]="effectiveStatus() === 'CONFIRMED'"
                [class.border-[#CBD5E1]]="effectiveStatus() === 'EXPIRED'"
                [class.bg-[#F1F5F9]]="effectiveStatus() === 'EXPIRED'"
                [class.text-[#475569]]="effectiveStatus() === 'EXPIRED'"
                [class.border-[#FECACA]]="effectiveStatus() === 'CANCELLED'"
                [class.bg-[#FEF2F2]]="effectiveStatus() === 'CANCELLED'"
                [class.text-[#991B1B]]="effectiveStatus() === 'CANCELLED'"
              >
                <span
                  aria-hidden="true"
                  class="h-1.5 w-1.5 rounded-full"
                  [class.bg-[#0E7490]]="effectiveStatus() === 'ACTIVE'"
                  [class.bg-[#16A34A]]="effectiveStatus() === 'CONFIRMED'"
                  [class.bg-[#64748B]]="effectiveStatus() === 'EXPIRED'"
                  [class.bg-[#DC2626]]="effectiveStatus() === 'CANCELLED'"
                ></span>
                {{ effectiveStatus() }}
              </span>
              <h1 class="mt-2 text-2xl font-bold text-text-primary">
                {{ res.event_name }}
              </h1>
              <p class="mt-1 text-sm text-text-secondary">
                {{ res.event_location }} · {{ res.event_start_date | date: 'EEEE, MMM d, y · h:mm a' }}
              </p>
              <p class="mt-1 text-xs text-text-muted">
                Expires at {{ res.expires_at | date: 'MMM d, y · h:mm:ss a' }}
              </p>
            </div>

            <div class="space-y-3">
              <h2 class="text-sm font-semibold tracking-wide text-text-muted uppercase">
                Reserved Tickets
              </h2>

              @for (item of res.items; track item.id) {
                <div class="flex items-center justify-between rounded-lg border border-divider bg-surface-subtle p-3.5">
                  <div>
                    <p class="text-sm font-semibold text-text-primary">
                      {{ item.ticket_category_name || 'Ticket Package' }}
                    </p>
                    <p class="text-xs text-text-secondary tabular-nums">
                      {{ item.quantity }} × {{ formatMoney(item.unit_price, res.currency) }}
                    </p>
                  </div>
                  <p class="text-sm font-bold text-text-primary tabular-nums">
                    {{ formatMoney(item.line_total, res.currency) }}
                  </p>
                </div>
              }
            </div>
          </section>

          <!-- Summary & Actions -->
          <aside class="space-y-4 rounded-xl border border-border-subtle bg-white p-6 shadow-xs lg:col-span-5">
            <h2 class="text-lg font-bold text-text-primary">Hold Summary</h2>

            <div class="flex items-center justify-between border-t border-divider pt-4">
              <span class="text-sm font-medium text-text-secondary">Total Amount</span>
              <span
                data-testid="checkout-total-amount"
                class="text-xl font-bold text-text-primary tabular-nums"
              >
                {{ formatMoney(res.total_amount, res.currency) }}
              </span>
            </div>

            <p class="text-xs text-text-muted">
              SkyPay payment processing connects in Phase 7. While your hold is active, you may cancel it to release tickets immediately.
            </p>

            <div class="space-y-2.5 pt-2">
              @if (canCancelHold()) {
                <button
                  type="button"
                  data-testid="cancel-reservation-btn"
                  (click)="onCancelReservation(res)"
                  [disabled]="cancelling()"
                  class="min-h-11 w-full rounded-lg border border-red-300 bg-white px-4 py-2.5 text-sm font-semibold text-red-700 transition hover:bg-red-50 focus-visible:ring-2 focus-visible:ring-red-600 focus-visible:ring-offset-2 focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-50"
                >
                  @if (cancelling()) {
                    Cancelling Hold...
                  } @else {
                    Cancel Reservation
                  }
                </button>
              }

              <a
                [routerLink]="['/events', res.event_id]"
                data-testid="back-to-event-link"
                class="flex min-h-11 w-full items-center justify-center rounded-lg px-4 py-2.5 text-sm font-semibold transition focus-visible:ring-2 focus-visible:ring-brand-action focus-visible:ring-offset-2 focus-visible:outline-none"
                [class.border]="canCancelHold()"
                [class.border-border-strong]="canCancelHold()"
                [class.bg-white]="canCancelHold()"
                [class.text-text-primary]="canCancelHold()"
                [class.hover:bg-slate-50]="canCancelHold()"
                [class.bg-brand-action]="!canCancelHold()"
                [class.text-white]="!canCancelHold()"
                [class.hover:bg-brand-action-hover]="!canCancelHold()"
              >
                {{ canCancelHold() ? 'Back to Event' : 'Return to Event' }}
              </a>
            </div>
          </aside>
        </div>
      }
    </div>
  `,
})
export class CustomerCheckoutPage implements OnInit {
  private readonly route = inject(ActivatedRoute);
  private readonly destroyRef = inject(DestroyRef);
  private readonly reservationService = inject(ReservationService);
  private readonly toastService = inject(NotificationService);

  private readonly reloadTrigger$ = new Subject<void>();
  private readonly announcedMilestones = new Set<string>();

  protected readonly loading = signal(true);
  protected readonly cancelling = signal(false);
  protected readonly loadError = signal<ApiError | null>(null);
  protected readonly actionError = signal<string | null>(null);
  protected readonly reservation = signal<Reservation | null>(null);
  protected readonly nowMs = signal(Date.now());
  protected readonly milestoneAnnouncement = signal('');

  protected readonly remainingSeconds = computed(() => {
    const res = this.reservation();
    if (!res) {
      return 0;
    }
    if (res.status !== 'ACTIVE' || res.is_expired) {
      return 0;
    }
    const expiresMs = Date.parse(res.expires_at);
    if (Number.isNaN(expiresMs)) {
      return 0;
    }
    return Math.max(0, Math.floor((expiresMs - this.nowMs()) / 1000));
  });

  protected readonly effectiveStatus = computed<ReservationStatus>(() => {
    const res = this.reservation();
    if (!res) {
      return 'EXPIRED';
    }
    if (res.status === 'ACTIVE' && (res.is_expired || this.remainingSeconds() <= 0)) {
      return 'EXPIRED';
    }
    return res.status;
  });

  protected readonly bannerState = computed<'normal' | 'warning' | 'expired' | 'cancelled' | 'confirmed'>(() => {
    const res = this.reservation();
    if (!res) {
      return 'expired';
    }
    if (res.status === 'CANCELLED') {
      return 'cancelled';
    }
    if (res.status === 'CONFIRMED') {
      return 'confirmed';
    }
    if (res.status !== 'ACTIVE' || res.is_expired || this.remainingSeconds() <= 0) {
      return 'expired';
    }
    if (this.remainingSeconds() <= 120) {
      return 'warning';
    }
    return 'normal';
  });

  protected readonly formattedCountdown = computed(() => {
    const total = this.remainingSeconds();
    const mins = Math.floor(total / 60);
    const secs = total % 60;
    return `${String(mins).padStart(2, '0')}:${String(secs).padStart(2, '0')}`;
  });

  protected readonly canCancelHold = computed(() => {
    const res = this.reservation();
    return Boolean(
      res &&
        res.status === 'ACTIVE' &&
        !res.is_expired &&
        this.remainingSeconds() > 0,
    );
  });

  ngOnInit(): void {
    interval(1000)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(() => {
        const res = this.reservation();
        if (!res || res.status !== 'ACTIVE' || res.is_expired) {
          return;
        }
        this.nowMs.set(Date.now());
        this.checkMilestones();
      });

    const paramId$ = this.route.paramMap.pipe(
      map((params) => params.get('reservationId') ?? ''),
      distinctUntilChanged(),
    );
    const retry$ = this.reloadTrigger$.pipe(
      map(() => this.route.snapshot.paramMap.get('reservationId') ?? ''),
    );

    const initialLoad$ = paramId$.pipe(
      tap(() => {
        this.loading.set(true);
        this.loadError.set(null);
        this.actionError.set(null);
      }),
    );
    const backgroundRefresh$ = retry$.pipe(
      tap(() => {
        this.loadError.set(null);
      }),
    );

    merge(initialLoad$, backgroundRefresh$)
      .pipe(
        switchMap((reservationId) => {
          if (!reservationId.trim()) {
            this.loadError.set({
              code: 'INVALID_RESERVATION_ID',
              message: 'No reservation ID was provided.',
              requestId: null,
              status: 400,
            });
            this.loading.set(false);
            return EMPTY;
          }
          return this.reservationService.getReservation(reservationId).pipe(
            catchError((err: unknown) => {
              this.loadError.set(extractApiError(err));
              this.loading.set(false);
              return EMPTY;
            }),
          );
        }),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe((res) => {
        this.reservation.set(res);
        this.nowMs.set(Date.now());
        this.announcedMilestones.clear();
        this.checkMilestones();
        this.loading.set(false);
      });
  }

  protected reloadReservation(): void {
    this.reloadTrigger$.next();
  }

  protected onCancelReservation(res: Reservation): void {
    if (!this.canCancelHold() || this.cancelling()) {
      return;
    }

    this.cancelling.set(true);
    this.actionError.set(null);

    this.reservationService
      .cancelReservation(res.id)
      .pipe(
        finalize(() => this.cancelling.set(false)),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe({
        next: () => {
          this.reservation.set({
            ...res,
            status: 'CANCELLED',
          });
          this.toastService.success(
            'Reservation Cancelled',
            'Your reserved tickets have been released.',
          );
        },
        error: (err: unknown) => {
          const apiErr = extractApiError(err);
          this.actionError.set(apiErr.message);
          if (apiErr.status === 409) {
            this.reloadTrigger$.next();
          }
        },
      });
  }

  protected formatMoney(amount: string, currency = 'ETB'): string {
    return formatEtbCurrency(amount, currency);
  }

  private checkMilestones(): void {
    const res = this.reservation();
    if (!res || res.status !== 'ACTIVE') {
      return;
    }
    const rem = this.remainingSeconds();
    const milestones: Array<{ sec: number; msg: string }> = [
      { sec: 300, msg: '5 minutes remaining to complete your ticket reservation.' },
      { sec: 120, msg: '2 minutes remaining before your ticket hold expires.' },
      { sec: 60, msg: '1 minute remaining before your ticket hold expires.' },
      { sec: 10, msg: '10 seconds remaining before your ticket hold expires.' },
      { sec: 0, msg: 'Your ticket reservation hold has expired.' },
    ];

    for (const m of milestones) {
      const key = String(m.sec);
      if (rem <= m.sec && !this.announcedMilestones.has(key)) {
        this.announcedMilestones.add(key);
        this.milestoneAnnouncement.set(m.msg);
      }
    }
  }
}
