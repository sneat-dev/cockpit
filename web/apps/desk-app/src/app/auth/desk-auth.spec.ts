import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import {
  ActivatedRouteSnapshot,
  Router,
  RouterStateSnapshot,
  UrlTree,
  provideRouter,
} from '@angular/router';
import { deskAuthGuard } from './desk-auth.guard';
import {
  DeskAuthService,
  DeskAuthStatus,
  DeskAuthUser,
  sanitizeReturnUrl,
} from './desk-auth.service';

describe('desk auth return URL and guard', () => {
  it('preserves /connect?code= and /connect?user_code= while rejecting external redirects', () => {
    expect(sanitizeReturnUrl('/connect?code=BCDF-GHJK')).toBe(
      '/connect?code=BCDF-GHJK',
    );
    expect(sanitizeReturnUrl('/connect?user_code=BCDF-GHJK')).toBe(
      '/connect?user_code=BCDF-GHJK',
    );
    expect(sanitizeReturnUrl('https://evil.example/connect')).toBe('/');
    expect(sanitizeReturnUrl('//evil.example/connect')).toBe('/');
    expect(sanitizeReturnUrl('/login?returnUrl=/connect')).toBe('/');
    expect(sanitizeReturnUrl(undefined)).toBe('/');
  });

  it('redirects unauthenticated visitors to /login with the /connect?code= returnUrl kept', async () => {
    class SignedOutAuth extends DeskAuthService {
      readonly status = signal<DeskAuthStatus>('notAuthenticated').asReadonly();
      readonly user = signal<DeskAuthUser | null>(null).asReadonly();
      override async waitForResolution(): Promise<DeskAuthStatus> {
        return 'notAuthenticated';
      }
      override async signOut(): Promise<void> {
        return;
      }
    }

    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        { provide: DeskAuthService, useClass: SignedOutAuth },
      ],
    });

    const router = TestBed.inject(Router);
    const result = await TestBed.runInInjectionContext(() =>
      deskAuthGuard(
        {} as ActivatedRouteSnapshot,
        { url: '/connect?code=BCDF-GHJK' } as RouterStateSnapshot,
      ),
    );

    expect(result).toBeInstanceOf(UrlTree);
    expect(router.serializeUrl(result as UrlTree)).toBe(
      '/login?returnUrl=%2Fconnect%3Fcode%3DBCDF-GHJK',
    );
  });
});
