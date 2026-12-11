import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  OnInit,
  signal,
} from '@angular/core';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute } from '@angular/router';
import { firstValueFrom } from 'rxjs';

import { extractApiError } from '../../../core/models/api-error.model';
import { PaginationMeta } from '../../../core/models/api-response.model';
import { OrganizerProfile } from '../../../core/models/organizer.model';
import {
  ReportColumn,
  ReportResponse,
  ReportType,
} from '../../../core/models/report.model';
import { NotificationService } from '../../../core/services/notification.service';
import { ReportService } from '../../../core/services/report.service';
import { AdminEventsService } from '../../../features/admin/services/admin-events.service';
import { AdminOrganizersService } from '../../../features/admin/services/admin-organizers.service';
import { OrganizerEventsService } from '../../../features/organizer/services/organizer-events.service';
import {
  DateRangeFilterComponent,
  DateRangeSelection,
} from '../../components/date-range-filter/date-range-filter';
import { EmptyState } from '../../components/empty-state/empty-state';
import { ErrorState } from '../../components/error-state/error-state';
import { LoadingState } from '../../components/loading-state/loading-state';
import {
  formatEtbCurrency,
  formatPercentValue,
  formatTableDateTime,
} from '../../utils/event-format.util';

interface ReportTabItem {
  slug: ReportType;
  label: string;
}

interface EventOption {
  id: string;
  name: string;
}

const ALL_REPORT_TABS: readonly ReportTabItem[] = [
  { slug: 'organizers', label: 'Organizers' },
  { slug: 'events', label: 'Events' },
  { slug: 'ticket-sales', label: 'Ticket Sales' },
  { slug: 'transactions', label: 'Transactions' },
  { slug: 'revenue', label: 'Revenue' },
  { slug: 'commissions', label: 'Commissions' },
  { slug: 'ticket-availability', label: 'Ticket Availability' },
  { slug: 'event-performance', label: 'Event Performance' },
];

@Component({
  selector: 'app-reports-viewer-page',
  standalone: true,
  imports: [
    FormsModule,
    DateRangeFilterComponent,
    LoadingState,
    ErrorState,
    EmptyState,
  ],
  templateUrl: './reports-viewer.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ReportsViewerPage implements OnInit {
  private readonly route = inject(ActivatedRoute);
  private readonly reportService = inject(ReportService);
  private readonly organizerEventsService = inject(OrganizerEventsService);
  private readonly adminEventsService = inject(AdminEventsService);
  private readonly adminOrganizersService = inject(AdminOrganizersService);
  private readonly notifications = inject(NotificationService);

  protected readonly portal = signal<'organizer' | 'admin'>('organizer');
  protected readonly availableTabs = computed<readonly ReportTabItem[]>(() =>
    this.portal() === 'admin'
      ? ALL_REPORT_TABS
      : ALL_REPORT_TABS.filter((t) => t.slug !== 'organizers'),
  );

  protected readonly activeReportType = signal<ReportType>('events');
  protected readonly fromDate = signal('');
  protected readonly toDate = signal('');
  protected readonly selectedOrganizerId = signal('');
  protected readonly selectedEventId = signal('');
  protected readonly page = signal(1);
  protected readonly limit = 20;

  protected readonly organizers = signal<OrganizerProfile[]>([]);
  protected readonly eventOptions = signal<EventOption[]>([]);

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

  protected readonly summaryEntries = computed(() => {
    const sum = this.report()?.summary;
    if (!sum) {
      return [] as { key: string; label: string; displayValue: string }[];
    }
    return Object.entries(sum).map(([key, raw]) => ({
      key,
      label: key
        .replace(/_/g, ' ')
        .replace(/\b\w/g, (ch) => ch.toUpperCase()),
      displayValue: this.formatSummaryValue(key, raw),
    }));
  });

  ngOnInit(): void {
    const portalData = this.route.snapshot.data['portal'];
    const resolvedPortal: 'organizer' | 'admin' =
      portalData === 'admin' ? 'admin' : 'organizer';
    this.portal.set(resolvedPortal);
    this.activeReportType.set(
      resolvedPortal === 'admin' ? 'organizers' : 'events',
    );

    if (resolvedPortal === 'admin') {
      void this.loadAdminOrganizers();
    }
    void this.loadEventOptions();
    void this.loadReport();
  }

  protected selectReportTab(slug: ReportType): void {
    if (this.activeReportType() === slug) {
      return;
    }
    this.activeReportType.set(slug);
    this.page.set(1);
    void this.loadReport();
  }

  protected onDateRangeChange(range: DateRangeSelection): void {
    this.fromDate.set(range.from);
    this.toDate.set(range.to);
    this.page.set(1);
    void this.loadReport();
  }

  protected onOrganizerFilterChange(organizerId: string): void {
    this.selectedOrganizerId.set(organizerId);
    this.selectedEventId.set('');
    this.page.set(1);
    void this.loadEventOptions();
    void this.loadReport();
  }

  protected onEventFilterChange(eventId: string): void {
    this.selectedEventId.set(eventId);
    this.page.set(1);
    void this.loadReport();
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
    void this.loadReport();
  }

  protected async loadReport(): Promise<void> {
    this.loading.set(true);
    this.errorMessage.set(null);
    this.errorRequestId.set(null);

    try {
      const query = {
        from: this.fromDate(),
        to: this.toDate(),
        event_id: this.selectedEventId(),
        page: this.page(),
        limit: this.limit,
        ...(this.portal() === 'admin' && this.selectedOrganizerId()
          ? { organizer_id: this.selectedOrganizerId() }
          : {}),
      };

      const obs =
        this.portal() === 'admin'
          ? this.reportService.getAdminReport(this.activeReportType(), query)
          : this.reportService.getOrganizerReport(
              this.activeReportType(),
              query,
            );

      const res = await firstValueFrom(obs);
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

  protected async exportReport(format: 'pdf' | 'xlsx'): Promise<void> {
    if (this.exportingFormat() !== null) {
      return;
    }
    this.exportingFormat.set(format);

    try {
      const file = await firstValueFrom(
        this.reportService.downloadReport(
          this.portal(),
          this.activeReportType(),
          format,
          {
            from: this.fromDate(),
            to: this.toDate(),
            event_id: this.selectedEventId(),
            ...(this.portal() === 'admin' && this.selectedOrganizerId()
              ? { organizer_id: this.selectedOrganizerId() }
              : {}),
          },
        ),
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
        'Export Complete',
        `Downloaded ${file.filename}.`,
      );
    } catch (err) {
      const apiErr = extractApiError(err);
      this.notifications.error('Export failed', apiErr.message, apiErr.requestId);
    } finally {
      this.exportingFormat.set(null);
    }
  }

  protected isRightAlignedColumn(col: ReportColumn): boolean {
    return (
      col.type === 'number' ||
      col.type === 'currency' ||
      col.type === 'percent'
    );
  }

  protected formatCell(col: ReportColumn, raw: unknown): string {
    if (raw === null || raw === undefined || raw === '') {
      return '—';
    }
    switch (col.type) {
      case 'currency':
        return formatEtbCurrency(
          typeof raw === 'string' || typeof raw === 'number' ? raw : '0.00',
          this.currencyCode(),
        );
      case 'percent':
        return formatPercentValue(
          typeof raw === 'string' || typeof raw === 'number' ? raw : '0',
        );
      case 'datetime':
        return formatTableDateTime(typeof raw === 'string' ? raw : null);
      case 'number':
        return String(raw);
      default:
        return String(raw);
    }
  }

  private formatSummaryValue(key: string, raw: unknown): string {
    if (raw === null || raw === undefined) {
      return '—';
    }
    const isMoneyKey =
      key.includes('amount') ||
      key.includes('revenue') ||
      key.includes('gross') ||
      key.includes('commission');
    if (isMoneyKey && (typeof raw === 'string' || typeof raw === 'number')) {
      return formatEtbCurrency(raw, this.currencyCode());
    }
    return String(raw);
  }

  private async loadAdminOrganizers(): Promise<void> {
    try {
      const res = await firstValueFrom(
        this.adminOrganizersService.listOrganizers({ page: 1, limit: 100 }),
      );
      this.organizers.set(res.data ?? []);
    } catch {
      // Non-blocking lookup
    }
  }

  private async loadEventOptions(): Promise<void> {
    try {
      if (this.portal() === 'admin') {
        const res = await firstValueFrom(
          this.adminEventsService.listEvents({
            organizer_id: this.selectedOrganizerId() || undefined,
            page: 1,
            limit: 100,
          }),
        );
        this.eventOptions.set(
          (res.items ?? []).map((ev) => ({ id: ev.id, name: ev.name })),
        );
      } else {
        const res = await firstValueFrom(
          this.organizerEventsService.listMyEvents({ page: 1, limit: 100 }),
        );
        this.eventOptions.set(
          (res.items ?? []).map((ev) => ({ id: ev.id, name: ev.name })),
        );
      }
    } catch {
      this.eventOptions.set([]);
    }
  }
}
