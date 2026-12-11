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
import { RouterLink } from '@angular/router';
import { catchError, EMPTY, finalize, Subject, switchMap, tap } from 'rxjs';

import {
  ApiError,
  extractApiError,
} from '../../../../core/models/api-error.model';
import { PaginationMeta } from '../../../../core/models/api-response.model';
import { Order, OrderStatus } from '../../../../core/models/order.model';
import { NotificationService } from '../../../../core/services/notification.service';
import { OrderService } from '../../../../core/services/order.service';
import { PaymentService } from '../../../../core/services/payment.service';
import { EmptyState } from '../../../../shared/components/empty-state/empty-state';
import { ErrorState } from '../../../../shared/components/error-state/error-state';
import { LoadingState } from '../../../../shared/components/loading-state/loading-state';
import { OrderStatusBadgeComponent } from '../../../../shared/components/status-badge/order-status-badge';
import { formatEtbCurrency } from '../../../../shared/utils/event-format.util';

const ORDER_STATUS_FILTERS: ReadonlyArray<OrderStatus | 'ALL'> = [
  'ALL',
  'PENDING',
  'CONFIRMED',
  'FAILED',
  'CANCELLED',
  'EXPIRED',
  'REFUND_REQUIRED',
  'REFUNDED',
];

@Component({
  selector: 'app-customer-orders-page',
  standalone: true,
  imports: [
    DatePipe,
    RouterLink,
    LoadingState,
    ErrorState,
    EmptyState,
    OrderStatusBadgeComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="space-y-6 pb-12" (keydown.escape)="closeDetailDrawer()">
      <header class="flex flex-col justify-between gap-4 sm:flex-row sm:items-end">
        <div>
          <h1 class="text-2xl font-bold text-text-primary">My Orders</h1>
          <p class="mt-1 text-sm text-text-secondary">
            Track ticket checkout orders, SkyPay payment attempts, and manual refund statuses.
          </p>
        </div>

        <div class="flex items-center gap-3">
          <label for="order-status-filter" class="sr-only">Filter by status</label>
          <select
            id="order-status-filter"
            data-testid="order-status-filter"
            [value]="statusFilter()"
            (change)="onStatusFilterChange($any($event.target).value)"
            class="h-10 rounded-lg border border-border-strong bg-white px-3 text-sm text-text-primary focus:border-brand-action focus:ring-2 focus:ring-brand-action/20 focus:outline-none"
          >
            @for (st of statusOptions; track st) {
              <option [value]="st">
                {{ st === 'ALL' ? 'All Statuses' : st.replace('_', ' ') }}
              </option>
            }
          </select>
        </div>
      </header>

      @if (loading()) {
        <app-loading-state message="Loading your orders..." />
      } @else if (loadError(); as err) {
        <app-error-state
          title="Unable to load orders"
          [message]="err.message"
          [requestId]="err.requestId"
          (retry)="loadOrders()"
        />
      } @else if (orders().length === 0) {
        <app-empty-state
          title="No orders found"
          description="When you reserve tickets and proceed to checkout, your orders and payment receipts will appear here."
        >
          <a
            routerLink="/events"
            class="inline-flex min-h-10 items-center rounded-lg bg-brand-action px-4 py-2 text-sm font-semibold text-white transition hover:bg-brand-action-hover"
          >
            Browse Events
          </a>
        </app-empty-state>
      } @else {
        <div class="overflow-hidden rounded-xl border border-border-subtle bg-white shadow-xs">
          <div class="overflow-x-auto">
            <table class="min-w-full divide-y divide-border-subtle text-left text-sm">
              <thead class="bg-surface-subtle text-xs font-semibold tracking-wide text-text-secondary uppercase">
                <tr>
                  <th class="px-4 py-3">Order #</th>
                  <th class="px-4 py-3">Status</th>
                  <th class="px-4 py-3">Created</th>
                  <th class="px-4 py-3 text-right">Total</th>
                  <th class="px-4 py-3 text-right">Actions</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-divider">
                @for (ord of orders(); track ord.id) {
                  <tr
                    data-testid="order-row"
                    class="transition hover:bg-slate-50/70"
                  >
                    <td class="px-4 py-3.5 font-mono text-xs font-semibold text-text-primary">
                      {{ ord.order_number }}
                    </td>
                    <td class="px-4 py-3.5">
                      <app-order-status-badge [status]="ord.status" />
                    </td>
                    <td class="px-4 py-3.5 text-xs text-text-secondary">
                      {{ ord.created_at | date: 'MMM d, y · h:mm a' }}
                    </td>
                    <td class="px-4 py-3.5 text-right font-semibold text-text-primary tabular-nums">
                      {{ formatMoney(ord.total_amount, ord.currency) }}
                    </td>
                    <td class="px-4 py-3.5 text-right">
                      <div class="inline-flex items-center justify-end gap-2">
                        @if (ord.status === 'PENDING') {
                          <a
                            [routerLink]="['/customer/checkout', ord.reservation_id]"
                            [queryParams]="{ order_id: ord.id }"
                            class="rounded-lg border border-brand-action px-3 py-1.5 text-xs font-semibold text-brand-action transition hover:bg-brand-tint"
                          >
                            Resume Pay
                          </a>
                        }
                        @if (ord.status === 'CONFIRMED') {
                          <a
                            routerLink="/customer/tickets"
                            [queryParams]="{ event_id: ord.event_id }"
                            class="rounded-lg border border-emerald-300 bg-emerald-50 px-3 py-1.5 text-xs font-semibold text-emerald-800 transition hover:bg-emerald-100"
                          >
                            View Tickets
                          </a>
                        }
                        <button
                          type="button"
                          data-testid="view-order-detail-btn"
                          (click)="openDetailDrawer(ord.id)"
                          class="rounded-lg border border-border-strong bg-white px-3 py-1.5 text-xs font-semibold text-text-primary transition hover:bg-slate-50"
                        >
                          Details
                        </button>
                      </div>
                    </td>
                  </tr>
                }
              </tbody>
            </table>
          </div>

          @if (pagination(); as pg) {
            <footer class="flex flex-wrap items-center justify-between gap-3 border-t border-border-subtle bg-surface-subtle px-4 py-3 text-xs text-text-secondary">
              <span>{{ paginationSummary() }}</span>
              <div class="flex items-center gap-2">
                <button
                  type="button"
                  (click)="goToPage(pg.page - 1)"
                  [disabled]="pg.page <= 1"
                  class="min-h-8 rounded-lg border border-border-strong bg-white px-3 font-medium text-text-primary disabled:opacity-50"
                >
                  Previous
                </button>
                <span class="px-2 font-medium tabular-nums">
                  Page {{ pg.page }} of {{ pg.total_pages || 1 }}
                </span>
                <button
                  type="button"
                  (click)="goToPage(pg.page + 1)"
                  [disabled]="pg.page >= pg.total_pages"
                  class="min-h-8 rounded-lg border border-border-strong bg-white px-3 font-medium text-text-primary disabled:opacity-50"
                >
                  Next
                </button>
              </div>
            </footer>
          }
        </div>
      }

      <!-- Slide-over Order Detail Drawer -->
      @if (drawerOpen()) {
        <div class="fixed inset-0 z-40 flex justify-end">
          <div
            aria-hidden="true"
            (click)="closeDetailDrawer()"
            class="fixed inset-0 bg-slate-900/50"
          ></div>
          <section
            role="dialog"
            aria-modal="true"
            aria-label="Order details"
            data-testid="order-detail-drawer"
            class="relative z-10 flex h-full w-full max-w-lg flex-col overflow-y-auto bg-white p-6 shadow-xl"
          >
            <div class="flex items-center justify-between border-b border-border-subtle pb-4">
              <h2 class="text-lg font-bold text-text-primary">Order Details</h2>
              <button
                type="button"
                (click)="closeDetailDrawer()"
                aria-label="Close order details"
                class="rounded-lg p-1.5 text-text-secondary hover:bg-slate-100"
              >
                ✕
              </button>
            </div>

            @if (detailLoading()) {
              <div class="py-8">
                <app-loading-state message="Loading order details..." />
              </div>
            } @else if (detailError(); as derr) {
              <div class="mt-4">
                <app-error-state
                  title="Unable to load order details"
                  [message]="derr.message"
                  [requestId]="derr.requestId"
                  (retry)="reloadSelectedOrder()"
                />
              </div>
            } @else if (selectedOrder(); as detail) {
              <div class="mt-5 space-y-5">
                <div class="flex items-center justify-between">
                  <div>
                    <p class="text-xs text-text-muted">Order Number</p>
                    <p class="font-mono text-sm font-bold text-text-primary">
                      {{ detail.order_number }}
                    </p>
                  </div>
                  <app-order-status-badge [status]="detail.status" />
                </div>

                @if (detail.status === 'REFUND_REQUIRED') {
                  <div
                    role="alert"
                    class="rounded-xl border border-orange-200 bg-orange-50 p-3.5 text-xs text-orange-950"
                  >
                    Payment succeeded, but this order could not be fulfilled (due to event suspension or hold-expiry sellout). Administrators have queued a manual refund.
                  </div>
                }

                <div class="space-y-2">
                  <h3 class="text-xs font-semibold tracking-wide text-text-muted uppercase">
                    Line Items
                  </h3>
                  @for (item of detail.items ?? []; track item.id) {
                    <div class="flex items-center justify-between rounded-lg border border-divider bg-surface-subtle p-3 text-xs">
                      <div>
                        <p class="font-semibold text-text-primary">
                          {{ item.ticket_category_name || 'Ticket Tier' }}
                        </p>
                        <p class="text-text-secondary tabular-nums">
                          {{ item.quantity }} × {{ formatMoney(item.unit_price, detail.currency) }}
                        </p>
                      </div>
                      <p class="font-bold text-text-primary tabular-nums">
                        {{ formatMoney(item.line_total, detail.currency) }}
                      </p>
                    </div>
                  }
                  <div class="flex items-center justify-between border-t border-divider pt-2 text-sm font-bold text-text-primary">
                    <span>Order Total</span>
                    <span class="tabular-nums">
                      {{ formatMoney(detail.total_amount, detail.currency) }}
                    </span>
                  </div>
                </div>

                <div class="space-y-2">
                  <h3 class="text-xs font-semibold tracking-wide text-text-muted uppercase">
                    Payment Attempts
                  </h3>
                  @if ((detail.payments ?? []).length === 0) {
                    <p class="text-xs text-text-muted">No SkyPay attempts recorded yet.</p>
                  } @else {
                    @for (pay of detail.payments ?? []; track pay.id) {
                      <div class="space-y-2 rounded-lg border border-border-subtle p-3 text-xs">
                        <div class="flex items-center justify-between gap-2">
                          <span class="font-mono font-semibold text-text-primary">
                            {{ pay.payment_reference }}
                          </span>
                          <app-order-status-badge [status]="pay.status" />
                        </div>
                        <div class="flex items-center justify-between text-text-secondary tabular-nums">
                          <span>{{ pay.provider }}</span>
                          <span>{{ formatMoney(pay.amount, pay.currency) }}</span>
                        </div>
                        @if (pay.provider_reference) {
                          <p class="font-mono text-[11px] text-text-muted">
                            Provider Ref: {{ pay.provider_reference }}
                          </p>
                        }
                        @if (pay.failure_reason) {
                          <p class="text-red-700">{{ pay.failure_reason }}</p>
                        }
                        @if (pay.status === 'PENDING' || pay.status === 'INITIATION_UNKNOWN') {
                          <button
                            type="button"
                            data-testid="drawer-verify-payment-btn"
                            (click)="verifyPaymentAttempt(pay.id)"
                            [disabled]="verifyingPaymentId() === pay.id"
                            class="min-h-9 w-full rounded-lg border border-brand-action bg-white px-3 py-1.5 text-xs font-semibold text-brand-action transition hover:bg-brand-tint disabled:opacity-50"
                          >
                            {{ verifyingPaymentId() === pay.id ? 'Verifying...' : 'Verify Payment Status' }}
                          </button>
                        }
                      </div>
                    }
                  }
                </div>
              </div>
            }
          </section>
        </div>
      }
    </div>
  `,
})
export class CustomerOrdersPage implements OnInit {
  private readonly orderService = inject(OrderService);
  private readonly paymentService = inject(PaymentService);
  private readonly toastService = inject(NotificationService);
  private readonly destroyRef = inject(DestroyRef);

  private readonly loadTrigger$ = new Subject<void>();
  private readonly detailTrigger$ = new Subject<string>();
  private currentSelectedOrderId: string | null = null;

  protected readonly statusOptions = ORDER_STATUS_FILTERS;
  protected readonly statusFilter = signal<OrderStatus | 'ALL'>('ALL');
  protected readonly page = signal(1);
  protected readonly loading = signal(true);
  protected readonly loadError = signal<ApiError | null>(null);
  protected readonly orders = signal<Order[]>([]);
  protected readonly pagination = signal<PaginationMeta | null>(null);

  protected readonly drawerOpen = signal(false);
  protected readonly detailLoading = signal(false);
  protected readonly detailError = signal<ApiError | null>(null);
  protected readonly selectedOrder = signal<Order | null>(null);
  protected readonly verifyingPaymentId = signal<string | null>(null);

  protected readonly paginationSummary = computed(() => {
    const pg = this.pagination();
    if (!pg || pg.total === 0) {
      return 'Showing 0 results';
    }
    const start = (pg.page - 1) * pg.limit + 1;
    const end = Math.min(pg.total, pg.page * pg.limit);
    return `Showing ${start}–${end} of ${pg.total}`;
  });

  ngOnInit(): void {
    this.loadTrigger$
      .pipe(
        tap(() => {
          this.loading.set(true);
          this.loadError.set(null);
        }),
        switchMap(() =>
          this.orderService
            .listOrders({
              status: this.statusFilter(),
              page: this.page(),
              limit: 20,
            })
            .pipe(
              catchError((err: unknown) => {
                this.loadError.set(extractApiError(err));
                this.loading.set(false);
                return EMPTY;
              }),
            ),
        ),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe((res) => {
        this.orders.set(res.items);
        this.pagination.set(res.pagination);
        this.loading.set(false);
      });

    this.detailTrigger$
      .pipe(
        tap(() => {
          this.detailLoading.set(true);
          this.detailError.set(null);
        }),
        switchMap((orderId) =>
          this.orderService.getOrder(orderId).pipe(
            catchError((err: unknown) => {
              this.detailError.set(extractApiError(err));
              this.detailLoading.set(false);
              return EMPTY;
            }),
          ),
        ),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe((detail) => {
        this.selectedOrder.set(detail);
        this.detailLoading.set(false);
      });

    this.loadOrders();
  }

  protected loadOrders(): void {
    this.loadTrigger$.next();
  }

  protected onStatusFilterChange(raw: string): void {
    this.statusFilter.set((raw || 'ALL') as OrderStatus | 'ALL');
    this.page.set(1);
    this.loadOrders();
  }

  protected goToPage(nextPage: number): void {
    const pg = this.pagination();
    if (!pg || nextPage < 1 || nextPage > pg.total_pages || nextPage === pg.page) {
      return;
    }
    this.page.set(nextPage);
    this.loadOrders();
  }

  protected openDetailDrawer(orderId: string): void {
    this.currentSelectedOrderId = orderId;
    this.selectedOrder.set(null);
    this.drawerOpen.set(true);
    this.detailTrigger$.next(orderId);
  }

  protected reloadSelectedOrder(): void {
    if (this.currentSelectedOrderId) {
      this.detailTrigger$.next(this.currentSelectedOrderId);
    }
  }

  protected closeDetailDrawer(): void {
    this.drawerOpen.set(false);
  }

  protected verifyPaymentAttempt(paymentId: string): void {
    if (this.verifyingPaymentId()) {
      return;
    }
    this.verifyingPaymentId.set(paymentId);
    this.paymentService
      .verifyPayment(paymentId)
      .pipe(
        finalize(() => this.verifyingPaymentId.set(null)),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe({
        next: (res) => {
          this.toastService.show(
            'info',
            'Payment Status Checked',
            `Order status is ${res.order_status}.`,
          );
          this.loadOrders();
          this.reloadSelectedOrder();
        },
        error: (err: unknown) => {
          const apiErr = extractApiError(err);
          this.toastService.error(
            'Verification Failed',
            apiErr.message,
            apiErr.requestId,
          );
        },
      });
  }

  protected formatMoney(amount: string, currency = 'ETB'): string {
    return formatEtbCurrency(amount, currency);
  }
}
