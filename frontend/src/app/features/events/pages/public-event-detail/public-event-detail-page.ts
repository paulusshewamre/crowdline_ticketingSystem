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
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import {
  catchError,
  distinctUntilChanged,
  EMPTY,
  finalize,
  map,
  merge,
  Subject,
  switchMap,
  tap,
} from 'rxjs';

import {
  ApiError,
  extractApiError,
} from '../../../../core/models/api-error.model';
import {
  EventImage,
  PublicEventDetail,
  TicketCategory,
} from '../../../../core/models/event.model';
import { AuthService } from '../../../../core/services/auth.service';
import { NotificationService } from '../../../../core/services/notification.service';
import { ReservationService } from '../../../../core/services/reservation.service';
import { EmptyState } from '../../../../shared/components/empty-state/empty-state';
import { ErrorState } from '../../../../shared/components/error-state/error-state';
import { LoadingState } from '../../../../shared/components/loading-state/loading-state';
import {
  formatEventCategory,
  formatMinorUnitsToCurrency,
  parseDecimalToMinorUnits,
  resolveEventImageSrc,
} from '../../../../shared/utils/event-format.util';
import { PublicEventsService } from '../../services/public-events.service';

export interface SelectedTicketLine {
  category: TicketCategory;
  quantity: number;
  subtotalMinorUnits: number;
}

const PRIMARY_FALLBACK_IMAGE_KEY = '__primary_fallback__';

@Component({
  selector: 'app-public-event-detail-page',
  standalone: true,
  imports: [DatePipe, RouterLink, LoadingState, ErrorState, EmptyState],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="space-y-6 pb-24 lg:pb-8">
      <!-- Breadcrumb -->
      <nav aria-label="Breadcrumb" class="flex items-center gap-2 text-xs text-text-secondary">
        <a
          routerLink="/events"
          class="font-medium text-brand-action hover:underline focus-visible:ring-2 focus-visible:ring-brand-action focus-visible:outline-none"
        >
          Events
        </a>
        <span aria-hidden="true">/</span>
        @if (event(); as ev) {
          <span>{{ categoryLabel(ev.category) }}</span>
          <span aria-hidden="true">/</span>
          <span class="truncate font-medium text-text-primary">{{ ev.name }}</span>
        } @else {
          <span>Event Details</span>
        }
      </nav>

      @if (loading()) {
        <app-loading-state message="Loading event details and ticket tiers..." />
      } @else if (loadError(); as err) {
        <app-error-state
          title="Unable to load event"
          [message]="err.message"
          [requestId]="err.requestId"
          (retry)="loadEvent()"
        />
      } @else if (event(); as ev) {
        <!-- BR-02 Sales Cutoff Alert -->
        @if (!ev.is_purchasable) {
          <div
            role="status"
            data-testid="sales-closed-banner"
            class="rounded-xl border border-amber-200 bg-amber-50 p-4 text-sm text-amber-900"
          >
            <p class="font-semibold">Ticket Sales Closed</p>
            <p class="mt-0.5 text-xs">
              Online ticket reservations close automatically once an event reaches its scheduled start time.
            </p>
          </div>
        }

        @if (conflictBanner(); as conflictMsg) {
          <div
            role="alert"
            data-testid="reservation-conflict-alert"
            class="rounded-xl border border-red-200 bg-red-50 p-4 text-sm text-red-900"
          >
            <p class="font-semibold">Ticket Availability Updated</p>
            <p class="mt-0.5 text-xs">{{ conflictMsg }}</p>
          </div>
        }

        <div class="grid grid-cols-1 gap-8 lg:grid-cols-12">
          <!-- Left Column: Gallery & Event Details -->
          <div class="space-y-6 lg:col-span-7">
            <!-- Promotional Gallery (Max 5 images; falls back to primary_image_url then gradient placeholder) -->
            <section aria-label="Event promotional gallery" class="overflow-hidden rounded-xl border border-border-subtle bg-white shadow-xs">
              <div class="aspect-video w-full overflow-hidden bg-slate-100">
                @if (activeHeroImage(); as hero) {
                  <img
                    data-testid="event-detail-hero-img"
                    [src]="hero.url"
                    [alt]="ev.name"
                    (error)="markImageFailed(hero.key)"
                    class="h-full w-full object-cover"
                  />
                } @else {
                  <div
                    data-testid="event-detail-hero-fallback"
                    class="flex h-full w-full flex-col items-center justify-center bg-gradient-to-br from-brand-primary to-slate-800 p-6 text-center text-white"
                  >
                    <span class="rounded-full bg-white/15 px-3 py-1 text-xs font-semibold tracking-wider uppercase">
                      {{ categoryLabel(ev.category) }}
                    </span>
                    <p class="mt-3 text-xl font-bold">{{ ev.name }}</p>
                  </div>
                }
              </div>

              @if (ev.images.length > 1) {
                <div class="flex gap-2.5 overflow-x-auto border-t border-divider bg-slate-50 p-3">
                  @for (img of ev.images; track img.id) {
                    @if (!failedImageIds().has(img.id)) {
                      <button
                        type="button"
                        [attr.data-testid]="'gallery-thumb-' + img.id"
                        (click)="selectImage(img)"
                        [attr.aria-label]="'View image ' + img.file_name"
                        [attr.aria-pressed]="activeHeroImage()?.key === img.id"
                        class="relative h-16 w-24 shrink-0 overflow-hidden rounded-lg border-2 transition focus-visible:ring-2 focus-visible:ring-brand-action focus-visible:outline-none"
                        [class.border-brand-action]="activeHeroImage()?.key === img.id"
                        [class.border-transparent]="activeHeroImage()?.key !== img.id"
                      >
                        @if (resolveImage(img); as thumbSrc) {
                          <img
                            [src]="thumbSrc"
                            [alt]="img.file_name"
                            (error)="markImageFailed(img.id)"
                            class="h-full w-full object-cover"
                          />
                        }
                      </button>
                    }
                  }
                </div>
              }
            </section>

            <!-- Event Metadata Card -->
            <section class="rounded-xl border border-border-subtle bg-white p-6 shadow-xs">
              <div class="flex flex-wrap items-center gap-2">
                <span class="rounded-full bg-brand-tint px-3 py-1 text-xs font-semibold text-brand-action">
                  {{ categoryLabel(ev.category) }}
                </span>
                @if (ev.organizer?.organization_name) {
                  <span class="rounded-full border border-emerald-200 bg-emerald-50 px-3 py-1 text-xs font-semibold text-emerald-700">
                    Verified Organizer: {{ ev.organizer?.organization_name }}
                  </span>
                }
              </div>

              <h1 class="mt-3 text-2xl font-bold tracking-tight text-text-primary sm:text-3xl">
                {{ ev.name }}
              </h1>

              <dl class="mt-5 grid grid-cols-1 gap-4 rounded-xl border border-divider bg-surface-subtle p-4 sm:grid-cols-2">
                <div>
                  <dt class="text-xs font-semibold text-text-muted uppercase">Starts</dt>
                  <dd class="mt-1 text-sm font-semibold text-text-primary">
                    {{ ev.start_date | date: 'EEEE, MMM d, y · h:mm a' }}
                  </dd>
                </div>

                @if (ev.end_date) {
                  <div>
                    <dt class="text-xs font-semibold text-text-muted uppercase">Ends</dt>
                    <dd class="mt-1 text-sm font-semibold text-text-primary">
                      {{ ev.end_date | date: 'EEEE, MMM d, y · h:mm a' }}
                    </dd>
                  </div>
                }

                <div>
                  <dt class="text-xs font-semibold text-text-muted uppercase">Venue & Location</dt>
                  <dd class="mt-1 text-sm font-semibold text-text-primary">
                    {{ ev.location }}
                  </dd>
                </div>

                <div>
                  <dt class="text-xs font-semibold text-text-muted uppercase">Total Venue Capacity</dt>
                  <dd class="mt-1 text-sm font-semibold text-text-primary tabular-nums">
                    {{ ev.capacity }} attendees
                  </dd>
                </div>
              </dl>

              <div class="mt-6">
                <h2 class="text-base font-semibold text-text-primary">About This Event</h2>
                <p class="mt-2 text-sm leading-relaxed whitespace-pre-line text-text-secondary sm:text-base">
                  {{ ev.description }}
                </p>
              </div>
            </section>
          </div>

          <!-- Right Column: Ticket Package Selection & Summary -->
          <div class="space-y-6 lg:col-span-5">
            <section
              aria-label="Ticket packages"
              class="rounded-xl border border-border-subtle bg-white p-6 shadow-xs"
            >
              <div class="flex items-center justify-between border-b border-divider pb-4">
                <div>
                  <h2 class="text-lg font-bold text-text-primary">Select Ticket Packages</h2>
                  <p class="mt-0.5 text-xs text-text-secondary">
                    Choose ticket quantities across available packages.
                  </p>
                </div>
                <span class="text-xs font-semibold text-text-muted tabular-nums">
                  {{ ev.available_tickets }} total left
                </span>
              </div>

              @if (ev.ticket_categories.length === 0) {
                <div class="mt-4">
                  <app-empty-state
                    title="No active ticket packages"
                    description="Tickets are not currently available for this event."
                  />
                </div>
              } @else {
                <div class="mt-4 space-y-3">
                  @for (cat of ev.ticket_categories; track cat.id) {
                    <div
                      [attr.data-testid]="'ticket-tier-' + cat.id"
                      class="rounded-xl border p-4 transition"
                      [class.border-brand-action]="getSelectedQty(cat.id) > 0"
                      [class.bg-brand-tint/30]="getSelectedQty(cat.id) > 0"
                      [class.border-border-subtle]="getSelectedQty(cat.id) === 0"
                    >
                      <div class="flex items-start justify-between gap-3">
                        <div class="min-w-0 flex-1">
                          <h3 class="text-base font-semibold text-text-primary">
                            {{ cat.name }}
                          </h3>
                          <p class="mt-1 text-xs leading-relaxed text-text-secondary">
                            {{ cat.description }}
                          </p>
                        </div>

                        <div class="text-right">
                          <p class="text-base font-bold text-brand-primary tabular-nums">
                            {{ formatCategoryPrice(cat.price, cat.currency) }}
                          </p>
                          @if (cat.available_quantity <= 0) {
                            <span class="mt-1 inline-block rounded-full border border-red-200 bg-red-50 px-2 py-0.5 text-[11px] font-semibold text-red-700">
                              Sold Out
                            </span>
                          } @else {
                            <p class="mt-1 text-xs text-text-muted tabular-nums">
                              {{ cat.available_quantity }} remaining
                            </p>
                          }
                        </div>
                      </div>

                      <!-- Quantity Stepper (44x44px touch targets; UI bound only, PostgreSQL enforces live inventory) -->
                      <div class="mt-4 flex items-center justify-between border-t border-divider pt-3">
                        <span class="text-xs font-medium text-text-secondary">
                          Quantity
                        </span>
                        <div class="flex items-center gap-2">
                          <button
                            type="button"
                            [attr.data-testid]="'decrement-cat-' + cat.id"
                            [attr.aria-label]="'Decrease ' + cat.name + ' quantity'"
                            (click)="decrement(cat)"
                            [disabled]="!ev.is_purchasable || submittingReservation() || getSelectedQty(cat.id) <= 0"
                            class="inline-flex h-11 w-11 items-center justify-center rounded-lg border border-border-strong bg-white text-base font-bold text-text-primary transition hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-40"
                          >
                            −
                          </button>
                          <span
                            [attr.data-testid]="'qty-cat-' + cat.id"
                            class="min-w-8 text-center text-sm font-bold text-text-primary tabular-nums"
                          >
                            {{ getSelectedQty(cat.id) }}
                          </span>
                          <button
                            type="button"
                            [attr.data-testid]="'increment-cat-' + cat.id"
                            [attr.aria-label]="'Increase ' + cat.name + ' quantity'"
                            (click)="increment(cat)"
                            [disabled]="
                              !ev.is_purchasable ||
                              submittingReservation() ||
                              cat.available_quantity <= 0 ||
                              getSelectedQty(cat.id) >= cat.available_quantity
                            "
                            class="inline-flex h-11 w-11 items-center justify-center rounded-lg border border-border-strong bg-white text-base font-bold text-text-primary transition hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-40"
                          >
                            +
                          </button>
                        </div>
                      </div>
                    </div>
                  }
                </div>
              }

              <!-- Selection Summary & Reserve CTA -->
              <div class="mt-6 border-t border-divider pt-4">
                <div class="flex items-center justify-between text-sm">
                  <span class="font-medium text-text-secondary">
                    Selected ({{ totalSelectedTickets() }} {{ totalSelectedTickets() === 1 ? 'ticket' : 'tickets' }})
                  </span>
                  <span
                    data-testid="selected-total-amount"
                    class="text-lg font-bold text-text-primary tabular-nums"
                  >
                    {{ formatMinorUnits(totalSelectedAmountMinorUnits(), ev.currency) }}
                  </span>
                </div>

                @if (!authService.isAuthenticated()) {
                  <p class="mt-2 text-xs text-text-muted">
                    Sign in with a customer account to reserve tickets for 10 minutes while completing SkyPay checkout.
                  </p>
                }

                <button
                  type="button"
                  data-testid="reserve-tickets-btn"
                  (click)="handleReserveClick(ev)"
                  [disabled]="!ev.is_purchasable || totalSelectedTickets() === 0 || submittingReservation()"
                  class="mt-4 min-h-11 w-full rounded-lg bg-brand-action px-5 py-2.5 text-sm font-semibold text-white transition hover:bg-brand-action-hover focus-visible:ring-2 focus-visible:ring-brand-action focus-visible:ring-offset-2 focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-50"
                >
                  @if (!ev.is_purchasable) {
                    Ticket Sales Closed
                  } @else if (submittingReservation()) {
                    Reserving Tickets...
                  } @else if (!authService.isAuthenticated()) {
                    Sign In to Reserve Tickets
                  } @else {
                    Reserve Tickets
                  }
                </button>
              </div>
            </section>
          </div>
        </div>
      }
    </div>
  `,
})
export class PublicEventDetailPage implements OnInit {
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly destroyRef = inject(DestroyRef);
  private readonly publicEventsService = inject(PublicEventsService);
  private readonly reservationService = inject(ReservationService);
  protected readonly authService = inject(AuthService);
  private readonly toastService = inject(NotificationService);

  private readonly reloadTrigger$ = new Subject<void>();

  protected readonly loading = signal(true);
  protected readonly submittingReservation = signal(false);
  protected readonly loadError = signal<ApiError | null>(null);
  protected readonly conflictBanner = signal<string | null>(null);
  protected readonly event = signal<PublicEventDetail | null>(null);
  protected readonly selectedImageId = signal<string | null>(null);
  protected readonly failedImageIds = signal<ReadonlySet<string>>(new Set());
  protected readonly quantities = signal<Record<string, number>>({});

  protected readonly activeHeroImage = computed<{
    key: string;
    url: string;
  } | null>(() => {
    const ev = this.event();
    if (!ev) {
      return null;
    }

    const failed = this.failedImageIds();
    const validImages = ev.images.filter((img) => !failed.has(img.id));

    if (validImages.length > 0) {
      const chosenId = this.selectedImageId();
      const match =
        validImages.find((img) => img.id === chosenId) ??
        validImages.find((img) => img.is_primary) ??
        validImages[0];
      const resolved = resolveEventImageSrc(match.url);
      if (resolved) {
        return { key: match.id, url: resolved };
      }
    }

    if (!failed.has(PRIMARY_FALLBACK_IMAGE_KEY) && ev.primary_image_url) {
      const fallbackUrl = resolveEventImageSrc(ev.primary_image_url);
      if (fallbackUrl) {
        return { key: PRIMARY_FALLBACK_IMAGE_KEY, url: fallbackUrl };
      }
    }

    return null;
  });

  protected readonly selectedLines = computed<SelectedTicketLine[]>(() => {
    const ev = this.event();
    const qtyMap = this.quantities();
    if (!ev) {
      return [];
    }

    const lines: SelectedTicketLine[] = [];
    for (const cat of ev.ticket_categories) {
      const qty = qtyMap[cat.id] ?? 0;
      if (qty > 0) {
        const unitMinor = parseDecimalToMinorUnits(cat.price);
        lines.push({
          category: cat,
          quantity: qty,
          subtotalMinorUnits: unitMinor * qty,
        });
      }
    }
    return lines;
  });

  protected readonly totalSelectedTickets = computed(() =>
    this.selectedLines().reduce((acc, line) => acc + line.quantity, 0),
  );

  protected readonly totalSelectedAmountMinorUnits = computed(() =>
    this.selectedLines().reduce((acc, line) => acc + line.subtotalMinorUnits, 0),
  );

  ngOnInit(): void {
    const routeEventId$ = this.route.paramMap.pipe(
      map((params) => params.get('id') ?? ''),
      distinctUntilChanged(),
      tap(() => {
        this.conflictBanner.set(null);
      }),
    );

    const manualRetry$ = this.reloadTrigger$.pipe(
      map(() => this.route.snapshot.paramMap.get('id') ?? ''),
    );

    merge(routeEventId$, manualRetry$)
      .pipe(
        tap(() => {
          this.loading.set(true);
          this.loadError.set(null);
        }),
        switchMap((eventId) => {
          if (!eventId) {
            this.loading.set(false);
            return EMPTY;
          }
          return this.publicEventsService.getEvent(eventId).pipe(
            catchError((err: unknown) => {
              this.loadError.set(extractApiError(err));
              this.loading.set(false);
              return EMPTY;
            }),
          );
        }),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe((detail) => {
        this.event.set(detail);
        const primary =
          detail.images.find((img) => img.is_primary) ?? detail.images[0];
        this.selectedImageId.set(primary ? primary.id : null);
        this.failedImageIds.set(new Set());
        this.quantities.set({});
        this.loading.set(false);
      });
  }

  protected loadEvent(): void {
    this.conflictBanner.set(null);
    this.reloadTrigger$.next();
  }

  protected selectImage(img: EventImage): void {
    this.selectedImageId.set(img.id);
  }

  protected markImageFailed(imageKey: string): void {
    this.failedImageIds.update((prev) => {
      const next = new Set(prev);
      next.add(imageKey);
      return next;
    });
  }

  protected resolveImage(img: EventImage): string | null {
    return resolveEventImageSrc(img.url);
  }

  protected getSelectedQty(categoryId: string): number {
    return this.quantities()[categoryId] ?? 0;
  }

  protected increment(cat: TicketCategory): void {
    const ev = this.event();
    if (!ev || !ev.is_purchasable || this.submittingReservation() || cat.available_quantity <= 0) {
      return;
    }
    this.quantities.update((prev) => {
      const current = prev[cat.id] ?? 0;
      if (current >= cat.available_quantity) {
        return prev;
      }
      return { ...prev, [cat.id]: current + 1 };
    });
  }

  protected decrement(cat: TicketCategory): void {
    const ev = this.event();
    if (!ev || !ev.is_purchasable || this.submittingReservation()) {
      return;
    }
    this.quantities.update((prev) => {
      const current = prev[cat.id] ?? 0;
      if (current <= 0) {
        return prev;
      }
      return { ...prev, [cat.id]: current - 1 };
    });
  }

  protected handleReserveClick(ev: PublicEventDetail): void {
    if (!ev.is_purchasable || this.totalSelectedTickets() === 0 || this.submittingReservation()) {
      return;
    }

    if (!this.authService.isAuthenticated()) {
      void this.router.navigate(['/auth/login'], {
        queryParams: { returnUrl: `/events/${ev.id}` },
      });
      return;
    }

    if (!this.authService.isCustomer()) {
      this.toastService.warning(
        'Customer Account Required',
        'Only customer accounts can reserve and purchase event tickets.',
      );
      return;
    }

    this.conflictBanner.set(null);
    this.submittingReservation.set(true);

    const items = this.selectedLines().map((line) => ({
      ticket_category_id: line.category.id,
      quantity: line.quantity,
    }));

    this.reservationService
      .createReservation({
        event_id: ev.id,
        items,
      })
      .pipe(
        finalize(() => this.submittingReservation.set(false)),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe({
        next: (created) => {
          this.toastService.success(
            'Tickets Reserved',
            'Your temporary hold is active. Complete checkout before the timer expires.',
          );
          void this.router.navigate(['/customer/checkout', created.id]);
        },
        error: (err: unknown) => {
          const apiErr = extractApiError(err);
          if (apiErr.status === 409) {
            this.conflictBanner.set(apiErr.message);
            this.reloadTrigger$.next();
            return;
          }
          this.toastService.error('Reservation Failed', apiErr.message);
        },
      });
  }

  protected categoryLabel(category: string): string {
    return formatEventCategory(category);
  }

  protected formatCategoryPrice(amount: string, currency = 'ETB'): string {
    return formatMinorUnitsToCurrency(
      parseDecimalToMinorUnits(amount),
      currency,
    );
  }

  protected formatMinorUnits(minorUnits: number, currency = 'ETB'): string {
    return formatMinorUnitsToCurrency(minorUnits, currency);
  }
}
