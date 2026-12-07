import { Routes } from '@angular/router';

export const EVENT_ROUTES: Routes = [
  {
    path: '',
    loadComponent: () =>
      import('./pages/events-landing/events-landing').then(
        (m) => m.EventsLanding,
      ),
  },
];