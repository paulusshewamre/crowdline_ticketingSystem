import { inject } from '@angular/core';
import { CanActivateFn, Router } from '@angular/router';

import { AuthService } from '../services/auth.service';
import { getDefaultRouteForRole } from './auth.guard';

export const guestGuard: CanActivateFn = async () => {
  const authService = inject(AuthService);
  const router = inject(Router);

  await authService.initializeSession();

  if (!authService.isAuthenticated()) {
    return true;
  }

  return router.createUrlTree([
    getDefaultRouteForRole(authService.userRole()),
  ]);
};
