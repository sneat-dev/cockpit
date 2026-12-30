import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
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
        provideRouter([
          ...appRoutes.filter((route) => route.path === 'portfolio'),
          { path: 'machines', component: MachinesStub },
        ]),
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
      startLeaving: async () => {
        const left = router.navigateByUrl('/machines');
        await settle();
        return { left };
      },
      click: async (label: string) => {
        const button = Array.from(el.querySelectorAll('button')).find(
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
    const { page, el, router, decide, startLeaving, click } = await open();
    decide();
    const { left } = await startLeaving();
    expect(el.textContent).toContain(
      'Unsaved portfolio changes will be discarded.',
    );
    await click('Cancel');
    expect(await left).toBe(false);
    expect(router.url).toBe('/portfolio');
    expect(page['reviews']().get('site')).toEqual({ role: 'Owned' });
    expect(el.textContent).not.toContain('will be discarded');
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
    const { page, el, startLeaving, click } = await open();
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
    expect(el.textContent).toContain('will be discarded');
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
