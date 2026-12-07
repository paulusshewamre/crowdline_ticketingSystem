import { Routes } from '@angular/router';

export const CUSTOMER_ROUTES: Routes = [
  {
    path: '',
    loadComponent: () =>
      import('./pages/customer-dashboard/customer-dashboard').then(
        (m) => m.CustomerDashboard,
      ),
  },
];