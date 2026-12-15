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
  of,
  Subject,
  switchMap,
  tap,
} from 'rxjs';

import {
  ApiError,
  extractApiError,
} from '../../../../core/models/api-error.model';
import { Order } from '../../../../core/models/order.model';
import {
  InitiatePaymentResponse,
  Payment,
  PaymentVerifyResponse,
} from '../../../../core/models/payment.model';
import {
  Reservation,
  ReservationStatus,
} from '../../../../core/models/reservation.model';
import { NotificationService } from '../../../../core/services/notification.service';
import { OrderService } from '../../../../core/services/order.service';
import { PaymentService } from '../../../../core/services/payment.service';
import { ReservationService } from '../../../../core/services/reservation.service';
import { ErrorState } from '../../../../shared/components/error-state/error-state';
import { LoadingState } from '../../../../shared/components/loading-state/loading-state';
import { OrderStatusBadgeComponent } from '../../../../shared/components/status-badge/order-status-badge';
import { formatEtbCurrency } from '../../../../shared/utils/event-format.util';

@Component({
  selector: 'app-customer-checkout-page',
  standalone: true,
  imports: [
    DatePipe,
    RouterLink,
    LoadingState,
    ErrorState,
    OrderStatusBadgeComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="mx-auto max-w-4xl space-y-6 pb-12">
      <!-- Breadcrumb -->
      <nav
        aria-label="Breadcrumb"
        class="flex items-center gap-2 font-mono text-xs text-text-secondary"
      >
        <a
          routerLink="/events"
          class="font-medium text-brand-text hover:underline focus-visible:ring-2 focus-visible:ring-brand-action focus-visible:outline-none"
        >
          Events
        </a>
        @if (reservation(); as evRes) {
          <span aria-hidden="true" class="text-text-muted">/</span>
          <a
            [routerLink]="['/events', evRes.event_id]"
            class="max-w-48 truncate font-medium text-brand-text hover:underline focus-visible:ring-2 focus-visible:ring-brand-action focus-visible:outline-none"
          >
            {{ evRes.event_name }}
          </a>
        }
        <span aria-hidden="true" class="text-text-muted">/</span>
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
          class="rounded-lg border p-5 transition-colors"
          [class.border-teal-600/35]="bannerState() === 'normal'"
          [class.bg-teal-500/10]="bannerState() === 'normal'"
          [class.text-teal-900]="bannerState() === 'normal'"
          [class.dark:text-teal-200]="bannerState() === 'normal'"
          [class.border-amber-600/35]="bannerState() === 'warning'"
          [class.bg-amber-400/10]="bannerState() === 'warning'"
          [class.text-amber-900]="bannerState() === 'warning'"
          [class.dark:text-amber-200]="bannerState() === 'warning'"
          [class.border-status-danger-border]="bannerState() === 'expired'"
          [class.bg-status-danger-bg]="bannerState() === 'expired'"
          [class.text-status-danger-text]="bannerState() === 'expired'"
          [class.border-border-subtle]="bannerState() === 'cancelled'"
          [class.bg-surface-elevated]="bannerState() === 'cancelled'"
          [class.text-text-secondary]="bannerState() === 'cancelled'"
          [class.border-status-success-border]="bannerState() === 'confirmed'"
          [class.bg-status-success-bg]="bannerState() === 'confirmed'"
          [class.text-status-success-text]="bannerState() === 'confirmed'"
        >
          <div class="flex flex-col justify-between gap-4 sm:flex-row sm:items-center">
            <div>
              <p
                data-testid="countdown-banner-heading"
                class="font-mono text-xs font-semibold tracking-wider uppercase opacity-85"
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
                    Your ticket order is confirmed and electronic tickets have been issued.
                  }
                  @case ('expired') {
                    Your reservation window has ended and held tickets have been released.
                  }
                  @default {
                    Complete SkyPay payment before the countdown reaches 00:00 to keep your seats.
                  }
                }
              </p>
            </div>

            <div class="text-left sm:text-right">
              <span class="block font-mono text-[11px] uppercase tracking-wider opacity-80">Time Remaining</span>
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
            class="dt-alert-danger p-4 text-sm"
          >
            {{ actErr }}
          </div>
        }

        <div class="grid grid-cols-1 gap-6 lg:grid-cols-12">
          <!-- Event & Line Items -->
          <section class="dt-card space-y-4 p-6 lg:col-span-7">
            <div class="border-b border-divider pb-4">
              <span
                data-testid="reservation-status-badge"
                class="inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 font-mono text-[11px] font-medium whitespace-nowrap"
                [class.border-teal-600/35]="effectiveStatus() === 'ACTIVE'"
                [class.bg-teal-500/10]="effectiveStatus() === 'ACTIVE'"
                [class.text-teal-800]="effectiveStatus() === 'ACTIVE'"
                [class.dark:text-teal-300]="effectiveStatus() === 'ACTIVE'"
                [class.border-status-success-border]="effectiveStatus() === 'CONFIRMED'"
                [class.bg-status-success-bg]="effectiveStatus() === 'CONFIRMED'"
                [class.text-status-success-text]="effectiveStatus() === 'CONFIRMED'"
                [class.border-status-neutral-border]="effectiveStatus() === 'EXPIRED'"
                [class.bg-status-neutral-bg]="effectiveStatus() === 'EXPIRED'"
                [class.text-status-neutral-text]="effectiveStatus() === 'EXPIRED'"
                [class.border-status-danger-border]="effectiveStatus() === 'CANCELLED'"
                [class.bg-status-danger-bg]="effectiveStatus() === 'CANCELLED'"
                [class.text-status-danger-text]="effectiveStatus() === 'CANCELLED'"
              >
                <span
                  aria-hidden="true"
                  class="h-1.5 w-1.5 rounded-full"
                  [class.bg-teal-500]="effectiveStatus() === 'ACTIVE'"
                  [class.bg-status-success-dot]="effectiveStatus() === 'CONFIRMED'"
                  [class.bg-status-neutral-dot]="effectiveStatus() === 'EXPIRED'"
                  [class.bg-status-danger-dot]="effectiveStatus() === 'CANCELLED'"
                ></span>
                {{ effectiveStatus() }}
              </span>
              <h1 class="mt-2 font-headline text-2xl font-bold text-text-primary">
                {{ res.event_name }}
              </h1>
              <p class="mt-1 text-sm text-text-secondary">
                {{ res.event_location }} · {{ res.event_start_date | date: 'EEEE, MMM d, y · h:mm a' }}
              </p>
              <p class="mt-1 font-mono text-xs text-text-muted">
                Expires at {{ res.expires_at | date: 'MMM d, y · h:mm:ss a' }}
              </p>
            </div>

            <div class="space-y-3">
              <h2 class="dt-label">
                Reserved Tickets
              </h2>

              @for (item of res.items; track item.id) {
                <div class="flex items-center justify-between rounded-md border border-border-subtle bg-surface-elevated p-3.5">
                  <div>
                    <p class="text-sm font-semibold text-text-primary">
                      {{ item.ticket_category_name || 'Ticket Package' }}
                    </p>
                    <p class="font-mono text-xs text-text-secondary tabular-nums">
                      {{ item.quantity }} × {{ formatMoney(item.unit_price, res.currency) }}
                    </p>
                  </div>
                  <p class="font-mono text-sm font-bold text-text-primary tabular-nums">
                    {{ formatMoney(item.line_total, res.currency) }}
                  </p>
                </div>
              }
            </div>
          </section>

          <!-- Summary & SkyPay Payment Panel -->
          <aside class="dt-card space-y-4 p-6 lg:col-span-5">
            <h2 class="font-headline text-lg font-bold text-text-primary">Order &amp; SkyPay Checkout</h2>

            <div class="flex items-center justify-between border-t border-divider pt-4">
              <span class="text-sm font-medium text-text-secondary">Total Amount</span>
              <span
                data-testid="checkout-total-amount"
                class="font-mono text-xl font-bold text-brand-accent tabular-nums"
              >
                {{ formatMoney(res.total_amount, res.currency) }}
              </span>
            </div>

            @if (order(); as ord) {
              <div
                data-testid="checkout-order-card"
                class="space-y-2 rounded-md border border-border-subtle bg-surface-elevated p-3.5 text-xs"
              >
                <div class="flex items-center justify-between gap-2">
                  <span class="font-medium text-text-secondary">Order Number</span>
                  <span class="font-mono font-semibold text-text-primary">{{ ord.order_number }}</span>
                </div>
                <div class="flex items-center justify-between gap-2">
                  <span class="font-medium text-text-secondary">Order Status</span>
                  <app-order-status-badge [status]="ord.status" />
                </div>
              </div>
            }

            @if (verifyResult(); as vr) {
              @if (vr.order_status === 'CONFIRMED') {
                <div
                  role="status"
                  data-testid="payment-confirmed-panel"
                  class="dt-alert-success space-y-3 p-4 text-sm"
                >
                  <p class="font-semibold">Payment Verified &amp; Order Confirmed</p>
                  <p class="text-xs leading-relaxed">
                    {{ vr.tickets_issued > 0 ? vr.tickets_issued + ' electronic ticket(s) issued.' : 'Your electronic tickets are ready in your wallet.' }}
                  </p>
                  <div class="flex flex-col gap-2 pt-1">
                    <a
                      routerLink="/customer/tickets"
                      data-testid="view-my-tickets-link"
                      class="flex min-h-11 w-full items-center justify-center rounded-md bg-emerald-600 px-4 py-2 text-sm font-semibold text-white transition hover:bg-emerald-500"
                    >
                      View My Tickets
                    </a>
                    <a
                      routerLink="/customer/orders"
                      class="dt-btn-secondary flex min-h-11 w-full text-sm"
                    >
                      View My Orders
                    </a>
                  </div>
                </div>
              } @else if (vr.order_status === 'REFUND_REQUIRED') {
                <div
                  role="alert"
                  data-testid="payment-refund-required-panel"
                  class="dt-alert-warning space-y-2 p-4 text-xs"
                >
                  <p class="text-sm font-semibold">Manual Refund Queued</p>
                  <p class="leading-relaxed">
                    Your payment was captured, but tickets could not be issued because the event was suspended or remaining stock sold out after hold expiration. Administrators have been notified to settle your refund.
                  </p>
                  <a
                    routerLink="/customer/orders"
                    class="mt-2 inline-flex font-semibold underline"
                  >
                    Track Status in My Orders
                  </a>
                </div>
              } @else if (vr.order_status === 'FAILED' || vr.order_status === 'CANCELLED') {
                <div
                  role="alert"
                  data-testid="payment-failed-panel"
                  class="dt-alert-danger space-y-2 p-4 text-xs"
                >
                  <p class="text-sm font-semibold">Payment Not Completed ({{ vr.order_status }})</p>
                  <p class="leading-relaxed">
                    Your held tickets have been released back to available inventory. Please return to the event page to start a new reservation.
                  </p>
                </div>
              }
            } @else if (initiationUnknownPayment(); as unk) {
              <div
                role="alert"
                data-testid="initiation-unknown-panel"
                class="dt-alert-warning space-y-3 p-4 text-xs"
              >
                <p class="text-sm font-semibold">Gateway Verification Required</p>
                <p class="leading-relaxed">
                  SkyPay did not confirm initiation before the timeout. Your ticket hold is preserved. Check status before retrying.
                </p>
                @if (unk.payment_reference) {
                  <p class="font-mono text-[11px]">Ref: {{ unk.payment_reference }}</p>
                }
                <button
                  type="button"
                  data-testid="reconcile-unknown-btn"
                  (click)="onVerifyPayment(unk.payment_id)"
                  [disabled]="verifying()"
                  class="min-h-11 w-full rounded-md bg-amber-600 px-4 py-2 text-sm font-semibold text-white transition hover:bg-amber-500 disabled:opacity-50"
                >
                  {{ verifying() ? 'Checking SkyPay Status...' : 'Check Payment Status' }}
                </button>
              </div>
            } @else if (activePayment(); as paySession) {
              <div
                data-testid="skypay-pending-panel"
                class="dt-alert-info space-y-3 p-4 text-xs"
              >
                <div class="flex items-center justify-between gap-2">
                  <span class="font-semibold">SkyPay Session Active</span>
                  <app-order-status-badge [status]="paySession.payment.status" />
                </div>
                <p class="font-mono text-[11px] opacity-85">
                  Ref: {{ paySession.payment.payment_reference }}
                </p>
                <p class="leading-relaxed opacity-90">
                  Ticket issuance occurs strictly after server-side SkyPay verification.
                </p>

                @if (paySession.checkout_url && !isMockCheckoutUrl(paySession.checkout_url)) {
                  <a
                    [href]="paySession.checkout_url"
                    target="_blank"
                    rel="noopener noreferrer"
                    data-testid="skypay-launch-link"
                    class="dt-btn-primary flex min-h-11 w-full text-sm"
                  >
                    Open SkyPay Checkout
                  </a>
                }

                @if (isMockCheckoutUrl(paySession.checkout_url)) {
                  <div class="space-y-2 rounded-md border border-border-subtle bg-surface-card p-3">
                    <p class="font-mono text-[11px] font-semibold tracking-wide text-text-muted uppercase">
                      SkyPay Sandbox Simulator
                    </p>
                    <div class="grid grid-cols-1 gap-2">
                      <button
                        type="button"
                        data-testid="mock-pay-success-btn"
                        (click)="onMockComplete(paySession.payment.id, 'SUCCESS')"
                        [disabled]="verifying()"
                        class="min-h-10 w-full rounded-md bg-emerald-600 px-3 py-2 text-xs font-semibold text-white transition hover:bg-emerald-500 disabled:opacity-50"
                      >
                        Simulate Successful Payment
                      </button>
                      <button
                        type="button"
                        data-testid="mock-pay-failed-btn"
                        (click)="onMockComplete(paySession.payment.id, 'FAILED')"
                        [disabled]="verifying()"
                        class="min-h-10 w-full rounded-md border border-status-danger-border bg-status-danger-bg px-3 py-2 text-xs font-semibold text-status-danger-text transition hover:opacity-90 disabled:opacity-50"
                      >
                        Simulate Failed Payment
                      </button>
                    </div>
                  </div>
                }

                <button
                  type="button"
                  data-testid="verify-payment-btn"
                  (click)="onVerifyPayment(paySession.payment.id)"
                  [disabled]="verifying()"
                  class="dt-btn-secondary min-h-11 w-full text-sm"
                >
                  {{ verifying() ? 'Verifying with SkyPay...' : 'Verify Payment Status' }}
                </button>
              </div>
            } @else if (canPay()) {
              <p class="text-xs leading-relaxed text-text-muted">
                Proceed to create your order and launch a secure SkyPay payment session before your hold expires.
              </p>

              <button
                type="button"
                data-testid="pay-with-skypay-btn"
                (click)="onProceedToSkyPay(res)"
                [disabled]="initiating() || cancelling()"
                class="dt-btn-primary min-h-11 w-full text-sm"
              >
                @if (initiating()) {
                  Contacting SkyPay...
                } @else {
                  Proceed to SkyPay Payment
                }
              </button>
            }

            <div class="space-y-2.5 pt-2">
              @if (canCancelHold()) {
                <button
                  type="button"
                  data-testid="cancel-reservation-btn"
                  (click)="onCancelReservation(res)"
                  [disabled]="cancelling() || initiating()"
                  class="min-h-11 w-full rounded-md border border-status-danger-border bg-status-danger-bg px-4 py-2.5 text-sm font-semibold text-status-danger-text transition hover:opacity-90 focus-visible:ring-2 focus-visible:ring-rose-500 focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-50"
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
                class="flex min-h-11 w-full items-center justify-center rounded-md px-4 py-2.5 text-sm font-semibold transition focus-visible:ring-2 focus-visible:ring-brand-action focus-visible:outline-none"
                [class.border]="canCancelHold()"
                [class.border-border-strong]="canCancelHold()"
                [class.bg-surface-elevated]="canCancelHold()"
                [class.text-text-primary]="canCancelHold()"
                [class.hover:bg-surface-subtle]="canCancelHold()"
                [class.bg-brand-action]="!canCancelHold()"
                [class.text-text-inverse]="!canCancelHold()"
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
  private readonly orderService = inject(OrderService);
  private readonly paymentService = inject(PaymentService);
  private readonly toastService = inject(NotificationService);

  private readonly reloadTrigger$ = new Subject<void>();
  private readonly announcedMilestones = new Set<string>();
  private currentAttemptIdempotencyKey: string | null = null;

  protected readonly loading = signal(true);
  protected readonly cancelling = signal(false);
  protected readonly initiating = signal(false);
  protected readonly verifying = signal(false);
  protected readonly loadError = signal<ApiError | null>(null);
  protected readonly actionError = signal<string | null>(null);
  protected readonly reservation = signal<Reservation | null>(null);
  protected readonly order = signal<Order | null>(null);
  protected readonly activePayment = signal<InitiatePaymentResponse | null>(null);
  protected readonly verifyResult = signal<PaymentVerifyResponse | null>(null);
  protected readonly initiationUnknownPayment = signal<{
    payment_id: string;
    payment_reference?: string;
  } | null>(null);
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
    if (
      res.status === 'ACTIVE' &&
      (res.is_expired || this.remainingSeconds() <= 0)
    ) {
      return 'EXPIRED';
    }
    return res.status;
  });

  protected readonly bannerState = computed<
    'normal' | 'warning' | 'expired' | 'cancelled' | 'confirmed'
  >(() => {
    const res = this.reservation();
    if (!res) {
      return 'expired';
    }
    if (
      res.status === 'CONFIRMED' ||
      this.verifyResult()?.order_status === 'CONFIRMED'
    ) {
      return 'confirmed';
    }
    if (res.status === 'CANCELLED') {
      return 'cancelled';
    }
    if (
      res.status !== 'ACTIVE' ||
      res.is_expired ||
      this.remainingSeconds() <= 0
    ) {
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
        this.remainingSeconds() > 0 &&
        !this.order() &&
        !this.activePayment(),
    );
  });

  protected readonly canPay = computed(() => {
    const res = this.reservation();
    return Boolean(
      res &&
        res.status === 'ACTIVE' &&
        !res.is_expired &&
        this.remainingSeconds() > 0 &&
        !this.activePayment() &&
        !this.verifyResult() &&
        !this.initiationUnknownPayment(),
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
        this.restoreReturnQueryState();
      });
  }

  protected reloadReservation(): void {
    this.reloadTrigger$.next();
  }

  protected onProceedToSkyPay(res: Reservation): void {
    if (!this.canPay() || this.initiating()) {
      return;
    }

    this.initiating.set(true);
    this.actionError.set(null);

    const existingOrder = this.order();
    const order$ = existingOrder
      ? of(existingOrder)
      : this.orderService.checkoutReservation(res.id).pipe(
          catchError((err: unknown) => {
            const apiErr = extractApiError(err);
            const details = apiErr.details as
              | { order_id?: string }
              | undefined;
            if (
              apiErr.status === 409 &&
              apiErr.code === 'RESERVATION_ALREADY_CHECKED_OUT' &&
              details?.order_id
            ) {
              return this.orderService.getOrder(details.order_id);
            }
            throw err;
          }),
        );

    order$
      .pipe(
        switchMap((ord) => {
          this.order.set(ord);
          const pendingExisting = ord.payments?.find(
            (p) =>
              p.status === 'PENDING' ||
              p.status === 'INITIATION_UNKNOWN' ||
              p.status === 'INITIATING',
          );
          if (pendingExisting?.status === 'INITIATION_UNKNOWN') {
            this.initiationUnknownPayment.set({
              payment_id: pendingExisting.id,
              payment_reference: pendingExisting.payment_reference,
            });
            return EMPTY;
          }
          if (!this.currentAttemptIdempotencyKey) {
            this.currentAttemptIdempotencyKey =
              pendingExisting?.idempotency_key || this.newIdempotencyKey();
          }
          return this.paymentService.initiatePayment({
            order_id: ord.id,
            idempotency_key: this.currentAttemptIdempotencyKey,
          });
        }),
        finalize(() => this.initiating.set(false)),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe({
        next: (initResp) => {
          this.activePayment.set(initResp);
          this.milestoneAnnouncement.set(
            `SkyPay payment session ${initResp.payment.payment_reference} created.`,
          );
        },
        error: (err: unknown) => {
          const apiErr = extractApiError(err);
          const details = apiErr.details as
            | { payment_id?: string; payment_reference?: string }
            | undefined;
          if (
            apiErr.code === 'PAYMENT_INITIATION_UNKNOWN' ||
            apiErr.code === 'INITIATION_UNKNOWN_RECONCILE_REQUIRED'
          ) {
            if (details?.payment_id) {
              this.initiationUnknownPayment.set({
                payment_id: details.payment_id,
                payment_reference: details.payment_reference,
              });
            }
          }
          this.actionError.set(apiErr.message);
          if (apiErr.status === 409) {
            this.reloadTrigger$.next();
          }
        },
      });
  }

  protected onVerifyPayment(paymentId: string): void {
    if (!paymentId || this.verifying()) {
      return;
    }

    this.verifying.set(true);
    this.actionError.set(null);

    this.paymentService
      .verifyPayment(paymentId)
      .pipe(
        finalize(() => this.verifying.set(false)),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe({
        next: (res) => this.applyVerifyResponse(res),
        error: (err: unknown) => {
          const apiErr = extractApiError(err);
          this.actionError.set(apiErr.message);
        },
      });
  }

  protected onMockComplete(
    paymentId: string,
    status: 'SUCCESS' | 'FAILED' | 'CANCELLED',
  ): void {
    if (!paymentId || this.verifying()) {
      return;
    }

    this.verifying.set(true);
    this.actionError.set(null);

    this.paymentService
      .mockCompletePayment(paymentId, status)
      .pipe(
        finalize(() => this.verifying.set(false)),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe({
        next: (res) => this.applyVerifyResponse(res),
        error: (err: unknown) => {
          const apiErr = extractApiError(err);
          this.actionError.set(apiErr.message);
        },
      });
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

  protected isMockCheckoutUrl(url: string | undefined): boolean {
    return Boolean(url && url.includes('mock_ref='));
  }

  protected formatMoney(amount: string, currency = 'ETB'): string {
    return formatEtbCurrency(amount, currency);
  }

  private applyVerifyResponse(res: PaymentVerifyResponse): void {
    if (res.order_status === 'PENDING' && res.payment.status === 'PENDING') {
      const current = this.activePayment();
      if (current) {
        this.activePayment.set({
          ...current,
          payment: res.payment,
        });
      }
      this.toastService.show(
        'info',
        'Payment Still Pending',
        'SkyPay reports this payment is still awaiting completion.',
      );
      return;
    }

    this.verifyResult.set(res);
    this.initiationUnknownPayment.set(null);
    this.activePayment.set(null);

    const ord = this.order();
    if (ord) {
      this.order.set({
        ...ord,
        status: res.order_status as Order['status'],
      });
    }

    const currRes = this.reservation();
    if (currRes && res.order_status === 'CONFIRMED') {
      this.reservation.set({ ...currRes, status: 'CONFIRMED' });
      this.toastService.success(
        'Payment Confirmed',
        `Issued ${res.tickets_issued} electronic ticket(s).`,
      );
    } else if (
      currRes &&
      (res.order_status === 'FAILED' || res.order_status === 'CANCELLED')
    ) {
      this.reservation.set({ ...currRes, status: 'CANCELLED' });
    }
  }

  private restoreReturnQueryState(): void {
    const qp = this.route.snapshot.queryParamMap;
    const orderId = qp?.get('order_id');
    const paymentId = qp?.get('payment_id');
    if (orderId && !this.order()) {
      this.orderService
        .getOrder(orderId)
        .pipe(takeUntilDestroyed(this.destroyRef))
        .subscribe({
          next: (ord) => this.order.set(ord),
          error: () => {
            /* ignore stale query param */
          },
        });
    }
    if (paymentId && !this.activePayment() && !this.verifyResult()) {
      this.paymentService
        .getPayment(paymentId)
        .pipe(takeUntilDestroyed(this.destroyRef))
        .subscribe({
          next: (p: Payment) => {
            if (p.status === 'INITIATION_UNKNOWN') {
              this.initiationUnknownPayment.set({
                payment_id: p.id,
                payment_reference: p.payment_reference,
              });
            } else if (p.status === 'PENDING') {
              this.activePayment.set({
                payment: p,
                order_status: this.order()?.status ?? 'PENDING',
              });
            }
          },
          error: () => {
            /* ignore stale query param */
          },
        });
    }
  }

  private newIdempotencyKey(): string {
    if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
      return crypto.randomUUID();
    }
    return `idem-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
  }

  private checkMilestones(): void {
    const res = this.reservation();
    if (!res || res.status !== 'ACTIVE') {
      return;
    }
    const rem = this.remainingSeconds();
    const milestones: Array<{ sec: number; msg: string }> = [
      {
        sec: 300,
        msg: '5 minutes remaining to complete your ticket reservation.',
      },
      {
        sec: 120,
        msg: '2 minutes remaining before your ticket hold expires.',
      },
      {
        sec: 60,
        msg: '1 minute remaining before your ticket hold expires.',
      },
      {
        sec: 10,
        msg: '10 seconds remaining before your ticket hold expires.',
      },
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
