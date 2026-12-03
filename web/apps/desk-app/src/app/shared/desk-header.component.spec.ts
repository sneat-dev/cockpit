import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { DeskThemeService } from './desk-theme.service';
import { DeskHeaderComponent } from './desk-header.component';
import { DeskAuthService, DeskAuthStatus } from '../auth/desk-auth.service';

describe('Cockpit application header', () => {
  function setup() {
    const status = signal<DeskAuthStatus>('authenticated');
    const auth = {
      status,
      user: signal({ displayName: 'Alex Dev' }),
      signOut: vi.fn().mockResolvedValue(undefined),
    };
    TestBed.configureTestingModule({
      imports: [DeskHeaderComponent],
      providers: [
        provideRouter([{ path: 'explore', children: [] }]),
        { provide: DeskAuthService, useValue: auth },
        {
          provide: DeskThemeService,
          useValue: { choice: signal('system'), state: signal('idle') },
        },
      ],
    });
    const fixture = TestBed.createComponent(DeskHeaderComponent);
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

  it('offers login on a public deep link and returns a direct entry to the Cockpit root', async () => {
    const { fixture, host, router, outlet, auth } = setup();
    await router.navigateByUrl('/explore?url=example%2Frepo');
    auth.status.set('notAuthenticated');
    const nav = vi.spyOn(router, 'navigateByUrl').mockResolvedValue(true);
    fixture.detectChanges();
    const login = host.querySelector<HTMLAnchorElement>('.login');
    if (!login) throw new Error('Missing Log in link');
    expect(new URL(login.href).searchParams.get('returnUrl')).toBe(
      '/explore?url=example%2Frepo',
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
