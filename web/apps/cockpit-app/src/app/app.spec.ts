import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { CanMatchFn, provideRouter } from '@angular/router';
import { TopMenuService } from '@sneat/core';
import { CockpitThemeService } from './shared/cockpit-theme.service';
import { App } from './app';
import { appRoutes } from './app.routes';
import { CockpitAuthService, CockpitAuthStatus } from './auth/cockpit-auth.service';
import { cockpitAuthGuard } from './auth/cockpit-auth.guard';

describe('App', () => {
  beforeEach(() =>
    TestBed.configureTestingModule({
      imports: [App],
      providers: [
        provideRouter([]), TopMenuService,
        { provide: CockpitThemeService, useValue: { choice: signal('system'), state: signal('idle') } },
        { provide: CockpitAuthService, useValue: { status: signal('notAuthenticated'), user: signal(null) } },
      ],
    }),
  );

  it('creates the root component and renders ion-app', () => {
    const fixture = TestBed.createComponent(App);
    fixture.detectChanges();
    expect(fixture.componentInstance).toBeTruthy();
    expect(fixture.nativeElement.querySelectorAll('cockpit-header')).toHaveLength(1);
    expect(
      (fixture.nativeElement as HTMLElement).querySelector('ion-app'),
    ).toBeTruthy();
  });

  it('waits for auth resolution before selecting the signed-in home or the public welcome', async () => {
    let finish!: (status: CockpitAuthStatus) => void;
    const pending = new Promise<CockpitAuthStatus>((resolve) => { finish = resolve; });
    const auth = { waitForResolution: vi.fn().mockReturnValueOnce(pending).mockResolvedValueOnce('authenticated') };
    TestBed.overrideProvider(CockpitAuthService, { useValue: auth });
    const [home, welcome] = appRoutes.filter((route) => route.path === '');
    const match = home.canMatch?.[0] as CanMatchFn;
    const check = () => TestBed.runInInjectionContext(() => match(home, [], {} as Parameters<CanMatchFn>[2]));
    const selecting = check();
    expect(auth.waitForResolution).toHaveBeenCalledOnce();
    finish('notAuthenticated');
    expect(await selecting).toBe(false);
    expect(await check()).toBe(true);
    expect(welcome.canActivate).toBeUndefined();
    expect(welcome.canMatch).toBeUndefined();
  });

  it('protects connection approval and leaves repository and machine navigation accessible', () => {
    const route = (path: string) => appRoutes.find((candidate) => candidate.path === path);
    for (const path of ['explore', 'repo/:host/:org/:repo', 'repositories', 'onboarding', 'machines']) {
      expect(route(path)).toBeDefined();
      expect(route(path)?.canActivate ?? []).not.toContain(cockpitAuthGuard);
    }
    expect(route('github')?.redirectTo).toBeDefined();
    expect(route('connect')?.canActivate).toContain(cockpitAuthGuard);
    expect(route('login')?.canActivate).toBeUndefined();
    const emailLinkIndex = appRoutes.findIndex(
      (candidate) => candidate.path === 'sign-in-from-email-link',
    );
    const wildcardIndex = appRoutes.findIndex(
      (candidate) => candidate.path === '**',
    );
    expect(emailLinkIndex).toBeGreaterThan(-1);
    expect(emailLinkIndex).toBeLessThan(wildcardIndex);
    expect(route('sign-in-from-email-link')?.loadComponent).toBeDefined();
    expect(route('sign-in-from-email-link')?.canActivate).toBeUndefined();
  });
});
