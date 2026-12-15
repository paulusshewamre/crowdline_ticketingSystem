import { DatePipe } from '@angular/common';
import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  inject,
  OnInit,
  signal,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { ActivatedRoute, RouterLink } from '@angular/router';
import QRCode from 'qrcode';
import { catchError, EMPTY, finalize, map, Subject, switchMap, tap } from 'rxjs';

import {
  ApiError,
  extractApiError,
} from '../../../../core/models/api-error.model';
import { Ticket } from '../../../../core/models/ticket.model';
import { NotificationService } from '../../../../core/services/notification.service';
import { TicketService } from '../../../../core/services/ticket.service';
import { ErrorState } from '../../../../shared/components/error-state/error-state';
import { LoadingState } from '../../../../shared/components/loading-state/loading-state';
import { OrderStatusBadgeComponent } from '../../../../shared/components/status-badge/order-status-badge';
import { formatEtbCurrency } from '../../../../shared/utils/event-format.util';

@Component({
  selector: 'app-electronic-ticket-pass-page',
  standalone: true,
  imports: [
    DatePipe,
    RouterLink,
    LoadingState,
    ErrorState,
    OrderStatusBadgeComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="mx-auto max-w-xl space-y-6 pb-12">
      <nav aria-label="Breadcrumb" class="flex items-center gap-2 font-mono text-xs text-text-secondary">
        <a
          routerLink="/customer/tickets"
          class="font-medium text-brand-text hover:underline"
        >
          My Tickets
        </a>
        <span aria-hidden="true" class="text-text-muted">/</span>
        <span class="font-medium text-text-primary">Electronic Ticket Pass</span>
      </nav>

      @if (loading()) {
        <app-loading-state message="Loading electronic ticket pass..." />
      } @else if (loadError(); as err) {
        <app-error-state
          title="Unable to load ticket pass"
          [message]="err.message"
          [requestId]="err.requestId"
          (retry)="reloadTicket()"
        />
      } @else if (ticket(); as tkt) {
        <article
          data-testid="electronic-ticket-pass"
          class="dt-card overflow-hidden"
        >
          <!-- Architectural Pass Header -->
          <div class="border-b border-border-subtle bg-surface-elevated p-6">
            <div class="flex items-start justify-between gap-3">
              <div>
                <p class="dt-eyebrow">
                  Crowdline Electronic Pass
                </p>
                <h1 class="mt-1 font-headline text-xl font-bold text-text-primary">{{ tkt.event_name }}</h1>
              </div>
              <app-order-status-badge [status]="tkt.status" />
            </div>
            <p class="mt-2 font-mono text-xs text-text-secondary">
              {{ tkt.event_start_date | date: 'EEEE, MMM d, y · h:mm a' }} · {{ tkt.event_location }}
            </p>
          </div>

          <!-- Status Advisory Banners -->
          @if (tkt.status === 'SUSPENDED' || tkt.status === 'CANCELLED') {
            <div
              role="alert"
              data-testid="ticket-invalid-banner"
              class="border-b border-status-danger-border bg-status-danger-bg px-6 py-3 text-xs font-medium text-status-danger-text"
            >
              @if (tkt.status === 'SUSPENDED') {
                This ticket is temporarily suspended while the event is under review and cannot be scanned at the entrance.
              } @else {
                This ticket has been cancelled and is no longer valid for entrance.
              }
            </div>
          } @else if (tkt.status === 'USED' && tkt.checked_in_at) {
            <div
              role="status"
              data-testid="ticket-used-banner"
              class="border-b border-status-info-border bg-status-info-bg px-6 py-3 font-mono text-xs font-medium text-status-info-text"
            >
              Checked in at {{ tkt.checked_in_at | date: 'MMM d, y · h:mm:ss a' }}
            </div>
          }

          <!-- High-Contrast Pure White Quiet-Zone QR Container (required for camera scan reliability) -->
          <div class="flex flex-col items-center space-y-4 p-6">
            <div
              class="relative rounded-lg border-2 border-border-strong bg-white p-5"
              [class.opacity-35]="tkt.status === 'SUSPENDED' || tkt.status === 'CANCELLED'"
            >
              @if (qrDataUrl(); as src) {
                <img
                  [src]="src"
                  [attr.alt]="'Electronic ticket QR code for ' + tkt.ticket_number"
                  data-testid="ticket-qr-image"
                  class="h-56 w-56 object-contain"
                />
              } @else {
                <div class="flex h-56 w-56 items-center justify-center font-mono text-xs text-slate-600">
                  Generating QR Pass...
                </div>
              }
            </div>

            <div class="text-center">
              <p class="dt-label">
                Ticket Number
              </p>
              <p
                data-testid="ticket-number-display"
                class="mt-1 font-mono text-base font-bold text-brand-text select-all"
              >
                {{ tkt.ticket_number }}
              </p>
            </div>

            <dl class="grid w-full grid-cols-2 gap-3 rounded-md border border-border-subtle bg-surface-elevated p-4 text-xs">
              <div>
                <dt class="font-mono text-[10px] uppercase tracking-wider text-text-muted">Category</dt>
                <dd class="mt-0.5 font-semibold text-text-primary">
                  {{ tkt.ticket_category }} (#{{ tkt.ticket_sequence }})
                </dd>
              </div>
              <div>
                <dt class="font-mono text-[10px] uppercase tracking-wider text-text-muted">Price</dt>
                <dd class="mt-0.5 font-mono font-semibold text-brand-accent tabular-nums">
                  {{ formatMoney(tkt.unit_price, tkt.currency) }}
                </dd>
              </div>
              <div>
                <dt class="font-mono text-[10px] uppercase tracking-wider text-text-muted">Order Ref</dt>
                <dd class="mt-0.5 font-mono font-medium text-text-primary">
                  {{ tkt.order_number }}
                </dd>
              </div>
              <div>
                <dt class="font-mono text-[10px] uppercase tracking-wider text-text-muted">Issued</dt>
                <dd class="mt-0.5 font-mono text-text-secondary">
                  {{ tkt.issued_at | date: 'MMM d, y' }}
                </dd>
              </div>
            </dl>

            <div class="flex w-full flex-col gap-2.5 pt-2 sm:flex-row">
              <button
                type="button"
                data-testid="pass-download-pdf-btn"
                (click)="onDownloadPdf(tkt)"
                [disabled]="downloading() || tkt.status === 'SUSPENDED' || tkt.status === 'CANCELLED'"
                class="dt-btn-primary min-h-11 flex-1 px-4 py-2.5 text-sm"
              >
                {{ downloading() ? 'Generating PDF...' : 'Download PDF Ticket' }}
              </button>
              <a
                routerLink="/customer/tickets"
                class="dt-btn-secondary min-h-11 px-4 py-2.5 text-sm"
              >
                All Tickets
              </a>
            </div>
          </div>
        </article>
      }
    </div>
  `,
})
export class ElectronicTicketPassPage implements OnInit {
  private readonly route = inject(ActivatedRoute);
  private readonly ticketService = inject(TicketService);
  private readonly toastService = inject(NotificationService);
  private readonly destroyRef = inject(DestroyRef);

  private readonly reloadTrigger$ = new Subject<void>();

  protected readonly loading = signal(true);
  protected readonly downloading = signal(false);
  protected readonly loadError = signal<ApiError | null>(null);
  protected readonly ticket = signal<Ticket | null>(null);
  protected readonly qrDataUrl = signal<string | null>(null);

  ngOnInit(): void {
    const routeId$ = this.route.paramMap.pipe(
      map((params) => params.get('id') ?? ''),
    );
    const retry$ = this.reloadTrigger$.pipe(
      map(() => this.route.snapshot.paramMap.get('id') ?? ''),
    );

    routeId$
      .pipe(
        tap(() => {
          this.loading.set(true);
          this.loadError.set(null);
        }),
        switchMap((id) => this.fetchTicket(id)),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe((tkt) => this.applyLoadedTicket(tkt));

    retry$
      .pipe(
        tap(() => {
          this.loading.set(true);
          this.loadError.set(null);
        }),
        switchMap((id) => this.fetchTicket(id)),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe((tkt) => this.applyLoadedTicket(tkt));
  }

  protected reloadTicket(): void {
    this.reloadTrigger$.next();
  }

  protected onDownloadPdf(tkt: Ticket): void {
    if (this.downloading()) {
      return;
    }
    this.downloading.set(true);
    this.ticketService
      .downloadTicketPdf(tkt.id)
      .pipe(
        finalize(() => this.downloading.set(false)),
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

  private fetchTicket(id: string) {
    if (!id.trim()) {
      this.loadError.set({
        code: 'INVALID_TICKET_ID',
        message: 'Ticket ID is required.',
        requestId: null,
        status: 400,
      });
      this.loading.set(false);
      return EMPTY;
    }
    return this.ticketService.getMyTicket(id).pipe(
      catchError((err: unknown) => {
        this.loadError.set(extractApiError(err));
        this.loading.set(false);
        return EMPTY;
      }),
    );
  }

  private applyLoadedTicket(tkt: Ticket): void {
    this.ticket.set(tkt);
    this.loading.set(false);
    void QRCode.toDataURL(tkt.qr_payload, {
      width: 280,
      margin: 2,
      color: {
        dark: '#0F172A',
        light: '#FFFFFF',
      },
    })
      .then((url) => this.qrDataUrl.set(url))
      .catch(() => this.qrDataUrl.set(null));
  }
}
