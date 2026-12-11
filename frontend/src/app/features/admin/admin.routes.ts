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
    loadComponent: () =>
      import('./pages/admin-transactions/admin-transactions').then(
        (m) => m.AdminTransactionsPage,
      ),
  },
  {
    path: 'commissions',
    loadComponent: () =>
      import('./pages/admin-commissions/admin-commissions').then(
        (m) => m.AdminCommissionsPage,
      ),
  },
  {
    path: 'reports',
    data: {
      portal: 'admin',
    },
    loadComponent: () =>
      import('../../shared/pages/reports-viewer/reports-viewer').then(
        (m) => m.ReportsViewerPage,
      ),
  },
  {
    path: 'audit-logs',
    loadComponent: () =>
      import('./pages/admin-audit-logs/admin-audit-logs').then(
        (m) => m.AdminAuditLogsPage,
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
