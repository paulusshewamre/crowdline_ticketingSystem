import { inject } from '@angular/core';
import { CanActivateFn, Router } from '@angular/router';

import { UserRole } from '../models/user.model';
import { AuthService } from '../services/auth.service';
import { getDefaultRouteForRole } from './auth.guard';

/**
 * Enforces role-based route authorization. Fails closed if no allowed roles are
 * specified on the guard invocation or route `data['roles']`.
 */
export function roleGuard(...allowedRoles: readonly UserRole[]): CanActivateFn {
  return async (route, state) => {
    const authService = inject(AuthService);
    const router = inject(Router);

    await authService.initializeSession();

    if (!authService.isAuthenticated()) {
      return router.createUrlTree(['/auth/login'], {
        queryParams:
          state.url && state.url !== '/' ? { returnUrl: state.url } : undefined,
      });
    }

    const routeRoles = route.data?.['roles'] as readonly UserRole[] | undefined;
    const effectiveRoles =
      allowedRoles.length > 0 ? allowedRoles : (routeRoles ?? []);

    if (effectiveRoles.length === 0) {
      return router.createUrlTree([
        getDefaultRouteForRole(authService.userRole()),
      ]);
    }

    if (authService.hasRole(effectiveRoles)) {
      return true;
    }

    return router.createUrlTree([
      getDefaultRouteForRole(authService.userRole()),
    ]);
  };
}
