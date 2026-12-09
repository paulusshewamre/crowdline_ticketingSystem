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
    data: {
      portal: 'Admin Console',
      title: 'Organizer Applications',
      description: 'Review organizer verification profiles and legal documents.',
    },
    loadComponent: () =>
      import('../../shared/components/route-placeholder/route-placeholder').then(
        (m) => m.RoutePlaceholderPage,
      ),
  },
  {
    path: 'organizers/:id',
    data: {
      portal: 'Admin Console',
      title: 'Organizer Application Review',
      description: 'Inspect submitted documents and approve or reject application.',
      backLink: '/admin/organizers',
      backLabel: 'Back to Organizers',
    },
    loadComponent: () =>
      import('../../shared/components/route-placeholder/route-placeholder').then(
        (m) => m.RoutePlaceholderPage,
      ),
  },
  {
    path: 'events',
    data: {
      portal: 'Admin Console',
      title: 'Event Review & Moderation',
      description: 'Approve, request changes, reject, or suspend platform events.',
    },
    loadComponent: () =>
      import('../../shared/components/route-placeholder/route-placeholder').then(
        (m) => m.RoutePlaceholderPage,
      ),
  },
  {
    path: 'events/:id',
    data: {
      portal: 'Admin Console',
      title: 'Event Review Detail',
      description: 'Verify event metadata, capacity, and legal permits.',
      backLink: '/admin/events',
      backLabel: 'Back to Events Queue',
    },
    loadComponent: () =>
      import('../../shared/components/route-placeholder/route-placeholder').then(
        (m) => m.RoutePlaceholderPage,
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
      title: 'Notifications',
      description: 'Platform operational alerts and refund action items.',
    },
    loadComponent: () =>
      import('../../shared/components/route-placeholder/route-placeholder').then(
        (m) => m.RoutePlaceholderPage,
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
