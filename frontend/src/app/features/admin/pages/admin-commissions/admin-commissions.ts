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
import {
  CommissionRule,
  CommissionScopeType,
} from '../../../../core/models/commission.model';
import { AdminEvent } from '../../../../core/models/event.model';
import { OrganizerProfile } from '../../../../core/models/organizer.model';
import { CommissionAdminService } from '../../../../core/services/commission-admin.service';
import { NotificationService } from '../../../../core/services/notification.service';
import { EmptyState } from '../../../../shared/components/empty-state/empty-state';
import { ErrorState } from '../../../../shared/components/error-state/error-state';
import { LoadingState } from '../../../../shared/components/loading-state/loading-state';
import {
  formatPercentValue,
  formatTableDateTime,
} from '../../../../shared/utils/event-format.util';
import { AdminEventsService } from '../../services/admin-events.service';
import { AdminOrganizersService } from '../../services/admin-organizers.service';

@Component({
  selector: 'app-admin-commissions-page',
  standalone: true,
  imports: [FormsModule, LoadingState, ErrorState, EmptyState],
  templateUrl: './admin-commissions.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AdminCommissionsPage implements OnInit {
  private readonly commissionService = inject(CommissionAdminService);
  private readonly organizersService = inject(AdminOrganizersService);
  private readonly eventsService = inject(AdminEventsService);
  private readonly notifications = inject(NotificationService);

  // Filters & pagination
  protected readonly scopeFilter = signal<CommissionScopeType | ''>('');
  protected readonly activeFilter = signal<'' | 'true' | 'false'>('');
  protected readonly page = signal(1);

  protected readonly loading = signal(true);
  protected readonly errorMessage = signal<string | null>(null);
  protected readonly errorRequestId = signal<string | null>(null);
  protected readonly rules = signal<CommissionRule[]>([]);
  protected readonly pagination = signal<PaginationMeta>({
    page: 1,
    limit: 20,
    total: 0,
    total_pages: 0,
  });

  // Target lookups & create form
  protected readonly organizers = signal<OrganizerProfile[]>([]);
  protected readonly events = signal<AdminEvent[]>([]);
  protected readonly newScope = signal<CommissionScopeType>('GLOBAL');
  protected readonly newOrganizerId = signal('');
  protected readonly newEventId = signal('');
  protected readonly newRate = signal('5.00');
  protected readonly creating = signal(false);
  protected readonly formError = signal<string | null>(null);

  // Inline edit state
  protected readonly editingRuleId = signal<string | null>(null);
  protected readonly editingRate = signal('');
  protected readonly mutatingRuleId = signal<string | null>(null);

  // Authoritative active global count check across active rules
  protected readonly activeGlobalCount = signal<number>(0);

  protected readonly matchingActiveRule = computed(() => {
    const scope = this.newScope();
    const orgId = this.newOrganizerId();
    const evId = this.newEventId();
    return (
      this.rules().find((r) => {
        if (!r.is_active || r.scope_type !== scope) return false;
        if (scope === 'GLOBAL') return true;
        if (scope === 'ORGANIZER') return r.organizer_id === orgId;
        return r.event_id === evId;
      }) ?? null
    );
  });

  protected readonly isCreateValid = computed(() => {
    if (!this.isValidRateString(this.newRate())) {
      return false;
    }
    if (this.newScope() === 'ORGANIZER' && !this.newOrganizerId()) {
      return false;
    }
    if (this.newScope() === 'EVENT' && !this.newEventId()) {
      return false;
    }
    return true;
  });

  ngOnInit(): void {
    void this.loadTargetLookups();
    void this.loadRules();
  }

  protected onScopeTabChange(scope: CommissionScopeType | ''): void {
    this.scopeFilter.set(scope);
    this.page.set(1);
    void this.loadRules();
  }

  protected onActiveFilterChange(val: '' | 'true' | 'false'): void {
    this.activeFilter.set(val);
    this.page.set(1);
    void this.loadRules();
  }

  protected goToPage(target: number): void {
    if (target < 1 || target > Math.max(1, this.pagination().total_pages)) {
      return;
    }
    this.page.set(target);
    void this.loadRules();
  }

  protected async loadRules(): Promise<void> {
    this.loading.set(true);
    this.errorMessage.set(null);
    this.errorRequestId.set(null);

    try {
      const isAct =
        this.activeFilter() === ''
          ? ''
          : this.activeFilter() === 'true';

      const [res, globalRes] = await Promise.all([
        firstValueFrom(
          this.commissionService.listRules({
            scope_type: this.scopeFilter(),
            is_active: isAct,
            page: this.page(),
            limit: 20,
          }),
        ),
        firstValueFrom(
          this.commissionService.listRules({
            scope_type: 'GLOBAL',
            is_active: true,
            page: 1,
            limit: 5,
          }),
        ),
      ]);
      this.rules.set(res.items);
      this.pagination.set(res.pagination);
      this.activeGlobalCount.set(globalRes.pagination.total);
    } catch (err) {
      const apiErr = extractApiError(err);
      this.errorMessage.set(apiErr.message);
      this.errorRequestId.set(apiErr.requestId);
    } finally {
      this.loading.set(false);
    }
  }

  protected onNewScopeChange(scope: CommissionScopeType): void {
    this.newScope.set(scope);
    this.formError.set(null);
    if (scope !== 'ORGANIZER') this.newOrganizerId.set('');
    if (scope !== 'EVENT') this.newEventId.set('');
  }

  protected async submitCreateRule(): Promise<void> {
    if (!this.isCreateValid() || this.creating()) {
      this.formError.set(
        'Select a valid scope/target and enter a percentage rate between 0.00 and 100.00.',
      );
      return;
    }

    this.creating.set(true);
    this.formError.set(null);

    try {
      const scope = this.newScope();
      const created = await firstValueFrom(
        this.commissionService.createRule({
          scope_type: scope,
          ...(scope === 'ORGANIZER'
            ? { organizer_id: this.newOrganizerId() }
            : {}),
          ...(scope === 'EVENT' ? { event_id: this.newEventId() } : {}),
          rate: this.newRate().trim(),
        }),
      );
      this.notifications.success(
        'Commission Rule Saved',
        `${created.scope_type} rule (${formatPercentValue(created.rate)}) is now active for ${created.target_name}.`,
      );
      this.newOrganizerId.set('');
      this.newEventId.set('');
      await this.loadRules();
    } catch (err) {
      const apiErr = extractApiError(err);
      this.formError.set(apiErr.message);
    } finally {
      this.creating.set(false);
    }
  }

  protected startEditRate(rule: CommissionRule): void {
    this.editingRuleId.set(rule.id);
    this.editingRate.set(rule.rate);
  }

  protected cancelEditRate(): void {
    this.editingRuleId.set(null);
    this.editingRate.set('');
  }

  protected async saveEditRate(rule: CommissionRule): Promise<void> {
    if (!this.isValidRateString(this.editingRate())) {
      this.notifications.error(
        'Invalid rate',
        'Commission rate must be a number between 0.00 and 100.00 (up to 2 decimal places).',
      );
      return;
    }
    this.mutatingRuleId.set(rule.id);

    try {
      await firstValueFrom(
        this.commissionService.updateRule(rule.id, {
          rate: this.editingRate().trim(),
        }),
      );
      this.notifications.success(
        'Rate Updated',
        `Updated commission rate for ${rule.target_name} to ${this.editingRate().trim()}%.`,
      );
      this.cancelEditRate();
      await this.loadRules();
    } catch (err) {
      const apiErr = extractApiError(err);
      this.notifications.error(
        'Unable to update rule',
        apiErr.message,
        apiErr.requestId,
      );
    } finally {
      this.mutatingRuleId.set(null);
    }
  }

  protected isLastActiveGlobal(rule: CommissionRule): boolean {
    return (
      rule.scope_type === 'GLOBAL' &&
      rule.is_active &&
      this.activeGlobalCount() <= 1
    );
  }

  protected async toggleRuleActive(rule: CommissionRule): Promise<void> {
    if (this.isLastActiveGlobal(rule) || this.mutatingRuleId() !== null) {
      return;
    }
    this.mutatingRuleId.set(rule.id);

    try {
      await firstValueFrom(
        this.commissionService.updateRule(rule.id, {
          is_active: !rule.is_active,
        }),
      );
      this.notifications.success(
        rule.is_active ? 'Rule Deactivated' : 'Rule Activated',
        `${rule.scope_type} rule for ${rule.target_name} updated.`,
      );
      await this.loadRules();
    } catch (err) {
      const apiErr = extractApiError(err);
      this.notifications.error(
        'Rule update blocked',
        apiErr.message,
        apiErr.requestId,
      );
    } finally {
      this.mutatingRuleId.set(null);
    }
  }

  protected isValidRateString(raw: string): boolean {
    const s = raw.trim();
    if (!/^\d{1,3}(\.\d{1,2})?$/.test(s)) {
      return false;
    }
    const num = Number(s);
    return Number.isFinite(num) && num >= 0 && num <= 100;
  }

  protected formatRate(rate: string): string {
    return formatPercentValue(rate);
  }

  protected formatDate(iso: string): string {
    return formatTableDateTime(iso);
  }

  private async loadTargetLookups(): Promise<void> {
    try {
      const [orgsRes, evsRes] = await Promise.all([
        firstValueFrom(
          this.organizersService.listOrganizers({ page: 1, limit: 100 }),
        ),
        firstValueFrom(
          this.eventsService.listEvents({ page: 1, limit: 100 }),
        ),
      ]);
      this.organizers.set(orgsRes.data ?? []);
      this.events.set(evsRes.items ?? []);
    } catch {
      // Non-blocking lookup failure; scope GLOBAL still works cleanly.
    }
  }
}
