import { Routes } from '@angular/router';

import { authGuard } from './core/guards/auth.guard';
import { guestGuard } from './core/guards/guest.guard';
import { roleGuard } from './core/guards/role.guard';

export const routes: Routes = [
  {
    path: '',
    pathMatch: 'full',
    redirectTo: 'events',
  },
  {
    path: 'auth',
    canActivate: [guestGuard],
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
    canActivate: [authGuard, roleGuard('CUSTOMER')],
    loadChildren: () =>
      import('./features/customer/customer.routes').then(
        (m) => m.CUSTOMER_ROUTES,
      ),
  },
  {
    path: 'organizer',
    canActivate: [authGuard, roleGuard('ORGANIZER')],
    loadChildren: () =>
      import('./features/organizer/organizer.routes').then(
        (m) => m.ORGANIZER_ROUTES,
      ),
  },
  {
    path: 'admin',
    canActivate: [authGuard, roleGuard('ADMIN')],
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