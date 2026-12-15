import { DOCUMENT } from '@angular/common';
import {
  Component,
  computed,
  effect,
  ElementRef,
  inject,
  OnDestroy,
  signal,
  untracked,
  viewChild,
} from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import {
  NavigationEnd,
  Router,
  RouterLink,
  RouterLinkActive,
  RouterOutlet,
} from '@angular/router';
import { filter, map, startWith } from 'rxjs';

import { getDefaultRouteForRole } from './core/guards/auth.guard';
import {
  AuthService,
  LogoutRevocationError,
} from './core/services/auth.service';
import { LoadingService } from './core/services/loading.service';
import { NotificationCenterService } from './core/services/notification-center.service';
import { NotificationService } from './core/services/notification.service';
import { OrganizerContextService } from './core/services/organizer-context.service';
import { ThemeService } from './core/services/theme.service';
import { ThemeToggleComponent } from './shared/components/theme-toggle/theme-toggle';

export interface NavItem {
  label: string;
  route: string;
  icon:
    | 'dashboard'
    | 'users'
    | 'organizers'
    | 'events'
    | 'transactions'
    | 'commissions'
    | 'reports'
    | 'audit'
    | 'notifications'
    | 'profile'
    | 'sales'
    | 'verify';
  exact?: boolean;
  requiresApproval?: boolean;
}

const FOCUSABLE_SELECTOR = [
  'a[href]',
  'button:not([disabled])',
  'input:not([disabled])',
  'select:not([disabled])',
  'textarea:not([disabled])',
  '[tabindex]:not([tabindex="-1"])',
].join(', ');

@Component({
  selector: 'app-root',
  standalone: true,
  imports: [RouterOutlet, RouterLink, RouterLinkActive, ThemeToggleComponent],
  templateUrl: './app.html',
  styleUrl: './app.css',
})
export class App implements OnDestroy {
  protected readonly authService = inject(AuthService);
  protected readonly loadingService = inject(LoadingService);
  protected readonly notificationService = inject(NotificationService);
  protected readonly notificationCenter = inject(NotificationCenterService);
  protected readonly organizerContext = inject(OrganizerContextService);
  protected readonly themeService = inject(ThemeService);
  private readonly router = inject(Router);
  private readonly doc = inject(DOCUMENT);

  protected readonly mobileDrawerRef =
    viewChild<ElementRef<HTMLElement>>('mobileDrawer');

  protected readonly mobileMenuOpen = signal(false);
  protected readonly accountMenuOpen = signal(false);
  protected readonly loggingOut = signal(false);

  private lastFocusedElement: HTMLElement | null = null;
  private lastNotifRefreshUserId: string | null = null;

  protected readonly currentUrl = toSignal(
    this.router.events.pipe(
      filter((event): event is NavigationEnd => event instanceof NavigationEnd),
      map((event) => event.urlAfterRedirects),
      startWith(this.router.url || '/events'),
    ),
    { initialValue: this.router.url || '/events' },
  );

  protected readonly isAuthShell = computed(() =>
    this.currentUrl().startsWith('/auth'),
  );
  protected readonly isAdminShell = computed(() =>
    this.currentUrl().startsWith('/admin'),
  );
  protected readonly isOrganizerShell = computed(() =>
    this.currentUrl().startsWith('/organizer'),
  );
  protected readonly isWorkspaceShell = computed(
    () => this.isAdminShell() || this.isOrganizerShell(),
  );

  protected readonly portalHomeRoute = computed(() =>
    getDefaultRouteForRole(this.authService.userRole()),
  );

  protected readonly unreadBadgeLabel = computed(() => {
    const count = this.notificationCenter.unreadCount();
    return count > 99 ? '99+' : String(count);
  });

  protected readonly notificationsAriaLabel = computed(() => {
    const count = this.notificationCenter.unreadCount();
    return count > 0 ? `Notifications (${count} unread)` : 'Notifications';
  });

  protected readonly userInitials = computed(() => {
    const name = this.authService.currentUser()?.full_name?.trim() ?? '';
    if (!name) {
      return 'U';
    }
    const parts = name.split(/\s+/);
    return parts
      .slice(0, 2)
      .map((part) => part[0]?.toUpperCase() ?? '')
      .join('');
  });

  protected readonly profileRoute = computed(() => {
    const role = this.authService.userRole();
    if (role === 'ADMIN') {
      return '/admin/profile';
    }
    if (role === 'ORGANIZER') {
      return '/organizer/account';
    }
    return '/customer/profile';
  });

  protected readonly notificationsRoute = computed(() => {
    const role = this.authService.userRole();
    if (role === 'ADMIN') {
      return '/admin/notifications';
    }
    if (role === 'ORGANIZER') {
      return '/organizer/notifications';
    }
    return '/customer/notifications';
  });

  protected readonly workspaceSectionLabel = computed(() => {
    const url = this.currentUrl();
    const items = this.isAdminShell() ? this.adminNavItems : this.organizerNavItems;
    const matched = items.find((item) =>
      item.exact ? url === item.route : url.startsWith(item.route),
    );
    if (matched) {
      return matched.label;
    }
    if (url.includes('/profile') || url.includes('/account')) {
      return 'Account Profile & Password';
    }
    return this.isAdminShell() ? 'Dashboard' : 'Dashboard';
  });

  protected readonly organizerNavItems: readonly NavItem[] = [
    { label: 'Dashboard', route: '/organizer/dashboard', icon: 'dashboard', exact: true },
    { label: 'My Events', route: '/organizer/events', icon: 'events', requiresApproval: true },
    {
      label: 'Sales & Transactions',
      route: '/organizer/sales',
      icon: 'sales',
      requiresApproval: true,
    },
    {
      label: 'Entrance Check-In',
      route: '/organizer/verify-tickets',
      icon: 'verify',
      requiresApproval: true,
    },
    { label: 'Reports', route: '/organizer/reports', icon: 'reports', requiresApproval: true },
    { label: 'Organization Profile', route: '/organizer/profile', icon: 'profile' },
    { label: 'Notifications', route: '/organizer/notifications', icon: 'notifications' },
  ];

  protected readonly adminNavItems: readonly NavItem[] = [
    { label: 'Dashboard', route: '/admin/dashboard', icon: 'dashboard', exact: true },
    { label: 'Users', route: '/admin/users', icon: 'users' },
    { label: 'Organizers', route: '/admin/organizers', icon: 'organizers' },
    { label: 'Events', route: '/admin/events', icon: 'events' },
    { label: 'Transactions & Refunds', route: '/admin/transactions', icon: 'transactions' },
    { label: 'Commission Rules', route: '/admin/commissions', icon: 'commissions' },
    { label: 'Reports', route: '/admin/reports', icon: 'reports' },
    { label: 'Audit Logs', route: '/admin/audit-logs', icon: 'audit' },
    { label: 'Notifications', route: '/admin/notifications', icon: 'notifications' },
  ];

  constructor() {
    effect(() => {
      const user = this.authService.currentUser();
      const isAuth = this.authService.isAuthenticated();
      if (!isAuth || !user) {
        this.lastNotifRefreshUserId = null;
        return;
      }
      if (this.lastNotifRefreshUserId !== user.id) {
        this.lastNotifRefreshUserId = user.id;
        untracked(() => {
          void this.notificationCenter.refreshUnreadCount();
        });
      }
    });

    effect(() => {
      if (this.isOrganizerShell() && this.authService.isOrganizer()) {
        untracked(() => {
          void this.organizerContext.ensureApprovalStatus();
        });
      }
    });

    effect(() => {
      const open = this.mobileMenuOpen();
      const drawer = this.mobileDrawerRef()?.nativeElement;

      if (open) {
        this.doc.body.style.overflow = 'hidden';
        if (drawer) {
          queueMicrotask(() => {
            const focusables = this.getFocusableElements(drawer);
            (focusables[0] ?? drawer).focus();
          });
        }
      } else {
        this.doc.body.style.overflow = '';
      }
    });
  }

  ngOnDestroy(): void {
    this.doc.body.style.overflow = '';
  }

  protected toggleMobileMenu(): void {
    if (this.mobileMenuOpen()) {
      this.closeMenus(true);
    } else {
      const active = this.doc.activeElement;
      this.lastFocusedElement = active instanceof HTMLElement ? active : null;
      this.accountMenuOpen.set(false);
      this.mobileMenuOpen.set(true);
    }
  }

  protected toggleAccountMenu(): void {
    this.accountMenuOpen.update((open) => !open);
  }

  protected closeMenus(restoreFocus = false): void {
    const wasDrawerOpen = this.mobileMenuOpen();
    this.mobileMenuOpen.set(false);
    this.accountMenuOpen.set(false);

    if (restoreFocus && wasDrawerOpen && this.lastFocusedElement) {
      const target = this.lastFocusedElement;
      this.lastFocusedElement = null;
      queueMicrotask(() => target.focus());
    } else if (!wasDrawerOpen) {
      this.lastFocusedElement = null;
    }
  }

  protected onDocumentKeydown(event: KeyboardEvent): void {
    if (event.key === 'Escape') {
      if (this.mobileMenuOpen()) {
        event.preventDefault();
        this.closeMenus(true);
      } else if (this.accountMenuOpen()) {
        event.preventDefault();
        this.accountMenuOpen.set(false);
      }
    }
  }

  protected onDrawerKeydown(event: KeyboardEvent): void {
    if (event.key !== 'Tab') {
      return;
    }

    const drawer = this.mobileDrawerRef()?.nativeElement;
    if (!drawer) {
      return;
    }

    const focusables = this.getFocusableElements(drawer);
    if (focusables.length === 0) {
      event.preventDefault();
      drawer.focus();
      return;
    }

    const first = focusables[0];
    const last = focusables[focusables.length - 1];
    const active = this.doc.activeElement;

    if (event.shiftKey) {
      if (active === first || !drawer.contains(active)) {
        event.preventDefault();
        last.focus();
      }
    } else if (active === last || !drawer.contains(active)) {
      event.preventDefault();
      first.focus();
    }
  }

  protected isNavItemLocked(item: NavItem): boolean {
    return (
      this.isOrganizerShell() &&
      Boolean(item.requiresApproval) &&
      !this.organizerContext.isApproved()
    );
  }

  protected isNotificationsNavItem(item: NavItem): boolean {
    return item.route.endsWith('/notifications');
  }

  private getFocusableElements(container: HTMLElement): HTMLElement[] {
    return Array.from(
      container.querySelectorAll<HTMLElement>(FOCUSABLE_SELECTOR),
    ).filter((el) => el.offsetParent !== null || el === container);
  }

  protected handleLogout(): void {
    if (this.loggingOut()) {
      return;
    }

    this.loggingOut.set(true);
    this.closeMenus(false);

    this.authService.logout().subscribe({
      next: () => {
        this.organizerContext.reset();
        this.notificationCenter.reset();
        this.lastNotifRefreshUserId = null;
        this.loggingOut.set(false);
        void this.router.navigate(['/auth/login']);
      },
      error: (err: unknown) => {
        this.organizerContext.reset();
        this.notificationCenter.reset();
        this.lastNotifRefreshUserId = null;
        this.loggingOut.set(false);
        if (err instanceof LogoutRevocationError) {
          this.notificationService.warning('Signed Out Locally', err.message);
        }
        void this.router.navigate(['/auth/login']);
      },
    });
  }
}
