import { Routes } from '@angular/router';

export const ORGANIZER_ROUTES: Routes = [
  {
    path: '',
    loadComponent: () =>
      import('./pages/organizer-dashboard/organizer-dashboard').then(
        (m) => m.OrganizerDashboard,
      ),
  },
];