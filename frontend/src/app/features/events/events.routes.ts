import { Routes } from '@angular/router';

export const EVENT_ROUTES: Routes = [
  {
    path: '',
    loadComponent: () =>
      import('./pages/events-landing/events-landing').then(
        (m) => m.EventsLanding,
      ),
  },
  {
    path: ':id',
    data: {
      portal: 'Events Discovery',
      title: 'Event Details & Tickets',
      description: 'Review event schedule, venue details, and ticket packages.',
      backLink: '/events',
      backLabel: 'Back to Events',
    },
    loadComponent: () =>
      import('../../shared/components/route-placeholder/route-placeholder').then(
        (m) => m.RoutePlaceholderPage,
      ),
  },
];
