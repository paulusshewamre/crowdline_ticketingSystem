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
import { AuditLogEntry } from '../../../../core/models/audit-log.model';
import { AuditLogService } from '../../../../core/services/audit-log.service';
import { EmptyState } from '../../../../shared/components/empty-state/empty-state';
import { ErrorState } from '../../../../shared/components/error-state/error-state';
import { LoadingState } from '../../../../shared/components/loading-state/loading-state';
import { formatTableDateTime } from '../../../../shared/utils/event-format.util';

@Component({
  selector: 'app-admin-audit-logs-page',
  standalone: true,
  imports: [FormsModule, LoadingState, ErrorState, EmptyState],
  templateUrl: './admin-audit-logs.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AdminAuditLogsPage implements OnInit {
  private readonly auditLogService = inject(AuditLogService);

  protected readonly entityTypes: readonly string[] = [
    'event',
    'organizer_profile',
    'order',
    'payment',
    'commission_rule',
    'ticket',
    'user',
  ];

  protected readonly entityTypeFilter = signal('');
  protected readonly actionFilter = signal('');
  protected readonly userIdFilter = signal('');
  protected readonly fromDate = signal('');
  protected readonly toDate = signal('');
  protected readonly page = signal(1);
  protected readonly limit = 20;

  protected readonly loading = signal(true);
  protected readonly errorMessage = signal<string | null>(null);
  protected readonly errorRequestId = signal<string | null>(null);
  protected readonly logs = signal<AuditLogEntry[]>([]);
  protected readonly pagination = signal<PaginationMeta>({
    page: 1,
    limit: 20,
    total: 0,
    total_pages: 0,
  });

  protected readonly selectedEntry = signal<AuditLogEntry | null>(null);
  private lastInspectTrigger: HTMLElement | null = null;

  @HostListener('document:keydown.escape')
  protected onEscape(): void {
    if (this.selectedEntry()) {
      this.closeDetails();
    }
  }

  ngOnInit(): void {
    void this.loadAuditLogs();
  }

  protected applyFilters(): void {
    this.page.set(1);
    void this.loadAuditLogs();
  }

  protected resetFilters(): void {
    this.entityTypeFilter.set('');
    this.actionFilter.set('');
    this.userIdFilter.set('');
    this.fromDate.set('');
    this.toDate.set('');
    this.page.set(1);
    void this.loadAuditLogs();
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
    void this.loadAuditLogs();
  }

  protected inspectDetails(entry: AuditLogEntry, event?: Event): void {
    this.lastInspectTrigger = (event?.currentTarget as HTMLElement) ?? null;
    this.selectedEntry.set(entry);
  }

  protected closeDetails(): void {
    this.selectedEntry.set(null);
    const trigger = this.lastInspectTrigger;
    this.lastInspectTrigger = null;
    queueMicrotask(() => {
      trigger?.focus();
    });
  }

  protected formatDetailsJson(details: Record<string, unknown> | undefined): string {
    if (!details || Object.keys(details).length === 0) {
      return '{}';
    }
    return JSON.stringify(details, null, 2);
  }

  protected formatDate(iso: string): string {
    return formatTableDateTime(iso);
  }

  protected async loadAuditLogs(): Promise<void> {
    this.loading.set(true);
    this.errorMessage.set(null);
    this.errorRequestId.set(null);

    try {
      const res = await firstValueFrom(
        this.auditLogService.listAuditLogs({
          entity_type: this.entityTypeFilter(),
          action: this.actionFilter(),
          user_id: this.userIdFilter(),
          from: this.fromDate(),
          to: this.toDate(),
          page: this.page(),
          limit: this.limit,
        }),
      );
      this.logs.set(res.items);
      this.pagination.set(res.pagination);
    } catch (err) {
      const apiErr = extractApiError(err);
      this.errorMessage.set(apiErr.message);
      this.errorRequestId.set(apiErr.requestId);
    } finally {
      this.loading.set(false);
    }
  }
}
