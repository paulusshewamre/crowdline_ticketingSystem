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
    data: {
      portal: 'Organizer Studio',
      title: 'Organization Profile & Verification',
      description:
        'Manage organization details and legal documents for admin approval.',
    },
    loadComponent: () =>
      import('../../shared/components/route-placeholder/route-placeholder').then(
        (m) => m.RoutePlaceholderPage,
      ),
  },
  {
    path: 'notifications',
    data: {
      portal: 'Organizer Studio',
      title: 'Notifications',
      description: 'Approval decisions, event reviews, and ticket sales alerts.',
    },
    loadComponent: () =>
      import('../../shared/components/route-placeholder/route-placeholder').then(
        (m) => m.RoutePlaceholderPage,
      ),
  },
  {
    path: 'events',
    canActivate: [approvedOrganizerGuard],
    data: {
      portal: 'Organizer Studio',
      title: 'My Events',
      description: 'Create, submit, and manage your ticketed events.',
      backLink: '/organizer/events/new',
      backLabel: '+ Create Event',
    },
    loadComponent: () =>
      import('../../shared/components/route-placeholder/route-placeholder').then(
        (m) => m.RoutePlaceholderPage,
      ),
  },
  {
    path: 'events/new',
    canActivate: [approvedOrganizerGuard],
    data: {
      portal: 'Organizer Studio',
      title: 'Create Event',
      description: 'Configure event details, ticket categories, media, and permits.',
      backLink: '/organizer/events',
      backLabel: 'Back to My Events',
    },
    loadComponent: () =>
      import('../../shared/components/route-placeholder/route-placeholder').then(
        (m) => m.RoutePlaceholderPage,
      ),
  },
  {
    path: 'events/:id/edit',
    canActivate: [approvedOrganizerGuard],
    data: {
      portal: 'Organizer Studio',
      title: 'Edit Event',
      description: 'Update event configuration, ticket tiers, and documents.',
      backLink: '/organizer/events',
      backLabel: 'Back to My Events',
    },
    loadComponent: () =>
      import('../../shared/components/route-placeholder/route-placeholder').then(
        (m) => m.RoutePlaceholderPage,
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
      import('../../shared/components/route-placeholder/route-placeholder').then(
        (m) => m.RoutePlaceholderPage,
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
