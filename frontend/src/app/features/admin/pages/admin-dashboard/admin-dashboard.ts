import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  OnInit,
  signal,
} from '@angular/core';
import { RouterLink } from '@angular/router';
import { firstValueFrom } from 'rxjs';

import { extractApiError } from '../../../../core/models/api-error.model';
import { AdminDashboardResponse } from '../../../../core/models/dashboard.model';
import { DashboardService } from '../../../../core/services/dashboard.service';
import { ThemeService } from '../../../../core/services/theme.service';
import {
  AnalyticsChartComponent,
  AnalyticsChartDataset,
} from '../../../../shared/components/analytics-chart/analytics-chart';
import {
  DateRangeFilterComponent,
  DateRangeSelection,
} from '../../../../shared/components/date-range-filter/date-range-filter';
import { EmptyState } from '../../../../shared/components/empty-state/empty-state';
import { ErrorState } from '../../../../shared/components/error-state/error-state';
import { EventStatusBadgeComponent } from '../../../../shared/components/event-status-badge/event-status-badge';
import { KpiCardComponent } from '../../../../shared/components/kpi-card/kpi-card';
import { LoadingState } from '../../../../shared/components/loading-state/loading-state';
import {
  formatEtbCurrency,
  tryParseDecimalToMinorUnits,
} from '../../../../shared/utils/event-format.util';

@Component({
  standalone: true,
  imports: [
    RouterLink,
    KpiCardComponent,
    DateRangeFilterComponent,
    AnalyticsChartComponent,
    LoadingState,
    ErrorState,
    EmptyState,
    EventStatusBadgeComponent,
  ],
  selector: 'app-admin-dashboard',
  styleUrl: './admin-dashboard.css',
  templateUrl: './admin-dashboard.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AdminDashboard implements OnInit {
  private readonly dashboardService = inject(DashboardService);
  private readonly themeService = inject(ThemeService);

  protected readonly fromDate = signal('');
  protected readonly toDate = signal('');
  protected readonly loading = signal(true);
  protected readonly errorMessage = signal<string | null>(null);
  protected readonly errorRequestId = signal<string | null>(null);
  protected readonly dashboard = signal<AdminDashboardResponse | null>(null);

  protected readonly currencyCode = computed(
    () => this.dashboard()?.currency || 'ETB',
  );

  protected readonly organizersSubtitle = computed(() => {
    const oc = this.dashboard()?.organizer_counts;
    if (!oc) return null;
    return `${oc.approved} Approved · ${oc.pending} Pending · ${oc.rejected} Rejected`;
  });

  protected readonly eventsSubtitle = computed(() => {
    const ec = this.dashboard()?.event_counts;
    if (!ec) return null;
    return `${ec.approved} Approved · ${ec.pending_review} Pending · ${ec.suspended} Suspended`;
  });

  protected readonly customerTicketsSubtitle = computed(() => {
    const cm = this.dashboard()?.customer_and_ticket_metrics;
    if (!cm) return null;
    return `${cm.total_customers} Customers · ${cm.total_tickets_used} Used`;
  });

  protected readonly grossVolumeDisplay = computed(() => {
    const fm = this.dashboard()?.payment_and_financial_metrics;
    return formatEtbCurrency(
      fm?.gross_transaction_volume ?? '0.00',
      this.currencyCode(),
    );
  });

  protected readonly commissionDisplay = computed(() => {
    const fm = this.dashboard()?.payment_and_financial_metrics;
    return formatEtbCurrency(
      fm?.total_platform_commission ?? '0.00',
      this.currencyCode(),
    );
  });

  protected readonly payoutLiabilityDisplay = computed(() => {
    const fm = this.dashboard()?.payment_and_financial_metrics;
    return formatEtbCurrency(
      fm?.net_organizer_payout_liability ?? '0.00',
      this.currencyCode(),
    );
  });

  protected readonly trendLabels = computed(() =>
    (this.dashboard()?.volume_series ?? []).map((pt) => pt.date),
  );

  protected readonly trendDatasets = computed<AnalyticsChartDataset[]>(() => {
    const series = this.dashboard()?.volume_series ?? [];
    if (series.length === 0) {
      return [];
    }
    const isDark = this.themeService.isDark();
    const volumeColor = isDark ? '#FF9A85' : '#C2412A';
    const volumeFill = isDark
      ? 'rgba(255, 154, 133, 0.14)'
      : 'rgba(194, 65, 42, 0.12)';
    const commissionColor = isDark ? '#6EE7B7' : '#047857';
    const commissionFill = isDark
      ? 'rgba(110, 231, 183, 0.14)'
      : 'rgba(4, 120, 87, 0.12)';

    return [
      {
        label: `Gross Volume (${this.currencyCode()})`,
        data: series.map(
          (pt) => (tryParseDecimalToMinorUnits(pt.gross_volume) ?? 0) / 100,
        ),
        backgroundColor: volumeFill,
        borderColor: volumeColor,
        borderWidth: 2,
      },
      {
        label: `Platform Commission (${this.currencyCode()})`,
        data: series.map(
          (pt) =>
            (tryParseDecimalToMinorUnits(pt.commission_amount) ?? 0) / 100,
        ),
        backgroundColor: commissionFill,
        borderColor: commissionColor,
        borderWidth: 2,
      },
    ];
  });

  ngOnInit(): void {
    void this.loadDashboard();
  }

  protected onDateRangeChange(range: DateRangeSelection): void {
    this.fromDate.set(range.from);
    this.toDate.set(range.to);
    void this.loadDashboard();
  }

  protected async loadDashboard(): Promise<void> {
    this.loading.set(true);
    this.errorMessage.set(null);
    this.errorRequestId.set(null);

    try {
      const data = await firstValueFrom(
        this.dashboardService.getAdminDashboard({
          from: this.fromDate(),
          to: this.toDate(),
        }),
      );
      this.dashboard.set(data);
    } catch (err) {
      const apiErr = extractApiError(err);
      this.errorMessage.set(apiErr.message);
      this.errorRequestId.set(apiErr.requestId);
    } finally {
      this.loading.set(false);
    }
  }

  protected formatMoney(amount: string): string {
    return formatEtbCurrency(amount, this.currencyCode());
  }
}
