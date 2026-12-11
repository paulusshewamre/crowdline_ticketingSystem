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
    },
    loadComponent: () =>
      import('./pages/customer-checkout/customer-checkout-page').then(
        (m) => m.CustomerCheckoutPage,
      ),
  },
  {
    path: 'orders',
    data: {
      portal: 'Customer Portal',
      title: 'My Orders',
      description: 'Track ticket orders, payment verifications, and receipts.',
    },
    loadComponent: () =>
      import('./pages/customer-orders/customer-orders-page').then(
        (m) => m.CustomerOrdersPage,
      ),
  },
  {
    path: 'tickets',
    data: {
      portal: 'Customer Portal',
      title: 'My Tickets',
      description: 'Access your electronic QR passes and PDF downloads.',
    },
    loadComponent: () =>
      import('./pages/customer-tickets/customer-tickets-page').then(
        (m) => m.CustomerTicketsPage,
      ),
  },
  {
    path: 'tickets/:id',
    data: {
      portal: 'Customer Portal',
      title: 'Electronic Ticket Pass',
      description: 'Present your QR code at the event entrance.',
    },
    loadComponent: () =>
      import('./pages/electronic-ticket-pass/electronic-ticket-pass-page').then(
        (m) => m.ElectronicTicketPassPage,
      ),
  },
  {
    path: 'notifications',
    data: {
      portal: 'Customer Portal',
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
