import { Routes } from '@angular/router';

import { approvedOrganizerGuard } from '../../core/guards/approved-organizer.guard';

export const ORGANIZER_ROUTES: Routes = [
  {
    path: '',
    pathMatch: 'full',
    redirectTo: 'dashboard',
  },
  {
    path: 'dashboard',
    loadComponent: () =>
      import('./pages/organizer-dashboard/organizer-dashboard').then(
        (m) => m.OrganizerDashboard,
      ),
  },
  {
    path: 'account',
    loadComponent: () =>
      import('../../shared/pages/account-profile/account-profile-page').then(
        (m) => m.AccountProfilePage,
      ),
  },
  {
    path: 'profile',
    loadComponent: () =>
      import('./pages/organizer-profile/organizer-profile-page').then(
        (m) => m.OrganizerProfilePage,
      ),
  },
  {
    path: 'notifications',
    data: {
      portal: 'Organizer Studio',
    },
    loadComponent: () =>
      import('../../shared/pages/notifications/notifications-page').then(
        (m) => m.NotificationsPage,
      ),
  },
  {
    path: 'events',
    canActivate: [approvedOrganizerGuard],
    loadComponent: () =>
      import('./pages/organizer-events-list/organizer-events-list-page').then(
        (m) => m.OrganizerEventsListPage,
      ),
  },
  {
    path: 'events/new',
    canActivate: [approvedOrganizerGuard],
    loadComponent: () =>
      import('./pages/organizer-event-builder/organizer-event-builder-page').then(
        (m) => m.OrganizerEventBuilderPage,
      ),
  },
  {
    path: 'events/:id/edit',
    canActivate: [approvedOrganizerGuard],
    loadComponent: () =>
      import('./pages/organizer-event-builder/organizer-event-builder-page').then(
        (m) => m.OrganizerEventBuilderPage,
      ),
  },
  {
    path: 'sales',
    canActivate: [approvedOrganizerGuard],
    data: {
      portal: 'Organizer Studio',
      title: 'Sales & Transactions',
      description: 'Review gross sales, commission deductions, and net earnings.',
    },
    loadComponent: () =>
      import('../../shared/components/route-placeholder/route-placeholder').then(
        (m) => m.RoutePlaceholderPage,
      ),
  },
  {
    path: 'verify-tickets',
    canActivate: [approvedOrganizerGuard],
    data: {
      portal: 'Organizer Studio',
      title: 'Entrance Ticket Verification',
      description: 'Scan QR passes or enter ticket numbers for gate check-in.',
    },
    loadComponent: () =>
      import('./pages/organizer-verify-tickets/organizer-verify-tickets-page').then(
        (m) => m.OrganizerVerifyTicketsPage,
      ),
  },
  {
    path: 'reports',
    canActivate: [approvedOrganizerGuard],
    data: {
      portal: 'Organizer Studio',
      title: 'Organizer Reports & Exports',
      description: 'Generate date-filtered event reports in PDF or Excel format.',
    },
    loadComponent: () =>
      import('../../shared/components/route-placeholder/route-placeholder').then(
        (m) => m.RoutePlaceholderPage,
      ),
  },
];
