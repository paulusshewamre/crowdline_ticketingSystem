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
import { RouterLink } from '@angular/router';
import { Subscription } from 'rxjs';

import {
  ApiError,
  extractApiError,
} from '../../../../core/models/api-error.model';
import { PaginationMeta } from '../../../../core/models/api-response.model';
import {
  OrganizerApprovalStatus,
  OrganizerProfile,
} from '../../../../core/models/organizer.model';
import { EmptyState } from '../../../../shared/components/empty-state/empty-state';
import { ErrorState } from '../../../../shared/components/error-state/error-state';
import { LoadingState } from '../../../../shared/components/loading-state/loading-state';
import { AdminOrganizersService } from '../../services/admin-organizers.service';

export interface StatusFilterOption {
  label: string;
  value: OrganizerApprovalStatus | '';
}

@Component({
  standalone: true,
  imports: [
    DatePipe,
    RouterLink,
    LoadingState,
    ErrorState,
    EmptyState,
  ],
  selector: 'app-admin-organizers-page',
  templateUrl: './admin-organizers-page.html',
})
export class AdminOrganizersPage implements OnInit {
  private readonly adminOrganizersService = inject(AdminOrganizersService);
  private readonly destroyRef = inject(DestroyRef);
  private activeRequest: Subscription | null = null;

  protected readonly statusOptions: readonly StatusFilterOption[] = [
    { label: 'All Applications', value: '' },
    { label: 'Pending Review', value: 'PENDING' },
    { label: 'Approved', value: 'APPROVED' },
    { label: 'Rejected', value: 'REJECTED' },
  ];

  protected readonly loading = signal(true);
  protected readonly loadError = signal<ApiError | null>(null);
  protected readonly organizers = signal<OrganizerProfile[]>([]);
  protected readonly pagination = signal<PaginationMeta>({
    page: 1,
    limit: 20,
    total: 0,
    total_pages: 1,
  });

  protected readonly selectedStatus = signal<OrganizerApprovalStatus | ''>('');
  protected readonly searchQuery = signal('');
  protected readonly page = signal(1);
  protected readonly limit = 20;

  protected readonly hasActiveFilters = computed(
    () =>
      this.selectedStatus() !== '' || this.searchQuery().trim().length > 0,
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

  protected readonly totalPages = computed(() =>
    Math.max(1, this.pagination().total_pages),
  );

  ngOnInit(): void {
    this.loadOrganizers();
  }

  protected loadOrganizers(): void {
    this.activeRequest?.unsubscribe();
    this.loading.set(true);
    this.loadError.set(null);

    this.activeRequest = this.adminOrganizersService
      .listOrganizers({
        status: this.selectedStatus(),
        q: this.searchQuery(),
        page: this.page(),
        limit: this.limit,
      })
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (res) => {
          this.organizers.set(res.data ?? []);
          if (res.pagination) {
            this.pagination.set(res.pagination);
          }
          this.loading.set(false);
        },
        error: (err: unknown) => {
          this.loadError.set(extractApiError(err));
          this.loading.set(false);
        },
      });
  }

  protected onSelectStatus(status: OrganizerApprovalStatus | ''): void {
    if (this.selectedStatus() === status) {
      return;
    }
    this.selectedStatus.set(status);
    this.page.set(1);
    this.loadOrganizers();
  }

  protected onApplySearch(): void {
    this.page.set(1);
    this.loadOrganizers();
  }

  protected onResetFilters(): void {
    this.selectedStatus.set('');
    this.searchQuery.set('');
    this.page.set(1);
    this.loadOrganizers();
  }

  protected goToPage(nextPage: number): void {
    const totalPages = this.totalPages();
    if (nextPage < 1 || nextPage > totalPages || nextPage === this.page()) {
      return;
    }
    this.page.set(nextPage);
    this.loadOrganizers();
  }
}
