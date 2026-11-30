import { inject } from '@angular/core';
import { CanActivateFn, Router, RouterStateSnapshot } from '@angular/router';
import {
  ConsoleAuthService,
  sanitizeReturnUrl,
  savePendingReturnUrl,
} from './console-auth.service';

export const consoleAuthGuard: CanActivateFn = async (
  _route,
  state: RouterStateSnapshot,
) => {
  const auth = inject(ConsoleAuthService);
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
