import { DatePipe } from '@angular/common';
import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  ElementRef,
  inject,
  OnInit,
  signal,
  viewChild,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { FormsModule } from '@angular/forms';
import { catchError, EMPTY, finalize } from 'rxjs';

import {
  ApiError,
  extractApiError,
} from '../../../../core/models/api-error.model';
import { OrganizerEvent } from '../../../../core/models/event.model';
import { VerifyTicketResponse } from '../../../../core/models/ticket.model';
import { TicketService } from '../../../../core/services/ticket.service';
import { EmptyState } from '../../../../shared/components/empty-state/empty-state';
import { ErrorState } from '../../../../shared/components/error-state/error-state';
import { LoadingState } from '../../../../shared/components/loading-state/loading-state';
import { OrderStatusBadgeComponent } from '../../../../shared/components/status-badge/order-status-badge';
import { OrganizerEventsService } from '../../services/organizer-events.service';

@Component({
  selector: 'app-organizer-verify-tickets-page',
  standalone: true,
  imports: [
    DatePipe,
    FormsModule,
    LoadingState,
    ErrorState,
    EmptyState,
    OrderStatusBadgeComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="mx-auto max-w-2xl space-y-6 pb-12">
      <header>
        <p class="dt-eyebrow">Gate Operations</p>
        <h1 class="mt-1 font-headline text-2xl font-bold text-text-primary">Entrance Ticket Verification</h1>
        <p class="mt-1 text-sm text-text-secondary">
          Select an approved event and scan a ticket QR payload or enter a ticket number for instant atomic check-in.
        </p>
      </header>

      @if (loadingEvents()) {
        <app-loading-state message="Loading your approved events..." />
      } @else if (eventsError(); as err) {
        <app-error-state
          title="Unable to load events"
          [message]="err.message"
          [requestId]="err.requestId"
          (retry)="loadApprovedEvents()"
        />
      } @else if (approvedEvents().length === 0) {
        <app-empty-state
          title="No approved events available"
          description="Only approved events are eligible for entrance check-in."
        />
      } @else {
        <section class="dt-card space-y-4 p-5 sm:p-6">
          <div>
            <label
              for="checkin-event-select"
              class="dt-label"
            >
              Active Event Gate
            </label>
            <select
              id="checkin-event-select"
              data-testid="verify-event-select"
              [ngModel]="selectedEventId()"
              (ngModelChange)="onEventChange($event)"
              class="dt-input mt-1.5 h-11 font-medium"
            >
              @for (ev of approvedEvents(); track ev.id) {
                <option [value]="ev.id">
                  {{ ev.name }} · {{ ev.start_date | date: 'MMM d, y' }}
                </option>
              }
            </select>
          </div>

          <form (ngSubmit)="onVerifySubmit()" class="space-y-3">
            <div>
              <label
                for="ticket-code-input"
                class="dt-label"
              >
                QR Payload or Ticket Number
              </label>
              <input
                #codeInput
                id="ticket-code-input"
                name="ticketCode"
                type="text"
                data-testid="verify-code-input"
                [(ngModel)]="ticketCode"
                placeholder="Paste v1.TKT-... QR payload or enter TKT-..."
                autocomplete="off"
                class="dt-input mt-1.5 h-12 px-3.5 font-mono placeholder:font-sans"
              />
              <p class="mt-1.5 font-mono text-[11px] text-text-muted">
                Compatible with USB/Bluetooth QR scanners (auto-submits on Enter).
              </p>
            </div>

            <button
              type="submit"
              data-testid="verify-submit-btn"
              [disabled]="verifying() || !selectedEventId() || !ticketCode.trim()"
              class="dt-btn-primary min-h-12 w-full px-4 py-3 text-sm"
            >
              {{ verifying() ? 'Verifying Ticket...' : 'Verify & Check In' }}
            </button>
          </form>
        </section>

        @if (verifySuccess(); as ok) {
          <section
            role="status"
            aria-live="polite"
            data-testid="verify-success-banner"
            class="space-y-3 rounded-lg border-2 border-status-success-border bg-status-success-bg p-6 text-status-success-text"
          >
            <div class="flex items-center justify-between gap-3">
              <p class="font-headline text-lg font-bold">VALID — ADMITTED</p>
              <app-order-status-badge [status]="ok.ticket.status" />
            </div>
            <div class="grid grid-cols-1 gap-2.5 rounded-md border border-status-success-border bg-surface-card p-3.5 text-xs sm:grid-cols-2">
              <div>
                <span class="dt-label">Ticket #</span>
                <p class="mt-0.5 font-mono font-bold text-text-primary">{{ ok.ticket.ticket_number }}</p>
              </div>
              <div>
                <span class="dt-label">Category</span>
                <p class="mt-0.5 font-semibold text-text-primary">
                  {{ ok.ticket.ticket_category || 'General' }} (#{{ ok.ticket.ticket_sequence }})
                </p>
              </div>
              @if (ok.ticket.checked_in_at) {
                <div class="sm:col-span-2">
                  <span class="dt-label">Checked In At</span>
                  <p class="mt-0.5 font-mono font-medium text-brand-accent">
                    {{ ok.ticket.checked_in_at | date: 'MMM d, y · h:mm:ss a' }}
                  </p>
                </div>
              }
            </div>
            <button
              type="button"
              data-testid="scan-next-btn"
              (click)="resetForNextScan()"
              class="min-h-11 w-full rounded-md bg-emerald-600 px-4 py-2 text-sm font-semibold text-white transition hover:bg-emerald-500"
            >
              Scan Next Ticket
            </button>
          </section>
        }

        @if (verifyError(); as vErr) {
          <section
            role="alert"
            aria-live="assertive"
            data-testid="verify-error-banner"
            class="space-y-3 rounded-lg border-2 p-6"
            [class.border-status-warning-border]="vErr.code === 'TICKET_ALREADY_USED'"
            [class.bg-status-warning-bg]="vErr.code === 'TICKET_ALREADY_USED'"
            [class.text-status-warning-text]="vErr.code === 'TICKET_ALREADY_USED'"
            [class.border-status-danger-border]="vErr.code !== 'TICKET_ALREADY_USED'"
            [class.bg-status-danger-bg]="vErr.code !== 'TICKET_ALREADY_USED'"
            [class.text-status-danger-text]="vErr.code !== 'TICKET_ALREADY_USED'"
          >
            <div class="flex items-center justify-between gap-2">
              <p class="font-headline text-lg font-bold">
                {{ vErr.code === 'TICKET_ALREADY_USED' ? 'ALREADY USED — DENY ENTRY' : 'INVALID — DENY ENTRY' }}
              </p>
              <span class="rounded-full border border-current/30 bg-surface-card px-2.5 py-0.5 font-mono text-[11px] font-semibold">
                {{ vErr.code }}
              </span>
            </div>
            <p class="text-sm font-medium">{{ vErr.message }}</p>
            @if (alreadyUsedTimestamp(vErr); as usedAt) {
              <p class="font-mono text-xs font-semibold">
                Previously checked in at: {{ usedAt | date: 'MMM d, y · h:mm:ss a' }}
              </p>
            }
            @if (vErr.requestId) {
              <p class="font-mono text-[11px] opacity-75">Request ID: {{ vErr.requestId }}</p>
            }
            <button
              type="button"
              data-testid="scan-next-error-btn"
              (click)="resetForNextScan()"
              class="min-h-11 w-full rounded-md border border-current/35 bg-surface-card px-4 py-2 text-sm font-semibold text-text-primary transition hover:bg-surface-elevated"
            >
              Clear &amp; Scan Next
            </button>
          </section>
        }
      }
    </div>
  `,
})
export class OrganizerVerifyTicketsPage implements OnInit {
  private readonly eventsService = inject(OrganizerEventsService);
  private readonly ticketService = inject(TicketService);
  private readonly destroyRef = inject(DestroyRef);

  protected readonly codeInputRef =
    viewChild<ElementRef<HTMLInputElement>>('codeInput');

  protected readonly loadingEvents = signal(true);
  protected readonly eventsError = signal<ApiError | null>(null);
  protected readonly approvedEvents = signal<OrganizerEvent[]>([]);
  protected readonly selectedEventId = signal('');

  protected ticketCode = '';
  protected readonly verifying = signal(false);
  protected readonly verifySuccess = signal<VerifyTicketResponse | null>(null);
  protected readonly verifyError = signal<ApiError | null>(null);

  ngOnInit(): void {
    this.loadApprovedEvents();
  }

  protected loadApprovedEvents(): void {
    this.loadingEvents.set(true);
    this.eventsError.set(null);

    this.eventsService
      .listMyEvents({ status: 'APPROVED', page: 1, limit: 100 })
      .pipe(
        catchError((err: unknown) => {
          this.eventsError.set(extractApiError(err));
          this.loadingEvents.set(false);
          return EMPTY;
        }),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe((res) => {
        this.approvedEvents.set(res.items);
        if (res.items.length > 0 && !this.selectedEventId()) {
          this.selectedEventId.set(res.items[0].id);
        }
        this.loadingEvents.set(false);
      });
  }

  protected onEventChange(eventId: string): void {
    this.selectedEventId.set(eventId);
    this.verifySuccess.set(null);
    this.verifyError.set(null);
  }

  protected onVerifySubmit(): void {
    const evId = this.selectedEventId();
    const raw = this.ticketCode.trim();
    if (!evId || !raw || this.verifying()) {
      return;
    }

    this.verifying.set(true);
    this.verifySuccess.set(null);
    this.verifyError.set(null);

    const payload = raw.includes('.')
      ? { qr_payload: raw }
      : { ticket_number: raw };

    this.ticketService
      .verifyEntranceTicket(evId, payload)
      .pipe(
        finalize(() => this.verifying.set(false)),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe({
        next: (resp) => {
          this.verifySuccess.set(resp);
          this.ticketCode = '';
        },
        error: (err: unknown) => {
          this.verifyError.set(extractApiError(err));
        },
      });
  }

  protected resetForNextScan(): void {
    this.verifySuccess.set(null);
    this.verifyError.set(null);
    this.ticketCode = '';
    queueMicrotask(() => this.codeInputRef()?.nativeElement.focus());
  }

  protected alreadyUsedTimestamp(err: ApiError): string | null {
    const details = err.details as { checked_in_at?: string } | undefined;
    return details?.checked_in_at ?? null;
  }
}
