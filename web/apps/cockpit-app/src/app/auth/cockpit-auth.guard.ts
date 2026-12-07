import { inject } from '@angular/core';
import { CanActivateFn, Router, RouterStateSnapshot } from '@angular/router';
import {
  CockpitAuthService,
  sanitizeReturnUrl,
  savePendingReturnUrl,
} from './cockpit-auth.service';

export const cockpitAuthGuard: CanActivateFn = async (
  _route,
  state: RouterStateSnapshot,
) => {
  const auth = inject(CockpitAuthService);
  const router = inject(Router);
  const status = await auth.waitForResolution();
  if (status === 'authenticated') {
    return true;
  }
  const returnUrl = sanitizeReturnUrl(state.url);
  savePendingReturnUrl(returnUrl);
  return router.createUrlTree(
    ['/login'],
    returnUrl !== '/' ? { queryParams: { returnUrl } } : undefined,
  );
};
