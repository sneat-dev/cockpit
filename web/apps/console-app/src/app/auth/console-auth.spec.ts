import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import {
  ActivatedRoute,
  ActivatedRouteSnapshot,
  Router,
  RouterStateSnapshot,
  UrlTree,
  convertToParamMap,
  provideRouter,
} from '@angular/router';
import { ConsoleLoginPageComponent } from '../login/console-login-page.component';
import { consoleAuthGuard } from './console-auth.guard';
import {
  ConsoleAuthService,
  ConsoleAuthStatus,
  ConsoleAuthUser,
  clearFreshSignIn,
  hasFreshSignIn,
  sanitizeReturnUrl,
} from './console-auth.service';

describe('console auth return URL and guard', () => {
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
    class SignedOutAuth extends ConsoleAuthService {
      readonly status = signal<ConsoleAuthStatus>('notAuthenticated').asReadonly();
      readonly user = signal<ConsoleAuthUser | null>(null).asReadonly();
      override async waitForResolution(): Promise<ConsoleAuthStatus> {
        return 'notAuthenticated';
      }
      override async signOut(): Promise<void> {
        return;
      }
    }

    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        { provide: ConsoleAuthService, useClass: SignedOutAuth },
      ],
    });

    const router = TestBed.inject(Router);
    const result = await TestBed.runInInjectionContext(() =>
      consoleAuthGuard(
        {} as ActivatedRouteSnapshot,
        { url: '/connect?code=BCDF-GHJK' } as RouterStateSnapshot,
      ),
    );

    expect(result).toBeInstanceOf(UrlTree);
    expect(router.serializeUrl(result as UrlTree)).toBe(
      '/login?returnUrl=%2Fconnect%3Fcode%3DBCDF-GHJK',
    );
  });

  it('marks fresh sign-in in ConsoleLoginPageComponent before redirecting to returnUrl', async () => {
    sessionStorage.clear();
    clearFreshSignIn();

    const statusSignal = signal<ConsoleAuthStatus>('notAuthenticated');
    const userSignal = signal<ConsoleAuthUser | null>(null);

    class ToggleableAuth extends ConsoleAuthService {
      override readonly status = statusSignal.asReadonly();
      override readonly user = userSignal.asReadonly();
      override async waitForResolution(): Promise<ConsoleAuthStatus> {
        return statusSignal();
      }
      override async signOut(): Promise<void> {
        statusSignal.set('notAuthenticated');
        userSignal.set(null);
      }
    }

    await TestBed.configureTestingModule({
      imports: [ConsoleLoginPageComponent],
      providers: [
        provideRouter([]),
        {
          provide: ActivatedRoute,
          useValue: {
            snapshot: {
              queryParamMap: convertToParamMap({
                returnUrl: '/connect?code=BCDF-GHJK',
              }),
            },
          },
        },
        { provide: ConsoleAuthService, useClass: ToggleableAuth },
      ],
    }).compileComponents();

    const router = TestBed.inject(Router);
    const navSpy = vi.spyOn(router, 'navigateByUrl').mockResolvedValue(true);

    const fixture = TestBed.createComponent(ConsoleLoginPageComponent);
    fixture.detectChanges();

    expect(hasFreshSignIn()).toBe(false);
    expect(navSpy).not.toHaveBeenCalled();

    // User finishes signing in
    userSignal.set({ uid: 'u1', email: 'dev@sneat.dev' });
    statusSignal.set('authenticated');
    fixture.detectChanges();

    expect(hasFreshSignIn()).toBe(true);
    expect(navSpy).toHaveBeenCalledWith('/connect?code=BCDF-GHJK', {
      replaceUrl: true,
    });

    sessionStorage.clear();
  });
});
