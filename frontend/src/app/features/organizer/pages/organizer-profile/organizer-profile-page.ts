import { DatePipe } from '@angular/common';
import {
  Component,
  computed,
  DestroyRef,
  inject,
  OnInit,
  signal,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import {
  FormBuilder,
  ReactiveFormsModule,
  Validators,
} from '@angular/forms';
import { ActivatedRoute } from '@angular/router';
import { Subscription } from 'rxjs';

import {
  ApiError,
  extractApiError,
} from '../../../../core/models/api-error.model';
import {
  OrganizerDocument,
  OrganizerProfile,
  OrganizerProfileRequest,
} from '../../../../core/models/organizer.model';
import { NotificationService } from '../../../../core/services/notification.service';
import { OrganizerContextService } from '../../../../core/services/organizer-context.service';
import { EmptyState } from '../../../../shared/components/empty-state/empty-state';
import { ErrorState } from '../../../../shared/components/error-state/error-state';
import { LoadingState } from '../../../../shared/components/loading-state/loading-state';
import { OrganizerProfileService } from '../../services/organizer-profile.service';

export const MAX_LEGAL_DOC_BYTES = 10 * 1024 * 1024;
const ALLOWED_EXTENSIONS = ['.pdf', '.jpg', '.jpeg', '.png'];
const ALLOWED_MIME_TYPES = new Set([
  'application/pdf',
  'image/jpeg',
  'image/png',
]);

export const DOCUMENT_TYPE_OPTIONS = [
  'Commercial Registration License',
  'TIN Certificate',
  'Event Organizer Permit',
  'Other',
] as const;

@Component({
  standalone: true,
  imports: [
    DatePipe,
    ReactiveFormsModule,
    LoadingState,
    ErrorState,
    EmptyState,
  ],
  selector: 'app-organizer-profile-page',
  templateUrl: './organizer-profile-page.html',
})
export class OrganizerProfilePage implements OnInit {
  private readonly fb = inject(FormBuilder);
  private readonly route = inject(ActivatedRoute);
  private readonly destroyRef = inject(DestroyRef);
  private readonly profileService = inject(OrganizerProfileService);
  private readonly organizerContext = inject(OrganizerContextService);
  private readonly toastService = inject(NotificationService);

  private activeLoadSub: Subscription | null = null;

  protected readonly documentTypes = DOCUMENT_TYPE_OPTIONS;

  protected readonly loading = signal(true);
  protected readonly loadError = signal<ApiError | null>(null);
  protected readonly profile = signal<OrganizerProfile | null>(null);
  protected readonly isOnboardingMode = signal(false);
  protected readonly approvalRequiredNotice = signal(false);

  protected readonly savingProfile = signal(false);
  protected readonly profileSubmitError = signal<string | null>(null);
  protected readonly profileSuccessBanner = signal<string | null>(null);

  protected readonly selectedDocumentType = signal<string>(
    DOCUMENT_TYPE_OPTIONS[0],
  );
  protected readonly uploadingDoc = signal(false);
  protected readonly uploadError = signal<string | null>(null);
  protected readonly isDraggingOver = signal(false);
  protected readonly downloadingDocId = signal<string | null>(null);
  protected readonly deletingDocId = signal<string | null>(null);

  protected readonly approvalStatus = computed(
    () => this.profile()?.approval_status ?? null,
  );
  protected readonly isApprovedLocked = computed(
    () => this.approvalStatus() === 'APPROVED',
  );
  protected readonly documents = computed<OrganizerDocument[]>(
    () => this.profile()?.documents ?? [],
  );

  protected readonly profileForm = this.fb.nonNullable.group({
    organization_name: [
      '',
      [
        Validators.required,
        Validators.minLength(2),
        Validators.maxLength(200),
      ],
    ],
    organization_type: ['', [Validators.maxLength(100)]],
    registration_number: ['', [Validators.maxLength(100)]],
    contact_email: [
      '',
      [Validators.required, Validators.email, Validators.maxLength(255)],
    ],
    contact_phone: [
      '',
      [
        Validators.required,
        Validators.minLength(5),
        Validators.maxLength(30),
      ],
    ],
    address: ['', [Validators.maxLength(2000)]],
  });

  ngOnInit(): void {
    this.route.queryParamMap
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe((params) => {
        this.approvalRequiredNotice.set(
          params.get('approvalRequired') === '1',
        );
      });

    this.loadProfile();
  }

  protected loadProfile(): void {
    this.activeLoadSub?.unsubscribe();
    this.loading.set(true);
    this.loadError.set(null);

    this.activeLoadSub = this.profileService
      .getMyProfile({ suppressErrorToast: true })
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (prof) => {
          this.profile.set(prof);
          this.isOnboardingMode.set(false);
          this.hydrateForm(prof);
          this.organizerContext.syncProfile(prof);
          this.loading.set(false);
        },
        error: (err: unknown) => {
          const apiErr = extractApiError(err);
          if (apiErr.status === 404) {
            this.profile.set(null);
            this.isOnboardingMode.set(true);
            this.profileForm.enable({ emitEvent: false });
            this.organizerContext.syncProfile(null);
            this.loading.set(false);
            return;
          }

          this.loadError.set(apiErr);
          this.loading.set(false);
        },
      });
  }

  private hydrateForm(prof: OrganizerProfile): void {
    this.profileForm.patchValue(
      {
        organization_name: prof.organization_name ?? '',
        organization_type: prof.organization_type ?? '',
        registration_number: prof.registration_number ?? '',
        contact_email: prof.contact_email ?? '',
        contact_phone: prof.contact_phone ?? '',
        address: prof.address ?? '',
      },
      { emitEvent: false },
    );

    if (prof.approval_status === 'APPROVED') {
      this.profileForm.disable({ emitEvent: false });
    } else {
      this.profileForm.enable({ emitEvent: false });
    }
  }

  protected onSubmitProfile(): void {
    if (this.isApprovedLocked() || this.savingProfile()) {
      return;
    }

    this.profileSubmitError.set(null);
    this.profileSuccessBanner.set(null);

    if (this.profileForm.invalid) {
      this.profileForm.markAllAsTouched();
      return;
    }

    const raw = this.profileForm.getRawValue();
    const payload: OrganizerProfileRequest = {
      organization_name: raw.organization_name.trim(),
      organization_type: this.toNullableString(raw.organization_type),
      registration_number: this.toNullableString(raw.registration_number),
      contact_email: raw.contact_email.trim().toLowerCase(),
      contact_phone: raw.contact_phone.trim(),
      address: this.toNullableString(raw.address),
    };

    const wasOnboarding = this.isOnboardingMode();
    const wasRejected = this.approvalStatus() === 'REJECTED';

    this.savingProfile.set(true);

    const request$ = wasOnboarding
      ? this.profileService.createProfile(payload)
      : this.profileService.updateProfile(payload);

    request$.pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: (saved) => {
        const existingDocs = this.profile()?.documents ?? [];
        const merged: OrganizerProfile = {
          ...saved,
          documents:
            Array.isArray(saved.documents) && saved.documents.length > 0
              ? saved.documents
              : existingDocs,
        };
        this.profile.set(merged);
        this.isOnboardingMode.set(false);
        this.hydrateForm(merged);
        this.organizerContext.syncProfile(merged);
        this.savingProfile.set(false);

        if (wasOnboarding) {
          const msg =
            'Organization profile created with PENDING status. Upload your legal verification documents to complete your submission.';
          this.profileSuccessBanner.set(msg);
          this.toastService.success('Profile Created', msg);
        } else if (wasRejected) {
          const msg =
            'Application updated and resubmitted. Your status has returned to PENDING for administrator review.';
          this.profileSuccessBanner.set(msg);
          this.toastService.success('Application Resubmitted', msg);
        } else {
          const msg = 'Organization profile updated.';
          this.profileSuccessBanner.set(msg);
          this.toastService.success('Profile Saved', msg);
        }
      },
      error: (err: unknown) => {
        const apiErr = extractApiError(err);
        this.profileSubmitError.set(apiErr.message);
        this.savingProfile.set(false);
      },
    });
  }

  protected onDocumentTypeChange(value: string): void {
    this.selectedDocumentType.set(value);
  }

  protected onFileSelected(event: Event): void {
    const input = event.target as HTMLInputElement;
    const file = input.files?.[0];
    input.value = '';
    if (file) {
      this.handleFileUpload(file);
    }
  }

  protected onDragOver(event: DragEvent): void {
    event.preventDefault();
    if (!this.isApprovedLocked() && !this.isOnboardingMode()) {
      this.isDraggingOver.set(true);
    }
  }

  protected onDragLeave(event: DragEvent): void {
    event.preventDefault();
    this.isDraggingOver.set(false);
  }

  protected onFileDropped(event: DragEvent): void {
    event.preventDefault();
    this.isDraggingOver.set(false);
    if (this.isApprovedLocked() || this.isOnboardingMode()) {
      return;
    }
    const file = event.dataTransfer?.files?.[0];
    if (file) {
      this.handleFileUpload(file);
    }
  }

  protected handleFileUpload(file: File): void {
    this.uploadError.set(null);

    if (this.isOnboardingMode() || !this.profile()) {
      this.uploadError.set(
        'Save your organization profile first before uploading legal documents.',
      );
      return;
    }

    if (this.isApprovedLocked()) {
      this.uploadError.set(
        'Approved organizer profiles cannot upload additional documents.',
      );
      return;
    }

    const validationError = this.validateSelectedFile(file);
    if (validationError) {
      this.uploadError.set(validationError);
      return;
    }

    const docType =
      this.selectedDocumentType().trim() || DOCUMENT_TYPE_OPTIONS[0];
    this.uploadingDoc.set(true);

    this.profileService
      .uploadDocument(docType, file)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (createdDoc) => {
          this.profile.update((current) => {
            if (!current) {
              return current;
            }
            const nextDocs = [createdDoc, ...(current.documents ?? [])];
            return {
              ...current,
              documents: nextDocs,
              document_count: nextDocs.length,
            };
          });
          this.uploadingDoc.set(false);
          this.toastService.success(
            'Document Uploaded',
            `${createdDoc.file_name} uploaded for verification.`,
          );
        },
        error: (err: unknown) => {
          const apiErr = extractApiError(err);
          this.uploadError.set(apiErr.message);
          this.uploadingDoc.set(false);
        },
      });
  }

  protected downloadDocument(doc: OrganizerDocument): void {
    if (this.downloadingDocId()) {
      return;
    }

    this.downloadingDocId.set(doc.id);

    this.profileService
      .downloadDocument(doc.id)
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
          anchor.download = doc.file_name || 'document';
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
            'Download Failed',
            apiErr.message,
            apiErr.requestId,
          );
        },
      });
  }

  protected deleteDocument(doc: OrganizerDocument): void {
    if (this.isApprovedLocked() || this.deletingDocId()) {
      return;
    }

    this.deletingDocId.set(doc.id);

    this.profileService
      .deleteDocument(doc.id)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: () => {
          this.profile.update((current) => {
            if (!current) {
              return current;
            }
            const nextDocs = (current.documents ?? []).filter(
              (item) => item.id !== doc.id,
            );
            return {
              ...current,
              documents: nextDocs,
              document_count: nextDocs.length,
            };
          });
          this.deletingDocId.set(null);
          this.toastService.success(
            'Document Removed',
            `${doc.file_name} has been deleted.`,
          );
        },
        error: (err: unknown) => {
          this.deletingDocId.set(null);
          const apiErr = extractApiError(err);
          this.toastService.error(
            'Delete Failed',
            apiErr.message,
            apiErr.requestId,
          );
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

  private validateSelectedFile(file: File): string | null {
    const lowerName = file.name.trim().toLowerCase();
    const hasAllowedExt = ALLOWED_EXTENSIONS.some((ext) =>
      lowerName.endsWith(ext),
    );
    if (!hasAllowedExt) {
      return 'Unsupported file format. Please upload a PDF, JPEG, or PNG document.';
    }

    if (file.type && !ALLOWED_MIME_TYPES.has(file.type)) {
      return 'Unsupported media type. Only PDF, JPEG, and PNG files are accepted.';
    }

    if (file.size <= 0) {
      return 'The selected file is empty (0 bytes).';
    }

    if (file.size > MAX_LEGAL_DOC_BYTES) {
      return 'File exceeds the 10 MB maximum upload limit.';
    }

    return null;
  }

  private toNullableString(value: string): string | null {
    const trimmed = value.trim();
    return trimmed === '' ? null : trimmed;
  }
}
