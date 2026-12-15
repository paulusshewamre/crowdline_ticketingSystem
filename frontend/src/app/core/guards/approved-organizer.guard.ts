import { inject } from '@angular/core';
import { CanActivateFn, Router } from '@angular/router';

import { AuthService } from '../services/auth.service';
import { OrganizerContextService } from '../services/organizer-context.service';
import { getDefaultRouteForRole } from './auth.guard';

/**
 * Enforces Crowdline BR-01 / DEC-18: organizers must hold authoritative
 * `approval_status === 'APPROVED'` from the backend before accessing event
 * creation/editing, sales, ticket verification, or organizer reports.
 */
export const approvedOrganizerGuard: CanActivateFn = async (_route, state) => {
  const authService = inject(AuthService);
  const organizerContext = inject(OrganizerContextService);
  const router = inject(Router);

  await authService.initializeSession();

  if (!authService.isAuthenticated()) {
    return router.createUrlTree(['/auth/login'], {
      queryParams:
        state.url && state.url !== '/' ? { returnUrl: state.url } : undefined,
    });
  }

  if (!authService.isOrganizer()) {
    return router.createUrlTree([
      getDefaultRouteForRole(authService.userRole()),
    ]);
  }

  const status = await organizerContext.ensureApprovalStatus();
  if (status === 'APPROVED') {
    return true;
  }

  return router.createUrlTree(['/organizer/profile'], {
    queryParams: { approvalRequired: '1' },
  });
};
