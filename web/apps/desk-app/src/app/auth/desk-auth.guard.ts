import { inject } from '@angular/core';
import { CanActivateFn, Router, RouterStateSnapshot } from '@angular/router';
import {
  DeskAuthService,
  sanitizeReturnUrl,
  savePendingReturnUrl,
} from './desk-auth.service';

export const deskAuthGuard: CanActivateFn = async (
  _route,
  state: RouterStateSnapshot,
) => {
  const auth = inject(DeskAuthService);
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
