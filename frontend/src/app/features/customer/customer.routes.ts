import { Routes } from '@angular/router';

export const CUSTOMER_ROUTES: Routes = [
  {
    path: '',
    pathMatch: 'full',
    redirectTo: 'orders',
  },
  {
    path: 'checkout/:reservationId',
    data: {
      portal: 'Customer Portal',
      title: 'Checkout & SkyPay Payment',
      description: 'Complete your ticket reservation before the timer expires.',
      backLink: '/customer/orders',
      backLabel: 'View Orders',
    },
    loadComponent: () =>
      import('../../shared/components/route-placeholder/route-placeholder').then(
        (m) => m.RoutePlaceholderPage,
      ),
  },
  {
    path: 'orders',
    data: {
      portal: 'Customer Portal',
      title: 'My Orders',
      description: 'Track ticket orders, payment verifications, and receipts.',
      backLink: '/events',
      backLabel: 'Browse Events',
    },
    loadComponent: () =>
      import('../../shared/components/route-placeholder/route-placeholder').then(
        (m) => m.RoutePlaceholderPage,
      ),
  },
  {
    path: 'tickets',
    data: {
      portal: 'Customer Portal',
      title: 'My Tickets',
      description: 'Access your electronic QR passes and PDF downloads.',
      backLink: '/events',
      backLabel: 'Browse Events',
    },
    loadComponent: () =>
      import('../../shared/components/route-placeholder/route-placeholder').then(
        (m) => m.RoutePlaceholderPage,
      ),
  },
  {
    path: 'tickets/:id',
    data: {
      portal: 'Customer Portal',
      title: 'Electronic Ticket Pass',
      description: 'Present your QR code at the event entrance.',
      backLink: '/customer/tickets',
      backLabel: 'All Tickets',
    },
    loadComponent: () =>
      import('../../shared/components/route-placeholder/route-placeholder').then(
        (m) => m.RoutePlaceholderPage,
      ),
  },
  {
    path: 'notifications',
    data: {
      portal: 'Customer Portal',
      title: 'Notifications',
      description: 'Order confirmations, ticket updates, and event notices.',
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
