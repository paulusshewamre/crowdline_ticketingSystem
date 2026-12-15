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
import { OrganizerDashboardResponse } from '../../../../core/models/dashboard.model';
import { DashboardService } from '../../../../core/services/dashboard.service';
import { NotificationCenterService } from '../../../../core/services/notification-center.service';
import { OrganizerContextService } from '../../../../core/services/organizer-context.service';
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
import { OrderStatusBadgeComponent } from '../../../../shared/components/status-badge/order-status-badge';
import {
  formatEtbCurrency,
  tryParseDecimalToMinorUnits,
} from '../../../../shared/utils/event-format.util';

const DARK_CHART_PALETTE = ['#FF9A85', '#6EE7B7', '#7DD3FC', '#FCD34D', '#9FB3B6'];
const LIGHT_CHART_PALETTE = ['#C2412A', '#047857', '#0369A1', '#B45309', '#43575B'];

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
    OrderStatusBadgeComponent,
  ],
  selector: 'app-organizer-dashboard',
  styleUrl: './organizer-dashboard.css',
  templateUrl: './organizer-dashboard.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class OrganizerDashboard implements OnInit {
  protected readonly organizerContext = inject(OrganizerContextService);
  protected readonly notificationCenter = inject(NotificationCenterService);
  private readonly dashboardService = inject(DashboardService);
  private readonly themeService = inject(ThemeService);

  protected readonly fromDate = signal('');
  protected readonly toDate = signal('');
  protected readonly loading = signal(true);
  protected readonly errorMessage = signal<string | null>(null);
  protected readonly errorRequestId = signal<string | null>(null);
  protected readonly dashboard = signal<OrganizerDashboardResponse | null>(null);

  protected readonly currencyCode = computed(
    () => this.dashboard()?.currency || 'ETB',
  );

  protected readonly eventsSubtitle = computed(() => {
    const ec = this.dashboard()?.event_counts;
    if (!ec) return null;
    const revOrRej = ec.changes_requested + ec.rejected;
    return `${ec.approved} Approved · ${ec.pending_review} Pending · ${revOrRej} Revisions/Rejected`;
  });

  protected readonly ticketsSubtitle = computed(() => {
    const tm = this.dashboard()?.ticket_metrics;
    if (!tm) return null;
    return `${tm.total_available} Available · ${tm.total_checked_in} Checked In`;
  });

  protected readonly grossSalesDisplay = computed(() => {
    const fin = this.dashboard()?.financials;
    return formatEtbCurrency(fin?.gross_sales_amount ?? '0.00', this.currencyCode());
  });

  protected readonly commissionDisplay = computed(() => {
    const fin = this.dashboard()?.financials;
    return formatEtbCurrency(
      fin?.platform_commission_amount ?? '0.00',
      this.currencyCode(),
    );
  });

  protected readonly netRevenueDisplay = computed(() => {
    const fin = this.dashboard()?.financials;
    return formatEtbCurrency(
      fin?.net_organizer_revenue ?? '0.00',
      this.currencyCode(),
    );
  });

  protected readonly splitPercentages = computed(() => {
    const fin = this.dashboard()?.financials;
    if (!fin) {
      return { netPercent: 0, commissionPercent: 0 };
    }
    const gross = tryParseDecimalToMinorUnits(fin.gross_sales_amount) ?? 0;
    const comm = tryParseDecimalToMinorUnits(fin.platform_commission_amount) ?? 0;
    const net = tryParseDecimalToMinorUnits(fin.net_organizer_revenue) ?? 0;
    if (gross <= 0) {
      return { netPercent: 0, commissionPercent: 0 };
    }
    const commPct = Math.round((comm * 1000) / gross) / 10;
    const netPct = Math.max(0, Math.round((net * 1000) / gross) / 10);
    return { netPercent: netPct, commissionPercent: commPct };
  });

  protected readonly categoryChartLabels = computed(() =>
    (this.dashboard()?.sales_by_category ?? []).map((c) => c.category_name),
  );

  protected readonly categoryChartDatasets = computed<AnalyticsChartDataset[]>(() => {
    const categories = this.dashboard()?.sales_by_category ?? [];
    if (categories.length === 0) {
      return [];
    }
    const palette = this.themeService.isDark()
      ? DARK_CHART_PALETTE
      : LIGHT_CHART_PALETTE;
    return [
      {
        label: `Gross Sales (${this.currencyCode()})`,
        data: categories.map(
          (c) => (tryParseDecimalToMinorUnits(c.gross_amount) ?? 0) / 100,
        ),
        backgroundColor: categories.map(
          (_, i) => palette[i % palette.length],
        ),
        borderWidth: 1,
      },
    ];
  });

  ngOnInit(): void {
    void this.initialize();
  }

  protected async initialize(): Promise<void> {
    await this.organizerContext.ensureApprovalStatus();
    if (this.organizerContext.approvalStatus() === null) {
      this.loading.set(false);
      this.dashboard.set(null);
      return;
    }
    await this.loadDashboard();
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
        this.dashboardService.getOrganizerDashboard({
          from: this.fromDate(),
          to: this.toDate(),
        }),
      );
      this.dashboard.set(data);
    } catch (err) {
      const apiErr = extractApiError(err);
      if (apiErr.status === 404) {
        this.dashboard.set(null);
      } else {
        this.errorMessage.set(apiErr.message);
        this.errorRequestId.set(apiErr.requestId);
      }
    } finally {
      this.loading.set(false);
    }
  }

  protected formatMoney(amount: string): string {
    return formatEtbCurrency(amount, this.currencyCode());
  }
}
