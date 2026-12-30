import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { DetailPaneDirective } from './detail-pane.directive';

@Component({
  imports: [DetailPaneDirective],
  template: `<header></header>
    @if (open()) {
      <aside cockpitDetail (dismiss)="dismissed()"></aside>
    }`,
})
class ListPage {
  readonly open = signal(true);
  readonly dismissed = vi.fn(() => this.open.set(false));
}

describe('Detail pane on a phone', () => {
  const list = { navigationId: 3, ɵrouterPageId: 4 };
  const here = location.href;

  beforeEach(() => {
    const original = window.matchMedia;
    vi.spyOn(window, 'matchMedia').mockImplementation((query) => ({
      ...original(query),
      matches: true,
    }));
    history.replaceState(list, '', here);
  });
  afterEach(() => {
    vi.restoreAllMocks();
    history.replaceState(null, '', here);
  });

  async function open() {
    TestBed.configureTestingModule({
      providers: [
        provideRouter([
          { path: 'next', children: [] },
          { path: 'refused', canActivate: [() => false], children: [] },
        ]),
      ],
    });
    const fixture = TestBed.createComponent(ListPage);
    fixture.detectChanges();
    await fixture.whenStable();
    expect(history.state).toHaveProperty('cockpitPane');
    // What the browser does for Back and Forward, without the wait.
    const show = (state: unknown, url: string) => {
      history.replaceState(state, '', url);
      window.dispatchEvent(new PopStateEvent('popstate', { state }));
      fixture.detectChanges();
    };
    const header: HTMLElement = fixture.nativeElement.querySelector('header');
    return { fixture, page: fixture.componentInstance, header, show };
  }

  it('closes on Back to its own page', async () => {
    const { page, show } = await open();
    show(list, here);
    expect(page.dismissed).toHaveBeenCalledOnce();
  });

  it('leaves a jump to another page to the router, and stays when that is undone', async () => {
    const { page, show } = await open();
    show({ navigationId: 1, ɵrouterPageId: 2 }, '/before');
    expect(page.dismissed).not.toHaveBeenCalled();

    const push = vi.spyOn(history, 'pushState');
    show(list, here);
    expect(page.dismissed).not.toHaveBeenCalled();
    // It has its entry again, so the next Back closes it.
    expect(push).toHaveBeenCalledOnce();
    expect(history.state).toHaveProperty('cockpitPane');
    show(list, here);
    expect(page.dismissed).toHaveBeenCalledOnce();
  });

  it('lets go of the rest of the app when a jump has left its page', async () => {
    const { page, header, show } = await open();
    expect(header.inert).toBe(true);
    show({ navigationId: 1, ɵrouterPageId: 2 }, '/before');
    // Ionic can keep the page that is left, so nothing destroys the pane.
    await TestBed.inject(Router).navigateByUrl('/next');
    expect(page.dismissed).toHaveBeenCalledOnce();
    expect(header.inert).toBe(false);
  });

  it('gives the page that takes its slot the next number', async () => {
    const { page } = await open();
    await TestBed.inject(Router).navigateByUrl('/next');
    expect(page.dismissed).toHaveBeenCalledOnce();
    expect(history.state).toMatchObject({ ɵrouterPageId: 5 });
  });

  it('keeps its number when the navigation is refused', async () => {
    await open();
    await TestBed.inject(Router).navigateByUrl('/refused');
    expect(history.state).toMatchObject({ ɵrouterPageId: 4 });
  });

  it('leaves the number of the list alone after a navigation that failed', async () => {
    const { fixture } = await open();
    const router = TestBed.inject(Router);
    await expect(router.navigateByUrl('/missing')).rejects.toThrow();
    fixture.detectChanges();
    await vi.waitFor(() => expect(history.state).toEqual(list));
    await router.navigateByUrl('/next');
    expect(history.state).toEqual(list);
  });
});
