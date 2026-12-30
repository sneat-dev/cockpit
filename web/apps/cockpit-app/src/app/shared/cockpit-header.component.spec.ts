import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { CockpitThemeService } from './cockpit-theme.service';
import { CockpitHeaderComponent } from './cockpit-header.component';
import { CockpitAuthService, CockpitAuthStatus } from '../auth/cockpit-auth.service';

describe('Cockpit application header', () => {
  function setup() {
    const status = signal<CockpitAuthStatus>('authenticated');
    const auth = {
      status,
      user: signal({ displayName: 'Alex Dev' }),
      signOut: vi.fn().mockResolvedValue(undefined),
    };
    TestBed.configureTestingModule({
      imports: [CockpitHeaderComponent],
      providers: [
        provideRouter([
          { path: 'sessions', children: [] },
          { path: 'portfolio', children: [] },
          { path: 'repositories', children: [] },
          { path: 'repo/:host/:org/:repo', children: [] },
          { path: 'machines', children: [] },
          { path: 'connect', children: [] },
        ]),
        { provide: CockpitAuthService, useValue: auth },
        {
          provide: CockpitThemeService,
          useValue: { choice: signal('system'), state: signal('idle') },
        },
      ],
    });
    const fixture = TestBed.createComponent(CockpitHeaderComponent);
    const outlet = { canGoBack: vi.fn(), pop: vi.fn() };
    fixture.componentRef.setInput('outlet', outlet);
    const router = TestBed.inject(Router);
    return {
      fixture,
      host: fixture.nativeElement as HTMLElement,
      router,
      outlet,
      auth,
    };
  }

  it.each([
    ['/', 'Sneat.dev | Cockpit home', 'page', false],
    ['/sessions', 'Sessions', 'page', false],
    ['/portfolio', 'Portfolio', 'page', false],
    ['/repositories', 'Repositories', 'page', false],
    ['/repo/github.com/org/project?branch=main', 'Repositories', 'location', true],
    ['/machines', 'Machines', 'page', false],
    ['/connect', 'Machines', 'location', true],
  ])(
    'shows the four destinations, identifies the current section, and toggles Back at %s',
    async (path, name, current, expectsBack) => {
      const { fixture, host, router } = setup();
      await router.navigateByUrl(path);
      fixture.detectChanges();
      const links = Array.from(
        host.querySelectorAll<HTMLAnchorElement>('nav a'),
      );
      expect(
        links.map((link) => [
          link.textContent.trim(),
          new URL(link.href).pathname,
        ]),
      ).toEqual([
        ['Sessions', '/sessions'],
        ['Portfolio', '/portfolio'],
        ['Repositories', '/repositories'],
        ['Machines', '/machines'],
      ]);
      const home = host.querySelector<HTMLAnchorElement>('.brand');
      expect(home?.getAttribute('href')).toBe('/');
      const active = Array.from(host.querySelectorAll<HTMLAnchorElement>('a[aria-current]'));
      expect(
        active.map((link) => [
          link.getAttribute('aria-label') ?? link.textContent.trim(),
          link.getAttribute('aria-current'),
        ]),
      ).toEqual([[name, current]]);
      expect(
        Boolean(host.querySelector('button[aria-label="Back"]')),
      ).toBe(expectsBack);
    },
  );

  it('shows the signed-in name and puts sign-out inside the dismissible account disclosure', async () => {
    const { fixture, host, router, auth } = setup();
    const nav = vi.spyOn(router, 'navigate').mockResolvedValue(true);
    fixture.detectChanges();
    const menu = host.querySelector('details');
    const trigger = host.querySelector('summary');
    if (!menu || !trigger) throw new Error('Missing account menu');
    expect(trigger.textContent).toContain('Alex Dev');
    expect(menu.open).toBe(false);
    expect(menu.querySelector('[data-testid="sign-out-button"]')).toBeTruthy();
    trigger.click();
    expect(menu.open).toBe(true);
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
    expect(menu.open).toBe(false);
    expect(document.activeElement).toBe(trigger);
    trigger.click();
    menu
      .querySelector<HTMLButtonElement>('[data-testid="sign-out-button"]')
      ?.click();
    await fixture.whenStable();
    expect(auth.signOut).toHaveBeenCalledOnce();
    expect(nav).toHaveBeenCalledWith(['/login'], { replaceUrl: true });
  });

  it('closes the account menu when a navigation starts, also while the page still asks', async () => {
    const { fixture, host, router } = setup();
    // The page that is left can hold the navigation back.
    router.resetConfig([
      {
        path: 'profile',
        canActivate: [() => new Promise<boolean>(() => undefined)],
        children: [],
      },
      { path: 'sessions', children: [] },
    ]);
    fixture.detectChanges();
    const menu = host.querySelector('details');
    if (!menu) throw new Error('Missing account menu');
    menu.open = true;
    menu.querySelector<HTMLElement>('.menu-panel')?.click();
    expect(menu.open).toBe(true);
    menu.querySelector<HTMLElement>('[data-testid="profile-link"]')?.click();
    await new Promise((resolve) => setTimeout(resolve));
    expect(router.url).toBe('/');
    expect(menu.open).toBe(false);

    // A menu that opens while the first page still loads stays open.
    const loaded = router.navigateByUrl('/sessions');
    menu.open = true;
    await loaded;
    expect(menu.open).toBe(true);
  });

  it('offers login on a public deep link and returns a direct entry to the Cockpit root', async () => {
    const { fixture, host, router, outlet, auth } = setup();
    await router.navigateByUrl('/repo/github.com/example/repo?commit=abc');
    auth.status.set('notAuthenticated');
    const nav = vi.spyOn(router, 'navigateByUrl').mockResolvedValue(true);
    fixture.detectChanges();
    const login = host.querySelector<HTMLAnchorElement>('.login');
    if (!login) throw new Error('Missing Log in link');
    expect(new URL(login.href).searchParams.get('returnUrl')).toBe(
      '/repo/github.com/example/repo?commit=abc',
    );
    const back = host.querySelector<HTMLButtonElement>(
      'button[aria-label="Back"]',
    );
    if (!back) throw new Error('Missing Back button');
    outlet.canGoBack.mockReturnValue(false);
    back.click();
    await fixture.whenStable();
    expect(nav).toHaveBeenCalledWith('/', { replaceUrl: true });
    nav.mockClear();
    outlet.canGoBack.mockReturnValue(true);
    outlet.pop.mockResolvedValue(true);
    back.click();
    await fixture.whenStable();
    expect(outlet.pop).toHaveBeenCalledOnce();
    expect(nav).not.toHaveBeenCalled();
  });
});
