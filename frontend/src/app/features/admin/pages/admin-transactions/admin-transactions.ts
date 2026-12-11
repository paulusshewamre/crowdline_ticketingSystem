import {
  ChangeDetectionStrategy,
  Component,
  HostListener,
  inject,
  OnInit,
  signal,
} from '@angular/core';
import { FormsModule } from '@angular/forms';
import { firstValueFrom } from 'rxjs';

import { extractApiError } from '../../../../core/models/api-error.model';
import { PaginationMeta } from '../../../../core/models/api-response.model';
import { AdminPaymentListItem } from '../../../../core/models/dashboard.model';
import { Order, OrderStatus } from '../../../../core/models/order.model';
import { PaymentStatus } from '../../../../core/models/payment.model';
import { NotificationService } from '../../../../core/services/notification.service';
import { OrderService } from '../../../../core/services/order.service';
import { PaymentService } from '../../../../core/services/payment.service';
import { EmptyState } from '../../../../shared/components/empty-state/empty-state';
import { ErrorState } from '../../../../shared/components/error-state/error-state';
import { LoadingState } from '../../../../shared/components/loading-state/loading-state';
import { OrderStatusBadgeComponent } from '../../../../shared/components/status-badge/order-status-badge';
import {
  formatEtbCurrency,
  formatTableDateTime,
} from '../../../../shared/utils/event-format.util';

@Component({
  selector: 'app-admin-transactions-page',
  standalone: true,
  imports: [
    FormsModule,
    LoadingState,
    ErrorState,
    EmptyState,
    OrderStatusBadgeComponent,
  ],
  templateUrl: './admin-transactions.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AdminTransactionsPage implements OnInit {
  private readonly orderService = inject(OrderService);
  private readonly paymentService = inject(PaymentService);
  private readonly notifications = inject(NotificationService);

  protected readonly activeSection = signal<'refunds' | 'payments'>('refunds');

  // Refund Required Queue state
  protected readonly orderStatusFilter = signal<OrderStatus | 'ALL'>('REFUND_REQUIRED');
  protected readonly ordersPage = signal(1);
  protected readonly ordersLoading = signal(true);
  protected readonly ordersError = signal<string | null>(null);
  protected readonly ordersRequestId = signal<string | null>(null);
  protected readonly orders = signal<Order[]>([]);
  protected readonly ordersPagination = signal<PaginationMeta>({
    page: 1,
    limit: 20,
    total: 0,
    total_pages: 0,
  });

  // Refund Resolution modal state
  protected readonly refundModalOrder = signal<Order | null>(null);
  protected readonly resolutionNotes = signal('');
  protected readonly externalRefundRef = signal('');
  protected readonly resolvingRefund = signal(false);
  protected readonly refundModalError = signal<string | null>(null);

  // Payment Monitor state
  protected readonly paymentStatusFilter = signal<PaymentStatus | 'ALL'>('ALL');
  protected readonly paymentSearch = signal('');
  protected readonly paymentsPage = signal(1);
  protected readonly paymentsLoading = signal(true);
  protected readonly paymentsError = signal<string | null>(null);
  protected readonly paymentsRequestId = signal<string | null>(null);
  protected readonly payments = signal<AdminPaymentListItem[]>([]);
  protected readonly paymentsPagination = signal<PaginationMeta>({
    page: 1,
    limit: 20,
    total: 0,
    total_pages: 0,
  });
  protected readonly verifyingPaymentId = signal<string | null>(null);

  protected readonly paymentStatuses: readonly (PaymentStatus | 'ALL')[] = [
    'ALL',
    'INITIATION_UNKNOWN',
    'PENDING',
    'INITIATING',
    'SUCCESS',
    'FAILED',
    'CANCELLED',
  ];

  @HostListener('document:keydown.escape')
  protected onEscape(): void {
    if (this.refundModalOrder() && !this.resolvingRefund()) {
      this.closeRefundModal();
    }
  }

  ngOnInit(): void {
    void this.loadOrders();
    void this.loadPayments();
  }

  protected onOrderStatusChange(status: OrderStatus | 'ALL'): void {
    this.orderStatusFilter.set(status);
    this.ordersPage.set(1);
    void this.loadOrders();
  }

  protected goToOrdersPage(target: number): void {
    if (target < 1 || target > Math.max(1, this.ordersPagination().total_pages)) {
      return;
    }
    this.ordersPage.set(target);
    void this.loadOrders();
  }

  protected async loadOrders(): Promise<void> {
    this.ordersLoading.set(true);
    this.ordersError.set(null);
    this.ordersRequestId.set(null);

    try {
      const res = await firstValueFrom(
        this.orderService.listAdminOrders({
          status: this.orderStatusFilter(),
          page: this.ordersPage(),
          limit: 20,
        }),
      );
      this.orders.set(res.items);
      this.ordersPagination.set(res.pagination);
    } catch (err) {
      const apiErr = extractApiError(err);
      this.ordersError.set(apiErr.message);
      this.ordersRequestId.set(apiErr.requestId);
    } finally {
      this.ordersLoading.set(false);
    }
  }

  protected openRefundModal(order: Order): void {
    this.refundModalOrder.set(order);
    this.resolutionNotes.set('');
    this.externalRefundRef.set('');
    this.refundModalError.set(null);
  }

  protected closeRefundModal(): void {
    this.refundModalOrder.set(null);
    this.resolutionNotes.set('');
    this.externalRefundRef.set('');
    this.refundModalError.set(null);
  }

  protected async submitManualRefund(): Promise<void> {
    const order = this.refundModalOrder();
    const notes = this.resolutionNotes().trim();
    if (!order || notes.length < 3 || this.resolvingRefund()) {
      return;
    }

    this.resolvingRefund.set(true);
    this.refundModalError.set(null);

    try {
      const extRef = this.externalRefundRef().trim();
      await firstValueFrom(
        this.orderService.resolveManualRefund(order.id, {
          resolution_notes: notes,
          ...(extRef ? { external_refund_ref: extRef } : {}),
        }),
      );
      this.notifications.success(
        'Refund Recorded',
        `Order ${order.order_number} marked as REFUNDED.`,
      );
      this.closeRefundModal();
      await Promise.all([this.loadOrders(), this.loadPayments()]);
    } catch (err) {
      const apiErr = extractApiError(err);
      this.refundModalError.set(apiErr.message);
    } finally {
      this.resolvingRefund.set(false);
    }
  }

  protected applyPaymentFilters(): void {
    this.paymentsPage.set(1);
    void this.loadPayments();
  }

  protected resetPaymentFilters(): void {
    this.paymentStatusFilter.set('ALL');
    this.paymentSearch.set('');
    this.paymentsPage.set(1);
    void this.loadPayments();
  }

  protected goToPaymentsPage(target: number): void {
    if (target < 1 || target > Math.max(1, this.paymentsPagination().total_pages)) {
      return;
    }
    this.paymentsPage.set(target);
    void this.loadPayments();
  }

  protected async loadPayments(): Promise<void> {
    this.paymentsLoading.set(true);
    this.paymentsError.set(null);
    this.paymentsRequestId.set(null);

    try {
      const res = await firstValueFrom(
        this.paymentService.listAdminPayments({
          status: this.paymentStatusFilter(),
          q: this.paymentSearch(),
          page: this.paymentsPage(),
          limit: 20,
        }),
      );
      this.payments.set(res.items);
      this.paymentsPagination.set(res.pagination);
    } catch (err) {
      const apiErr = extractApiError(err);
      this.paymentsError.set(apiErr.message);
      this.paymentsRequestId.set(apiErr.requestId);
    } finally {
      this.paymentsLoading.set(false);
    }
  }

  protected canVerifyPayment(status: PaymentStatus): boolean {
    return (
      status === 'INITIATING' ||
      status === 'PENDING' ||
      status === 'INITIATION_UNKNOWN'
    );
  }

  protected async verifyPaymentStatus(payment: AdminPaymentListItem): Promise<void> {
    if (this.verifyingPaymentId() !== null) {
      return;
    }
    this.verifyingPaymentId.set(payment.id);

    try {
      const res = await firstValueFrom(
        this.paymentService.verifyPayment(payment.id),
      );
      const summary = res.refund_required
        ? `Order ${payment.order_number} flagged REFUND_REQUIRED.`
        : `Payment ${payment.payment_reference} status: ${res.payment.status} (Order: ${res.order_status}).`;
      this.notifications.success('Verification Complete', summary);
      await Promise.all([this.loadPayments(), this.loadOrders()]);
    } catch (err) {
      const apiErr = extractApiError(err);
      this.notifications.error(
        'Verification failed',
        apiErr.message,
        apiErr.requestId,
      );
    } finally {
      this.verifyingPaymentId.set(null);
    }
  }

  protected latestPaymentRef(order: Order): string {
    return order.payments?.[0]?.payment_reference ?? '—';
  }

  protected formatMoney(amount: string, currency = 'ETB'): string {
    return formatEtbCurrency(amount, currency);
  }

  protected formatDate(iso: string | undefined): string {
    return formatTableDateTime(iso);
  }
}
