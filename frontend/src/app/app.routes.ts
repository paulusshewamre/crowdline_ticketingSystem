import { Routes } from '@angular/router';

export const routes: Routes = [
  {
    path: '',
    pathMatch: 'full',
    redirectTo: 'events',
  },
  {
    path: 'auth',
    loadChildren: () =>
      import('./features/auth/auth.routes').then(
        (m) => m.AUTH_ROUTES,
      ),
  },
  {
    path: 'events',
    loadChildren: () =>
      import('./features/events/events.routes').then(
        (m) => m.EVENT_ROUTES,
      ),
  },
  {
    path: 'customer',
    loadChildren: () =>
      import('./features/customer/customer.routes').then(
        (m) => m.CUSTOMER_ROUTES,
      ),
  },
  {
    path: 'organizer',
    loadChildren: () =>
      import('./features/organizer/organizer.routes').then(
        (m) => m.ORGANIZER_ROUTES,
      ),
  },
  {
    path: 'admin',
    loadChildren: () =>
      import('./features/admin/admin.routes').then(
        (m) => m.ADMIN_ROUTES,
      ),
  },
  {
    path: '**',
    redirectTo: 'events',
  },
];