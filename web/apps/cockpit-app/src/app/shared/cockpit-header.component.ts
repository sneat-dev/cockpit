import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  computed,
  inject,
  input,
  signal,
  viewChild,
} from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { NavigationEnd, Router, RouterLink } from '@angular/router';
import { IonRouterOutlet } from '@ionic/angular/ion-router-outlet';
import { filter, map, tap } from 'rxjs';
import {
  clearFreshSignIn,
  CockpitAuthService,
} from '../auth/cockpit-auth.service';
import { RepositorySearch } from './repository-search';
import { RepositorySearchComponent } from './repository-search.component';
import { CockpitThemeSwitcherComponent } from './cockpit-theme-switcher.component';

@Component({
  selector: 'cockpit-header',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    CockpitThemeSwitcherComponent,
    RouterLink,
    RepositorySearchComponent,
  ],
  templateUrl: './cockpit-header.component.html',
  styleUrl: './cockpit-header.component.scss',
  host: {
    '(document:click)': 'closeOutside($event)',
    '(document:keydown.escape)': 'closeWithEscape($event)',
  },
})
export class CockpitHeaderComponent {
  private readonly auth = inject(CockpitAuthService);
  private readonly router = inject(Router);
  protected readonly query = inject(RepositorySearch).query;
  private readonly menu = viewChild<ElementRef<HTMLDetailsElement>>('menu');
  private readonly menuButton =
    viewChild<ElementRef<HTMLElement>>('menuButton');
  readonly outlet = input.required<IonRouterOutlet>();

  private readonly url = toSignal(
    this.router.events.pipe(
      filter((event) => event instanceof NavigationEnd),
      map((event) => event.urlAfterRedirects),
      tap((url) => {
        this.closeMenu();
        if (url.split(/[?#]/, 1)[0] !== '/repositories') this.query.set('');
      }),
    ),
    { initialValue: this.router.url },
  );
  protected readonly path = computed(() => this.url().split(/[?#]/, 1)[0]);
  protected readonly showBack = computed(
    () =>
      !['/', '/sessions', '/repositories', '/machines', '/portfolio'].includes(
        this.path(),
      ),
  );
  protected readonly overviewLocation = computed(() =>
    this.path() === '/' ? 'page' : null,
  );
  protected readonly repositoryLocation = computed(() => {
    const path = this.path();
    if (path === '/repositories') return 'page';
    return path.startsWith('/repo/') ||
      path === '/explore' ||
      path === '/github'
      ? 'location'
      : null;
  });
  protected readonly machineLocation = computed(() => {
    const path = this.path();
    if (path === '/machines') return 'page';
    return path === '/connect' ? 'location' : null;
  });
  protected readonly loginParams = computed(() => {
    const path = this.path();
    if (path === '/login') return this.router.parseUrl(this.url()).queryParams;
    return path === '/' ? {} : { returnUrl: this.url() };
  });
  protected readonly status = this.auth.status;
  protected readonly userLabel = computed(() => {
    const user = this.auth.user();
    return user?.displayName || user?.email || 'Account';
  });
  protected readonly signingOut = signal(false);
  protected readonly signOutError = signal('');

  protected async back(): Promise<void> {
    if (this.outlet().canGoBack() && (await this.outlet().pop())) return;
    await this.router.navigateByUrl('/', { replaceUrl: true });
  }

  private closeMenu(): void {
    const menu = this.menu()?.nativeElement;
    if (menu) menu.open = false;
  }

  /** A link closes the menu too: its page may open only after a question. */
  protected closeOutside(event: Event): void {
    const menu = this.menu()?.nativeElement;
    if (!menu?.open) return;
    const path = event.composedPath();
    if (
      !path.includes(menu) ||
      path.some((target) => target instanceof HTMLAnchorElement)
    )
      this.closeMenu();
  }

  protected closeWithEscape(event: Event): void {
    if (this.menu()?.nativeElement.open) {
      this.closeMenu();
      this.menuButton()?.nativeElement.focus();
      event.preventDefault();
    }
  }

  protected async signOut(): Promise<void> {
    if (this.signingOut()) return;
    this.signingOut.set(true);
    this.signOutError.set('');
    clearFreshSignIn();
    try {
      await this.auth.signOut();
      await this.router.navigate(['/login'], { replaceUrl: true });
    } catch {
      this.signOutError.set('Sign-out did not finish. Please try again.');
    } finally {
      this.signingOut.set(false);
    }
  }
}
