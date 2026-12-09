import { DatePipe, DOCUMENT } from '@angular/common';
import {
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
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { Subscription } from 'rxjs';

import {
  ApiError,
  extractApiError,
} from '../../../../core/models/api-error.model';
import {
  OrganizerDocument,
  OrganizerProfile,
} from '../../../../core/models/organizer.model';
import { NotificationService } from '../../../../core/services/notification.service';
import { EmptyState } from '../../../../shared/components/empty-state/empty-state';
import { ErrorState } from '../../../../shared/components/error-state/error-state';
import { LoadingState } from '../../../../shared/components/loading-state/loading-state';
import { AdminOrganizersService } from '../../services/admin-organizers.service';

export type ReviewModalMode = 'APPROVE' | 'REJECT' | null;

const FOCUSABLE_SELECTOR = [
  'a[href]',
  'button:not([disabled])',
  'input:not([disabled])',
  'select:not([disabled])',
  'textarea:not([disabled])',
  '[tabindex]:not([tabindex="-1"])',
].join(', ');

@Component({
  standalone: true,
  imports: [
    DatePipe,
    FormsModule,
    RouterLink,
    LoadingState,
    ErrorState,
    EmptyState,
  ],
  selector: 'app-admin-organizer-review-page',
  templateUrl: './admin-organizer-review-page.html',
})
export class AdminOrganizerReviewPage implements OnInit, OnDestroy {
  private readonly route = inject(ActivatedRoute);
  private readonly destroyRef = inject(DestroyRef);
  private readonly doc = inject(DOCUMENT);
  private readonly adminOrganizersService = inject(AdminOrganizersService);
  private readonly toastService = inject(NotificationService);

  private activeLoadSub: Subscription | null = null;
  private lastFocusedElement: HTMLElement | null = null;

  protected readonly reviewDialogRef =
    viewChild<ElementRef<HTMLElement>>('reviewDialog');

  protected readonly organizerId = signal<string>('');
  protected readonly loading = signal(true);
  protected readonly loadError = signal<ApiError | null>(null);
  protected readonly organizer = signal<OrganizerProfile | null>(null);

  protected readonly downloadingDocId = signal<string | null>(null);
  protected readonly activeModal = signal<ReviewModalMode>(null);
  protected readonly approveComments = signal('');
  protected readonly rejectReason = signal('');
  protected readonly modalError = signal<string | null>(null);
  protected readonly submittingDecision = signal(false);

  protected readonly isPending = computed(
    () => this.organizer()?.approval_status === 'PENDING',
  );
  protected readonly documents = computed<OrganizerDocument[]>(
    () => this.organizer()?.documents ?? [],
  );
  protected readonly isRejectReasonValid = computed(
    () => this.rejectReason().trim().length >= 3,
  );

  ngOnInit(): void {
    this.route.paramMap
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe((params) => {
        const id = params.get('id') ?? '';
        this.organizerId.set(id);
        this.loadOrganizer();
      });
  }

  ngOnDestroy(): void {
    this.doc.body.style.overflow = '';
  }

  protected loadOrganizer(): void {
    const id = this.organizerId();
    if (!id) {
      this.loading.set(false);
      this.loadError.set({
        code: 'INVALID_ORGANIZER_ID',
        message: 'Organizer ID is missing from the route.',
        requestId: null,
        status: 400,
      });
      return;
    }

    this.activeLoadSub?.unsubscribe();
    this.loading.set(true);
    this.loadError.set(null);

    this.activeLoadSub = this.adminOrganizersService
      .getOrganizer(id)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (detail) => {
          this.organizer.set(detail);
          this.loading.set(false);
        },
        error: (err: unknown) => {
          this.loadError.set(extractApiError(err));
          this.loading.set(false);
        },
      });
  }

  protected downloadDocument(docItem: OrganizerDocument): void {
    const orgId = this.organizer()?.id;
    if (!orgId || this.downloadingDocId()) {
      return;
    }

    this.downloadingDocId.set(docItem.id);

    this.adminOrganizersService
      .downloadDocument(orgId, docItem.id)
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
          anchor.download = docItem.file_name || 'legal-document';
          anchor.style.display = 'none';
          document.body.appendChild(anchor);
          anchor.click();
          document.body.removeChild(anchor);
          setTimeout(() => URL.revokeObjectURL(objectUrl), 1000);
        },
        error: (err: unknown) => {
          this.downloadingDocId.set(null);
          const apiErr = extractApiError(err);
          this.toastService.error(
            'Document Download Failed',
            apiErr.message,
            apiErr.requestId,
          );
        },
      });
  }

  protected openDecisionModal(mode: Exclude<ReviewModalMode, null>): void {
    if (!this.isPending()) {
      return;
    }

    const active = this.doc.activeElement;
    this.lastFocusedElement = active instanceof HTMLElement ? active : null;
    this.modalError.set(null);
    this.approveComments.set('');
    this.rejectReason.set('');
    this.activeModal.set(mode);
    this.doc.body.style.overflow = 'hidden';

    queueMicrotask(() => {
      const dialog = this.reviewDialogRef()?.nativeElement;
      if (dialog) {
        const focusables = this.getFocusableElements(dialog);
        (focusables[0] ?? dialog).focus();
      }
    });
  }

  protected closeDecisionModal(restoreFocus = true): void {
    if (this.submittingDecision()) {
      return;
    }
    this.activeModal.set(null);
    this.modalError.set(null);
    this.doc.body.style.overflow = '';

    if (restoreFocus && this.lastFocusedElement) {
      const target = this.lastFocusedElement;
      this.lastFocusedElement = null;
      queueMicrotask(() => target.focus());
    } else {
      this.lastFocusedElement = null;
    }
  }

  protected onModalKeydown(event: KeyboardEvent): void {
    if (event.key === 'Escape') {
      event.preventDefault();
      this.closeDecisionModal(true);
      return;
    }

    if (event.key !== 'Tab') {
      return;
    }

    const dialog = this.reviewDialogRef()?.nativeElement;
    if (!dialog) {
      return;
    }

    const focusables = this.getFocusableElements(dialog);
    if (focusables.length === 0) {
      event.preventDefault();
      dialog.focus();
      return;
    }

    const first = focusables[0];
    const last = focusables[focusables.length - 1];
    const active = this.doc.activeElement;

    if (event.shiftKey) {
      if (active === first || !dialog.contains(active)) {
        event.preventDefault();
        last.focus();
      }
    } else if (active === last || !dialog.contains(active)) {
      event.preventDefault();
      first.focus();
    }
  }

  protected confirmDecision(): void {
    const current = this.organizer();
    const mode = this.activeModal();
    if (!current || !mode || this.submittingDecision()) {
      return;
    }

    this.modalError.set(null);

    if (mode === 'REJECT' && !this.isRejectReasonValid()) {
      this.modalError.set(
        'Please provide a rejection reason of at least 3 characters.',
      );
      return;
    }

    this.submittingDecision.set(true);

    if (mode === 'APPROVE') {
      const trimmedComments = this.approveComments().trim();
      this.adminOrganizersService
        .approveOrganizer(
          current.id,
          trimmedComments ? { comments: trimmedComments } : {},
        )
        .pipe(takeUntilDestroyed(this.destroyRef))
        .subscribe({
          next: (updated) => {
            this.organizer.set({
              ...current,
              ...updated,
              documents:
                Array.isArray(updated.documents) && updated.documents.length > 0
                  ? updated.documents
                  : current.documents,
              owner: updated.owner ?? current.owner,
            });
            this.submittingDecision.set(false);
            this.closeDecisionModal(false);
            this.toastService.success(
              'Organizer Approved',
              `${updated.organization_name} is now approved to create events.`,
            );
          },
          error: (err: unknown) => {
            const apiErr = extractApiError(err);
            this.modalError.set(apiErr.message);
            this.submittingDecision.set(false);
          },
        });
      return;
    }

    const trimmedReason = this.rejectReason().trim();
    this.adminOrganizersService
      .rejectOrganizer(current.id, { reason: trimmedReason })
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (updated) => {
          this.organizer.set({
            ...current,
            ...updated,
            documents:
              Array.isArray(updated.documents) && updated.documents.length > 0
                ? updated.documents
                : current.documents,
            owner: updated.owner ?? current.owner,
          });
          this.submittingDecision.set(false);
          this.closeDecisionModal(false);
          this.toastService.warning(
            'Application Rejected',
            `${updated.organization_name} has been notified with your rejection feedback.`,
          );
        },
        error: (err: unknown) => {
          const apiErr = extractApiError(err);
          this.modalError.set(apiErr.message);
          this.submittingDecision.set(false);
        },
      });
  }

  protected formatFileSize(bytes: number): string {
    if (!Number.isFinite(bytes) || bytes <= 0) {
      return '0 B';
    }
    if (bytes < 1024) {
      return `${bytes} B`;
    }
    if (bytes < 1024 * 1024) {
      return `${(bytes / 1024).toFixed(1)} KB`;
    }
    return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
  }

  private getFocusableElements(container: HTMLElement): HTMLElement[] {
    return Array.from(
      container.querySelectorAll<HTMLElement>(FOCUSABLE_SELECTOR),
    ).filter((el) => el.offsetParent !== null || el === container);
  }
}
