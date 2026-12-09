import { DatePipe, DOCUMENT } from '@angular/common';
import {
  Component,
  computed,
  DestroyRef,
  effect,
  ElementRef,
  inject,
  OnDestroy,
  OnInit,
  signal,
  viewChild,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { FormBuilder, ReactiveFormsModule } from '@angular/forms';
import { catchError, EMPTY, Subject, switchMap, tap } from 'rxjs';

import {
  ApiError,
  extractApiError,
} from '../../../../core/models/api-error.model';
import { PaginationMeta } from '../../../../core/models/api-response.model';
import {
  AdminUsersQuery,
  User,
  UserRole,
} from '../../../../core/models/user.model';
import { AuthService } from '../../../../core/services/auth.service';
import { NotificationService } from '../../../../core/services/notification.service';
import { EmptyState } from '../../../../shared/components/empty-state/empty-state';
import { ErrorState } from '../../../../shared/components/error-state/error-state';
import { LoadingState } from '../../../../shared/components/loading-state/loading-state';
import { AdminUsersService } from '../../services/admin-users.service';

export interface StatusConfirmationTarget {
  user: User;
  nextActive: boolean;
}

const MODAL_FOCUSABLE_SELECTOR = [
  'button:not([disabled])',
  'a[href]',
  'input:not([disabled])',
  '[tabindex]:not([tabindex="-1"])',
].join(', ');

@Component({
  selector: 'app-admin-users-page',
  standalone: true,
  imports: [
    DatePipe,
    ReactiveFormsModule,
    LoadingState,
    ErrorState,
    EmptyState,
  ],
  templateUrl: './admin-users-page.html',
})
export class AdminUsersPage implements OnInit, OnDestroy {
  private readonly fb = inject(FormBuilder);
  private readonly destroyRef = inject(DestroyRef);
  private readonly adminUsersService = inject(AdminUsersService);
  protected readonly authService = inject(AuthService);
  private readonly notifications = inject(NotificationService);
  private readonly doc = inject(DOCUMENT);

  protected readonly statusModalRef =
    viewChild<ElementRef<HTMLElement>>('statusModal');

  protected readonly users = signal<readonly User[]>([]);
  protected readonly pagination = signal<PaginationMeta>({
    page: 1,
    limit: 20,
    total: 0,
    total_pages: 0,
  });
  protected readonly loading = signal<boolean>(true);
  protected readonly error = signal<ApiError | null>(null);

  protected readonly appliedQuery = signal<AdminUsersQuery>({
    page: 1,
    limit: 20,
  });

  protected readonly pendingTarget = signal<StatusConfirmationTarget | null>(
    null,
  );
  protected readonly updatingStatus = signal<boolean>(false);
  protected readonly modalError = signal<string | null>(null);

  private readonly loadTrigger$ = new Subject<AdminUsersQuery>();
  private lastFocusedTrigger: HTMLElement | null = null;
  private focusTimerId: ReturnType<typeof setTimeout> | null = null;

  protected readonly filterForm = this.fb.nonNullable.group({
    q: [''],
    role: ['' as UserRole | ''],
    is_active: ['' as 'true' | 'false' | ''],
  });

  protected readonly hasActiveFilters = computed(() => {
    const query = this.appliedQuery();
    return Boolean(
      (query.q && query.q.trim().length > 0) ||
        query.role ||
        typeof query.is_active === 'boolean',
    );
  });

  protected readonly showingFrom = computed(() => {
    const { page, limit, total } = this.pagination();
    if (total === 0) {
      return 0;
    }
    return (page - 1) * limit + 1;
  });

  protected readonly showingTo = computed(() => {
    const { page, limit, total } = this.pagination();
    if (total === 0) {
      return 0;
    }
    return Math.min(page * limit, total);
  });

  protected readonly visiblePages = computed<readonly number[]>(() => {
    const { page, total_pages } = this.pagination();
    if (total_pages <= 0) {
      return [];
    }

    const maxButtons = 5;
    let start = Math.max(1, page - Math.floor(maxButtons / 2));
    const end = Math.min(total_pages, start + maxButtons - 1);
    start = Math.max(1, end - maxButtons + 1);

    const pages: number[] = [];
    for (let p = start; p <= end; p++) {
      pages.push(p);
    }
    return pages;
  });

  constructor() {
    // Cancel overlapping in-flight list requests via switchMap and clean up on destroy.
    this.loadTrigger$
      .pipe(
        tap(() => {
          this.loading.set(true);
          this.error.set(null);
        }),
        switchMap((query) =>
          this.adminUsersService.listUsers(query).pipe(
            catchError((err: unknown) => {
              this.error.set(extractApiError(err));
              this.loading.set(false);
              return EMPTY;
            }),
          ),
        ),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe((result) => {
        this.users.set(result.users);
        this.pagination.set(result.pagination);
        this.loading.set(false);
      });

    effect(() => {
      const target = this.pendingTarget();

      if (this.focusTimerId !== null) {
        clearTimeout(this.focusTimerId);
        this.focusTimerId = null;
      }

      if (target) {
        this.doc.body.style.overflow = 'hidden';
        this.focusTimerId = setTimeout(() => {
          this.focusTimerId = null;
          const modalEl = this.statusModalRef()?.nativeElement;
          if (modalEl) {
            const focusables = this.getModalFocusables(modalEl);
            (focusables[0] ?? modalEl).focus();
          }
        }, 0);
      } else {
        this.doc.body.style.overflow = '';
      }
    });
  }

  ngOnInit(): void {
    this.loadUsers();
  }

  ngOnDestroy(): void {
    if (this.focusTimerId !== null) {
      clearTimeout(this.focusTimerId);
      this.focusTimerId = null;
    }
    this.doc.body.style.overflow = '';
  }

  protected loadUsers(): void {
    this.loadTrigger$.next(this.appliedQuery());
  }

  protected applyFilters(): void {
    const raw = this.filterForm.getRawValue();
    const trimmedQ = raw.q.trim();

    let isActiveFilter: boolean | undefined;
    if (raw.is_active === 'true') {
      isActiveFilter = true;
    } else if (raw.is_active === 'false') {
      isActiveFilter = false;
    }

    this.appliedQuery.update((prev) => ({
      page: 1,
      limit: prev.limit ?? 20,
      q: trimmedQ.length > 0 ? trimmedQ : undefined,
      role: raw.role || undefined,
      is_active: isActiveFilter,
    }));

    this.loadUsers();
  }

  protected resetFilters(): void {
    this.filterForm.reset({
      q: '',
      role: '',
      is_active: '',
    });

    this.appliedQuery.update((prev) => ({
      page: 1,
      limit: prev.limit ?? 20,
    }));

    this.loadUsers();
  }

  protected goToPage(targetPage: number): void {
    const { page, total_pages } = this.pagination();
    if (targetPage < 1 || targetPage > total_pages || targetPage === page) {
      return;
    }

    this.appliedQuery.update((prev) => ({
      ...prev,
      page: targetPage,
    }));
    this.loadUsers();
  }

  protected isCurrentUser(user: User): boolean {
    return this.authService.currentUser()?.id === user.id;
  }

  protected openStatusModal(user: User, nextActive: boolean): void {
    if (this.isCurrentUser(user) && !nextActive) {
      return;
    }

    const active = this.doc.activeElement;
    this.lastFocusedTrigger = active instanceof HTMLElement ? active : null;
    this.modalError.set(null);
    this.pendingTarget.set({ user, nextActive });
  }

  protected closeStatusModal(restoreFocus = true): void {
    if (this.updatingStatus()) {
      return;
    }

    this.pendingTarget.set(null);
    this.modalError.set(null);
    this.restoreTriggerFocus(restoreFocus);
  }

  protected confirmStatusChange(): void {
    const target = this.pendingTarget();
    if (!target || this.updatingStatus()) {
      return;
    }

    this.updatingStatus.set(true);
    this.modalError.set(null);

    this.adminUsersService
      .updateUserStatus(target.user.id, target.nextActive)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (updatedUser) => {
          this.updatingStatus.set(false);
          this.pendingTarget.set(null);

          const activeFilter = this.appliedQuery().is_active;
          if (
            typeof activeFilter === 'boolean' &&
            updatedUser.is_active !== activeFilter
          ) {
            const currentPage = this.appliedQuery().page ?? 1;
            if (this.users().length <= 1 && currentPage > 1) {
              this.appliedQuery.update((prev) => ({
                ...prev,
                page: currentPage - 1,
              }));
            }
            this.loadUsers();
          } else {
            this.users.update((list) =>
              list.map((item) =>
                item.id === updatedUser.id ? updatedUser : item,
              ),
            );
          }

          this.notifications.success(
            updatedUser.is_active ? 'Account Activated' : 'Account Deactivated',
            `${updatedUser.full_name} (${updatedUser.email}) is now ${
              updatedUser.is_active ? 'active' : 'deactivated'
            }.`,
          );

          this.restoreTriggerFocus(true);
        },
        error: (err: unknown) => {
          this.updatingStatus.set(false);
          this.modalError.set(extractApiError(err).message);
        },
      });
  }

  protected onModalKeydown(event: KeyboardEvent): void {
    if (event.key === 'Escape') {
      event.preventDefault();
      this.closeStatusModal(true);
      return;
    }

    if (event.key !== 'Tab') {
      return;
    }

    const modalEl = this.statusModalRef()?.nativeElement;
    if (!modalEl) {
      return;
    }

    const focusables = this.getModalFocusables(modalEl);
    if (focusables.length === 0) {
      event.preventDefault();
      modalEl.focus();
      return;
    }

    const first = focusables[0];
    const last = focusables[focusables.length - 1];
    const active = this.doc.activeElement;

    if (event.shiftKey) {
      if (active === first || !modalEl.contains(active)) {
        event.preventDefault();
        last.focus();
      }
    } else if (active === last || !modalEl.contains(active)) {
      event.preventDefault();
      first.focus();
    }
  }

  private restoreTriggerFocus(shouldRestore: boolean): void {
    const trigger = this.lastFocusedTrigger;
    this.lastFocusedTrigger = null;

    if (shouldRestore && trigger) {
      setTimeout(() => {
        trigger.focus();
      }, 0);
    }
  }

  private getModalFocusables(container: HTMLElement): HTMLElement[] {
    return Array.from(
      container.querySelectorAll<HTMLElement>(MODAL_FOCUSABLE_SELECTOR),
    );
  }
}
