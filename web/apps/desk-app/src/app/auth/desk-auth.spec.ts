import { signal } from '@angular/core';
import { of } from 'rxjs';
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
import { DeskLoginPageComponent } from '../login/desk-login-page.component';
import { deskAuthGuard } from './desk-auth.guard';
import {
  DeskAuthService,
  DeskAuthStatus,
  DeskAuthUser,
  clearFreshSignIn,
  hasFreshSignIn,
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
      override signInWithGitHub = vi.fn(async () => undefined);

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

  it('marks fresh sign-in in DeskLoginPageComponent before redirecting to returnUrl', async () => {
    sessionStorage.clear();
    clearFreshSignIn();

    const statusSignal = signal<DeskAuthStatus>('notAuthenticated');
    const userSignal = signal<DeskAuthUser | null>(null);

    class ToggleableAuth extends DeskAuthService {
      override readonly status = statusSignal.asReadonly();
      override readonly user = userSignal.asReadonly();
      override signInWithGitHub = vi.fn(async () => undefined);

      override async waitForResolution(): Promise<DeskAuthStatus> {
        return statusSignal();
      }
      override async signOut(): Promise<void> {
        statusSignal.set('notAuthenticated');
        userSignal.set(null);
      }
    }

    const queryParamMap = convertToParamMap({returnUrl: '/connect?code=BCDF-GHJK'});
    await TestBed.configureTestingModule({
      imports: [DeskLoginPageComponent],
      providers: [
        provideRouter([]),
        {
          provide: ActivatedRoute,
          useValue: {
            snapshot: {queryParamMap},
            queryParamMap: of(queryParamMap),
          },
        },
        { provide: DeskAuthService, useClass: ToggleableAuth },
      ],
    }).compileComponents();

    const router = TestBed.inject(Router);
    const navSpy = vi.spyOn(router, 'navigateByUrl').mockResolvedValue(true);

    const fixture = TestBed.createComponent(DeskLoginPageComponent);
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
  it('uses the explicit audit link ahead of an old machine approval on an existing session', async () => {
    sessionStorage.setItem('desk:auth:returnUrl', '/connect?code=OLD');
    clearFreshSignIn();
    const queryParamMap = convertToParamMap({ returnUrl: '/repositories?review=next' });
    await TestBed.configureTestingModule({
      imports: [DeskLoginPageComponent],
      providers: [
        provideRouter([]),
        { provide: DeskAuthService, useValue: { status: signal('authenticated'), user: signal({uid: 'existing-user'}) } },
        { provide: ActivatedRoute, useValue: { snapshot: {queryParamMap}, queryParamMap: of(queryParamMap) } },
      ],
    }).compileComponents();

    const navigate = vi.spyOn(TestBed.inject(Router), 'navigateByUrl').mockResolvedValue(true);
    TestBed.createComponent(DeskLoginPageComponent).detectChanges();
    expect(navigate).toHaveBeenCalledWith('/repositories?review=next', { replaceUrl: true });
    expect(sessionStorage.getItem('desk:auth:returnUrl')).toBeNull();
    expect(hasFreshSignIn()).toBe(false);
  });

});
