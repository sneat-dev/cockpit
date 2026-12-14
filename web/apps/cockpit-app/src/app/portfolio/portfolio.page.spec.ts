import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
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
