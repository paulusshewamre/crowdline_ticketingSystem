import { DatePipe } from '@angular/common';
import {
  Component,
  computed,
  DestroyRef,
  inject,
  OnInit,
  signal,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { Subscription } from 'rxjs';

import {
  ApiError,
  extractApiError,
} from '../../../core/models/api-error.model';
import { PaginationMeta } from '../../../core/models/api-response.model';
import { UserNotification } from '../../../core/models/notification.model';
import { AuthService } from '../../../core/services/auth.service';
import { NotificationCenterService } from '../../../core/services/notification-center.service';
import { NotificationService } from '../../../core/services/notification.service';
import { EmptyState } from '../../components/empty-state/empty-state';
import { ErrorState } from '../../components/error-state/error-state';
import { LoadingState } from '../../components/loading-state/loading-state';

export type NotificationFilterTab = 'ALL' | 'UNREAD' | 'READ';

export interface NotificationTabOption {
  label: string;
  value: NotificationFilterTab;
}

@Component({
  standalone: true,
  imports: [
    DatePipe,
    RouterLink,
    LoadingState,
    ErrorState,
    EmptyState,
  ],
  selector: 'app-notifications-page',
  templateUrl: './notifications-page.html',
})
export class NotificationsPage implements OnInit {
  private readonly route = inject(ActivatedRoute);
  private readonly destroyRef = inject(DestroyRef);
  private readonly authService = inject(AuthService);
  protected readonly notificationCenter = inject(NotificationCenterService);
  private readonly toastService = inject(NotificationService);

  private activeRequest: Subscription | null = null;

  protected readonly filterTabs: readonly NotificationTabOption[] = [
    { label: 'All', value: 'ALL' },
    { label: 'Unread', value: 'UNREAD' },
    { label: 'Read', value: 'READ' },
  ];

  protected readonly portalLabel = signal<string>('Notification Center');
  protected readonly loading = signal(true);
  protected readonly loadError = signal<ApiError | null>(null);
  protected readonly notifications = signal<UserNotification[]>([]);
  protected readonly pagination = signal<PaginationMeta>({
    page: 1,
    limit: 20,
    total: 0,
    total_pages: 1,
  });

  protected readonly activeTab = signal<NotificationFilterTab>('ALL');
  protected readonly page = signal(1);
  protected readonly limit = 20;
  protected readonly markingIds = signal<ReadonlySet<string>>(new Set());

  protected readonly totalPages = computed(() =>
    Math.max(1, this.pagination().total_pages),
  );

  protected readonly rangeStart = computed(() => {
    const meta = this.pagination();
    if (meta.total === 0) {
      return 0;
    }
    return (meta.page - 1) * meta.limit + 1;
  });

  protected readonly rangeEnd = computed(() => {
    const meta = this.pagination();
    return Math.min(meta.page * meta.limit, meta.total);
  });

  protected readonly emptyTitle = computed(() => {
    const tab = this.activeTab();
    if (tab === 'UNREAD') {
      return 'No unread notifications';
    }
    if (tab === 'READ') {
      return 'No read notifications';
    }
    return 'No notifications yet';
  });

  protected readonly emptyDescription = computed(() => {
    const tab = this.activeTab();
    if (tab === 'UNREAD') {
      return 'You are all caught up. New account and operational alerts will appear here.';
    }
    if (tab === 'READ') {
      return 'Notifications you have already reviewed will appear under this tab.';
    }
    return 'Account updates, verification decisions, and activity notifications appear here.';
  });

  ngOnInit(): void {
    const portalFromRoute = this.route.snapshot.data['portal'];
    if (typeof portalFromRoute === 'string' && portalFromRoute.trim() !== '') {
      this.portalLabel.set(portalFromRoute.trim());
    }

    this.loadNotifications();
  }

  protected loadNotifications(): void {
    this.activeRequest?.unsubscribe();
    this.loading.set(true);
    this.loadError.set(null);

    const tab = this.activeTab();
    const isReadFilter: boolean | '' =
      tab === 'UNREAD' ? false : tab === 'READ' ? true : '';

    this.activeRequest = this.notificationCenter
      .listNotifications({
        is_read: isReadFilter,
        page: this.page(),
        limit: this.limit,
      })
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (res) => {
          this.notifications.set(res.data?.notifications ?? []);
          if (res.pagination) {
            this.pagination.set(res.pagination);
          }
          this.loading.set(false);
        },
        error: (err: unknown) => {
          this.loadError.set(extractApiError(err));
          this.loading.set(false);
        },
      });
  }

  protected onSelectTab(tab: NotificationFilterTab): void {
    if (this.activeTab() === tab) {
      return;
    }
    this.activeTab.set(tab);
    this.page.set(1);
    this.loadNotifications();
  }

  protected isMarking(notificationId: string): boolean {
    return this.markingIds().has(notificationId);
  }

  protected markAsRead(item: UserNotification): void {
    if (item.is_read || this.isMarking(item.id)) {
      return;
    }

    this.markingIds.update((prev) => {
      const next = new Set(prev);
      next.add(item.id);
      return next;
    });

    this.notificationCenter
      .markAsRead(item.id, { knownUnread: !item.is_read })
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (updated) => {
          this.markingIds.update((prev) => {
            const next = new Set(prev);
            next.delete(item.id);
            return next;
          });

          if (this.activeTab() === 'UNREAD') {
            let remainingOnPage = 0;
            this.notifications.update((items) => {
              const next = items.filter((entry) => entry.id !== item.id);
              remainingOnPage = next.length;
              return next;
            });
            this.pagination.update((meta) => {
              const nextTotal = Math.max(0, meta.total - 1);
              return {
                ...meta,
                total: nextTotal,
                total_pages:
                  nextTotal > 0 ? Math.ceil(nextTotal / meta.limit) : 0,
              };
            });
            if (remainingOnPage === 0 && this.page() > 1) {
              this.page.update((p) => Math.max(1, p - 1));
              this.loadNotifications();
            }
          } else {
            this.notifications.update((items) =>
              items.map((entry) =>
                entry.id === item.id
                  ? { ...entry, ...updated, is_read: true }
                  : entry,
              ),
            );
          }
        },
        error: (err: unknown) => {
          this.markingIds.update((prev) => {
            const next = new Set(prev);
            next.delete(item.id);
            return next;
          });
          const apiErr = extractApiError(err);
          this.toastService.error(
            'Unable to Update Notification',
            apiErr.message,
            apiErr.requestId,
          );
        },
      });
  }

  protected getActionRoute(item: UserNotification): string | null {
    if (this.authService.isOrganizer()) {
      if (
        item.type === 'ORGANIZER_APPROVED' ||
        item.type === 'ORGANIZER_REJECTED'
      ) {
        return '/organizer/profile';
      }
      if (
        item.type === 'EVENT_APPROVED' ||
        item.type === 'EVENT_REJECTED' ||
        item.type === 'EVENT_CHANGES_REQUESTED' ||
        item.type === 'EVENT_SUSPENDED' ||
        item.type === 'EVENT_UNSUSPENDED'
      ) {
        if (item.entity_id && item.entity_id.trim() !== '') {
          return `/organizer/events/${encodeURIComponent(item.entity_id.trim())}/edit`;
        }
        return '/organizer/events';
      }
      if (item.type === 'NEW_TICKET_SALE') {
        return '/organizer/sales';
      }
    }
    if (this.authService.isCustomer()) {
      if (
        item.type === 'EVENT_SUSPENDED' ||
        item.type === 'TICKET_PURCHASE_CONFIRMED'
      ) {
        return '/customer/tickets';
      }
      if (
        item.type === 'ORDER_REFUND_REQUIRED' ||
        item.type === 'ORDER_REFUNDED'
      ) {
        return '/customer/orders';
      }
    }
    return null;
  }

  protected getActionLabel(item: UserNotification): string {
    if (item.type === 'ORGANIZER_REJECTED') {
      return 'Review Feedback & Resubmit';
    }
    if (item.type === 'ORGANIZER_APPROVED') {
      return 'View Verified Profile';
    }
    if (item.type === 'EVENT_CHANGES_REQUESTED') {
      return 'Update & Resubmit Event';
    }
    if (item.type === 'EVENT_SUSPENDED') {
      return this.authService.isCustomer()
        ? 'View Affected Tickets'
        : 'Review Suspension Notice';
    }
    if (item.type === 'TICKET_PURCHASE_CONFIRMED') {
      return 'View My Tickets';
    }
    if (
      item.type === 'ORDER_REFUND_REQUIRED' ||
      item.type === 'ORDER_REFUNDED'
    ) {
      return 'View Order Details';
    }
    if (item.type === 'NEW_TICKET_SALE') {
      return 'View Sales';
    }
    if (
      item.type === 'EVENT_APPROVED' ||
      item.type === 'EVENT_REJECTED' ||
      item.type === 'EVENT_UNSUSPENDED'
    ) {
      return 'View My Events';
    }
    return 'View Details';
  }

  protected formatTypeLabel(rawType: string): string {
    if (!rawType) {
      return 'SYSTEM';
    }
    return rawType.replace(/_/g, ' ');
  }

  protected goToPage(nextPage: number): void {
    const maxPages = this.totalPages();
    if (nextPage < 1 || nextPage > maxPages || nextPage === this.page()) {
      return;
    }
    this.page.set(nextPage);
    this.loadNotifications();
  }
}
