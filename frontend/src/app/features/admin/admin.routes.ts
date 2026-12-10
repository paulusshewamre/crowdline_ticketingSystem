import { Routes } from '@angular/router';

export const ADMIN_ROUTES: Routes = [
  {
    path: '',
    pathMatch: 'full',
    redirectTo: 'dashboard',
  },
  {
    path: 'dashboard',
    loadComponent: () =>
      import('./pages/admin-dashboard/admin-dashboard').then(
        (m) => m.AdminDashboard,
      ),
  },
  {
    path: 'users',
    loadComponent: () =>
      import('./pages/admin-users/admin-users-page').then(
        (m) => m.AdminUsersPage,
      ),
  },
  {
    path: 'organizers',
    loadComponent: () =>
      import('./pages/admin-organizers-queue/admin-organizers-page').then(
        (m) => m.AdminOrganizersPage,
      ),
  },
  {
    path: 'organizers/:id',
    loadComponent: () =>
      import('./pages/admin-organizer-review/admin-organizer-review-page').then(
        (m) => m.AdminOrganizerReviewPage,
      ),
  },
  {
    path: 'events',
    loadComponent: () =>
      import('./pages/admin-events-queue/admin-events-queue-page').then(
        (m) => m.AdminEventsQueuePage,
      ),
  },
  {
    path: 'events/:id',
    loadComponent: () =>
      import('./pages/admin-event-review/admin-event-review-page').then(
        (m) => m.AdminEventReviewPage,
      ),
  },
  {
    path: 'transactions',
    data: {
      portal: 'Admin Console',
      title: 'Transactions & Refund Resolution',
      description: 'Monitor SkyPay payments and resolve REFUND_REQUIRED orders.',
    },
    loadComponent: () =>
      import('../../shared/components/route-placeholder/route-placeholder').then(
        (m) => m.RoutePlaceholderPage,
      ),
  },
  {
    path: 'commissions',
    data: {
      portal: 'Admin Console',
      title: 'Commission Rules',
      description: 'Configure GLOBAL, ORGANIZER, and EVENT commission percentages.',
    },
    loadComponent: () =>
      import('../../shared/components/route-placeholder/route-placeholder').then(
        (m) => m.RoutePlaceholderPage,
      ),
  },
  {
    path: 'reports',
    data: {
      portal: 'Admin Console',
      title: 'System Reports & Exports',
      description: 'Run all 8 platform reports and export to PDF or XLSX.',
    },
    loadComponent: () =>
      import('../../shared/components/route-placeholder/route-placeholder').then(
        (m) => m.RoutePlaceholderPage,
      ),
  },
  {
    path: 'audit-logs',
    data: {
      portal: 'Admin Console',
      title: 'Audit Logs',
      description: 'Inspect append-only security and operational audit records.',
    },
    loadComponent: () =>
      import('../../shared/components/route-placeholder/route-placeholder').then(
        (m) => m.RoutePlaceholderPage,
      ),
  },
  {
    path: 'notifications',
    data: {
      portal: 'Admin Console',
    },
    loadComponent: () =>
      import('../../shared/pages/notifications/notifications-page').then(
        (m) => m.NotificationsPage,
      ),
  },
  {
    path: 'profile',
    loadComponent: () =>
      import('../../shared/pages/account-profile/account-profile-page').then(
        (m) => m.AccountProfilePage,
      ),
  },
];
