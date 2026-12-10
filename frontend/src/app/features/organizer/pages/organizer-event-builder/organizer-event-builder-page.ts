import { DatePipe } from '@angular/common';
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  DestroyRef,
  inject,
  OnDestroy,
  OnInit,
  signal,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import {
  FormBuilder,
  ReactiveFormsModule,
  Validators,
} from '@angular/forms';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import {
  catchError,
  distinctUntilChanged,
  EMPTY,
  map,
  merge,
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
  EVENT_CATEGORIES,
  EventCategory,
  EventDocument,
  EventImage,
  OrganizerEvent,
  TicketCategory,
  UpdateEventRequest,
  UpdateTicketCategoryRequest,
} from '../../../../core/models/event.model';
import { NotificationService } from '../../../../core/services/notification.service';
import { EmptyState } from '../../../../shared/components/empty-state/empty-state';
import { ErrorState } from '../../../../shared/components/error-state/error-state';
import { EventStatusBadgeComponent } from '../../../../shared/components/event-status-badge/event-status-badge';
import { LoadingState } from '../../../../shared/components/loading-state/loading-state';
import {
  formatFileSize,
  formatMinorUnitsToCurrency,
  parseDecimalToMinorUnits,
  resolveEventImageSrc,
  tryParseDecimalToMinorUnits,
} from '../../../../shared/utils/event-format.util';
import { OrganizerEventsService } from '../../services/organizer-events.service';

export type BuilderTab = 'details' | 'categories' | 'images' | 'documents';

const MAX_EVENT_IMAGE_BYTES = 5 * 1024 * 1024;
const MAX_EVENT_IMAGES_COUNT = 5;
const ALLOWED_IMAGE_MIMES = new Set(['image/jpeg', 'image/png', 'image/webp']);
const ALLOWED_IMAGE_EXTS = ['.jpg', '.jpeg', '.png', '.webp'];

const MAX_EVENT_DOC_BYTES = 10 * 1024 * 1024;
const ALLOWED_DOC_MIMES = new Set([
  'application/pdf',
  'image/jpeg',
  'image/png',
]);
const ALLOWED_DOC_EXTS = ['.pdf', '.jpg', '.jpeg', '.png'];

export const EVENT_PERMIT_TYPES = [
  'Event Permit',
  'Venue Booking Agreement',
  'Safety & Security Clearance',
  'Municipal License',
  'Other',
] as const;

function toDateTimeLocalValue(iso: string | null | undefined): string {
  if (!iso) {
    return '';
  }
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) {
    return '';
  }
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

@Component({
  selector: 'app-organizer-event-builder-page',
  standalone: true,
  imports: [
    DatePipe,
    ReactiveFormsModule,
    RouterLink,
    LoadingState,
    ErrorState,
    EmptyState,
    EventStatusBadgeComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="space-y-6">
      <!-- Breadcrumb & Header -->
      <div class="flex flex-col gap-4 rounded-xl border border-border-subtle bg-white p-6 shadow-xs sm:flex-row sm:items-center sm:justify-between">
        <div>
          <a
            routerLink="/organizer/events"
            class="text-xs font-semibold text-brand-action hover:underline"
          >
            ← Back to My Events
          </a>
          <div class="mt-2 flex flex-wrap items-center gap-3">
            <h1 class="text-2xl font-bold tracking-tight text-text-primary">
              {{ isCreateMode() ? 'Create New Event' : (event()?.name || 'Configure Event') }}
            </h1>
            @if (event(); as ev) {
              <app-event-status-badge [status]="ev.status" />
            } @else {
              <app-event-status-badge status="DRAFT" />
            }
          </div>
          <p class="mt-1 text-sm text-text-secondary">
            {{
              isCreateMode()
                ? 'Save your core event details first to unlock ticket categories, promotional images, and legal permit uploads.'
                : 'Manage event metadata, ticket tiers, promotional gallery, and private legal verification permits.'
            }}
          </p>
        </div>

        @if (event(); as ev) {
          @if (canSubmitStatus()) {
            <button
              type="button"
              data-testid="submit-event-review-btn"
              (click)="submitForReview()"
              [disabled]="!isReadyForSubmission() || submittingReview()"
              class="min-h-10 rounded-lg bg-brand-action px-4 py-2 text-sm font-semibold text-white transition hover:bg-brand-action-hover focus-visible:ring-2 focus-visible:ring-brand-action focus-visible:ring-offset-2 focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-50"
            >
              {{ submittingReview() ? 'Submitting...' : 'Submit for Review' }}
            </button>
          }
        }
      </div>

      @if (loading()) {
        <app-loading-state message="Loading event configuration..." />
      } @else if (loadError(); as err) {
        <app-error-state
          title="Unable to load event"
          [message]="err.message"
          [requestId]="err.requestId"
          (retry)="loadExistingEvent()"
        />
      } @else {
        <!-- Status-Driven Contextual Banners -->
        @if (event(); as ev) {
          @if (ev.status === 'PENDING_REVIEW') {
            <div
              role="status"
              data-testid="pending-review-lock-banner"
              class="rounded-xl border border-blue-200 bg-blue-50 p-4 text-sm text-blue-900"
            >
              <p class="font-semibold">Submitted & Locked for Admin Review</p>
              <p class="mt-0.5 text-xs">
                Edits to metadata, ticket tiers, images, and legal documents are locked while an administrator reviews your event.
              </p>
            </div>
          } @else if (ev.status === 'CHANGES_REQUESTED') {
            <div
              role="alert"
              data-testid="changes-requested-banner"
              class="rounded-xl border border-amber-200 bg-amber-50 p-4 text-sm text-amber-950"
            >
              <p class="font-semibold">Admin Requested Changes Before Approval</p>
              <p class="mt-1 text-xs leading-relaxed">
                {{ ev.review_comments || 'Please review your event details, ticket categories, and legal documents, then resubmit.' }}
              </p>
            </div>
          } @else if (ev.status === 'REJECTED') {
            <div
              role="alert"
              data-testid="rejected-event-banner"
              class="rounded-xl border border-red-200 bg-red-50 p-4 text-sm text-red-900"
            >
              <p class="font-semibold">Event Application Rejected (Terminal)</p>
              <p class="mt-1 text-xs leading-relaxed">
                {{ ev.review_comments || 'This event was rejected by an administrator and can no longer be edited or resubmitted.' }}
              </p>
            </div>
          } @else if (ev.status === 'SUSPENDED') {
            <div
              role="alert"
              data-testid="suspended-event-banner"
              class="rounded-xl border border-rose-300 bg-rose-50 p-4 text-sm text-rose-950"
            >
              <p class="font-semibold">Event Suspended by Administration</p>
              <p class="mt-1 text-xs leading-relaxed">
                {{ ev.suspension_reason || 'Public ticket sales are halted and editing is locked until administrative reinstatement.' }}
              </p>
            </div>
          } @else if (isPostSalesCoreLocked()) {
            <div
              role="status"
              data-testid="post-sales-lock-banner"
              class="rounded-xl border border-indigo-200 bg-indigo-50 p-4 text-sm text-indigo-950"
            >
              <p class="font-semibold">Verified Event With Active Sales or Holds (DEC-19)</p>
              <p class="mt-0.5 text-xs">
                Core verified fields (name, category, schedule, venue, capacity) and active ticket tier prices are locked to protect ticket holders. Event description remains editable.
              </p>
            </div>
          }

          <!-- Pre-Submission Readiness Checklist -->
          @if (canSubmitStatus()) {
            <section
              aria-label="Pre-submission readiness checklist"
              data-testid="submission-readiness-card"
              class="rounded-xl border border-border-subtle bg-white p-5 shadow-xs"
            >
              <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
                <div>
                  <h2 class="text-sm font-bold text-text-primary">Submission Readiness Checklist</h2>
                  <p class="text-xs text-text-secondary">
                    Complete all three requirements before submitting your event for administrative review.
                  </p>
                </div>
                <span
                  class="self-start rounded-full px-3 py-1 text-xs font-semibold sm:self-auto"
                  [class.bg-emerald-50]="isReadyForSubmission()"
                  [class.text-emerald-700]="isReadyForSubmission()"
                  [class.bg-amber-50]="!isReadyForSubmission()"
                  [class.text-amber-800]="!isReadyForSubmission()"
                >
                  {{ isReadyForSubmission() ? 'Ready to Submit' : 'Incomplete' }}
                </span>
              </div>

              <ul class="mt-4 grid grid-cols-1 gap-3 text-xs sm:grid-cols-3">
                <li class="flex items-center gap-2 rounded-lg border border-emerald-200 bg-emerald-50/70 px-3 py-2.5 font-medium text-emerald-900">
                  <span aria-hidden="true" class="font-bold">✓</span>
                  <span>1. Event details saved</span>
                </li>
                <li
                  class="flex items-center gap-2 rounded-lg border px-3 py-2.5 font-medium"
                  [class.border-emerald-200]="hasActiveCategory()"
                  [class.bg-emerald-50/70]="hasActiveCategory()"
                  [class.text-emerald-900]="hasActiveCategory()"
                  [class.border-slate-200]="!hasActiveCategory()"
                  [class.bg-slate-50]="!hasActiveCategory()"
                  [class.text-text-secondary]="!hasActiveCategory()"
                >
                  <span aria-hidden="true" class="font-bold">{{ hasActiveCategory() ? '✓' : '○' }}</span>
                  <span>2. At least 1 active ticket tier ({{ activeCategoriesCount() }})</span>
                </li>
                <li
                  class="flex items-center gap-2 rounded-lg border px-3 py-2.5 font-medium"
                  [class.border-emerald-200]="hasLegalDocument()"
                  [class.bg-emerald-50/70]="hasLegalDocument()"
                  [class.text-emerald-900]="hasLegalDocument()"
                  [class.border-slate-200]="!hasLegalDocument()"
                  [class.bg-slate-50]="!hasLegalDocument()"
                  [class.text-text-secondary]="!hasLegalDocument()"
                >
                  <span aria-hidden="true" class="font-bold">{{ hasLegalDocument() ? '✓' : '○' }}</span>
                  <span>3. At least 1 legal permit ({{ documents().length }})</span>
                </li>
              </ul>
            </section>
          }
        }

        <!-- 4-Tab Underline Navigation -->
        <div class="rounded-t-xl border-x border-t border-border-subtle bg-white px-4 pt-2">
          <nav aria-label="Event builder sections" class="-mb-px flex gap-6 overflow-x-auto">
            <button
              type="button"
              data-testid="builder-tab-details"
              (click)="selectTab('details')"
              class="border-b-2 py-3 text-sm font-semibold whitespace-nowrap transition"
              [class.border-brand-action]="activeTab() === 'details'"
              [class.text-brand-action]="activeTab() === 'details'"
              [class.border-transparent]="activeTab() !== 'details'"
              [class.text-text-secondary]="activeTab() !== 'details'"
            >
              1. Event Details
            </button>

            <button
              type="button"
              data-testid="builder-tab-categories"
              [disabled]="isCreateMode()"
              (click)="selectTab('categories')"
              class="border-b-2 py-3 text-sm font-semibold whitespace-nowrap transition disabled:cursor-not-allowed disabled:opacity-45"
              [class.border-brand-action]="activeTab() === 'categories'"
              [class.text-brand-action]="activeTab() === 'categories'"
              [class.border-transparent]="activeTab() !== 'categories'"
              [class.text-text-secondary]="activeTab() !== 'categories'"
            >
              2. Ticket Categories ({{ categories().length }})
            </button>

            <button
              type="button"
              data-testid="builder-tab-images"
              [disabled]="isCreateMode()"
              (click)="selectTab('images')"
              class="border-b-2 py-3 text-sm font-semibold whitespace-nowrap transition disabled:cursor-not-allowed disabled:opacity-45"
              [class.border-brand-action]="activeTab() === 'images'"
              [class.text-brand-action]="activeTab() === 'images'"
              [class.border-transparent]="activeTab() !== 'images'"
              [class.text-text-secondary]="activeTab() !== 'images'"
            >
              3. Promotional Images ({{ images().length }}/5)
            </button>

            <button
              type="button"
              data-testid="builder-tab-documents"
              [disabled]="isCreateMode()"
              (click)="selectTab('documents')"
              class="border-b-2 py-3 text-sm font-semibold whitespace-nowrap transition disabled:cursor-not-allowed disabled:opacity-45"
              [class.border-brand-action]="activeTab() === 'documents'"
              [class.text-brand-action]="activeTab() === 'documents'"
              [class.border-transparent]="activeTab() !== 'documents'"
              [class.text-text-secondary]="activeTab() !== 'documents'"
            >
              4. Legal Permits ({{ documents().length }})
            </button>
          </nav>
        </div>

        <!-- TAB 1: EVENT DETAILS -->
        @if (activeTab() === 'details') {
          <section class="rounded-b-xl border-x border-b border-border-subtle bg-white p-6 shadow-xs">
            @if (detailsError(); as dErr) {
              <div role="alert" class="mb-5 rounded-xl border border-red-200 bg-red-50 p-4 text-xs text-red-900">
                {{ dErr }}
              </div>
            }

            <form [formGroup]="detailsForm" (ngSubmit)="saveDetails()" class="space-y-5">
              <div class="grid grid-cols-1 gap-5 sm:grid-cols-2">
                <div>
                  <label for="ev-name" class="block text-xs font-semibold text-text-secondary">
                    Event Name *
                  </label>
                  <input
                    id="ev-name"
                    type="text"
                    formControlName="name"
                    placeholder="e.g., Addis Ababa Jazz & Culture Festival"
                    class="mt-1 h-10 w-full rounded-lg border border-border-strong bg-white px-3 text-sm text-text-primary disabled:bg-slate-100 disabled:text-text-muted"
                  />
                  @if (detailsForm.controls.name.touched && detailsForm.controls.name.invalid) {
                    <p class="mt-1 text-xs text-red-700">Event name is required (2–200 characters).</p>
                  }
                </div>

                <div>
                  <label for="ev-category" class="block text-xs font-semibold text-text-secondary">
                    Category *
                  </label>
                  <select
                    id="ev-category"
                    formControlName="category"
                    class="mt-1 h-10 w-full rounded-lg border border-border-strong bg-white px-3 text-sm text-text-primary disabled:bg-slate-100 disabled:text-text-muted"
                  >
                    @for (cat of categoryOptions; track cat.value) {
                      <option [value]="cat.value">{{ cat.label }}</option>
                    }
                  </select>
                </div>

                <div>
                  <label for="ev-start-date" class="block text-xs font-semibold text-text-secondary">
                    Start Date & Time *
                  </label>
                  <input
                    id="ev-start-date"
                    type="datetime-local"
                    formControlName="start_date"
                    class="mt-1 h-10 w-full rounded-lg border border-border-strong bg-white px-3 text-sm text-text-primary disabled:bg-slate-100 disabled:text-text-muted"
                  />
                </div>

                <div>
                  <label for="ev-end-date" class="block text-xs font-semibold text-text-secondary">
                    End Date & Time (Optional)
                  </label>
                  <input
                    id="ev-end-date"
                    type="datetime-local"
                    formControlName="end_date"
                    class="mt-1 h-10 w-full rounded-lg border border-border-strong bg-white px-3 text-sm text-text-primary disabled:bg-slate-100 disabled:text-text-muted"
                  />
                </div>

                <div>
                  <label for="ev-location" class="block text-xs font-semibold text-text-secondary">
                    Venue & Location *
                  </label>
                  <input
                    id="ev-location"
                    type="text"
                    formControlName="location"
                    placeholder="e.g., Millennium Hall, Addis Ababa"
                    class="mt-1 h-10 w-full rounded-lg border border-border-strong bg-white px-3 text-sm text-text-primary disabled:bg-slate-100 disabled:text-text-muted"
                  />
                </div>

                <div>
                  <label for="ev-capacity" class="block text-xs font-semibold text-text-secondary">
                    Total Venue Capacity *
                  </label>
                  <input
                    id="ev-capacity"
                    type="number"
                    min="1"
                    formControlName="capacity"
                    class="mt-1 h-10 w-full rounded-lg border border-border-strong bg-white px-3 text-sm text-text-primary tabular-nums disabled:bg-slate-100 disabled:text-text-muted"
                  />
                </div>
              </div>

              <div>
                <label for="ev-description" class="block text-xs font-semibold text-text-secondary">
                  Event Description *
                </label>
                <textarea
                  id="ev-description"
                  rows="5"
                  formControlName="description"
                  placeholder="Describe schedule highlights, gate rules, guest artists, and venue directions..."
                  class="mt-1 w-full rounded-lg border border-border-strong bg-white p-3 text-sm text-text-primary disabled:bg-slate-100 disabled:text-text-muted"
                ></textarea>
              </div>

              @if (!isCompletelyLocked()) {
                <div class="flex justify-end border-t border-divider pt-4">
                  <button
                    type="submit"
                    data-testid="save-event-details-btn"
                    [disabled]="savingDetails()"
                    class="min-h-10 rounded-lg bg-brand-action px-5 py-2 text-sm font-semibold text-white transition hover:bg-brand-action-hover disabled:cursor-not-allowed disabled:opacity-50"
                  >
                    {{
                      savingDetails()
                        ? 'Saving...'
                        : isCreateMode()
                          ? 'Create Draft & Continue'
                          : 'Save Event Details'
                    }}
                  </button>
                </div>
              }
            </form>
          </section>
        }

        <!-- TAB 2: TICKET CATEGORIES -->
        @if (activeTab() === 'categories' && event(); as ev) {
          <section class="space-y-6 rounded-b-xl border-x border-b border-border-subtle bg-white p-6 shadow-xs">
            <!-- BR-03 Capacity Allocation Meter -->
            <div class="rounded-xl border border-divider bg-surface-subtle p-4">
              <div class="flex flex-wrap items-center justify-between gap-2 text-xs">
                <span class="font-semibold text-text-primary">
                  Venue Capacity Allocation (BR-03)
                </span>
                <span data-testid="capacity-allocation-summary" class="font-bold text-text-primary tabular-nums">
                  {{ ev.allocated_quantity }} / {{ ev.capacity }} allocated ({{ remainingCapacity() }} remaining)
                </span>
              </div>
              <div class="mt-2.5 h-2.5 w-full overflow-hidden rounded-full bg-slate-200">
                <div
                  class="h-full rounded-full transition-all"
                  [class.bg-emerald-600]="allocationPercent() < 90"
                  [class.bg-amber-500]="allocationPercent() >= 90 && allocationPercent() <= 100"
                  [class.bg-red-600]="allocationPercent() > 100"
                  [style.width.%]="allocationPercent()"
                ></div>
              </div>
            </div>

            <!-- Add or Edit Ticket Category Form -->
            @if (!isCompletelyLocked()) {
              <form
                [formGroup]="categoryForm"
                (ngSubmit)="submitTicketCategoryForm()"
                class="rounded-xl border border-border-subtle p-5"
              >
                <div class="flex items-center justify-between gap-2">
                  <div>
                    <h2 class="text-base font-bold text-text-primary">
                      {{ editingCategory() ? 'Edit Ticket Package Tier' : 'Add Ticket Package Tier' }}
                    </h2>
                    <p class="mt-0.5 text-xs text-text-secondary">
                      Define tier name, package benefits, ETB price, and ticket allocation within venue capacity.
                    </p>
                  </div>
                  @if (editingCategory()) {
                    <button
                      type="button"
                      (click)="cancelEditingCategory()"
                      class="rounded-lg border border-border-strong bg-white px-3 py-1.5 text-xs font-medium text-text-secondary hover:bg-slate-50"
                    >
                      Cancel Edit
                    </button>
                  }
                </div>

                @if (categoryError(); as cErr) {
                  <div role="alert" class="mt-3 rounded-lg border border-red-200 bg-red-50 p-3 text-xs text-red-900">
                    {{ cErr }}
                  </div>
                }

                <div class="mt-4 grid grid-cols-1 gap-4 sm:grid-cols-12">
                  <div class="sm:col-span-4">
                    <label for="cat-name" class="block text-xs font-semibold text-text-secondary">
                      Tier Name *
                    </label>
                    <input
                      id="cat-name"
                      type="text"
                      formControlName="name"
                      placeholder="e.g., Normal, VIP, VVIP"
                      class="mt-1 h-10 w-full rounded-lg border border-border-strong bg-white px-3 text-sm"
                    />
                  </div>

                  <div class="sm:col-span-4">
                    <label for="cat-price" class="block text-xs font-semibold text-text-secondary">
                      Price (ETB) *
                    </label>
                    <input
                      id="cat-price"
                      type="number"
                      min="0"
                      step="0.01"
                      formControlName="price"
                      placeholder="1500.00"
                      class="mt-1 h-10 w-full rounded-lg border border-border-strong bg-white px-3 text-sm tabular-nums disabled:bg-slate-100 disabled:text-text-muted"
                    />
                  </div>

                  <div class="sm:col-span-4">
                    <label for="cat-qty" class="block text-xs font-semibold text-text-secondary">
                      Ticket Quantity *
                    </label>
                    <input
                      id="cat-qty"
                      type="number"
                      [min]="editingCategory()?.is_active === false ? 0 : 1"
                      max="1000000"
                      formControlName="total_quantity"
                      placeholder="100"
                      class="mt-1 h-10 w-full rounded-lg border border-border-strong bg-white px-3 text-sm tabular-nums"
                    />
                  </div>

                  <div class="sm:col-span-12">
                    <label for="cat-desc" class="block text-xs font-semibold text-text-secondary">
                      Package Benefits & Description *
                    </label>
                    <input
                      id="cat-desc"
                      type="text"
                      formControlName="description"
                      placeholder="e.g., General admission standing access, or Front-row seating + lounge access"
                      class="mt-1 h-10 w-full rounded-lg border border-border-strong bg-white px-3 text-sm"
                    />
                  </div>
                </div>

                <div class="mt-4 flex justify-end">
                  <button
                    type="submit"
                    data-testid="add-ticket-category-btn"
                    [disabled]="savingCategory()"
                    class="min-h-10 rounded-lg bg-brand-action px-4 py-2 text-sm font-semibold text-white transition hover:bg-brand-action-hover disabled:opacity-50"
                  >
                    {{
                      savingCategory()
                        ? 'Saving...'
                        : editingCategory()
                          ? 'Save Category Changes'
                          : '+ Add Ticket Category'
                    }}
                  </button>
                </div>
              </form>
            }

            <!-- Existing Ticket Categories Table -->
            @if (categories().length === 0) {
              <app-empty-state
                title="No ticket categories yet"
                description="Add at least one active ticket package (e.g., Normal or VIP) before submitting your event for review."
              />
            } @else {
              <div class="overflow-hidden rounded-xl border border-border-subtle">
                <div class="overflow-x-auto">
                  <table class="min-w-full divide-y divide-border-subtle text-left text-[13px]">
                    <thead class="bg-surface-subtle text-xs font-semibold text-text-secondary uppercase">
                      <tr>
                        <th scope="col" class="px-4 py-3">Package</th>
                        <th scope="col" class="px-4 py-3 text-right">Price</th>
                        <th scope="col" class="px-4 py-3 text-right">Total</th>
                        <th scope="col" class="px-4 py-3 text-right">Sold / Held</th>
                        <th scope="col" class="px-4 py-3 text-right">Available</th>
                        <th scope="col" class="px-4 py-3">Status</th>
                        @if (!isCompletelyLocked()) {
                          <th scope="col" class="px-4 py-3 text-right">Actions</th>
                        }
                      </tr>
                    </thead>
                    <tbody class="divide-y divide-divider">
                      @for (cat of categories(); track cat.id) {
                        <tr>
                          <td class="px-4 py-3.5 align-top">
                            <p class="font-semibold text-text-primary">{{ cat.name }}</p>
                            <p class="mt-0.5 text-xs text-text-secondary">{{ cat.description }}</p>
                          </td>
                          <td class="px-4 py-3.5 text-right align-top font-semibold text-text-primary tabular-nums">
                            {{ formatCategoryPrice(cat.price, cat.currency) }}
                          </td>
                          <td class="px-4 py-3.5 text-right align-top tabular-nums">
                            {{ cat.total_quantity }}
                          </td>
                          <td class="px-4 py-3.5 text-right align-top text-xs text-text-secondary tabular-nums">
                            {{ cat.sold_quantity }} sold · {{ cat.reserved_quantity }} held
                          </td>
                          <td class="px-4 py-3.5 text-right align-top font-semibold text-text-primary tabular-nums">
                            {{ cat.available_quantity }}
                          </td>
                          <td class="px-4 py-3.5 align-top">
                            @if (cat.is_active) {
                              <span class="rounded-full border border-emerald-200 bg-emerald-50 px-2.5 py-0.5 text-xs font-semibold text-emerald-700">
                                Active
                              </span>
                            } @else {
                              <span class="rounded-full border border-slate-300 bg-slate-100 px-2.5 py-0.5 text-xs font-semibold text-slate-700">
                                Inactive
                              </span>
                            }
                          </td>
                          @if (!isCompletelyLocked()) {
                            <td class="px-4 py-3.5 text-right align-top">
                              <div class="inline-flex items-center gap-2">
                                <button
                                  type="button"
                                  [attr.data-testid]="'edit-cat-' + cat.id"
                                  (click)="startEditingCategory(cat)"
                                  [disabled]="busyCategoryId() === cat.id"
                                  class="rounded-lg border border-border-strong bg-white px-2.5 py-1 text-xs font-medium text-text-primary hover:bg-slate-50 disabled:opacity-50"
                                >
                                  Edit
                                </button>
                                <button
                                  type="button"
                                  [attr.data-testid]="'toggle-cat-' + cat.id"
                                  (click)="toggleCategoryActive(cat)"
                                  [disabled]="busyCategoryId() === cat.id"
                                  class="rounded-lg border border-border-strong bg-white px-2.5 py-1 text-xs font-medium text-text-primary hover:bg-slate-50 disabled:opacity-50"
                                >
                                  {{ cat.is_active ? 'Deactivate' : 'Activate' }}
                                </button>
                                @if (cat.sold_quantity === 0 && cat.reserved_quantity === 0) {
                                  <button
                                    type="button"
                                    [attr.data-testid]="'delete-cat-' + cat.id"
                                    (click)="removeTicketCategory(cat)"
                                    [disabled]="busyCategoryId() === cat.id"
                                    class="rounded-lg border border-red-200 bg-red-50 px-2.5 py-1 text-xs font-medium text-red-700 hover:bg-red-100 disabled:opacity-50"
                                  >
                                    Delete
                                  </button>
                                }
                              </div>
                            </td>
                          }
                        </tr>
                      }
                    </tbody>
                  </table>
                </div>
              </div>
            }
          </section>
        }

        <!-- TAB 3: PROMOTIONAL IMAGES -->
        @if (activeTab() === 'images' && event(); as ev) {
          <section class="space-y-6 rounded-b-xl border-x border-b border-border-subtle bg-white p-6 shadow-xs">
            @if (!isCompletelyLocked()) {
              <div class="rounded-xl border border-dashed border-border-strong bg-surface-subtle p-5">
                <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
                  <div>
                    <h2 class="text-base font-bold text-text-primary">
                      Upload Promotional Event Image ({{ images().length }} / 5)
                    </h2>
                    <p class="mt-0.5 text-xs text-text-secondary">
                      Accepted formats: JPEG, PNG, or WEBP up to 5 MB. Maximum 5 images per event.
                    </p>
                  </div>

                  <label class="inline-flex cursor-pointer items-center gap-2 text-xs font-medium text-text-primary">
                    <input
                      type="checkbox"
                      [checked]="uploadAsPrimary()"
                      (change)="uploadAsPrimary.set($any($event.target).checked)"
                      class="h-4 w-4 rounded border-border-strong text-brand-action"
                    />
                    <span>Set as primary cover</span>
                  </label>
                </div>

                @if (imageError(); as iErr) {
                  <p role="alert" class="mt-3 text-xs font-medium text-red-700">{{ iErr }}</p>
                }

                <div class="mt-4">
                  <input
                    id="event-image-input"
                    data-testid="event-image-file-input"
                    type="file"
                    accept=".jpg,.jpeg,.png,.webp,image/jpeg,image/png,image/webp"
                    [disabled]="uploadingImage() || images().length >= 5"
                    (change)="onImageFileSelected($event)"
                    class="block w-full text-xs text-text-secondary file:mr-3 file:rounded-lg file:border-0 file:bg-brand-action file:px-4 file:py-2 file:text-xs file:font-semibold file:text-white hover:file:bg-brand-action-hover disabled:opacity-50"
                  />
                </div>
              </div>
            }

            @if (images().length === 0) {
              <app-empty-state
                title="No promotional images uploaded"
                description="Upload up to 5 cover or gallery images to showcase your event on the public discovery page."
              />
            } @else {
              <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
                @for (img of images(); track img.id) {
                  <div class="overflow-hidden rounded-xl border border-border-subtle bg-white shadow-xs">
                    <div class="relative aspect-video bg-slate-100">
                      @if (!failedImageIds().has(img.id) && resolveImage(img); as imgSrc) {
                        <img
                          [src]="imgSrc"
                          [alt]="img.file_name"
                          (error)="markImageFailed(img.id)"
                          class="h-full w-full object-cover"
                        />
                      } @else {
                        <div class="flex h-full w-full items-center justify-center bg-slate-200 px-3 text-center text-xs font-medium text-text-secondary">
                          {{ img.file_name }}
                        </div>
                      }
                      @if (img.is_primary) {
                        <span class="absolute top-2.5 left-2.5 rounded-full bg-brand-action px-2.5 py-0.5 text-[11px] font-semibold text-white">
                          Primary Cover
                        </span>
                      }
                    </div>
                    <div class="p-3.5">
                      <p class="truncate text-xs font-semibold text-text-primary">{{ img.file_name }}</p>
                      <p class="mt-0.5 text-[11px] text-text-muted">{{ formatBytes(img.file_size) }}</p>

                      @if (!isCompletelyLocked()) {
                        <div class="mt-3 flex items-center gap-2">
                          @if (!img.is_primary) {
                            <button
                              type="button"
                              [attr.data-testid]="'set-primary-img-' + img.id"
                              (click)="makePrimaryImage(img)"
                              class="rounded-lg border border-border-strong bg-white px-2.5 py-1 text-xs font-medium text-text-primary hover:bg-slate-50"
                            >
                              Set Primary
                            </button>
                          }
                          <button
                            type="button"
                            [attr.data-testid]="'delete-img-' + img.id"
                            (click)="removeImage(img)"
                            class="rounded-lg border border-red-200 bg-red-50 px-2.5 py-1 text-xs font-medium text-red-700 hover:bg-red-100"
                          >
                            Delete
                          </button>
                        </div>
                      }
                    </div>
                  </div>
                }
              </div>
            }
          </section>
        }

        <!-- TAB 4: LEGAL PERMITS -->
        @if (activeTab() === 'documents' && event(); as ev) {
          <section class="space-y-6 rounded-b-xl border-x border-b border-border-subtle bg-white p-6 shadow-xs">
            @if (!isCompletelyLocked()) {
              <div class="rounded-xl border border-dashed border-border-strong bg-surface-subtle p-5">
                <h2 class="text-base font-bold text-text-primary">
                  Upload Legal Verification Permit
                </h2>
                <p class="mt-0.5 text-xs text-text-secondary">
                  Private permits are visible only to you and platform administrators (never exposed publicly). PDF, JPEG, or PNG up to 10 MB.
                </p>

                @if (docError(); as docErr) {
                  <p role="alert" class="mt-3 text-xs font-medium text-red-700">{{ docErr }}</p>
                }

                <div class="mt-4 grid grid-cols-1 gap-3 sm:grid-cols-12">
                  <div class="sm:col-span-5">
                    <label for="permit-type-select" class="block text-xs font-semibold text-text-secondary">
                      Permit Category
                    </label>
                    <select
                      id="permit-type-select"
                      [value]="selectedPermitType()"
                      (change)="selectedPermitType.set($any($event.target).value)"
                      class="mt-1 h-10 w-full rounded-lg border border-border-strong bg-white px-3 text-sm"
                    >
                      @for (pt of permitTypes; track pt) {
                        <option [value]="pt">{{ pt }}</option>
                      }
                    </select>
                  </div>

                  <div class="flex items-end sm:col-span-7">
                    <input
                      id="event-doc-input"
                      data-testid="event-doc-file-input"
                      type="file"
                      accept=".pdf,.jpg,.jpeg,.png,application/pdf,image/jpeg,image/png"
                      [disabled]="uploadingDoc()"
                      (change)="onDocumentFileSelected($event)"
                      class="block w-full text-xs text-text-secondary file:mr-3 file:rounded-lg file:border-0 file:bg-brand-action file:px-4 file:py-2 file:text-xs file:font-semibold file:text-white hover:file:bg-brand-action-hover disabled:opacity-50"
                    />
                  </div>
                </div>
              </div>
            }

            @if (documents().length === 0) {
              <app-empty-state
                title="No legal permits uploaded"
                description="Upload at least one event or venue permit document before submitting your event for administrative review."
              />
            } @else {
              <div class="overflow-hidden rounded-xl border border-border-subtle">
                <table class="min-w-full divide-y divide-border-subtle text-left text-[13px]">
                  <thead class="bg-surface-subtle text-xs font-semibold text-text-secondary uppercase">
                    <tr>
                      <th scope="col" class="px-4 py-3">Permit Type</th>
                      <th scope="col" class="px-4 py-3">File Name</th>
                      <th scope="col" class="px-4 py-3 text-right">Size</th>
                      <th scope="col" class="px-4 py-3">Uploaded</th>
                      <th scope="col" class="px-4 py-3 text-right">Actions</th>
                    </tr>
                  </thead>
                  <tbody class="divide-y divide-divider">
                    @for (doc of documents(); track doc.id) {
                      <tr>
                        <td class="px-4 py-3 font-semibold text-text-primary">{{ doc.document_type }}</td>
                        <td class="px-4 py-3 text-text-secondary">{{ doc.file_name }}</td>
                        <td class="px-4 py-3 text-right text-text-muted tabular-nums">{{ formatBytes(doc.file_size) }}</td>
                        <td class="px-4 py-3 text-xs text-text-muted tabular-nums">{{ doc.uploaded_at | date: 'MMM d, y' }}</td>
                        <td class="px-4 py-3 text-right">
                          <div class="inline-flex items-center gap-2">
                            <button
                              type="button"
                              [attr.data-testid]="'download-doc-' + doc.id"
                              [disabled]="downloadingDocId() === doc.id"
                              (click)="downloadPermit(doc)"
                              class="rounded-lg border border-border-strong bg-white px-2.5 py-1 text-xs font-medium text-text-primary hover:bg-slate-50 disabled:opacity-50"
                            >
                              {{ downloadingDocId() === doc.id ? 'Downloading...' : 'Download' }}
                            </button>
                            @if (canDeleteDocuments()) {
                              <button
                                type="button"
                                [attr.data-testid]="'delete-doc-' + doc.id"
                                (click)="removePermit(doc)"
                                class="rounded-lg border border-red-200 bg-red-50 px-2.5 py-1 text-xs font-medium text-red-700 hover:bg-red-100"
                              >
                                Delete
                              </button>
                            }
                          </div>
                        </td>
                      </tr>
                    }
                  </tbody>
                </table>
              </div>
            }
          </section>
        }
      }
    </div>
  `,
})
export class OrganizerEventBuilderPage implements OnInit, OnDestroy {
  private readonly fb = inject(FormBuilder);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly destroyRef = inject(DestroyRef);
  private readonly organizerEventsService = inject(OrganizerEventsService);
  private readonly toastService = inject(NotificationService);

  private readonly reloadTrigger$ = new Subject<void>();
  private previewFetchSubs: Subscription[] = [];

  protected readonly categoryOptions = EVENT_CATEGORIES;
  protected readonly permitTypes = EVENT_PERMIT_TYPES;

  protected readonly eventId = signal<string | null>(null);
  protected readonly isCreateMode = computed(() => this.eventId() === null);

  protected readonly loading = signal(false);
  protected readonly loadError = signal<ApiError | null>(null);
  protected readonly event = signal<OrganizerEvent | null>(null);
  protected readonly activeTab = signal<BuilderTab>('details');

  protected readonly savingDetails = signal(false);
  protected readonly detailsError = signal<string | null>(null);

  protected readonly editingCategory = signal<TicketCategory | null>(null);
  protected readonly savingCategory = signal(false);
  protected readonly busyCategoryId = signal<string | null>(null);
  protected readonly categoryError = signal<string | null>(null);

  protected readonly uploadingImage = signal(false);
  protected readonly uploadAsPrimary = signal(false);
  protected readonly imageError = signal<string | null>(null);
  protected readonly failedImageIds = signal<ReadonlySet<string>>(new Set());
  protected readonly previewBlobUrls = signal<Record<string, string>>({});

  protected readonly selectedPermitType = signal<string>(EVENT_PERMIT_TYPES[0]);
  protected readonly uploadingDoc = signal(false);
  protected readonly downloadingDocId = signal<string | null>(null);
  protected readonly docError = signal<string | null>(null);

  protected readonly submittingReview = signal(false);

  protected readonly categories = computed<TicketCategory[]>(
    () => this.event()?.ticket_categories ?? [],
  );
  protected readonly images = computed<EventImage[]>(
    () => this.event()?.images ?? [],
  );
  protected readonly documents = computed<EventDocument[]>(
    () => this.event()?.documents ?? [],
  );

  protected readonly activeCategoriesCount = computed(
    () => this.categories().filter((c) => c.is_active).length,
  );
  protected readonly hasActiveCategory = computed(
    () => this.activeCategoriesCount() >= 1,
  );
  protected readonly hasLegalDocument = computed(
    () => this.documents().length >= 1,
  );
  protected readonly canSubmitStatus = computed(() => {
    const st = this.event()?.status;
    return st === 'DRAFT' || st === 'CHANGES_REQUESTED';
  });
  protected readonly isReadyForSubmission = computed(
    () =>
      this.canSubmitStatus() &&
      this.hasActiveCategory() &&
      this.hasLegalDocument(),
  );

  protected readonly isCompletelyLocked = computed(() => {
    const st = this.event()?.status;
    return st === 'PENDING_REVIEW' || st === 'REJECTED' || st === 'SUSPENDED';
  });

  protected readonly isPostSalesCoreLocked = computed(() => {
    const ev = this.event();
    return Boolean(ev && ev.status === 'APPROVED' && ev.has_sales_or_holds);
  });

  protected readonly canDeleteDocuments = computed(() => {
    const st = this.event()?.status;
    return st === 'DRAFT' || st === 'CHANGES_REQUESTED';
  });

  protected readonly remainingCapacity = computed(() => {
    const ev = this.event();
    if (!ev) {
      return 0;
    }
    return Math.max(0, ev.capacity - ev.allocated_quantity);
  });

  protected readonly allocationPercent = computed(() => {
    const ev = this.event();
    if (!ev || ev.capacity <= 0) {
      return 0;
    }
    return Math.min(100, Math.round((ev.allocated_quantity / ev.capacity) * 100));
  });

  protected readonly detailsForm = this.fb.nonNullable.group({
    name: [
      '',
      [Validators.required, Validators.minLength(2), Validators.maxLength(200)],
    ],
    category: ['CONCERT' as EventCategory, [Validators.required]],
    start_date: ['', [Validators.required]],
    end_date: [''],
    location: [
      '',
      [Validators.required, Validators.minLength(2), Validators.maxLength(500)],
    ],
    capacity: [
      100,
      [Validators.required, Validators.min(1), Validators.max(1000000)],
    ],
    description: [
      '',
      [Validators.required, Validators.minLength(10), Validators.maxLength(10000)],
    ],
  });

  protected readonly categoryForm = this.fb.nonNullable.group({
    name: ['', [Validators.required, Validators.minLength(1), Validators.maxLength(100)]],
    price: [0, [Validators.required, Validators.min(0)]],
    total_quantity: [
      10,
      [Validators.required, Validators.min(1), Validators.max(1000000)],
    ],
    description: [
      '',
      [Validators.required, Validators.minLength(2), Validators.maxLength(2000)],
    ],
  });

  ngOnInit(): void {
    const routeId$ = this.route.paramMap.pipe(
      map((params) => params.get('id')),
      distinctUntilChanged(),
      tap(() => {
        this.detailsError.set(null);
        this.categoryError.set(null);
        this.imageError.set(null);
        this.docError.set(null);
        this.cancelEditingCategory();
      }),
    );

    const manualRetry$ = this.reloadTrigger$.pipe(
      map(() => this.eventId()),
    );

    merge(routeId$, manualRetry$)
      .pipe(
        tap((id) => {
          this.eventId.set(id);
          this.loadError.set(null);
          if (!id) {
            this.revokePreviewBlobUrls();
            this.event.set(null);
            this.loading.set(false);
            this.detailsForm.enable({ emitEvent: false });
          } else {
            this.loading.set(true);
          }
        }),
        switchMap((id) => {
          if (!id) {
            return EMPTY;
          }
          return this.organizerEventsService.getMyEvent(id).pipe(
            catchError((err: unknown) => {
              this.loadError.set(extractApiError(err));
              this.loading.set(false);
              return EMPTY;
            }),
          );
        }),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe((ev) => {
        this.applyEventState(ev);
        this.loading.set(false);
      });
  }

  ngOnDestroy(): void {
    this.revokePreviewBlobUrls();
  }

  protected loadExistingEvent(): void {
    this.reloadTrigger$.next();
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

  private loadUnapprovedImagePreviews(ev: OrganizerEvent): void {
    this.revokePreviewBlobUrls();
    if (ev.status === 'APPROVED' || ev.images.length === 0) {
      return;
    }

    for (const img of ev.images) {
      const sub = this.organizerEventsService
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

  private applyEventState(ev: OrganizerEvent): void {
    this.event.set(ev);
    this.failedImageIds.set(new Set());
    this.loadUnapprovedImagePreviews(ev);
    this.detailsForm.patchValue(
      {
        name: ev.name,
        category: ev.category,
        start_date: toDateTimeLocalValue(ev.start_date),
        end_date: toDateTimeLocalValue(ev.end_date),
        location: ev.location,
        capacity: ev.capacity,
        description: ev.description,
      },
      { emitEvent: false },
    );

    if (
      ev.status === 'PENDING_REVIEW' ||
      ev.status === 'REJECTED' ||
      ev.status === 'SUSPENDED'
    ) {
      this.detailsForm.disable({ emitEvent: false });
    } else if (ev.status === 'APPROVED' && ev.has_sales_or_holds) {
      this.detailsForm.enable({ emitEvent: false });
      this.detailsForm.controls.name.disable({ emitEvent: false });
      this.detailsForm.controls.category.disable({ emitEvent: false });
      this.detailsForm.controls.start_date.disable({ emitEvent: false });
      this.detailsForm.controls.end_date.disable({ emitEvent: false });
      this.detailsForm.controls.location.disable({ emitEvent: false });
      this.detailsForm.controls.capacity.disable({ emitEvent: false });
    } else {
      this.detailsForm.enable({ emitEvent: false });
    }
  }

  protected selectTab(tab: BuilderTab): void {
    if (this.isCreateMode() && tab !== 'details') {
      return;
    }
    this.activeTab.set(tab);
  }

  protected saveDetails(): void {
    if (this.isCompletelyLocked() || this.savingDetails()) {
      return;
    }

    this.detailsForm.markAllAsTouched();
    if (this.detailsForm.invalid) {
      this.detailsError.set(
        'Please complete all required event fields before saving.',
      );
      return;
    }

    const raw = this.detailsForm.getRawValue();
    const startDate = new Date(raw.start_date);
    if (Number.isNaN(startDate.getTime())) {
      this.detailsError.set('Please enter a valid start date and time.');
      return;
    }

    let endDateIso: string | null = null;
    if (raw.end_date && raw.end_date.trim() !== '') {
      const endDate = new Date(raw.end_date);
      if (Number.isNaN(endDate.getTime()) || endDate < startDate) {
        this.detailsError.set(
          'End date must be on or after the event start date.',
        );
        return;
      }
      endDateIso = endDate.toISOString();
    }

    this.detailsError.set(null);
    this.savingDetails.set(true);

    const existing = this.event();
    if (!existing) {
      this.organizerEventsService
        .createEvent({
          name: raw.name.trim(),
          category: raw.category,
          description: raw.description.trim(),
          start_date: startDate.toISOString(),
          end_date: endDateIso,
          location: raw.location.trim(),
          capacity: Number(raw.capacity),
        })
        .pipe(takeUntilDestroyed(this.destroyRef))
        .subscribe({
          next: (created) => {
            this.savingDetails.set(false);
            this.applyEventState(created);
            this.toastService.success(
              'Draft Event Created',
              'Now configure ticket tiers, promotional images, and legal permits.',
            );
            void this.router.navigate([
              '/organizer/events',
              created.id,
              'edit',
            ]);
          },
          error: (err: unknown) => {
            this.savingDetails.set(false);
            this.detailsError.set(extractApiError(err).message);
          },
        });
      return;
    }

    const updatePayload: UpdateEventRequest = this.isPostSalesCoreLocked()
      ? { description: raw.description.trim() }
      : {
          name: raw.name.trim(),
          category: raw.category,
          description: raw.description.trim(),
          start_date: startDate.toISOString(),
          end_date: endDateIso,
          clear_end_date: Boolean(existing.end_date && !endDateIso),
          location: raw.location.trim(),
          capacity: Number(raw.capacity),
        };

    this.organizerEventsService
      .updateEvent(existing.id, updatePayload)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (updated) => {
          this.savingDetails.set(false);
          this.applyEventState(updated);
          this.toastService.success(
            'Event Updated',
            'Your event details have been saved.',
          );
        },
        error: (err: unknown) => {
          this.savingDetails.set(false);
          this.detailsError.set(extractApiError(err).message);
        },
      });
  }

  protected startEditingCategory(cat: TicketCategory): void {
    const ev = this.event();
    if (!ev || this.isCompletelyLocked()) {
      return;
    }
    this.editingCategory.set(cat);
    this.categoryError.set(null);
    const minQty = cat.is_active ? 1 : 0;
    this.categoryForm.controls.total_quantity.setValidators([
      Validators.required,
      Validators.min(minQty),
      Validators.max(1000000),
    ]);
    this.categoryForm.controls.total_quantity.updateValueAndValidity({
      emitEvent: false,
    });
    const parsedMinor = tryParseDecimalToMinorUnits(cat.price);
    this.categoryForm.patchValue({
      name: cat.name,
      price: parsedMinor !== null ? parsedMinor / 100 : 0,
      total_quantity: cat.total_quantity,
      description: cat.description,
    });
    const priceLocked =
      ev.status === 'APPROVED' &&
      cat.sold_quantity + cat.reserved_quantity > 0;
    if (priceLocked) {
      this.categoryForm.controls.price.disable({ emitEvent: false });
    } else {
      this.categoryForm.controls.price.enable({ emitEvent: false });
    }
  }

  protected cancelEditingCategory(): void {
    this.editingCategory.set(null);
    this.categoryError.set(null);
    this.categoryForm.controls.total_quantity.setValidators([
      Validators.required,
      Validators.min(1),
      Validators.max(1000000),
    ]);
    this.categoryForm.enable({ emitEvent: false });
    this.categoryForm.reset({
      name: '',
      price: 0,
      total_quantity: 10,
      description: '',
    });
  }

  protected submitTicketCategoryForm(): void {
    const ev = this.event();
    if (!ev || this.isCompletelyLocked() || this.savingCategory()) {
      return;
    }

    this.categoryForm.markAllAsTouched();
    if (this.categoryForm.invalid) {
      this.categoryError.set(
        'Enter tier name, benefits description, price, and quantity.',
      );
      return;
    }

    const raw = this.categoryForm.getRawValue();
    const qty = Number(raw.total_quantity);
    const editing = this.editingCategory();

    const availableHeadroom = editing
      ? this.remainingCapacity() + editing.total_quantity
      : this.remainingCapacity();

    if (qty > availableHeadroom) {
      this.categoryError.set(
        `Ticket quantity (${qty}) exceeds available venue capacity (${availableHeadroom}).`,
      );
      return;
    }

    this.categoryError.set(null);
    this.savingCategory.set(true);

    if (editing) {
      const priceLocked =
        ev.status === 'APPROVED' &&
        editing.sold_quantity + editing.reserved_quantity > 0;
      const updateReq: UpdateTicketCategoryRequest = {
        name: raw.name.trim(),
        description: raw.description.trim(),
        total_quantity: qty,
        ...(priceLocked ? {} : { price: Number(raw.price) }),
      };

      this.organizerEventsService
        .updateTicketCategory(ev.id, editing.id, updateReq)
        .pipe(takeUntilDestroyed(this.destroyRef))
        .subscribe({
          next: () => {
            this.savingCategory.set(false);
            this.cancelEditingCategory();
            this.toastService.success(
              'Ticket Tier Updated',
              'Ticket category changes saved.',
            );
            this.loadExistingEvent();
          },
          error: (err: unknown) => {
            this.savingCategory.set(false);
            this.categoryError.set(extractApiError(err).message);
          },
        });
      return;
    }

    this.organizerEventsService
      .createTicketCategory(ev.id, {
        name: raw.name.trim(),
        description: raw.description.trim(),
        price: Number(raw.price),
        total_quantity: qty,
      })
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: () => {
          this.savingCategory.set(false);
          this.cancelEditingCategory();
          this.toastService.success(
            'Ticket Tier Added',
            'Ticket category saved.',
          );
          this.loadExistingEvent();
        },
        error: (err: unknown) => {
          this.savingCategory.set(false);
          this.categoryError.set(extractApiError(err).message);
        },
      });
  }

  protected toggleCategoryActive(cat: TicketCategory): void {
    const ev = this.event();
    if (!ev || this.isCompletelyLocked() || this.busyCategoryId()) {
      return;
    }

    this.busyCategoryId.set(cat.id);
    this.organizerEventsService
      .updateTicketCategory(ev.id, cat.id, { is_active: !cat.is_active })
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: () => {
          this.busyCategoryId.set(null);
          this.loadExistingEvent();
        },
        error: (err: unknown) => {
          this.busyCategoryId.set(null);
          const apiErr = extractApiError(err);
          this.toastService.error(
            'Update Failed',
            apiErr.message,
            apiErr.requestId,
          );
        },
      });
  }

  protected removeTicketCategory(cat: TicketCategory): void {
    const ev = this.event();
    if (!ev || this.isCompletelyLocked() || this.busyCategoryId()) {
      return;
    }

    this.busyCategoryId.set(cat.id);
    this.organizerEventsService
      .deleteTicketCategory(ev.id, cat.id)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: () => {
          this.busyCategoryId.set(null);
          this.toastService.success(
            'Ticket Tier Deleted',
            `${cat.name} removed.`,
          );
          this.loadExistingEvent();
        },
        error: (err: unknown) => {
          this.busyCategoryId.set(null);
          const apiErr = extractApiError(err);
          this.toastService.error(
            'Cannot Delete Tier',
            apiErr.message,
            apiErr.requestId,
          );
        },
      });
  }

  protected onImageFileSelected(event: Event): void {
    const input = event.target as HTMLInputElement;
    const file = input.files?.[0];
    input.value = '';
    const ev = this.event();
    if (!file || !ev || this.isCompletelyLocked()) {
      return;
    }

    if (this.images().length >= MAX_EVENT_IMAGES_COUNT) {
      this.imageError.set('Maximum 5 promotional images allowed per event.');
      return;
    }

    const lower = file.name.toLowerCase();
    const validExt = ALLOWED_IMAGE_EXTS.some((ext) => lower.endsWith(ext));
    if (!validExt && !ALLOWED_IMAGE_MIMES.has(file.type)) {
      this.imageError.set(
        'Unsupported image format. Upload JPEG, PNG, or WEBP.',
      );
      return;
    }

    if (file.size <= 0 || file.size > MAX_EVENT_IMAGE_BYTES) {
      this.imageError.set('Image size must be between 1 byte and 5 MB.');
      return;
    }

    this.imageError.set(null);
    this.uploadingImage.set(true);

    this.organizerEventsService
      .uploadImage(ev.id, file, this.uploadAsPrimary())
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: () => {
          this.uploadingImage.set(false);
          this.uploadAsPrimary.set(false);
          this.toastService.success(
            'Image Uploaded',
            `${file.name} added to gallery.`,
          );
          this.loadExistingEvent();
        },
        error: (err: unknown) => {
          this.uploadingImage.set(false);
          this.imageError.set(extractApiError(err).message);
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

  protected makePrimaryImage(img: EventImage): void {
    const ev = this.event();
    if (!ev || this.isCompletelyLocked()) {
      return;
    }

    this.organizerEventsService
      .setPrimaryImage(ev.id, img.id)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: () => {
          this.toastService.success(
            'Primary Cover Updated',
            `${img.file_name} is now primary.`,
          );
          this.loadExistingEvent();
        },
        error: (err: unknown) => {
          const apiErr = extractApiError(err);
          this.toastService.error(
            'Update Failed',
            apiErr.message,
            apiErr.requestId,
          );
        },
      });
  }

  protected removeImage(img: EventImage): void {
    const ev = this.event();
    if (!ev || this.isCompletelyLocked()) {
      return;
    }

    this.organizerEventsService
      .deleteImage(ev.id, img.id)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: () => {
          this.toastService.success(
            'Image Removed',
            `${img.file_name} deleted.`,
          );
          this.loadExistingEvent();
        },
        error: (err: unknown) => {
          const apiErr = extractApiError(err);
          this.toastService.error(
            'Delete Failed',
            apiErr.message,
            apiErr.requestId,
          );
        },
      });
  }

  protected onDocumentFileSelected(event: Event): void {
    const input = event.target as HTMLInputElement;
    const file = input.files?.[0];
    input.value = '';
    const ev = this.event();
    if (!file || !ev || this.isCompletelyLocked()) {
      return;
    }

    const lower = file.name.toLowerCase();
    const validExt = ALLOWED_DOC_EXTS.some((ext) => lower.endsWith(ext));
    if (!validExt && !ALLOWED_DOC_MIMES.has(file.type)) {
      this.docError.set('Unsupported file type. Upload PDF, JPEG, or PNG.');
      return;
    }

    if (file.size <= 0 || file.size > MAX_EVENT_DOC_BYTES) {
      this.docError.set('Document size must be between 1 byte and 10 MB.');
      return;
    }

    this.docError.set(null);
    this.uploadingDoc.set(true);

    this.organizerEventsService
      .uploadDocument(ev.id, this.selectedPermitType(), file)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: () => {
          this.uploadingDoc.set(false);
          this.toastService.success(
            'Legal Permit Uploaded',
            `${file.name} saved.`,
          );
          this.loadExistingEvent();
        },
        error: (err: unknown) => {
          this.uploadingDoc.set(false);
          this.docError.set(extractApiError(err).message);
        },
      });
  }

  protected downloadPermit(doc: EventDocument): void {
    const ev = this.event();
    if (!ev || this.downloadingDocId()) {
      return;
    }

    this.downloadingDocId.set(doc.id);
    this.organizerEventsService
      .downloadDocument(ev.id, doc.id)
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
          anchor.download = doc.file_name;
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

  protected removePermit(doc: EventDocument): void {
    const ev = this.event();
    if (!ev || !this.canDeleteDocuments()) {
      return;
    }

    this.organizerEventsService
      .deleteDocument(ev.id, doc.id)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: () => {
          this.toastService.success(
            'Permit Deleted',
            `${doc.file_name} removed.`,
          );
          this.loadExistingEvent();
        },
        error: (err: unknown) => {
          const apiErr = extractApiError(err);
          this.toastService.error(
            'Delete Failed',
            apiErr.message,
            apiErr.requestId,
          );
        },
      });
  }

  protected submitForReview(): void {
    const ev = this.event();
    if (!ev || !this.isReadyForSubmission() || this.submittingReview()) {
      return;
    }

    this.submittingReview.set(true);
    this.organizerEventsService
      .submitEvent(ev.id)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (submitted) => {
          this.submittingReview.set(false);
          this.applyEventState(submitted);
          this.toastService.success(
            'Event Submitted for Review',
            'Your event is now locked while an administrator reviews your details and permits.',
          );
        },
        error: (err: unknown) => {
          this.submittingReview.set(false);
          const apiErr = extractApiError(err);
          this.toastService.error(
            'Submission Blocked',
            apiErr.message,
            apiErr.requestId,
          );
        },
      });
  }

  protected resolveImage(img: EventImage): string | null {
    const ev = this.event();
    if (ev && ev.status !== 'APPROVED') {
      return this.previewBlobUrls()[img.id] ?? null;
    }
    return resolveEventImageSrc(img.url);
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
