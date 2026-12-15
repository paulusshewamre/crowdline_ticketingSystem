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
import {
  catchError,
  EMPTY,
  Subject,
  switchMap,
  tap,
} from 'rxjs';

import {
  ApiError,
  extractApiError,
} from '../../../../core/models/api-error.model';
import { PaginationMeta } from '../../../../core/models/api-response.model';
import {
  EVENT_STATUSES,
  EventStatus,
  OrganizerEvent,
} from '../../../../core/models/event.model';
import { EmptyState } from '../../../../shared/components/empty-state/empty-state';
import { ErrorState } from '../../../../shared/components/error-state/error-state';
import { EventStatusBadgeComponent } from '../../../../shared/components/event-status-badge/event-status-badge';
import { LoadingState } from '../../../../shared/components/loading-state/loading-state';
import { formatEventCategory } from '../../../../shared/utils/event-format.util';
import { OrganizerEventsService } from '../../services/organizer-events.service';

interface StatusFilterTab {
  label: string;
  value: EventStatus | '';
}

@Component({
  selector: 'app-organizer-events-list-page',
  standalone: true,
  imports: [
    DatePipe,
    RouterLink,
    LoadingState,
    ErrorState,
    EmptyState,
    EventStatusBadgeComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="space-y-6">
      <!-- Page Header -->
      <div class="dt-card flex flex-col gap-4 p-6 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <p class="dt-eyebrow">
            Organizer Studio
          </p>
          <h1 class="mt-1 font-headline text-2xl font-bold tracking-tight text-text-primary sm:text-[28px]">
            My Events
          </h1>
          <p class="mt-1 text-sm text-text-secondary">
            Create draft events, configure ticket packages, upload legal permits, and submit for admin review.
          </p>
        </div>

        <a
          routerLink="/organizer/events/new"
          data-testid="create-event-cta"
          class="dt-btn-primary min-h-10 px-4 py-2 text-sm"
        >
          + Create Event
        </a>
      </div>

      <!-- Status Tabs & Search Toolbar -->
      <section class="dt-card p-5">
        <div
          role="tablist"
          aria-label="Filter events by lifecycle status"
          class="flex flex-wrap gap-1.5 border-b border-divider pb-4"
        >
          @for (tab of statusTabs; track tab.value) {
            <button
              type="button"
              role="tab"
              [attr.data-testid]="'org-events-tab-' + (tab.value || 'ALL')"
              [attr.aria-selected]="selectedStatus() === tab.value"
              (click)="selectStatus(tab.value)"
              class="rounded-md px-3 py-1.5 text-xs font-semibold transition-colors focus-visible:ring-2 focus-visible:ring-brand-action focus-visible:outline-none"
              [class.bg-brand-action]="selectedStatus() === tab.value"
              [class.text-text-inverse]="selectedStatus() === tab.value"
              [class.bg-surface-elevated]="selectedStatus() !== tab.value"
              [class.text-text-secondary]="selectedStatus() !== tab.value"
              [class.hover:text-text-primary]="selectedStatus() !== tab.value"
            >
              {{ tab.label }}
            </button>
          }
        </div>

        <form
          (submit)="onSearchSubmit($event)"
          class="mt-4 flex flex-col gap-3 sm:flex-row sm:items-end"
        >
          <div class="flex-1">
            <label for="org-events-search" class="dt-label">
              Search Your Events
            </label>
            <input
              id="org-events-search"
              name="q"
              type="search"
              [value]="searchQuery()"
              (input)="searchQuery.set($any($event.target).value)"
              placeholder="Search by event name, venue, or category..."
              class="dt-input mt-1.5"
            />
          </div>

          <div class="flex items-center gap-2">
            <button
              type="submit"
              data-testid="org-events-search-btn"
              class="dt-btn-primary h-10 px-4 text-sm"
            >
              Search
            </button>
            @if (selectedStatus() !== '' || searchQuery().trim() !== '') {
              <button
                type="button"
                data-testid="org-events-reset-btn"
                (click)="resetFilters()"
                class="dt-btn-outline h-10 px-3.5 text-sm"
              >
                Reset
              </button>
            }
          </div>
        </form>
      </section>

      <!-- Tri-State Content -->
      @if (loading()) {
        <app-loading-state message="Loading your events..." />
      } @else if (loadError(); as err) {
        <app-error-state
          title="Unable to load your events"
          [message]="err.message"
          [requestId]="err.requestId"
          (retry)="loadEvents()"
        />
      } @else if (events().length === 0) {
        <app-empty-state
          title="No events found"
          description="Create your first event to configure ticket tiers, promotional images, and legal verification permits."
        >
          <a
            routerLink="/organizer/events/new"
            class="dt-btn-primary px-4 py-2 text-sm"
          >
            + Create Event
          </a>
        </app-empty-state>
      } @else {
        <div class="dt-table-wrap">
          <div class="overflow-x-auto">
            <table class="min-w-full border-collapse text-left text-[13px]">
              <thead class="dt-table-head">
                <tr>
                  <th scope="col" class="px-5 py-3.5">Event</th>
                  <th scope="col" class="px-4 py-3.5">Schedule &amp; Venue</th>
                  <th scope="col" class="px-4 py-3.5 text-right">Allocation</th>
                  <th scope="col" class="px-4 py-3.5">Sales Activity</th>
                  <th scope="col" class="px-4 py-3.5">Status</th>
                  <th scope="col" class="px-5 py-3.5 text-right">Actions</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-divider bg-surface-card">
                @for (ev of events(); track ev.id) {
                  <tr class="dt-table-row">
                    <td class="px-5 py-4 align-top">
                      <a
                        [routerLink]="['/organizer/events', ev.id, 'edit']"
                        class="font-semibold text-text-primary transition hover:text-brand-text hover:underline"
                      >
                        {{ ev.name }}
                      </a>
                      <p class="mt-0.5 font-mono text-[11px] text-text-muted uppercase">
                        {{ categoryLabel(ev.category) }}
                      </p>

                      @if (ev.status === 'CHANGES_REQUESTED' && ev.review_comments) {
                        <p class="dt-alert-warning mt-2 px-2.5 py-1.5 text-xs">
                          <span class="font-semibold">Admin feedback:</span> {{ ev.review_comments }}
                        </p>
                      }
                      @if (ev.status === 'REJECTED' && ev.review_comments) {
                        <p class="dt-alert-danger mt-2 px-2.5 py-1.5 text-xs">
                          <span class="font-semibold">Rejection reason:</span> {{ ev.review_comments }}
                        </p>
                      }
                      @if (ev.status === 'SUSPENDED' && ev.suspension_reason) {
                        <p class="dt-alert-danger mt-2 px-2.5 py-1.5 text-xs">
                          <span class="font-semibold">Suspension reason:</span> {{ ev.suspension_reason }}
                        </p>
                      }
                    </td>

                    <td class="px-4 py-4 align-top">
                      <p class="font-mono text-xs font-medium text-brand-text tabular-nums">
                        {{ ev.start_date | date: 'MMM d, y · h:mm a' }}
                      </p>
                      <p class="mt-0.5 text-xs text-text-secondary">
                        {{ ev.location }}
                      </p>
                    </td>

                    <td class="px-4 py-4 text-right align-top font-mono tabular-nums">
                      <p class="font-semibold text-text-primary">
                        {{ ev.allocated_quantity }} / {{ ev.capacity }}
                      </p>
                      <p class="mt-0.5 text-[11px] text-text-muted">
                        tickets allocated
                      </p>
                    </td>

                    <td class="px-4 py-4 align-top text-xs text-text-secondary">
                      <p class="font-medium text-text-primary">
                        {{ ev.has_sales_or_holds ? 'Sales / holds active' : 'No sales or holds' }}
                      </p>
                      <p class="mt-0.5 font-mono text-[11px] text-text-muted tabular-nums">
                        Updated {{ ev.updated_at | date: 'MMM d, y' }}
                      </p>
                    </td>

                    <td class="px-4 py-4 align-top">
                      <app-event-status-badge [status]="ev.status" />
                    </td>

                    <td class="px-5 py-4 text-right align-top">
                      <div class="inline-flex items-center justify-end gap-2">
                        <a
                          [routerLink]="['/organizer/events', ev.id, 'edit']"
                          [attr.data-testid]="'manage-event-' + ev.id"
                          class="dt-btn-secondary px-3 py-1.5 text-xs"
                        >
                          {{ ev.status === 'DRAFT' || ev.status === 'CHANGES_REQUESTED' ? 'Edit & Submit' : 'Manage' }}
                        </a>
                        @if (ev.status === 'APPROVED') {
                          <a
                            [routerLink]="['/events', ev.id]"
                            class="inline-flex items-center rounded-md border border-brand-action/40 bg-brand-tint px-3 py-1.5 text-xs font-semibold text-brand-text transition hover:bg-brand-action hover:text-text-inverse"
                          >
                            Public Page
                          </a>
                        }
                      </div>
                    </td>
                  </tr>
                }
              </tbody>
            </table>
          </div>

          <!-- Pagination Footer -->
          <div class="flex flex-col items-center justify-between gap-3 border-t border-border-subtle bg-surface-elevated px-5 py-3.5 sm:flex-row">
            <p class="font-mono text-xs text-text-secondary tabular-nums">
              Showing {{ rangeStart() }}–{{ rangeEnd() }} of {{ pagination().total }} events
            </p>
            <div class="flex items-center gap-2">
              <button
                type="button"
                data-testid="org-events-prev-page-btn"
                (click)="goToPage(page() - 1)"
                [disabled]="page() <= 1"
                class="dt-btn-outline h-8 px-3 text-xs"
              >
                Previous
              </button>
              <span class="px-2 font-mono text-xs font-medium text-text-primary tabular-nums">
                Page {{ page() }} of {{ totalPages() }}
              </span>
              <button
                type="button"
                data-testid="org-events-next-page-btn"
                (click)="goToPage(page() + 1)"
                [disabled]="page() >= totalPages()"
                class="dt-btn-outline h-8 px-3 text-xs"
              >
                Next
              </button>
            </div>
          </div>
        </div>
      }
    </div>
  `,
})
export class OrganizerEventsListPage implements OnInit {
  private readonly organizerEventsService = inject(OrganizerEventsService);
  private readonly destroyRef = inject(DestroyRef);

  private readonly loadTrigger$ = new Subject<void>();

  protected readonly statusTabs: readonly StatusFilterTab[] = [
    { label: 'All Events', value: '' },
    ...EVENT_STATUSES.map((s) => ({ label: s.label, value: s.value })),
  ];

  protected readonly selectedStatus = signal<EventStatus | ''>('');
  protected readonly searchQuery = signal('');
  protected readonly loading = signal(true);
  protected readonly loadError = signal<ApiError | null>(null);
  protected readonly events = signal<OrganizerEvent[]>([]);
  protected readonly page = signal(1);
  protected readonly limit = 20;
  protected readonly pagination = signal<PaginationMeta>({
    page: 1,
    limit: 20,
    total: 0,
    total_pages: 1,
  });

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

  ngOnInit(): void {
    this.loadTrigger$
      .pipe(
        tap(() => {
          this.loading.set(true);
          this.loadError.set(null);
        }),
        switchMap(() =>
          this.organizerEventsService
            .listMyEvents({
              status: this.selectedStatus(),
              q: this.searchQuery(),
              page: this.page(),
              limit: this.limit,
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
        this.events.set(res.items ?? []);
        if (res.pagination) {
          this.pagination.set(res.pagination);
        }
        this.loading.set(false);
      });

    this.loadEvents();
  }

  protected selectStatus(status: EventStatus | ''): void {
    if (this.selectedStatus() === status) {
      return;
    }
    this.selectedStatus.set(status);
    this.page.set(1);
    this.loadEvents();
  }

  protected onSearchSubmit(event: Event): void {
    event.preventDefault();
    this.page.set(1);
    this.loadEvents();
  }

  protected resetFilters(): void {
    this.selectedStatus.set('');
    this.searchQuery.set('');
    this.page.set(1);
    this.loadEvents();
  }

  protected loadEvents(): void {
    this.loadTrigger$.next();
  }

  protected goToPage(nextPage: number): void {
    if (nextPage < 1 || nextPage > this.totalPages() || nextPage === this.page()) {
      return;
    }
    this.page.set(nextPage);
    this.loadEvents();
  }

  protected categoryLabel(category: string): string {
    return formatEventCategory(category);
  }
}
