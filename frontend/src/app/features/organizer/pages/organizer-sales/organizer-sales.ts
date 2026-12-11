import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  OnInit,
  signal,
} from '@angular/core';
import { FormsModule } from '@angular/forms';
import { firstValueFrom } from 'rxjs';

import { extractApiError } from '../../../../core/models/api-error.model';
import { PaginationMeta } from '../../../../core/models/api-response.model';
import { OrganizerEvent } from '../../../../core/models/event.model';
import { ReportResponse } from '../../../../core/models/report.model';
import { NotificationService } from '../../../../core/services/notification.service';
import { ReportService } from '../../../../core/services/report.service';
import {
  DateRangeFilterComponent,
  DateRangeSelection,
} from '../../../../shared/components/date-range-filter/date-range-filter';
import { EmptyState } from '../../../../shared/components/empty-state/empty-state';
import { ErrorState } from '../../../../shared/components/error-state/error-state';
import { KpiCardComponent } from '../../../../shared/components/kpi-card/kpi-card';
import { LoadingState } from '../../../../shared/components/loading-state/loading-state';
import { OrderStatusBadgeComponent } from '../../../../shared/components/status-badge/order-status-badge';
import {
  formatEtbCurrency,
  formatTableDateTime,
} from '../../../../shared/utils/event-format.util';
import { OrganizerEventsService } from '../../services/organizer-events.service';

@Component({
  selector: 'app-organizer-sales-page',
  standalone: true,
  imports: [
    FormsModule,
    DateRangeFilterComponent,
    KpiCardComponent,
    LoadingState,
    ErrorState,
    EmptyState,
    OrderStatusBadgeComponent,
  ],
  templateUrl: './organizer-sales.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class OrganizerSalesPage implements OnInit {
  private readonly reportService = inject(ReportService);
  private readonly organizerEventsService = inject(OrganizerEventsService);
  private readonly notifications = inject(NotificationService);

  protected readonly fromDate = signal('');
  protected readonly toDate = signal('');
  protected readonly selectedEventId = signal('');
  protected readonly page = signal(1);
  protected readonly limit = 20;

  protected readonly events = signal<OrganizerEvent[]>([]);
  protected readonly loading = signal(true);
  protected readonly errorMessage = signal<string | null>(null);
  protected readonly errorRequestId = signal<string | null>(null);
  protected readonly exportingFormat = signal<'pdf' | 'xlsx' | null>(null);

  protected readonly report = signal<ReportResponse | null>(null);
  protected readonly pagination = signal<PaginationMeta>({
    page: 1,
    limit: 20,
    total: 0,
    total_pages: 0,
  });

  protected readonly currencyCode = computed(
    () => this.report()?.currency || 'ETB',
  );

  protected readonly rows = computed(() => this.report()?.rows ?? []);

  protected readonly grossTotalDisplay = computed(() => {
    const val = this.report()?.summary?.['gross_sales_amount'];
    return formatEtbCurrency(
      typeof val === 'string' || typeof val === 'number' ? val : '0.00',
      this.currencyCode(),
    );
  });

  protected readonly commissionTotalDisplay = computed(() => {
    const val = this.report()?.summary?.['platform_commission_amount'];
    return formatEtbCurrency(
      typeof val === 'string' || typeof val === 'number' ? val : '0.00',
      this.currencyCode(),
    );
  });

  protected readonly netTotalDisplay = computed(() => {
    const val = this.report()?.summary?.['net_organizer_revenue'];
    return formatEtbCurrency(
      typeof val === 'string' || typeof val === 'number' ? val : '0.00',
      this.currencyCode(),
    );
  });

  protected readonly confirmedOrdersCount = computed(() => {
    const val = this.report()?.summary?.['confirmed_orders'];
    return typeof val === 'number' ? val : 0;
  });

  ngOnInit(): void {
    void this.loadEvents();
    void this.loadTransactions();
  }

  protected onDateRangeChange(range: DateRangeSelection): void {
    this.fromDate.set(range.from);
    this.toDate.set(range.to);
    this.page.set(1);
    void this.loadTransactions();
  }

  protected onEventFilterChange(eventId: string): void {
    this.selectedEventId.set(eventId);
    this.page.set(1);
    void this.loadTransactions();
  }

  protected goToPage(targetPage: number): void {
    if (
      targetPage < 1 ||
      targetPage > Math.max(1, this.pagination().total_pages) ||
      targetPage === this.page()
    ) {
      return;
    }
    this.page.set(targetPage);
    void this.loadTransactions();
  }

  protected async loadTransactions(): Promise<void> {
    this.loading.set(true);
    this.errorMessage.set(null);
    this.errorRequestId.set(null);

    try {
      const res = await firstValueFrom(
        this.reportService.getOrganizerReport('transactions', {
          from: this.fromDate(),
          to: this.toDate(),
          event_id: this.selectedEventId(),
          page: this.page(),
          limit: this.limit,
        }),
      );
      this.report.set(res.report);
      this.pagination.set(res.pagination);
    } catch (err) {
      const apiErr = extractApiError(err);
      this.errorMessage.set(apiErr.message);
      this.errorRequestId.set(apiErr.requestId);
    } finally {
      this.loading.set(false);
    }
  }

  protected async exportFile(format: 'pdf' | 'xlsx'): Promise<void> {
    if (this.exportingFormat() !== null) {
      return;
    }
    this.exportingFormat.set(format);

    try {
      const file = await firstValueFrom(
        this.reportService.downloadReport('organizer', 'transactions', format, {
          from: this.fromDate(),
          to: this.toDate(),
          event_id: this.selectedEventId(),
        }),
      );
      const url = URL.createObjectURL(file.blob);
      const anchor = document.createElement('a');
      anchor.href = url;
      anchor.download = file.filename;
      document.body.appendChild(anchor);
      anchor.click();
      anchor.remove();
      URL.revokeObjectURL(url);
      this.notifications.success(
        'Export ready',
        `Downloaded ${file.filename}.`,
      );
    } catch (err) {
      const apiErr = extractApiError(err);
      this.notifications.error('Export failed', apiErr.message, apiErr.requestId);
    } finally {
      this.exportingFormat.set(null);
    }
  }

  private async loadEvents(): Promise<void> {
    try {
      const res = await firstValueFrom(
        this.organizerEventsService.listMyEvents({ page: 1, limit: 100 }),
      );
      this.events.set(res.items);
    } catch {
      // Event filter dropdown remains "All Events" if list fails.
    }
  }

  protected cellText(row: Record<string, unknown>, key: string): string {
    const val = row[key];
    return typeof val === 'string' && val.trim() !== '' ? val : '—';
  }

  protected formatMoneyCell(row: Record<string, unknown>, key: string): string {
    const val = row[key];
    return formatEtbCurrency(
      typeof val === 'string' || typeof val === 'number' ? val : '0.00',
      this.currencyCode(),
    );
  }

  protected formatDateCell(row: Record<string, unknown>, key: string): string {
    const val = row[key];
    return formatTableDateTime(typeof val === 'string' ? val : null);
  }
}
