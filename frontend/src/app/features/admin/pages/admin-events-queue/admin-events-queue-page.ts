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
  AdminEvent,
  EVENT_CATEGORIES,
  EVENT_STATUSES,
  EventCategory,
  EventStatus,
} from '../../../../core/models/event.model';
import { EmptyState } from '../../../../shared/components/empty-state/empty-state';
import { ErrorState } from '../../../../shared/components/error-state/error-state';
import { EventStatusBadgeComponent } from '../../../../shared/components/event-status-badge/event-status-badge';
import { LoadingState } from '../../../../shared/components/loading-state/loading-state';
import { formatEventCategory } from '../../../../shared/utils/event-format.util';
import { AdminEventsService } from '../../services/admin-events.service';

interface AdminEventStatusTab {
  label: string;
  value: EventStatus | '';
}

@Component({
  selector: 'app-admin-events-queue-page',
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
      <div class="flex flex-col gap-3 rounded-xl border border-border-subtle bg-white p-6 shadow-xs sm:flex-row sm:items-center sm:justify-between">
        <div>
          <p class="text-xs font-semibold tracking-wider text-indigo-700 uppercase">
            Admin Console · Event Moderation
          </p>
          <h1 class="mt-1 text-2xl font-bold tracking-tight text-text-primary sm:text-[28px]">
            Event Review & Moderation Queue
          </h1>
          <p class="mt-1 text-sm text-text-secondary">
            Inspect event metadata, capacity allocations, and private legal permits before approving or moderating events.
          </p>
        </div>

        @if (!loading() && !loadError()) {
          <p class="text-xs font-semibold text-text-muted tabular-nums">
            {{ pagination().total }} {{ pagination().total === 1 ? 'event' : 'events' }}
          </p>
        }
      </div>

      <!-- Status Tabs & Search Filters -->
      <section class="rounded-xl border border-border-subtle bg-white p-5 shadow-xs">
        <div
          role="tablist"
          aria-label="Filter platform events by moderation status"
          class="flex flex-wrap gap-1.5 border-b border-divider pb-4"
        >
          @for (tab of statusTabs; track tab.value) {
            <button
              type="button"
              role="tab"
              [attr.data-testid]="'admin-events-tab-' + (tab.value || 'ALL')"
              [attr.aria-selected]="selectedStatus() === tab.value"
              (click)="selectStatus(tab.value)"
              class="rounded-lg px-3 py-1.5 text-xs font-semibold transition focus-visible:ring-2 focus-visible:ring-brand-action focus-visible:outline-none"
              [class.bg-brand-action]="selectedStatus() === tab.value"
              [class.text-white]="selectedStatus() === tab.value"
              [class.bg-slate-100]="selectedStatus() !== tab.value"
              [class.text-text-secondary]="selectedStatus() !== tab.value"
              [class.hover:bg-slate-200]="selectedStatus() !== tab.value"
            >
              {{ tab.label }}
            </button>
          }
        </div>

        <form
          (submit)="onFilterSubmit($event)"
          class="mt-4 grid grid-cols-1 gap-3 sm:grid-cols-12"
        >
          <div class="sm:col-span-6">
            <label for="admin-events-search" class="block text-xs font-semibold text-text-secondary">
              Search Events or Locations
            </label>
            <input
              id="admin-events-search"
              name="q"
              type="search"
              [value]="searchQuery()"
              (input)="searchQuery.set($any($event.target).value)"
              placeholder="Search event name, venue, or keyword..."
              class="mt-1 h-10 w-full rounded-lg border border-border-strong bg-white px-3 text-sm text-text-primary placeholder:text-text-muted focus:border-brand-action focus:ring-2 focus:ring-brand-action/20 focus:outline-none"
            />
          </div>

          <div class="sm:col-span-3">
            <label for="admin-events-category" class="block text-xs font-semibold text-text-secondary">
              Category
            </label>
            <select
              id="admin-events-category"
              name="category"
              [value]="selectedCategory()"
              (change)="onCategoryChange($any($event.target).value)"
              class="mt-1 h-10 w-full rounded-lg border border-border-strong bg-white px-3 text-sm text-text-primary focus:border-brand-action focus:ring-2 focus:ring-brand-action/20 focus:outline-none"
            >
              <option value="">All Categories</option>
              @for (cat of categories; track cat.value) {
                <option [value]="cat.value">{{ cat.label }}</option>
              }
            </select>
          </div>

          <div class="flex items-end gap-2 sm:col-span-3">
            <button
              type="submit"
              data-testid="admin-events-apply-btn"
              class="h-10 flex-1 rounded-lg bg-brand-action px-4 text-sm font-medium text-white transition hover:bg-brand-action-hover focus-visible:ring-2 focus-visible:ring-brand-action focus-visible:outline-none"
            >
              Apply
            </button>
            @if (hasActiveFilters()) {
              <button
                type="button"
                data-testid="admin-events-reset-btn"
                (click)="resetFilters()"
                class="h-10 rounded-lg border border-border-strong bg-white px-3 text-sm font-medium text-text-secondary transition hover:bg-slate-50"
              >
                Reset
              </button>
            }
          </div>
        </form>
      </section>

      <!-- Tri-State Content -->
      @if (loading()) {
        <app-loading-state message="Loading platform event queue..." />
      } @else if (loadError(); as err) {
        <app-error-state
          title="Unable to load events queue"
          [message]="err.message"
          [requestId]="err.requestId"
          (retry)="loadEvents()"
        />
      } @else if (events().length === 0) {
        <app-empty-state
          title="No events in this view"
          description="No platform events matched the selected moderation status or search filter."
        >
          @if (hasActiveFilters()) {
            <button
              type="button"
              (click)="resetFilters()"
              class="rounded-lg bg-brand-action px-4 py-2 text-sm font-medium text-white transition hover:bg-brand-action-hover"
            >
              Clear Filters
            </button>
          }
        </app-empty-state>
      } @else {
        <div class="overflow-hidden rounded-xl border border-border-subtle bg-white shadow-xs">
          <div class="overflow-x-auto">
            <table class="min-w-full divide-y divide-border-subtle text-left text-[13px]">
              <thead class="bg-surface-subtle text-xs font-semibold tracking-wide text-text-secondary uppercase">
                <tr>
                  <th scope="col" class="px-5 py-3.5">Event</th>
                  <th scope="col" class="px-4 py-3.5">Organizer</th>
                  <th scope="col" class="px-4 py-3.5">Schedule & Venue</th>
                  <th scope="col" class="px-4 py-3.5 text-right">Capacity</th>
                  <th scope="col" class="px-4 py-3.5">Sales &amp; Submitted</th>
                  <th scope="col" class="px-4 py-3.5">Status</th>
                  <th scope="col" class="px-5 py-3.5 text-right">Review</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-divider">
                @for (ev of events(); track ev.id) {
                  <tr class="transition hover:bg-slate-50/70">
                    <td class="px-5 py-4 align-top">
                      <a
                        [routerLink]="['/admin/events', ev.id]"
                        class="font-semibold text-text-primary hover:text-brand-action hover:underline"
                      >
                        {{ ev.name }}
                      </a>
                      <p class="mt-0.5 text-xs text-text-muted">
                        {{ categoryLabel(ev.category) }}
                      </p>
                    </td>

                    <td class="px-4 py-4 align-top">
                      <p class="font-medium text-text-primary">
                        {{ ev.organizer?.organization_name || 'Verified Organizer' }}
                      </p>
                      @if (ev.organizer?.contact_email) {
                        <p class="mt-0.5 text-xs text-text-muted">
                          {{ ev.organizer?.contact_email }}
                        </p>
                      }
                    </td>

                    <td class="px-4 py-4 align-top">
                      <p class="font-medium text-text-primary tabular-nums">
                        {{ ev.start_date | date: 'MMM d, y · h:mm a' }}
                      </p>
                      <p class="mt-0.5 text-xs text-text-secondary">
                        {{ ev.location }}
                      </p>
                    </td>

                    <td class="px-4 py-4 text-right align-top tabular-nums">
                      <p class="font-semibold text-text-primary">
                        {{ ev.allocated_quantity }} / {{ ev.capacity }}
                      </p>
                      <p class="mt-0.5 text-xs text-text-muted">
                        tickets allocated
                      </p>
                    </td>

                    <td class="px-4 py-4 align-top text-xs text-text-secondary">
                      <p class="font-medium text-text-primary">
                        {{ ev.has_sales_or_holds ? 'Active sales / holds' : 'No sales yet' }}
                      </p>
                      <p class="mt-0.5 text-text-muted tabular-nums">
                        {{ ev.created_at | date: 'MMM d, y' }}
                      </p>
                    </td>

                    <td class="px-4 py-4 align-top">
                      <app-event-status-badge [status]="ev.status" />
                    </td>

                    <td class="px-5 py-4 text-right align-top">
                      <a
                        [routerLink]="['/admin/events', ev.id]"
                        [attr.data-testid]="'review-event-link-' + ev.id"
                        class="inline-flex items-center rounded-lg border border-border-strong bg-white px-3 py-1.5 text-xs font-semibold text-text-primary transition hover:bg-slate-50"
                      >
                        Inspect & Review
                      </a>
                    </td>
                  </tr>
                }
              </tbody>
            </table>
          </div>

          <!-- Pagination Footer -->
          <div class="flex flex-col items-center justify-between gap-3 border-t border-border-subtle bg-surface-subtle px-5 py-3.5 sm:flex-row">
            <p class="text-xs text-text-secondary tabular-nums">
              Showing {{ rangeStart() }}–{{ rangeEnd() }} of {{ pagination().total }} events
            </p>
            <div class="flex items-center gap-2">
              <button
                type="button"
                data-testid="admin-events-prev-page-btn"
                (click)="goToPage(page() - 1)"
                [disabled]="page() <= 1"
                class="min-h-9 rounded-lg border border-border-strong bg-white px-3 text-xs font-medium text-text-primary transition hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-50"
              >
                Previous
              </button>
              <span class="px-2 text-xs font-medium text-text-secondary tabular-nums">
                Page {{ page() }} of {{ totalPages() }}
              </span>
              <button
                type="button"
                data-testid="admin-events-next-page-btn"
                (click)="goToPage(page() + 1)"
                [disabled]="page() >= totalPages()"
                class="min-h-9 rounded-lg border border-border-strong bg-white px-3 text-xs font-medium text-text-primary transition hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-50"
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
export class AdminEventsQueuePage implements OnInit {
  private readonly adminEventsService = inject(AdminEventsService);
  private readonly destroyRef = inject(DestroyRef);

  private readonly loadTrigger$ = new Subject<void>();

  protected readonly categories = EVENT_CATEGORIES;
  protected readonly statusTabs: readonly AdminEventStatusTab[] = [
    { label: 'All Events', value: '' },
    ...EVENT_STATUSES.map((s) => ({ label: s.label, value: s.value })),
  ];

  protected readonly selectedStatus = signal<EventStatus | ''>('');
  protected readonly selectedCategory = signal<EventCategory | ''>('');
  protected readonly searchQuery = signal('');
  protected readonly loading = signal(true);
  protected readonly loadError = signal<ApiError | null>(null);
  protected readonly events = signal<AdminEvent[]>([]);
  protected readonly page = signal(1);
  protected readonly limit = 20;
  protected readonly pagination = signal<PaginationMeta>({
    page: 1,
    limit: 20,
    total: 0,
    total_pages: 1,
  });

  protected readonly hasActiveFilters = computed(
    () =>
      this.selectedStatus() !== '' ||
      this.selectedCategory() !== '' ||
      this.searchQuery().trim() !== '',
  );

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
          this.adminEventsService
            .listEvents({
              status: this.selectedStatus(),
              category: this.selectedCategory(),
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

  protected onCategoryChange(value: string): void {
    this.selectedCategory.set((value as EventCategory) || '');
  }

  protected onFilterSubmit(event: Event): void {
    event.preventDefault();
    this.page.set(1);
    this.loadEvents();
  }

  protected resetFilters(): void {
    this.selectedStatus.set('');
    this.selectedCategory.set('');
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
