import { DatePipe, DOCUMENT } from '@angular/common';
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  DestroyRef,
  ElementRef,
  inject,
  OnDestroy,
  OnInit,
  signal,
  viewChild,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { ActivatedRoute, RouterLink } from '@angular/router';
import {
  catchError,
  distinctUntilChanged,
  EMPTY,
  map,
  merge,
  Observable,
  Subject,
  Subscription,
  switchMap,
  tap,
} from 'rxjs';

import {
  ApiError,
  extractApiError,
} from '../../../../core/models/api-error.model';
import {
  AdminEvent,
  EventDocument,
  EventImage,
  TicketCategory,
} from '../../../../core/models/event.model';
import { NotificationService } from '../../../../core/services/notification.service';
import { EmptyState } from '../../../../shared/components/empty-state/empty-state';
import { ErrorState } from '../../../../shared/components/error-state/error-state';
import { EventStatusBadgeComponent } from '../../../../shared/components/event-status-badge/event-status-badge';
import { LoadingState } from '../../../../shared/components/loading-state/loading-state';
import {
  formatEventCategory,
  formatFileSize,
  formatMinorUnitsToCurrency,
  parseDecimalToMinorUnits,
  resolveEventImageSrc,
} from '../../../../shared/utils/event-format.util';
import { AdminEventsService } from '../../services/admin-events.service';

export type EventModerationAction =
  | 'APPROVE'
  | 'REQUEST_CHANGES'
  | 'REJECT'
  | 'SUSPEND'
  | 'UNSUSPEND'
  | null;

@Component({
  selector: 'app-admin-event-review-page',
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
    <div (keydown)="onKeydown($event)" class="space-y-6">
      <!-- Breadcrumb & Header -->
      <div class="flex flex-col gap-4 rounded-xl border border-border-subtle bg-white p-6 shadow-xs sm:flex-row sm:items-center sm:justify-between">
        <div>
          <a
            routerLink="/admin/events"
            class="text-xs font-semibold text-brand-action hover:underline"
          >
            ← Back to Events Queue
          </a>
          <div class="mt-2 flex flex-wrap items-center gap-3">
            <h1 class="text-2xl font-bold tracking-tight text-text-primary">
              {{ event()?.name || 'Event Review Detail' }}
            </h1>
            @if (event(); as ev) {
              <app-event-status-badge [status]="ev.status" />
            }
          </div>
          @if (event(); as ev) {
            <p class="mt-1 text-xs text-text-muted font-mono">
              Event ID: {{ ev.id }}
            </p>
          }
        </div>
      </div>

      @if (loading()) {
        <app-loading-state message="Loading event submission and verification permits..." />
      } @else if (loadError(); as err) {
        <app-error-state
          title="Unable to load event details"
          [message]="err.message"
          [requestId]="err.requestId"
          (retry)="loadEvent()"
        />
      } @else if (event(); as ev) {
        <!-- Split Two-Column Review Workspace -->
        <div class="grid grid-cols-1 gap-6 lg:grid-cols-12">
          <!-- Left Column (7 cols): Event Metadata, Organizer, Ticket Tiers & Gallery -->
          <div class="space-y-6 lg:col-span-7">
            <!-- Core Event Metadata -->
            <section class="rounded-xl border border-border-subtle bg-white p-6 shadow-xs">
              <div class="flex flex-wrap items-center justify-between gap-2 border-b border-divider pb-4">
                <div>
                  <h2 class="text-base font-bold text-text-primary">Event Specifications</h2>
                  <p class="text-xs text-text-secondary">
                    Submitted {{ ev.created_at | date: 'MMM d, y · h:mm a' }}
                  </p>
                </div>
                <span class="rounded-full bg-brand-tint px-3 py-1 text-xs font-semibold text-brand-action">
                  {{ categoryLabel(ev.category) }}
                </span>
              </div>

              <dl class="mt-4 grid grid-cols-1 gap-4 sm:grid-cols-2">
                <div>
                  <dt class="text-xs font-semibold text-text-muted uppercase">Organizer</dt>
                  <dd class="mt-1 text-sm font-semibold text-text-primary">
                    {{ ev.organizer?.organization_name || 'N/A' }}
                  </dd>
                  @if (ev.organizer?.contact_email) {
                    <dd class="text-xs text-text-secondary">{{ ev.organizer?.contact_email }}</dd>
                  }
                </div>

                <div>
                  <dt class="text-xs font-semibold text-text-muted uppercase">Venue & Location</dt>
                  <dd class="mt-1 text-sm font-semibold text-text-primary">{{ ev.location }}</dd>
                </div>

                <div>
                  <dt class="text-xs font-semibold text-text-muted uppercase">Start Date & Time</dt>
                  <dd class="mt-1 text-sm font-semibold text-text-primary tabular-nums">
                    {{ ev.start_date | date: 'EEEE, MMM d, y · h:mm a' }}
                  </dd>
                </div>

                <div>
                  <dt class="text-xs font-semibold text-text-muted uppercase">End Date & Time</dt>
                  <dd class="mt-1 text-sm font-semibold text-text-primary tabular-nums">
                    {{ ev.end_date ? (ev.end_date | date: 'EEEE, MMM d, y · h:mm a') : 'Not specified' }}
                  </dd>
                </div>

                <div>
                  <dt class="text-xs font-semibold text-text-muted uppercase">Venue Capacity vs Allocated</dt>
                  <dd class="mt-1 text-sm font-semibold text-text-primary tabular-nums">
                    {{ ev.allocated_quantity }} / {{ ev.capacity }} tickets allocated
                  </dd>
                </div>

                <div>
                  <dt class="text-xs font-semibold text-text-muted uppercase">Sales / Holds Activity</dt>
                  <dd class="mt-1 text-sm font-semibold text-text-primary">
                    {{ ev.has_sales_or_holds ? 'Active sales or reservations present' : 'No sales or holds yet' }}
                  </dd>
                </div>
              </dl>

              <div class="mt-5 border-t border-divider pt-4">
                <h3 class="text-xs font-semibold text-text-muted uppercase">Event Description</h3>
                <p class="mt-2 text-sm leading-relaxed whitespace-pre-line text-text-secondary">
                  {{ ev.description }}
                </p>
              </div>
            </section>

            <!-- Ticket Categories Table -->
            <section class="rounded-xl border border-border-subtle bg-white p-6 shadow-xs">
              <h2 class="text-base font-bold text-text-primary">
                Ticket Categories ({{ categories().length }})
              </h2>
              <p class="mt-0.5 text-xs text-text-secondary">
                Verify ticket package descriptions, ETB pricing, and total quantities against venue capacity.
              </p>

              @if (categories().length === 0) {
                <div class="mt-4">
                  <app-empty-state
                    title="No ticket categories configured"
                    description="This event does not have any ticket tiers."
                  />
                </div>
              } @else {
                <div class="mt-4 overflow-hidden rounded-xl border border-border-subtle">
                  <div class="overflow-x-auto">
                    <table class="min-w-full divide-y divide-border-subtle text-left text-[13px]">
                      <thead class="bg-surface-subtle text-xs font-semibold text-text-secondary uppercase">
                        <tr>
                          <th scope="col" class="px-4 py-3">Package</th>
                          <th scope="col" class="px-4 py-3 text-right">Price</th>
                          <th scope="col" class="px-4 py-3 text-right">Total</th>
                          <th scope="col" class="px-4 py-3 text-right">Sold / Held</th>
                          <th scope="col" class="px-4 py-3">Status</th>
                        </tr>
                      </thead>
                      <tbody class="divide-y divide-divider">
                        @for (cat of categories(); track cat.id) {
                          <tr>
                            <td class="px-4 py-3 align-top">
                              <p class="font-semibold text-text-primary">{{ cat.name }}</p>
                              <p class="mt-0.5 text-xs text-text-secondary">{{ cat.description }}</p>
                            </td>
                            <td class="px-4 py-3 text-right align-top font-semibold text-text-primary tabular-nums">
                              {{ formatCategoryPrice(cat.price, cat.currency) }}
                            </td>
                            <td class="px-4 py-3 text-right align-top tabular-nums">
                              {{ cat.total_quantity }}
                            </td>
                            <td class="px-4 py-3 text-right align-top text-xs text-text-secondary tabular-nums">
                              {{ cat.sold_quantity }} / {{ cat.reserved_quantity }}
                            </td>
                            <td class="px-4 py-3 align-top">
                              <span
                                class="rounded-full border px-2 py-0.5 text-xs font-semibold"
                                [class.border-emerald-200]="cat.is_active"
                                [class.bg-emerald-50]="cat.is_active"
                                [class.text-emerald-700]="cat.is_active"
                                [class.border-slate-300]="!cat.is_active"
                                [class.bg-slate-100]="!cat.is_active"
                                [class.text-slate-700]="!cat.is_active"
                              >
                                {{ cat.is_active ? 'Active' : 'Inactive' }}
                              </span>
                            </td>
                          </tr>
                        }
                      </tbody>
                    </table>
                  </div>
                </div>
              }
            </section>

            <!-- Promotional Gallery -->
            <section class="rounded-xl border border-border-subtle bg-white p-6 shadow-xs">
              <h2 class="text-base font-bold text-text-primary">
                Promotional Images ({{ images().length }}/5)
              </h2>

              @if (images().length === 0) {
                <p class="mt-2 text-xs text-text-muted">No promotional images uploaded.</p>
              } @else {
                <div class="mt-4 grid grid-cols-2 gap-3 sm:grid-cols-3">
                  @for (img of images(); track img.id) {
                    <div class="overflow-hidden rounded-lg border border-border-subtle bg-slate-50">
                      <div class="relative aspect-video bg-slate-100">
                        @if (!failedImageIds().has(img.id) && resolveImage(img); as imgSrc) {
                          <img
                            [src]="imgSrc"
                            [alt]="img.file_name"
                            (error)="markImageFailed(img.id)"
                            class="h-full w-full object-cover"
                          />
                        } @else {
                          <div class="flex h-full w-full items-center justify-center p-2 text-center text-xs text-text-secondary">
                            {{ img.file_name }}
                          </div>
                        }
                        @if (img.is_primary) {
                          <span class="absolute top-2 left-2 rounded-full bg-brand-action px-2 py-0.5 text-[10px] font-semibold text-white">
                            Primary
                          </span>
                        }
                      </div>
                      <p class="truncate px-2.5 py-1.5 text-[11px] font-medium text-text-secondary">
                        {{ img.file_name }}
                      </p>
                    </div>
                  }
                </div>
              }
            </section>
          </div>

          <!-- Right Column (5 cols): Private Legal Permits & Moderation Actions -->
          <div class="space-y-6 lg:col-span-5">
            <!-- Private Legal Verification Permits -->
            <section
              aria-label="Private legal permits"
              class="rounded-xl border border-border-subtle bg-white p-6 shadow-xs"
            >
              <div class="flex items-center justify-between">
                <div>
                  <h2 class="text-base font-bold text-text-primary">
                    Legal Verification Permits ({{ documents().length }})
                  </h2>
                  <p class="mt-0.5 text-xs text-text-secondary">
                    Confidential organizer permits streamed directly from private storage.
                  </p>
                </div>
              </div>

              @if (documents().length === 0) {
                <div class="mt-4">
                  <app-empty-state
                    title="No legal permits attached"
                    description="The organizer has not uploaded any legal permits for this event."
                  />
                </div>
              } @else {
                <ul class="mt-4 space-y-3">
                  @for (doc of documents(); track doc.id) {
                    <li class="flex items-center justify-between gap-3 rounded-xl border border-border-subtle bg-surface-subtle p-3.5">
                      <div class="min-w-0 flex-1">
                        <p class="text-xs font-bold text-text-primary">{{ doc.document_type }}</p>
                        <p class="mt-0.5 truncate text-xs text-text-secondary">{{ doc.file_name }}</p>
                        <p class="mt-0.5 text-[11px] text-text-muted">
                          {{ formatBytes(doc.file_size) }} · {{ doc.uploaded_at | date: 'MMM d, y' }}
                        </p>
                      </div>
                      <button
                        type="button"
                        [attr.data-testid]="'admin-download-doc-' + doc.id"
                        [disabled]="downloadingDocId() === doc.id"
                        (click)="downloadDocument(doc)"
                        class="shrink-0 rounded-lg border border-border-strong bg-white px-3 py-1.5 text-xs font-semibold text-text-primary transition hover:bg-slate-50 disabled:opacity-50"
                      >
                        {{ downloadingDocId() === doc.id ? 'Downloading...' : 'Download Permit' }}
                      </button>
                    </li>
                  }
                </ul>
              }
            </section>

            <!-- State-Valid Moderation Decisions Panel -->
            <section
              aria-label="Moderation actions"
              data-testid="admin-event-moderation-panel"
              class="rounded-xl border border-border-subtle bg-white p-6 shadow-xs"
            >
              <h2 class="text-base font-bold text-text-primary">Moderation Decision</h2>

              @if (ev.review_comments) {
                <div class="mt-3 rounded-lg border border-slate-200 bg-surface-subtle p-3 text-xs">
                  <p class="font-semibold text-text-primary">Recorded Review Notes</p>
                  <p class="mt-1 text-text-secondary">{{ ev.review_comments }}</p>
                </div>
              }

              @if (ev.suspension_reason) {
                <div class="mt-3 rounded-lg border border-rose-200 bg-rose-50 p-3 text-xs text-rose-900">
                  <p class="font-semibold">Recorded Suspension Reason</p>
                  <p class="mt-1">{{ ev.suspension_reason }}</p>
                </div>
              }

              @if (ev.status === 'PENDING_REVIEW') {
                <p class="mt-2 text-xs text-text-secondary">
                  Approve to publish immediately for public browsing and ticket sales, request changes with feedback, or permanently reject.
                </p>

                <div class="mt-5 flex flex-col gap-2.5">
                  <button
                    type="button"
                    data-testid="open-approve-event-modal-btn"
                    (click)="openModal('APPROVE')"
                    class="min-h-10 w-full rounded-lg bg-emerald-600 px-4 py-2 text-sm font-semibold text-white transition hover:bg-emerald-700"
                  >
                    Approve & Publish Event
                  </button>
                  <button
                    type="button"
                    data-testid="open-request-changes-modal-btn"
                    (click)="openModal('REQUEST_CHANGES')"
                    class="min-h-10 w-full rounded-lg border border-amber-300 bg-amber-50 px-4 py-2 text-sm font-semibold text-amber-900 transition hover:bg-amber-100"
                  >
                    Request Changes
                  </button>
                  <button
                    type="button"
                    data-testid="open-reject-event-modal-btn"
                    (click)="openModal('REJECT')"
                    class="min-h-10 w-full rounded-lg bg-red-600 px-4 py-2 text-sm font-semibold text-white transition hover:bg-red-700"
                  >
                    Reject Event
                  </button>
                </div>
              } @else if (ev.status === 'APPROVED') {
                <p class="mt-2 text-xs text-text-secondary">
                  This event is currently live. Suspending immediately halts public ticket sales, cancels active reservations, and suspends valid issued tickets.
                </p>
                <div class="mt-5">
                  <button
                    type="button"
                    data-testid="open-suspend-event-modal-btn"
                    (click)="openModal('SUSPEND')"
                    class="min-h-10 w-full rounded-lg bg-rose-700 px-4 py-2 text-sm font-semibold text-white transition hover:bg-rose-800"
                  >
                    Suspend Live Event
                  </button>
                </div>
              } @else if (ev.status === 'SUSPENDED') {
                <p class="mt-2 text-xs text-text-secondary">
                  Unsuspending restores public visibility, re-enables ticket reservations, and reinstates suspended valid tickets.
                </p>
                <div class="mt-5">
                  <button
                    type="button"
                    data-testid="open-unsuspend-event-modal-btn"
                    (click)="openModal('UNSUSPEND')"
                    class="min-h-10 w-full rounded-lg bg-brand-action px-4 py-2 text-sm font-semibold text-white transition hover:bg-brand-action-hover"
                  >
                    Unsuspend & Reinstate Event
                  </button>
                </div>
              } @else {
                <p class="mt-3 rounded-lg border border-divider bg-surface-subtle p-3 text-xs text-text-secondary">
                  No administrative moderation actions are available while this event is in <span class="font-semibold">{{ ev.status }}</span> status.
                </p>
              }
            </section>
          </div>
        </div>
      }

      <!-- Accessible Moderation Confirmation Modal -->
      @if (activeModal(); as mode) {
        <div class="fixed inset-0 z-50 flex items-center justify-center p-4">
          <div
            aria-hidden="true"
            (click)="closeModal()"
            class="fixed inset-0 bg-slate-900/50 backdrop-blur-[1px]"
          ></div>

          <div
            #moderationDialog
            role="dialog"
            aria-modal="true"
            [attr.aria-label]="modalTitle()"
            tabindex="-1"
            class="relative z-10 w-full max-w-lg rounded-xl border border-border-subtle bg-white p-6 shadow-xl focus:outline-none"
          >
            <h2 class="text-lg font-bold text-text-primary">{{ modalTitle() }}</h2>
            <p class="mt-1.5 text-xs leading-relaxed text-text-secondary">
              {{ modalDescription() }}
            </p>

            @if (modalError(); as mErr) {
              <div role="alert" class="mt-3 rounded-lg border border-red-200 bg-red-50 p-3 text-xs text-red-900">
                {{ mErr }}
              </div>
            }

            <div class="mt-4">
              <div class="flex items-center justify-between">
                <label for="moderation-note-input" class="block text-xs font-semibold text-text-secondary">
                  {{ isNoteRequired() ? 'Reason / Required Comments *' : 'Optional Review Comments' }}
                </label>
                <span class="text-[11px] text-text-muted tabular-nums">
                  {{ noteInput().length }}/1000
                </span>
              </div>
              <textarea
                id="moderation-note-input"
                data-testid="moderation-note-input"
                rows="4"
                maxlength="1000"
                [value]="noteInput()"
                (input)="noteInput.set($any($event.target).value)"
                [placeholder]="
                  isNoteRequired()
                    ? 'Provide a clear explanation (minimum 3 characters)...'
                    : 'Optional note recorded in audit trail and organizer notification...'
                "
                class="mt-1 w-full rounded-lg border border-border-strong bg-white p-3 text-sm text-text-primary focus:border-brand-action focus:ring-2 focus:ring-brand-action/20 focus:outline-none"
              ></textarea>
            </div>

            <div class="mt-6 flex items-center justify-end gap-3">
              <button
                type="button"
                data-testid="cancel-moderation-modal-btn"
                (click)="closeModal()"
                [disabled]="submittingDecision()"
                class="min-h-10 rounded-lg border border-border-strong bg-white px-4 text-sm font-medium text-text-secondary hover:bg-slate-50"
              >
                Cancel
              </button>
              <button
                type="button"
                data-testid="confirm-moderation-modal-btn"
                (click)="confirmModeration()"
                [disabled]="submittingDecision() || (isNoteRequired() && !isNoteValid())"
                class="min-h-10 rounded-lg px-4 text-sm font-semibold text-white transition disabled:cursor-not-allowed disabled:opacity-50"
                [class.bg-emerald-600]="mode === 'APPROVE'"
                [class.hover:bg-emerald-700]="mode === 'APPROVE'"
                [class.bg-amber-600]="mode === 'REQUEST_CHANGES'"
                [class.hover:bg-amber-700]="mode === 'REQUEST_CHANGES'"
                [class.bg-red-600]="mode === 'REJECT' || mode === 'SUSPEND'"
                [class.hover:bg-red-700]="mode === 'REJECT' || mode === 'SUSPEND'"
                [class.bg-brand-action]="mode === 'UNSUSPEND'"
                [class.hover:bg-brand-action-hover]="mode === 'UNSUSPEND'"
              >
                {{ submittingDecision() ? 'Processing...' : modalConfirmLabel() }}
              </button>
            </div>
          </div>
        </div>
      }
    </div>
  `,
})
export class AdminEventReviewPage implements OnInit, OnDestroy {
  private readonly route = inject(ActivatedRoute);
  private readonly destroyRef = inject(DestroyRef);
  private readonly doc = inject(DOCUMENT);
  private readonly adminEventsService = inject(AdminEventsService);
  private readonly toastService = inject(NotificationService);

  private readonly reloadTrigger$ = new Subject<void>();
  private previewFetchSubs: Subscription[] = [];
  private lastFocusedElement: HTMLElement | null = null;

  protected readonly moderationDialogRef =
    viewChild<ElementRef<HTMLElement>>('moderationDialog');

  protected readonly loading = signal(true);
  protected readonly loadError = signal<ApiError | null>(null);
  protected readonly event = signal<AdminEvent | null>(null);
  protected readonly failedImageIds = signal<ReadonlySet<string>>(new Set());
  protected readonly previewBlobUrls = signal<Record<string, string>>({});
  protected readonly downloadingDocId = signal<string | null>(null);

  protected readonly activeModal = signal<EventModerationAction>(null);
  protected readonly noteInput = signal('');
  protected readonly modalError = signal<string | null>(null);
  protected readonly submittingDecision = signal(false);

  protected readonly categories = computed<TicketCategory[]>(
    () => this.event()?.ticket_categories ?? [],
  );
  protected readonly images = computed<EventImage[]>(
    () => this.event()?.images ?? [],
  );
  protected readonly documents = computed<EventDocument[]>(
    () => this.event()?.documents ?? [],
  );

  protected readonly isNoteRequired = computed(() => {
    const mode = this.activeModal();
    return mode === 'REQUEST_CHANGES' || mode === 'REJECT' || mode === 'SUSPEND';
  });

  protected readonly isNoteValid = computed(
    () => this.noteInput().trim().length >= 3,
  );

  protected readonly modalTitle = computed(() => {
    switch (this.activeModal()) {
      case 'APPROVE':
        return 'Approve & Publish Event';
      case 'REQUEST_CHANGES':
        return 'Request Changes from Organizer';
      case 'REJECT':
        return 'Permanently Reject Event';
      case 'SUSPEND':
        return 'Suspend Live Event';
      case 'UNSUSPEND':
        return 'Unsuspend & Reinstate Event';
      default:
        return '';
    }
  });

  protected readonly modalDescription = computed(() => {
    switch (this.activeModal()) {
      case 'APPROVE':
        return 'Approving transitions this event to APPROVED and immediately makes active ticket categories available for public reservation.';
      case 'REQUEST_CHANGES':
        return 'Returns the event to CHANGES_REQUESTED so the organizer can update details, tiers, or legal permits and resubmit.';
      case 'REJECT':
        return 'Rejecting transitions this event to terminal REJECTED status. The organizer will be notified with your rejection reason.';
      case 'SUSPEND':
        return 'Suspending halts public sales immediately, cancels active reservations and pending orders, suspends valid issued tickets, and notifies affected customers.';
      case 'UNSUSPEND':
        return 'Unsuspending restores APPROVED status, reopens public sales, and reinstates suspended valid tickets.';
      default:
        return '';
    }
  });

  protected readonly modalConfirmLabel = computed(() => {
    switch (this.activeModal()) {
      case 'APPROVE':
        return 'Confirm Approval';
      case 'REQUEST_CHANGES':
        return 'Send Change Request';
      case 'REJECT':
        return 'Confirm Rejection';
      case 'SUSPEND':
        return 'Confirm Suspension';
      case 'UNSUSPEND':
        return 'Confirm Unsuspend';
      default:
        return 'Confirm';
    }
  });

  ngOnInit(): void {
    const routeId$ = this.route.paramMap.pipe(
      map((params) => params.get('id') ?? ''),
      distinctUntilChanged(),
    );

    const manualRetry$ = this.reloadTrigger$.pipe(
      map(() => this.route.snapshot.paramMap.get('id') ?? ''),
    );

    merge(routeId$, manualRetry$)
      .pipe(
        tap(() => {
          this.loading.set(true);
          this.loadError.set(null);
        }),
        switchMap((eventId) => {
          if (!eventId) {
            this.loading.set(false);
            this.loadError.set({
              code: 'INVALID_EVENT_ID',
              message: 'Event ID is missing from the route.',
              requestId: null,
              status: 400,
            });
            return EMPTY;
          }
          return this.adminEventsService.getEvent(eventId).pipe(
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
        this.failedImageIds.set(new Set());
        this.loadUnapprovedImagePreviews(detail);
        this.loading.set(false);
      });
  }

  ngOnDestroy(): void {
    this.doc.body.style.overflow = '';
    this.revokePreviewBlobUrls();
  }

  private revokePreviewBlobUrls(): void {
    for (const sub of this.previewFetchSubs) {
      sub.unsubscribe();
    }
    this.previewFetchSubs = [];
    const current = this.previewBlobUrls();
    for (const url of Object.values(current)) {
      URL.revokeObjectURL(url);
    }
    this.previewBlobUrls.set({});
  }

  private loadUnapprovedImagePreviews(ev: AdminEvent): void {
    this.revokePreviewBlobUrls();
    if (ev.status === 'APPROVED' || ev.images.length === 0) {
      return;
    }

    for (const img of ev.images) {
      const sub = this.adminEventsService
        .getImageBlob(ev.id, img.id)
        .pipe(takeUntilDestroyed(this.destroyRef))
        .subscribe({
          next: (blob) => {
            const objUrl = URL.createObjectURL(blob);
            this.previewBlobUrls.update((prev) => ({ ...prev, [img.id]: objUrl }));
          },
          error: () => {
            this.markImageFailed(img.id);
          },
        });
      this.previewFetchSubs.push(sub);
    }
  }

  protected loadEvent(): void {
    this.reloadTrigger$.next();
  }

  protected openModal(mode: Exclude<EventModerationAction, null>): void {
    const active = this.doc.activeElement;
    this.lastFocusedElement = active instanceof HTMLElement ? active : null;
    this.noteInput.set('');
    this.modalError.set(null);
    this.activeModal.set(mode);
    this.doc.body.style.overflow = 'hidden';

    queueMicrotask(() => {
      this.moderationDialogRef()?.nativeElement.focus();
    });
  }

  protected closeModal(): void {
    if (this.submittingDecision()) {
      return;
    }
    this.activeModal.set(null);
    this.modalError.set(null);
    this.doc.body.style.overflow = '';
    if (this.lastFocusedElement) {
      const target = this.lastFocusedElement;
      this.lastFocusedElement = null;
      queueMicrotask(() => target.focus());
    }
  }

  protected onKeydown(event: KeyboardEvent): void {
    if (this.activeModal() === null) {
      return;
    }
    if (event.key === 'Escape') {
      event.preventDefault();
      this.closeModal();
      return;
    }
    if (event.key === 'Tab') {
      const dialog = this.moderationDialogRef()?.nativeElement;
      if (!dialog) {
        return;
      }
      const focusable = Array.from(
        dialog.querySelectorAll<HTMLElement>(
          'button:not([disabled]), textarea:not([disabled]), input:not([disabled]), select:not([disabled]), a[href], [tabindex]:not([tabindex="-1"])',
        ),
      );
      if (focusable.length === 0) {
        event.preventDefault();
        dialog.focus();
        return;
      }
      const first = focusable[0];
      const last = focusable[focusable.length - 1];
      const active = this.doc.activeElement;
      if (event.shiftKey) {
        if (active === first || active === dialog) {
          event.preventDefault();
          last.focus();
        }
      } else if (active === last) {
        event.preventDefault();
        first.focus();
      }
    }
  }

  protected confirmModeration(): void {
    const ev = this.event();
    const mode = this.activeModal();
    if (!ev || !mode || this.submittingDecision()) {
      return;
    }

    const trimmedNote = this.noteInput().trim();
    if (this.isNoteRequired() && trimmedNote.length < 3) {
      this.modalError.set('Please enter at least 3 characters.');
      return;
    }

    this.modalError.set(null);
    this.submittingDecision.set(true);

    let request$: Observable<AdminEvent>;
    switch (mode) {
      case 'APPROVE':
        request$ = this.adminEventsService.approveEvent(ev.id, {
          comments: trimmedNote || null,
        });
        break;
      case 'REQUEST_CHANGES':
        request$ = this.adminEventsService.requestChanges(ev.id, {
          comments: trimmedNote,
        });
        break;
      case 'REJECT':
        request$ = this.adminEventsService.rejectEvent(ev.id, {
          reason: trimmedNote,
        });
        break;
      case 'SUSPEND':
        request$ = this.adminEventsService.suspendEvent(ev.id, {
          reason: trimmedNote,
        });
        break;
      case 'UNSUSPEND':
        request$ = this.adminEventsService.unsuspendEvent(ev.id, {
          comments: trimmedNote || null,
        });
        break;
    }

    request$.pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: (updated) => {
        this.submittingDecision.set(false);
        this.event.set(updated);
        this.closeModal();
        this.toastService.success(
          'Event Status Updated',
          `${updated.name} is now ${updated.status}.`,
        );
      },
      error: (err: unknown) => {
        this.submittingDecision.set(false);
        this.modalError.set(extractApiError(err).message);
      },
    });
  }

  protected downloadDocument(docItem: EventDocument): void {
    const ev = this.event();
    if (!ev || this.downloadingDocId()) {
      return;
    }

    this.downloadingDocId.set(docItem.id);
    this.adminEventsService
      .downloadDocument(ev.id, docItem.id)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (response) => {
          this.downloadingDocId.set(null);
          const blob = response.body;
          if (!blob) {
            return;
          }
          const objectUrl = URL.createObjectURL(blob);
          const anchor = document.createElement('a');
          anchor.href = objectUrl;
          anchor.download = docItem.file_name || 'event-permit';
          anchor.style.display = 'none';
          document.body.appendChild(anchor);
          anchor.click();
          document.body.removeChild(anchor);
          setTimeout(() => URL.revokeObjectURL(objectUrl), 1000);
        },
        error: (err: unknown) => {
          this.downloadingDocId.set(null);
          const apiErr = extractApiError(err);
          this.toastService.error('Download Failed', apiErr.message, apiErr.requestId);
        },
      });
  }

  protected markImageFailed(imageId: string): void {
    this.failedImageIds.update((prev) => {
      const next = new Set(prev);
      next.add(imageId);
      return next;
    });
  }

  protected resolveImage(img: EventImage): string | null {
    const ev = this.event();
    if (ev && ev.status !== 'APPROVED') {
      return this.previewBlobUrls()[img.id] ?? null;
    }
    return resolveEventImageSrc(img.url);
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

  protected formatBytes(bytes: number): string {
    return formatFileSize(bytes);
  }
}
