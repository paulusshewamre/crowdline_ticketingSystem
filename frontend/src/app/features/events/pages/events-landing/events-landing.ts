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
  EVENT_CATEGORIES,
  EventCategory,
  PublicEventSummary,
} from '../../../../core/models/event.model';
import { EmptyState } from '../../../../shared/components/empty-state/empty-state';
import { ErrorState } from '../../../../shared/components/error-state/error-state';
import { LoadingState } from '../../../../shared/components/loading-state/loading-state';
import {
  formatEventCategory,
  formatStartingPrice,
  resolveEventImageSrc,
} from '../../../../shared/utils/event-format.util';
import { PublicEventsService } from '../../services/public-events.service';

@Component({
  selector: 'app-events-landing',
  standalone: true,
  imports: [DatePipe, RouterLink, LoadingState, ErrorState, EmptyState],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="space-y-6">
      <!-- Page Header -->
      <section class="rounded-xl border border-border-subtle bg-white p-6 shadow-xs">
        <div class="flex flex-col gap-2 sm:flex-row sm:items-end sm:justify-between">
          <div>
            <p class="text-xs font-semibold tracking-wider text-brand-action uppercase">
              DAFTECH Event Discovery
            </p>
            <h1 class="mt-1 text-2xl font-bold tracking-tight text-text-primary sm:text-[28px]">
              Upcoming Events in Ethiopia
            </h1>
            <p class="mt-1 text-sm text-text-secondary">
              Browse verified concerts, festivals, conferences, and exhibitions with instant electronic ticketing.
            </p>
          </div>
          @if (!loading() && !loadError()) {
            <p class="text-xs font-medium text-text-muted tabular-nums">
              {{ pagination().total }} {{ pagination().total === 1 ? 'event' : 'events' }} available
            </p>
          }
        </div>

        <!-- Filter & Search Toolbar (FR-07: q, category, location, date_from, date_to) -->
        <form
          (submit)="onFilterSubmit($event)"
          class="mt-5 grid grid-cols-1 gap-3 border-t border-divider pt-5 sm:grid-cols-2 lg:grid-cols-12"
        >
          <div class="lg:col-span-3">
            <label for="events-search-q" class="block text-xs font-semibold text-text-secondary">
              Search Events
            </label>
            <input
              id="events-search-q"
              name="q"
              type="search"
              [value]="searchQuery()"
              (input)="searchQuery.set($any($event.target).value)"
              placeholder="Event name, organizer, keyword..."
              class="mt-1 h-10 w-full rounded-lg border border-border-strong bg-white px-3 text-sm text-text-primary placeholder:text-text-muted focus:border-brand-action focus:ring-2 focus:ring-brand-action/20 focus:outline-none"
            />
          </div>

          <div class="lg:col-span-2">
            <label for="events-filter-category" class="block text-xs font-semibold text-text-secondary">
              Category
            </label>
            <select
              id="events-filter-category"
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

          <div class="lg:col-span-2">
            <label for="events-filter-location" class="block text-xs font-semibold text-text-secondary">
              Location
            </label>
            <input
              id="events-filter-location"
              name="location"
              type="text"
              [value]="locationFilter()"
              (input)="locationFilter.set($any($event.target).value)"
              placeholder="Addis Ababa, Skylight..."
              class="mt-1 h-10 w-full rounded-lg border border-border-strong bg-white px-3 text-sm text-text-primary placeholder:text-text-muted focus:border-brand-action focus:ring-2 focus:ring-brand-action/20 focus:outline-none"
            />
          </div>

          <div class="lg:col-span-2">
            <label for="events-filter-from" class="block text-xs font-semibold text-text-secondary">
              From Date
            </label>
            <input
              id="events-filter-from"
              name="dateFrom"
              type="date"
              [value]="dateFrom()"
              (input)="dateFrom.set($any($event.target).value)"
              class="mt-1 h-10 w-full rounded-lg border border-border-strong bg-white px-3 text-sm text-text-primary focus:border-brand-action focus:ring-2 focus:ring-brand-action/20 focus:outline-none"
            />
          </div>

          <div class="lg:col-span-2">
            <label for="events-filter-to" class="block text-xs font-semibold text-text-secondary">
              To Date
            </label>
            <input
              id="events-filter-to"
              name="dateTo"
              type="date"
              [value]="dateTo()"
              (input)="dateTo.set($any($event.target).value)"
              class="mt-1 h-10 w-full rounded-lg border border-border-strong bg-white px-3 text-sm text-text-primary focus:border-brand-action focus:ring-2 focus:ring-brand-action/20 focus:outline-none"
            />
          </div>

          <div class="flex items-end gap-2 sm:col-span-2 lg:col-span-1">
            <button
              type="submit"
              data-testid="events-apply-filters-btn"
              class="h-10 flex-1 rounded-lg bg-brand-action px-3 text-sm font-medium text-white transition hover:bg-brand-action-hover focus-visible:ring-2 focus-visible:ring-brand-action focus-visible:ring-offset-2 focus-visible:outline-none"
            >
              Search
            </button>
          </div>

          @if (filterError(); as fErr) {
            <p role="alert" class="text-xs font-medium text-red-700 sm:col-span-2 lg:col-span-12">
              {{ fErr }}
            </p>
          }

          @if (hasActiveFilters()) {
            <div class="flex justify-end sm:col-span-2 lg:col-span-12">
              <button
                type="button"
                data-testid="events-reset-filters-btn"
                (click)="resetFilters()"
                class="rounded-lg border border-border-strong bg-white px-3 py-1.5 text-xs font-medium text-text-secondary transition hover:bg-slate-50 focus-visible:ring-2 focus-visible:ring-brand-action focus-visible:outline-none"
              >
                Reset All Filters
              </button>
            </div>
          }
        </form>
      </section>

      <!-- Tri-State Content -->
      @if (loading()) {
        <app-loading-state message="Loading upcoming verified events..." />
      } @else if (loadError(); as err) {
        <app-error-state
          title="Unable to load events"
          [message]="err.message"
          [requestId]="err.requestId"
          (retry)="loadEvents()"
        />
      } @else if (events().length === 0) {
        <app-empty-state
          title="No events found"
          description="No approved events matched your current search or filter criteria."
        >
          @if (filterError(); as fErr) {
            <p role="alert" class="text-xs font-medium text-red-700 sm:col-span-2 lg:col-span-12">
              {{ fErr }}
            </p>
          }

          @if (hasActiveFilters()) {
            <button
              type="button"
              (click)="resetFilters()"
              class="rounded-lg bg-brand-action px-4 py-2 text-sm font-medium text-white transition hover:bg-brand-action-hover"
            >
              Clear All Filters
            </button>
          }
        </app-empty-state>
      } @else {
        <section aria-label="Events list" class="grid grid-cols-1 gap-6 sm:grid-cols-2 lg:grid-cols-3">
          @for (event of events(); track event.id) {
            <article
              class="group flex flex-col overflow-hidden rounded-xl border border-border-subtle bg-white shadow-xs transition hover:border-brand-action/40 hover:shadow-md"
            >
              <a
                [routerLink]="['/events', event.id]"
                class="relative block aspect-video w-full overflow-hidden bg-slate-100 focus-visible:ring-2 focus-visible:ring-brand-action focus-visible:outline-none"
              >
                @if (getCardImageUrl(event); as imgSrc) {
                  <img
                    [src]="imgSrc"
                    [alt]="event.name"
                    (error)="markImageFailed(event.id)"
                    class="h-full w-full object-cover transition duration-300 group-hover:scale-[1.02]"
                  />
                } @else {
                  <div
                    [attr.data-testid]="'event-card-fallback-' + event.id"
                    class="flex h-full w-full flex-col items-center justify-center bg-gradient-to-br from-brand-primary to-slate-800 p-4 text-center text-white"
                  >
                    <span class="rounded-full bg-white/15 px-3 py-1 text-[11px] font-semibold tracking-wider uppercase">
                      {{ categoryLabel(event.category) }}
                    </span>
                    <p class="mt-2 line-clamp-1 text-sm font-semibold text-white/90">
                      {{ event.location }}
                    </p>
                  </div>
                }

                <div class="absolute top-3 left-3 flex flex-wrap gap-1.5">
                  <span class="rounded-full bg-white/95 px-2.5 py-0.5 text-xs font-semibold text-brand-primary shadow-xs">
                    {{ categoryLabel(event.category) }}
                  </span>
                </div>

                @if (!event.is_purchasable) {
                  <span class="absolute top-3 right-3 rounded-full border border-amber-200 bg-amber-50 px-2.5 py-0.5 text-xs font-semibold text-amber-800">
                    Sales Closed
                  </span>
                }
              </a>

              <div class="flex flex-1 flex-col p-5">
                <p class="text-xs font-semibold text-brand-action">
                  {{ event.start_date | date: 'MMM d, y · h:mm a' }}
                </p>

                <h2 class="mt-1.5 line-clamp-2 text-lg font-semibold text-text-primary">
                  <a
                    [routerLink]="['/events', event.id]"
                    class="hover:text-brand-action focus-visible:underline focus-visible:outline-none"
                  >
                    {{ event.name }}
                  </a>
                </h2>

                <p class="mt-1.5 flex items-center gap-1.5 text-xs text-text-secondary">
                  <span aria-hidden="true" class="inline-block h-1.5 w-1.5 rounded-full bg-teal-600"></span>
                  <span class="truncate">{{ event.location }}</span>
                </p>

                @if (event.organizer?.organization_name) {
                  <p class="mt-1 truncate text-xs text-text-muted">
                    Hosted by {{ event.organizer?.organization_name }}
                  </p>
                }

                <div class="mt-auto flex items-center justify-between border-t border-divider pt-4">
                  <div>
                    <p class="text-xs text-text-muted">Tickets</p>
                    <p class="text-sm font-bold text-text-primary tabular-nums">
                      {{ startingPriceLabel(event) }}
                    </p>
                  </div>

                  @if (event.available_tickets <= 0) {
                    <span class="rounded-full border border-red-200 bg-red-50 px-2.5 py-0.5 text-xs font-semibold text-red-700">
                      Sold Out
                    </span>
                  } @else if (event.available_tickets <= 15) {
                    <span class="rounded-full border border-amber-200 bg-amber-50 px-2.5 py-0.5 text-xs font-semibold text-amber-800 tabular-nums">
                      {{ event.available_tickets }} left
                    </span>
                  } @else {
                    <span class="rounded-full border border-emerald-200 bg-emerald-50 px-2.5 py-0.5 text-xs font-semibold text-emerald-700 tabular-nums">
                      {{ event.available_tickets }} available
                    </span>
                  }
                </div>
              </div>
            </article>
          }
        </section>

        <!-- Pagination Footer -->
        @if (pagination().total > 0) {
          <nav
            aria-label="Events pagination"
            class="flex flex-col items-center justify-between gap-3 rounded-xl border border-border-subtle bg-white px-5 py-3.5 sm:flex-row"
          >
            <p class="text-xs text-text-secondary tabular-nums">
              Showing {{ rangeStart() }}–{{ rangeEnd() }} of {{ pagination().total }} events
            </p>
            <div class="flex items-center gap-2">
              <button
                type="button"
                data-testid="events-prev-page-btn"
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
                data-testid="events-next-page-btn"
                (click)="goToPage(page() + 1)"
                [disabled]="page() >= totalPages()"
                class="min-h-9 rounded-lg border border-border-strong bg-white px-3 text-xs font-medium text-text-primary transition hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-50"
              >
                Next
              </button>
            </div>
          </nav>
        }
      }
    </div>
  `,
})
export class EventsLanding implements OnInit {
  private readonly publicEventsService = inject(PublicEventsService);
  private readonly destroyRef = inject(DestroyRef);

  private readonly loadTrigger$ = new Subject<void>();

  protected readonly categories = EVENT_CATEGORIES;

  protected readonly searchQuery = signal('');
  protected readonly selectedCategory = signal<EventCategory | ''>('');
  protected readonly locationFilter = signal('');
  protected readonly dateFrom = signal('');
  protected readonly dateTo = signal('');
  protected readonly filterError = signal<string | null>(null);

  protected readonly loading = signal(true);
  protected readonly loadError = signal<ApiError | null>(null);
  protected readonly events = signal<PublicEventSummary[]>([]);
  protected readonly failedImageIds = signal<ReadonlySet<string>>(new Set());
  protected readonly page = signal(1);
  protected readonly limit = 12;
  protected readonly pagination = signal<PaginationMeta>({
    page: 1,
    limit: 12,
    total: 0,
    total_pages: 1,
  });

  protected readonly hasActiveFilters = computed(
    () =>
      this.searchQuery().trim() !== '' ||
      this.selectedCategory() !== '' ||
      this.locationFilter().trim() !== '' ||
      this.dateFrom().trim() !== '' ||
      this.dateTo().trim() !== '',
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
          this.publicEventsService
            .listEvents({
              q: this.searchQuery(),
              category: this.selectedCategory(),
              location: this.locationFilter(),
              date_from: this.dateFrom(),
              date_to: this.dateTo(),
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

  protected onCategoryChange(value: string): void {
    this.selectedCategory.set((value as EventCategory) || '');
  }

  protected onFilterSubmit(event: Event): void {
    event.preventDefault();
    this.applyFilters();
  }

  protected applyFilters(): void {
    const from = this.dateFrom().trim();
    const to = this.dateTo().trim();
    if (from !== '' && to !== '' && to < from) {
      this.filterError.set('To Date must be on or after From Date.');
      return;
    }
    this.filterError.set(null);
    this.page.set(1);
    this.loadEvents();
  }

  protected resetFilters(): void {
    this.searchQuery.set('');
    this.selectedCategory.set('');
    this.locationFilter.set('');
    this.dateFrom.set('');
    this.dateTo.set('');
    this.filterError.set(null);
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

  protected getCardImageUrl(event: PublicEventSummary): string | null {
    if (this.failedImageIds().has(event.id)) {
      return null;
    }
    return resolveEventImageSrc(event.primary_image_url);
  }

  protected markImageFailed(eventId: string): void {
    this.failedImageIds.update((prev) => {
      const next = new Set(prev);
      next.add(eventId);
      return next;
    });
  }

  protected categoryLabel(category: EventCategory): string {
    return formatEventCategory(category);
  }

  protected startingPriceLabel(event: PublicEventSummary): string {
    return formatStartingPrice(event.starting_price, event.currency);
  }
}
