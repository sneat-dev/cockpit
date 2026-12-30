import { Location } from '@angular/common';
import { Component, inject, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router, withRouterConfig } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { appRoutes } from '../app.routes';
import { CockpitAuthService } from '../auth/cockpit-auth.service';
import { Inventory } from './inventory';
import { SpacePortfolio } from './space-portfolio';
import { PortfolioPage } from './portfolio.page';
import { Renewals, renewalItem } from './renewals';

function setup(guest = false) {
  const status = signal(guest ? 'notAuthenticated' : 'authenticated');
  const user = signal<{ uid: string; githubId?: string }>({ uid: 'alice' });
  const read = vi.fn();
  TestBed.configureTestingModule({
    imports: [PortfolioPage],
    providers: [
      provideRouter([]),
      { provide: SpacePortfolio, useValue: { spaces: async () => [] } },
      {
        provide: CockpitAuthService,
        useValue: {
          user,
          status,
          signInWithGitHub: async () => status.set('authenticated'),
        },
      },
    ],
  }).overrideComponent(PortfolioPage, {
    set: { providers: [{ provide: Renewals, useValue: { read } }] },
  });
  const fixture = TestBed.createComponent(PortfolioPage);
  const el = fixture.nativeElement as HTMLElement;
  const click = (label: string) => {
    const target = [...Array.from(el.querySelectorAll('button'))].find((b) =>
      b.textContent.trim().includes(label),
    );
    if (!target) throw new Error('Missing button ' + label);
    target.click();
    fixture.detectChanges();
  };
  fixture.detectChanges();
  click('Renewals');
  return { fixture, el, click, user, read };
}
describe('shared focus session', () => {
  it.each([
    { uid: 'bob', githubId: '73' },
    { uid: 'alice', githubId: '73' },
    { uid: 'alice' },
  ])(
    'preserves the first link and clears rankings on identity change to %o',
    (next) => {
      const { fixture, click, user } = setup();
      click('Discover');
      const db = new Inventory();
      db.read('sample/portfolio/products/$records/alpha.yaml', 'name: Alpha');
      const page = fixture.componentInstance;
      page['items'].set(db.items());
      const focus = page['focus'];
      focus.load(db);
      focus.adding.set('product/alpha');
      focus.add();
      focus.reviewing.set(true);
      focus.destination.set('org/sample');
      fixture.detectChanges();
      expect(focus.proposal().change).toBeUndefined();
      user.set({ uid: 'alice', githubId: '42' });
      fixture.detectChanges();
      expect(focus.proposal().change?.githubId).toBe('42');
      user.set(next);
      fixture.detectChanges();
      expect(focus.dirty()).toBe(false);
      expect(focus.order()).toEqual([]);
      expect(focus.sources().size).toBe(0);
      expect(focus.proposal().change).toBeUndefined();
      expect(page['items']()).toEqual([]);
    },
  );
});
describe('Personal RenewOn snapshot', () => {
  const item = renewalItem('id', {
    title: 'Shared hosting',
    renewalDate: '2027-01-03',
    autoRenew: true,
    status: 'active',
  });
  const snapshot = { items: [item], partial: true };
  it('preserves local review through in-page guest sign-in without loading personal data', async () => {
    const { fixture, el, click, read } = setup(true);
    click('Discover');
    const page = fixture.componentInstance;
    page['items'].set([
      {
        kind: 'Website',
        id: 'site',
        name: 'docs.test',
        source: 'local',
        phase: 'Other',
        status: 'Unverified',
      },
    ]);
    page['reviews'].set(
      new Map([['site', { role: 'Owned', intent: 'Let expire' }]]),
    );
    fixture.detectChanges();
    click('Renewals');
    click('Sign in with GitHub');
    await fixture.whenStable();
    fixture.detectChanges();
    expect(el.textContent).toContain('Let expire');
    expect(read).not.toHaveBeenCalled();
  });
  it('only reads on demand and drops results when the active user changes', async () => {
    const { fixture, el, click, user, read } = setup();
    expect(read).not.toHaveBeenCalled();
    read.mockResolvedValue(snapshot);
    click('Load personal renewals');
    await fixture.whenStable();
    fixture.detectChanges();
    expect(el.textContent).toContain('Shared hosting');
    expect(el.textContent).toContain('Partial results');
    click('Shared hosting');
    expect(el.textContent).toContain('2027-01-03');
    user.set({ uid: 'alice' });
    fixture.detectChanges();
    expect(el.textContent).toContain('Shared hosting');
    user.set({ uid: 'bob' });
    fixture.detectChanges();
    expect(el.textContent).not.toContain('Shared hosting');
    expect(read).toHaveBeenCalledTimes(1);
  });
  it('ignores a response after cancellation', async () => {
    const { fixture, el, click, read } = setup();
    let finish: (value: unknown) => void = () => undefined;
    read.mockImplementation(
      () =>
        new Promise((resolve) => {
          finish = resolve;
        }),
    );
    fixture.componentInstance['fromDate'].set('2026-01-01');
    click('Load personal renewals');
    expect(read.mock.calls[0][1]).toBe('2026-01-01');
    expect(fixture.componentInstance['fromDate']()).toBe('');
    click('Cancel');
    finish(snapshot);
    await fixture.whenStable();
    fixture.detectChanges();
    expect(el.textContent).not.toContain('Shared hosting');
    expect(read.mock.calls[0][0].aborted).toBe(true);
  });
});

@Component({ template: 'Machines page' })
class MachinesStub {}

describe('leaving Portfolio', () => {
  beforeAll(() => {
    // jsdom has no modal dialogs.
    HTMLDialogElement.prototype.showModal = function () {
      this.open = true;
    };
    HTMLDialogElement.prototype.close = function () {
      if (!this.open) return;
      this.open = false;
      // Like in a browser, the event comes later.
      setTimeout(() => this.dispatchEvent(new Event('close')));
    };
  });
  afterEach(() => vi.restoreAllMocks());

  const site = {
    kind: 'Website',
    id: 'site',
    name: 'docs.test',
    source: 'local',
    phase: 'Other',
    status: 'Unverified',
  } as const;

  async function open() {
    const user = signal<{ uid: string } | null>({ uid: 'alice' });
    const status = signal('authenticated');
    TestBed.configureTestingModule({
      providers: [
        // Like in main.ts.
        provideRouter(
          [
            { path: '', pathMatch: 'full', component: MachinesStub },
            ...appRoutes.filter((route) => route.path === 'portfolio'),
            { path: 'machines', component: MachinesStub },
            {
              path: 'sessions',
              canActivate: [() => inject(Router).createUrlTree(['/machines'])],
              component: MachinesStub,
            },
            {
              path: 'refused',
              canActivate: [() => false],
              component: MachinesStub,
            },
            {
              path: 'slow',
              canActivate: [() => new Promise<boolean>(() => undefined)],
              component: MachinesStub,
            },
          ],
          withRouterConfig({ canceledNavigationResolution: 'computed' }),
        ),
        { provide: SpacePortfolio, useValue: { spaces: async () => [] } },
        { provide: CockpitAuthService, useValue: { user, status } },
      ],
    }).overrideComponent(PortfolioPage, {
      set: { providers: [{ provide: Renewals, useValue: {} }] },
    });
    const harness = await RouterTestingHarness.create();
    const page = await harness.navigateByUrl('/portfolio', PortfolioPage);
    const router = TestBed.inject(Router);
    const el = harness.fixture.nativeElement as HTMLElement;
    const settle = async () => {
      await new Promise((resolve) => setTimeout(resolve));
      harness.detectChanges();
    };
    return {
      page,
      el,
      settle,
      asking: () => el.querySelector('dialog')?.open ?? false,
      edit: () => {
        page['items'].set([site]);
        page['select'](site);
        page['responsibility'].set('Owned');
        page['action'].set('End');
        page['reason'].set('No demand');
        harness.detectChanges();
      },
      router,
      decide: () => {
        page['items'].set([site]);
        page['reviews'].set(new Map([['site', { role: 'Owned' }]]));
        harness.detectChanges();
      },
      leave: async () => {
        const left = router.navigateByUrl('/machines');
        await settle();
        return left;
      },
      startLeaving: async (url = '/machines') => {
        const left = router.navigateByUrl(url);
        await settle();
        return { left };
      },
      click: async (label: string) => {
        // A modal question makes the rest of the page inert.
        const active = el.querySelector('dialog[open]') ?? el;
        const button = Array.from(active.querySelectorAll('button')).find(
          (b) => b.textContent.trim() === label,
        );
        if (!button) throw new Error('Missing button ' + label);
        button.click();
        await settle();
      },
      signOut: () => {
        user.set(null);
        status.set('notAuthenticated');
      },
    };
  }
  const closeTab = () => {
    const event = new Event('beforeunload', { cancelable: true });
    window.dispatchEvent(event);
    return event.defaultPrevented;
  };

  it('asks first, and staying keeps the unsaved decision', async () => {
    const { page, el, asking, router, decide, startLeaving, click } =
      await open();
    decide();
    const { left } = await startLeaving();
    expect(asking()).toBe(true);
    expect(el.querySelector('dialog')?.textContent).toContain(
      'Unsaved portfolio changes will be discarded.',
    );
    await click('Cancel');
    expect(await left).toBe(false);
    expect(router.url).toBe('/portfolio');
    expect(page['reviews']().get('site')).toEqual({ role: 'Owned' });
    expect(asking()).toBe(false);
  });

  it('asks about an edit that is not staged yet, and staying keeps it', async () => {
    const { page, el, asking, edit, startLeaving, click } = await open();
    edit();
    expect(closeTab()).toBe(true);
    const { left } = await startLeaving();
    expect(asking()).toBe(true);
    await click('Cancel');
    expect(await left).toBe(false);
    expect(page['selected']()).toBe(site);
    expect(page['action']()).toBe('End');
    expect(el.querySelector('textarea')?.value).toBe('No demand');
  });

  it('does not ask when an item is only opened, or its edit is taken back', async () => {
    const { page, edit, decide, settle, leave } = await open();
    decide();
    page['select'](site);
    page['reviews'].set(new Map());
    page['select'](site);
    await settle();
    expect(closeTab()).toBe(false);
    edit();
    page['responsibility'].set('Unconfirmed');
    await settle();
    expect(closeTab()).toBe(false);
    expect(await leave()).toBe(true);
  });

  it('asks once when the destination redirects', async () => {
    const { router, decide, startLeaving, click } = await open();
    decide();
    const { left } = await startLeaving('/sessions');
    await click('Discard changes');
    expect(await left).toBe(true);
    expect(router.url).toBe('/machines');
  });

  it('closes the question when its navigation is replaced, and keeps the drafts', async () => {
    const { page, asking, router, decide, settle, startLeaving } = await open();
    decide();
    await startLeaving();
    expect(asking()).toBe(true);
    // Forward, after a Back that asked: the user is on Portfolio again.
    await router.navigateByUrl('/portfolio');
    await settle();
    expect(asking()).toBe(false);
    expect(page['reviews']().size).toBe(1);

    await startLeaving('/slow');
    const { left } = await startLeaving();
    expect(asking()).toBe(true);
    page['leaveDialog']()?.answer(false);
    expect(await left).toBe(false);
  });

  it.each(['/refused', '/slow'])(
    'keeps the drafts and asks again when the agreed way to %s did not leave',
    async (url) => {
      const { page, asking, router, decide, settle, startLeaving, click } =
        await open();
      decide();
      await startLeaving(url);
      await click('Discard changes');
      await router.navigateByUrl('/portfolio');
      await settle();
      expect(router.url).toBe('/portfolio');
      expect(page['reviews']().size).toBe(1);

      const { left } = await startLeaving();
      expect(asking()).toBe(true);
      await click('Discard changes');
      expect(await left).toBe(true);
    },
  );

  it('shows its own address again when the entry behind Back has no number', async () => {
    const { page, asking, decide, settle, router, click } = await open();
    router.setUpLocationChangeListener();
    page.ionViewWillEnter();
    decide();
    const address = TestBed.inject(Location);
    // The first entry was left before the router had opened its page.
    address.back();
    await settle();
    await settle();
    expect(asking()).toBe(true);
    expect(address.path()).toBe('');
    expect(address.getState()).toBeNull();
    await click('Cancel');
    expect(address.path()).toBe('/portfolio');
    expect(page['reviews']().size).toBe(1);
  });

  it('closes the question like Cancel on Escape or Back', async () => {
    const { el, router, decide, startLeaving } = await open();
    decide();
    const { left } = await startLeaving();
    el.querySelector('dialog')?.close();
    expect(await left).toBe(false);
    expect(router.url).toBe('/portfolio');
  });

  it('keeps the browser history and the open edit on a phone', async () => {
    const original = window.matchMedia;
    vi.spyOn(window, 'matchMedia').mockImplementation((query) => ({
      ...original(query),
      matches: true,
    }));
    history.replaceState(null, '');
    const { page, el, asking, decide, edit, settle, startLeaving, click } =
      await open();
    decide();
    const { left } = await startLeaving();
    expect(asking()).toBe(true);
    expect(history.state).toBeNull();
    await click('Cancel');
    expect(await left).toBe(false);

    // The open item has an entry of its own. A navigation closes that pane.
    edit();
    await settle();
    expect(history.state).toHaveProperty('cockpitPane');
    const question = el.querySelector<HTMLElement>('cockpit-leave-dialog');
    expect(question?.inert).toBe(true);
    const again = await startLeaving();
    expect(asking()).toBe(true);
    expect(question?.inert).toBe(false);
    await click('Cancel');
    expect(await again.left).toBe(false);
    expect(page['reason']()).toBe('No demand');
  });

  it('leaves after the user agrees to discard the decision', async () => {
    const { el, router, decide, startLeaving, click } = await open();
    decide();
    const { left } = await startLeaving();
    await click('Discard changes');
    expect(await left).toBe(true);
    expect(router.url).toBe('/machines');
    expect(el.textContent).toContain('Machines page');
  });

  it('does not ask when nothing changed', async () => {
    const { router, leave } = await open();
    expect(await leave()).toBe(true);
    expect(router.url).toBe('/machines');
  });

  it('asks when the unsaved order belongs to another portfolio source', async () => {
    const { page, asking, startLeaving, click } = await open();
    const db = new Inventory();
    for (const root of ['one', 'two']) {
      db.read(root + '/portfolio/products/$records/alpha.yaml', 'name: Alpha');
      db.read(root + '/portfolio/focus.yaml', 'items: []');
    }
    page['items'].set(db.items());
    page['focus'].load(db);
    page['focus'].select('one');
    page['focus'].adding.set('product/alpha');
    page['focus'].add();
    page['focus'].select('two');
    const { left } = await startLeaving();
    expect(asking()).toBe(true);
    await click('Cancel');
    expect(await left).toBe(false);
  });

  it('does not hold back a user who signed out', async () => {
    const { router, decide, signOut, startLeaving } = await open();
    decide();
    signOut();
    const { left } = await startLeaving();
    expect(await left).toBe(true);
    expect(router.url).toBe('/machines');
  });

  it('makes the browser ask before the tab closes, only while something is unsaved', async () => {
    const { page, decide, settle } = await open();
    expect(closeTab()).toBe(false);
    decide();
    expect(closeTab()).toBe(true);
    page['reviews'].set(new Map());
    await settle();
    expect(closeTab()).toBe(false);
    decide();
    page.ionViewWillLeave();
    await settle();
    expect(closeTab()).toBe(false);
  });
});
