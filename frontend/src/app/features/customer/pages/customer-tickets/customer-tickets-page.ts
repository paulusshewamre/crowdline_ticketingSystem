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
import { ActivatedRoute, RouterLink } from '@angular/router';
import { catchError, EMPTY, finalize, Subject, switchMap, tap } from 'rxjs';

import {
  ApiError,
  extractApiError,
} from '../../../../core/models/api-error.model';
import { PaginationMeta } from '../../../../core/models/api-response.model';
import { Ticket } from '../../../../core/models/ticket.model';
import { NotificationService } from '../../../../core/services/notification.service';
import { TicketService } from '../../../../core/services/ticket.service';
import { EmptyState } from '../../../../shared/components/empty-state/empty-state';
import { ErrorState } from '../../../../shared/components/error-state/error-state';
import { LoadingState } from '../../../../shared/components/loading-state/loading-state';
import { OrderStatusBadgeComponent } from '../../../../shared/components/status-badge/order-status-badge';
import { formatEtbCurrency } from '../../../../shared/utils/event-format.util';

@Component({
  selector: 'app-customer-tickets-page',
  standalone: true,
  imports: [
    DatePipe,
    RouterLink,
    LoadingState,
    ErrorState,
    EmptyState,
    OrderStatusBadgeComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="space-y-6 pb-12">
      <header class="flex flex-col justify-between gap-3 sm:flex-row sm:items-end">
        <div>
          <h1 class="text-2xl font-bold text-text-primary">My Tickets</h1>
          <p class="mt-1 text-sm text-text-secondary">
            Access your electronic QR passes and download printable PDF tickets.
          </p>
        </div>
        <a
          routerLink="/events"
          class="inline-flex min-h-10 items-center rounded-lg border border-border-strong bg-white px-4 py-2 text-sm font-semibold text-text-primary transition hover:bg-slate-50"
        >
          Browse Events
        </a>
      </header>

      @if (loading()) {
        <app-loading-state message="Loading your electronic tickets..." />
      } @else if (loadError(); as err) {
        <app-error-state
          title="Unable to load tickets"
          [message]="err.message"
          [requestId]="err.requestId"
          (retry)="loadTickets()"
        />
      } @else if (tickets().length === 0) {
        <app-empty-state
          title="No tickets issued yet"
          description="Confirmed ticket purchases will appear here with instant QR passes and PDF downloads."
        >
          <a
            routerLink="/events"
            class="inline-flex min-h-10 items-center rounded-lg bg-brand-action px-4 py-2 text-sm font-semibold text-white transition hover:bg-brand-action-hover"
          >
            Discover Events
          </a>
        </app-empty-state>
      } @else {
        <div class="grid grid-cols-1 gap-4 md:grid-cols-2">
          @for (tkt of tickets(); track tkt.id) {
            <article
              data-testid="ticket-card"
              class="flex flex-col justify-between rounded-xl border border-border-subtle bg-white p-5 shadow-xs"
            >
              <div class="space-y-3">
                <div class="flex items-start justify-between gap-3">
                  <div>
                    <p class="font-mono text-xs font-semibold text-text-muted">
                      {{ tkt.ticket_number }}
                    </p>
                    <h2 class="mt-0.5 text-lg font-bold text-text-primary">
                      {{ tkt.event_name }}
                    </h2>
                  </div>
                  <app-order-status-badge [status]="tkt.status" />
                </div>

                <div class="space-y-1 text-xs text-text-secondary">
                  <p>{{ tkt.event_start_date | date: 'EEEE, MMM d, y · h:mm a' }}</p>
                  <p>{{ tkt.event_location }}</p>
                </div>

                <div class="flex items-center justify-between rounded-lg border border-divider bg-surface-subtle px-3 py-2 text-xs">
                  <span class="font-semibold text-text-primary">
                    {{ tkt.ticket_category }} (#{{ tkt.ticket_sequence }})
                  </span>
                  <span class="font-bold text-text-primary tabular-nums">
                    {{ formatMoney(tkt.unit_price, tkt.currency) }}
                  </span>
                </div>
              </div>

              <div class="mt-4 flex flex-wrap items-center gap-2 border-t border-divider pt-4">
                <a
                  [routerLink]="['/customer/tickets', tkt.id]"
                  data-testid="view-qr-pass-link"
                  class="flex min-h-10 flex-1 items-center justify-center rounded-lg bg-brand-action px-3.5 py-2 text-xs font-semibold text-white transition hover:bg-brand-action-hover"
                >
                  View QR Pass
                </a>
                <button
                  type="button"
                  data-testid="download-ticket-pdf-btn"
                  (click)="onDownloadPdf(tkt)"
                  [disabled]="downloadingId() === tkt.id || tkt.status === 'SUSPENDED' || tkt.status === 'CANCELLED'"
                  class="min-h-10 rounded-lg border border-border-strong bg-white px-3.5 py-2 text-xs font-semibold text-text-primary transition hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-50"
                >
                  {{ downloadingId() === tkt.id ? 'Downloading...' : 'Download PDF' }}
                </button>
              </div>
            </article>
          }
        </div>

        @if (pagination(); as pg) {
          <footer class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-border-subtle bg-white px-4 py-3 text-xs text-text-secondary">
            <span>{{ paginationSummary() }}</span>
            <div class="flex items-center gap-2">
              <button
                type="button"
                (click)="goToPage(pg.page - 1)"
                [disabled]="pg.page <= 1"
                class="min-h-8 rounded-lg border border-border-strong bg-white px-3 font-medium text-text-primary disabled:opacity-50"
              >
                Previous
              </button>
              <span class="px-2 font-medium tabular-nums">
                Page {{ pg.page }} of {{ pg.total_pages || 1 }}
              </span>
              <button
                type="button"
                (click)="goToPage(pg.page + 1)"
                [disabled]="pg.page >= pg.total_pages"
                class="min-h-8 rounded-lg border border-border-strong bg-white px-3 font-medium text-text-primary disabled:opacity-50"
              >
                Next
              </button>
            </div>
          </footer>
        }
      }
    </div>
  `,
})
export class CustomerTicketsPage implements OnInit {
  private readonly route = inject(ActivatedRoute);
  private readonly ticketService = inject(TicketService);
  private readonly toastService = inject(NotificationService);
  private readonly destroyRef = inject(DestroyRef);

  private readonly loadTrigger$ = new Subject<void>();

  protected readonly page = signal(1);
  protected readonly eventIdFilter = signal<string | undefined>(undefined);
  protected readonly loading = signal(true);
  protected readonly loadError = signal<ApiError | null>(null);
  protected readonly tickets = signal<Ticket[]>([]);
  protected readonly pagination = signal<PaginationMeta | null>(null);
  protected readonly downloadingId = signal<string | null>(null);

  protected readonly paginationSummary = computed(() => {
    const pg = this.pagination();
    if (!pg || pg.total === 0) {
      return 'Showing 0 tickets';
    }
    const start = (pg.page - 1) * pg.limit + 1;
    const end = Math.min(pg.total, pg.page * pg.limit);
    return `Showing ${start}–${end} of ${pg.total}`;
  });

  ngOnInit(): void {
    const evId = this.route.snapshot.queryParamMap?.get('event_id');
    if (evId) {
      this.eventIdFilter.set(evId);
    }

    this.loadTrigger$
      .pipe(
        tap(() => {
          this.loading.set(true);
          this.loadError.set(null);
        }),
        switchMap(() =>
          this.ticketService
            .listMyTickets({
              event_id: this.eventIdFilter(),
              page: this.page(),
              limit: 20,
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
        this.tickets.set(res.items);
        this.pagination.set(res.pagination);
        this.loading.set(false);
      });

    this.loadTickets();
  }

  protected loadTickets(): void {
    this.loadTrigger$.next();
  }

  protected goToPage(nextPage: number): void {
    const pg = this.pagination();
    if (!pg || nextPage < 1 || nextPage > pg.total_pages || nextPage === pg.page) {
      return;
    }
    this.page.set(nextPage);
    this.loadTickets();
  }

  protected onDownloadPdf(tkt: Ticket): void {
    if (this.downloadingId()) {
      return;
    }
    this.downloadingId.set(tkt.id);
    this.ticketService
      .downloadTicketPdf(tkt.id)
      .pipe(
        finalize(() => this.downloadingId.set(null)),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe({
        next: (blob) => {
          const url = URL.createObjectURL(blob);
          const anchor = document.createElement('a');
          anchor.href = url;
          anchor.download = `ticket-${tkt.ticket_number}.pdf`;
          anchor.click();
          URL.revokeObjectURL(url);
        },
        error: (err: unknown) => {
          const apiErr = extractApiError(err);
          this.toastService.error(
            'PDF Download Failed',
            apiErr.message,
            apiErr.requestId,
          );
        },
      });
  }

  protected formatMoney(amount: string, currency = 'ETB'): string {
    return formatEtbCurrency(amount, currency);
  }
}
