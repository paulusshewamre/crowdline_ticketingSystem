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
      <!-- Discovery Header & Search/Filter Toolbar (Stitch public-home-redesign) -->
      <section class="dt-card p-6 space-y-5">
        <div class="flex flex-col gap-4 lg:flex-row lg:items-end lg:justify-between">
          <div class="space-y-1.5">
            <p class="dt-eyebrow">
              Crowdline Event Discovery
            </p>
            <h1 class="font-headline text-2xl font-bold tracking-tight text-text-primary sm:text-3xl">
              Upcoming Events in Ethiopia
            </h1>
            <p class="max-w-2xl text-sm text-text-secondary">
              Browse verified concerts, festivals, conferences, and exhibitions with instant electronic ticketing.
            </p>
          </div>

          <div class="flex flex-wrap items-center gap-2.5">
            @if (!loading() && !loadError()) {
              <span class="inline-flex items-center rounded-full border border-border-subtle bg-surface-elevated px-3 py-1.5 font-mono text-xs text-text-primary tabular-nums">
                {{ pagination().total }} {{ pagination().total === 1 ? 'event' : 'events' }} available
              </span>
            }
            <span class="dt-badge-success py-1.5 font-mono">
              <svg class="h-3.5 w-3.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10" />
                <path d="m9 12 2 2 4-4" />
              </svg>
              Verified Electronic Ticketing
            </span>
          </div>
        </div>

        <!-- 5-Field Search & Filter Toolbar (FR-07: q, category, location, date_from, date_to) -->
        <form
          (submit)="onFilterSubmit($event)"
          class="grid grid-cols-1 gap-3.5 border-t border-divider pt-5 sm:grid-cols-2 lg:grid-cols-12 lg:items-end"
        >
          <div class="lg:col-span-3">
            <label for="events-search-q" class="dt-label">
              Search Events
            </label>
            <div class="relative mt-1.5">
              <svg class="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-text-muted" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round">
                <circle cx="11" cy="11" r="8" />
                <path d="m21 21-4.3-4.3" />
              </svg>
              <input
                id="events-search-q"
                name="q"
                type="search"
                [value]="searchQuery()"
                (input)="searchQuery.set($any($event.target).value)"
                placeholder="Event name, organizer, keyword..."
                class="dt-input pl-9"
              />
            </div>
          </div>

          <div class="lg:col-span-2">
            <label for="events-filter-category" class="dt-label">
              Category
            </label>
            <select
              id="events-filter-category"
              name="category"
              [value]="selectedCategory()"
              (change)="onCategoryChange($any($event.target).value)"
              class="dt-input mt-1.5"
            >
              <option value="">All Categories</option>
              @for (cat of categories; track cat.value) {
                <option [value]="cat.value">{{ cat.label }}</option>
              }
            </select>
          </div>

          <div class="lg:col-span-2">
            <label for="events-filter-location" class="dt-label">
              Location
            </label>
            <div class="relative mt-1.5">
              <svg class="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-text-muted" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round">
                <path d="M20 10c0 6-8 12-8 12s-8-6-8-12a8 8 0 0 1 16 0Z" />
                <circle cx="12" cy="10" r="3" />
              </svg>
              <input
                id="events-filter-location"
                name="location"
                type="text"
                [value]="locationFilter()"
                (input)="locationFilter.set($any($event.target).value)"
                placeholder="Addis Ababa, Skylight..."
                class="dt-input pl-9"
              />
            </div>
          </div>

          <div class="lg:col-span-2">
            <label for="events-filter-from" class="dt-label">
              From Date
            </label>
            <input
              id="events-filter-from"
              name="dateFrom"
              type="date"
              [value]="dateFrom()"
              (input)="dateFrom.set($any($event.target).value)"
              class="dt-input mt-1.5 font-mono text-xs"
            />
          </div>

          <div class="lg:col-span-2">
            <label for="events-filter-to" class="dt-label">
              To Date
            </label>
            <input
              id="events-filter-to"
              name="dateTo"
              type="date"
              [value]="dateTo()"
              (input)="dateTo.set($any($event.target).value)"
              class="dt-input mt-1.5 font-mono text-xs"
            />
          </div>

          <div class="flex items-end sm:col-span-2 lg:col-span-1">
            <button
              type="submit"
              data-testid="events-apply-filters-btn"
              class="dt-btn-primary h-10 w-full px-3 text-sm"
            >
              Search
            </button>
          </div>

          @if (filterError(); as fErr) {
            <p role="alert" class="text-xs font-medium text-status-danger-text sm:col-span-2 lg:col-span-12">
              {{ fErr }}
            </p>
          }
        </form>

        <!-- Category Quick-Filter Chips & Reset -->
        <div class="flex flex-wrap items-center justify-between gap-3 pt-1">
          <div class="flex flex-wrap items-center gap-2" role="group" aria-label="Quick category filter">
            <button
              type="button"
              (click)="selectCategoryChip('')"
              [class]="
                selectedCategory() === ''
                  ? 'rounded-full bg-brand-action px-3 py-1 text-xs font-semibold text-text-inverse'
                  : 'rounded-full border border-border-subtle bg-surface-elevated px-3 py-1 text-xs font-medium text-text-secondary hover:border-border-strong hover:text-text-primary'
              "
              class="transition-colors focus-visible:ring-2 focus-visible:ring-brand-action focus-visible:outline-none"
            >
              All Categories
            </button>
            @for (cat of categories; track cat.value) {
              <button
                type="button"
                (click)="selectCategoryChip(cat.value)"
                [class]="
                  selectedCategory() === cat.value
                    ? 'rounded-full bg-brand-action px-3 py-1 text-xs font-semibold text-text-inverse'
                    : 'rounded-full border border-border-subtle bg-surface-elevated px-3 py-1 text-xs font-medium text-text-secondary hover:border-border-strong hover:text-text-primary'
                "
                class="transition-colors focus-visible:ring-2 focus-visible:ring-brand-action focus-visible:outline-none"
              >
                {{ cat.label }}
              </button>
            }
          </div>

          @if (hasActiveFilters()) {
            <button
              type="button"
              data-testid="events-reset-filters-btn"
              (click)="resetFilters()"
              class="dt-btn-outline h-8 px-3 text-xs"
            >
              Reset All Filters
            </button>
          }
        </div>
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
            <p role="alert" class="text-xs font-medium text-status-danger-text">
              {{ fErr }}
            </p>
          }

          @if (hasActiveFilters()) {
            <button
              type="button"
              (click)="resetFilters()"
              class="dt-btn-primary px-4 py-2 text-sm"
            >
              Clear All Filters
            </button>
          }
        </app-empty-state>
      } @else {
        <section aria-label="Events list" class="grid grid-cols-1 gap-6 sm:grid-cols-2 lg:grid-cols-3">
          @for (event of events(); track event.id) {
            <article
              class="group dt-card flex flex-col overflow-hidden transition-colors hover:border-border-strong"
            >
              <a
                [routerLink]="['/events', event.id]"
                class="relative block aspect-video w-full overflow-hidden bg-surface-elevated focus-visible:ring-2 focus-visible:ring-brand-action focus-visible:outline-none"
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
                    class="flex h-full w-full flex-col items-center justify-center bg-surface-elevated p-4 text-center"
                  >
                    <span class="rounded-full border border-border-strong bg-surface-card px-3 py-1 font-mono text-[11px] font-semibold tracking-wider text-brand-text uppercase">
                      {{ categoryLabel(event.category) }}
                    </span>
                    <p class="mt-2 line-clamp-1 text-sm font-medium text-text-secondary">
                      {{ event.location }}
                    </p>
                  </div>
                }

                <div class="absolute top-3 left-3 flex flex-wrap gap-1.5">
                  <span class="rounded-full border border-border-subtle bg-surface-card/90 px-2.5 py-0.5 font-mono text-[11px] font-semibold tracking-wider text-text-primary uppercase backdrop-blur-xs">
                    {{ categoryLabel(event.category) }}
                  </span>
                </div>

                @if (!event.is_purchasable) {
                  <span class="dt-badge-warning absolute top-3 right-3 font-mono text-[11px]">
                    Sales Closed
                  </span>
                }
              </a>

              <div class="flex flex-1 flex-col p-5">
                <p class="font-mono text-xs font-medium text-brand-text tabular-nums">
                  {{ event.start_date | date: 'MMM d, y · h:mm a' }}
                </p>

                <h2 class="mt-1.5 line-clamp-2 font-headline text-lg font-semibold leading-snug text-text-primary">
                  <a
                    [routerLink]="['/events', event.id]"
                    class="transition hover:text-brand-text focus-visible:underline focus-visible:outline-none"
                  >
                    {{ event.name }}
                  </a>
                </h2>

                <p class="mt-2 flex items-center gap-2 text-xs text-text-secondary">
                  <span aria-hidden="true" class="inline-block h-1.5 w-1.5 shrink-0 rounded-full bg-brand-accent"></span>
                  <span class="truncate">{{ event.location }}</span>
                </p>

                @if (event.organizer?.organization_name) {
                  <p class="mt-1 truncate text-xs text-text-muted">
                    Hosted by {{ event.organizer?.organization_name }}
                  </p>
                }

                <div class="mt-auto flex items-end justify-between gap-2 border-t border-divider pt-4">
                  <div>
                    <p class="font-mono text-[10px] tracking-wider text-text-muted uppercase">Tickets</p>
                    <p class="mt-0.5 font-mono text-sm font-bold text-text-primary tabular-nums">
                      {{ startingPriceLabel(event) }}
                    </p>
                  </div>

                  <div class="flex flex-col items-end gap-1.5">
                    @if (event.available_tickets <= 0) {
                      <span class="dt-badge-danger font-mono text-[11px] font-medium">
                        Sold Out
                      </span>
                    } @else if (event.available_tickets <= 15) {
                      <span class="dt-badge-warning font-mono text-[11px] font-medium tabular-nums">
                        {{ event.available_tickets }} left
                      </span>
                    } @else {
                      <span class="dt-badge-success font-mono text-[11px] font-medium tabular-nums">
                        {{ event.available_tickets }} available
                      </span>
                    }

                    <a
                      [routerLink]="['/events', event.id]"
                      class="inline-flex items-center gap-1 text-xs font-semibold text-brand-text transition hover:underline"
                    >
                      View Details →
                    </a>
                  </div>
                </div>
              </div>
            </article>
          }
        </section>

        <!-- Pagination Footer -->
        @if (pagination().total > 0) {
          <nav
            aria-label="Events pagination"
            class="dt-card flex flex-col items-center justify-between gap-3 px-5 py-3.5 sm:flex-row"
          >
            <p class="font-mono text-xs text-text-secondary tabular-nums">
              Showing {{ rangeStart() }}–{{ rangeEnd() }} of {{ pagination().total }} events
            </p>
            <div class="flex items-center gap-2">
              <button
                type="button"
                data-testid="events-prev-page-btn"
                (click)="goToPage(page() - 1)"
                [disabled]="page() <= 1"
                class="dt-btn-outline h-8 px-3 text-xs"
              >
                Previous
              </button>
              <span class="inline-flex h-8 min-w-8 items-center justify-center rounded bg-brand-action px-2.5 font-mono text-xs font-bold text-text-inverse tabular-nums">
                {{ page() }}
              </span>
              <span class="px-1 font-mono text-xs text-text-secondary tabular-nums">
                Page {{ page() }} of {{ totalPages() }}
              </span>
              <button
                type="button"
                data-testid="events-next-page-btn"
                (click)="goToPage(page() + 1)"
                [disabled]="page() >= totalPages()"
                class="dt-btn-outline h-8 px-3 text-xs"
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

  protected selectCategoryChip(value: EventCategory | ''): void {
    this.selectedCategory.set(value);
    this.applyFilters();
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
