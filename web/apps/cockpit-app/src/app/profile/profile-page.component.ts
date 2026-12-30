import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  resource,
  signal,
} from '@angular/core';
import { GitHubAppConfirmAccessComponent } from '../github/github-app-confirm-access.component';
import { Router, RouterLink } from '@angular/router';
import {
  CockpitAuthService,
  clearFreshSignIn,
} from '../auth/cockpit-auth.service';
import {
  GitHubAppInstallation,
  GitHubAppService,
} from '../github/github-app.service';
import { GitHubAuditService } from '../github/github-audit.service';
import { GitHubConnectComponent } from '../github/github-connect.component';
import {
  CockpitThemeService,
  ThemeChoice,
} from '../shared/cockpit-theme.service';

@Component({
  selector: 'cockpit-profile-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    RouterLink,
    GitHubConnectComponent,
    GitHubAppConfirmAccessComponent,
  ],
  template: `
    <main class="profile page-width">
      <header class="profile-header">
        <h1>Profile &amp; settings</h1>
        <p class="profile-subtitle">
          Your Sneat account identity, linked providers, and Cockpit
          preferences.
        </p>
      </header>

      @if (user(); as current) {
        <div class="profile-grid">
          <section class="panel" aria-labelledby="account-heading">
            <h2 id="account-heading">Account</h2>
            <dl class="detail-list">
              <div>
                <dt>Name</dt>
                <dd>{{ current.displayName || 'Not set' }}</dd>
              </div>
              <div>
                <dt>Email</dt>
                <dd>{{ current.email || 'Not set' }}</dd>
              </div>
              <div>
                <dt>Sneat User ID</dt>
                <dd>
                  <code>{{ current.uid }}</code>
                </dd>
              </div>
            </dl>
          </section>

          <section class="panel" aria-labelledby="providers-heading">
            <h2 id="providers-heading">Connected providers</h2>
            <div class="provider-row">
              <div>
                <h3>GitHub</h3>
                @if (current.githubId) {
                  <p class="muted">
                    Connected · ID <code>{{ current.githubId }}</code>
                    @if (githubAccount.hasValue()) {
                      · <strong>{{ githubAccount.value().login }}</strong>
                    }
                  </p>
                } @else {
                  <p class="muted">Not linked to this Sneat account.</p>
                }
              </div>
              @if (current.githubId) {
                <a class="secondary-action" routerLink="/repositories">
                  View repositories
                </a>
              }
            </div>
            @if (!current.githubId) {
              <cockpit-github-connect />
            }
            <hr class="provider-divider" />
            <cockpit-github-app-confirm-access
              [installationIds]="unverifiedInstallationIds()"
              [linkingOn]="linkingOn()"
            />
            <div class="provider-row">
              <div>
                <h3>Sneat.dev GitHub App</h3>
                @if (linkedInstallations().length > 0) {
                  <p class="muted">
                    Installed on
                    @for (
                      inst of linkedInstallations();
                      track inst.installation_id;
                      let last = $last
                    ) {
                      <strong>{{ inst.account_login }}</strong>{{
                        last ? '' : ', '
                      }}
                    }
                  </p>
                } @else {
                  <p class="muted">
                    Not installed yet. Install to unlock private repos, 5,000+
                    req/hr, and live CodeGrapher indexing.
                  </p>
                }
              </div>
              <a
                class="secondary-action"
                [href]="installUrl"
                target="_blank"
                rel="noopener noreferrer"
              >
                {{
                  linkedInstallations().length > 0
                    ? 'Manage on GitHub'
                    : 'Install Sneat.dev GitHub App'
                }}
              </a>
            </div>
          </section>

          <section class="panel" aria-labelledby="appearance-heading">
            <h2 id="appearance-heading">Appearance</h2>
            <p class="muted">
              Choose how Sneat Cockpit looks on this device and across your
              account.
            </p>
            <div class="theme-options" role="group" aria-label="Color theme">
              @for (option of themeOptions; track option.value) {
                <button
                  type="button"
                  class="theme-option"
                  [attr.aria-pressed]="theme.choice() === option.value"
                  (click)="theme.set(option.value)"
                >
                  <span aria-hidden="true">{{ option.icon }}</span>
                  <span>{{ option.label }}</span>
                </button>
              }
            </div>
          </section>

          <section class="panel" aria-labelledby="session-heading">
            <h2 id="session-heading">Session &amp; cache</h2>
            <div class="session-actions">
              <button
                type="button"
                class="secondary-action"
                (click)="clearGitHubCache()"
              >
                Clear GitHub cache
              </button>
              <button
                type="button"
                class="secondary-action danger-btn"
                [disabled]="signingOut()"
                (click)="signOut()"
              >
                {{ signingOut() ? 'Signing out…' : 'Sign out' }}
              </button>
            </div>
            @if (cacheNotice()) {
              <p class="muted" role="status">{{ cacheNotice() }}</p>
            }
          </section>
        </div>
      } @else {
        <p class="muted" role="status">Loading profile…</p>
      }
    </main>
  `,
  styles: `
    :host {
      display: block;
      height: 100%;
      overflow-y: auto;
      background: var(--cockpit-surface);
      color: var(--cockpit-text);
      font: 1rem/1.5 var(--body);
    }
    .profile {
      box-sizing: border-box;
      width: min(100%, var(--cockpit-shell-max-width, 88rem));
      margin-inline: auto;
      padding: clamp(1.25rem, 3vw, 2rem)
        var(--cockpit-shell-gutter, clamp(1rem, 3vw, 2.5rem)) 3.5rem;
      display: grid;
      gap: 1.25rem;
    }
    h1,
    h2,
    h3,
    p,
    dl {
      margin: 0;
    }
    .profile-header h1 {
      font-size: clamp(1.7rem, 3vw, 2.2rem);
      letter-spacing: -0.03em;
      font-weight: 720;
    }
    .profile-subtitle,
    .muted {
      color: var(--cockpit-text-muted);
      font-size: 0.9rem;
      margin-top: 0.25rem;
    }
    .profile-grid {
      display: grid;
      grid-template-columns: repeat(2, minmax(0, 1fr));
      gap: 1.25rem;
      align-items: start;
    }
    .panel {
      background: var(--cockpit-surface-raised);
      border: none;
      border-radius: 0.85rem;
      padding: 1.25rem;
      display: grid;
      gap: 0.85rem;
    }
    .panel h2 {
      font-size: 1.1rem;
      font-weight: 680;
    }
    .detail-list {
      display: grid;
      gap: 0.7rem;
    }
    .detail-list dt {
      font-size: 0.78rem;
      font-weight: 650;
      text-transform: uppercase;
      letter-spacing: 0.04em;
      color: var(--cockpit-text-muted);
    }
    .detail-list dd {
      margin: 0.15rem 0 0;
      font-size: 0.95rem;
      overflow-wrap: anywhere;
    }
    .provider-row {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      justify-content: space-between;
      gap: 0.75rem;
    }
    .provider-row h3 {
      font-size: 0.98rem;
      font-weight: 650;
    }
    .provider-divider {
      border: 0;
      border-top: 1px solid var(--cockpit-border);
      margin: 0.25rem 0;
    }
    .theme-options,
    .session-actions {
      display: flex;
      flex-wrap: wrap;
      gap: 0.55rem;
    }
    .theme-option,
    .secondary-action {
      display: inline-flex;
      align-items: center;
      gap: 0.45rem;
      min-height: 2.25rem;
      padding: 0.4rem 0.85rem;
      border-radius: 0.5rem;
      border: none;
      background: var(--cockpit-surface);
      color: var(--cockpit-text);
      font: inherit;
      font-size: 0.88rem;
      font-weight: 600;
      text-decoration: none;
      cursor: pointer;
    }
    .theme-option[aria-pressed='true'] {
      background: var(--cockpit-text);
      color: var(--cockpit-surface-raised);
    }
    .danger-btn:hover {
      background: color-mix(in srgb, var(--error) 10%, var(--paper));
      color: var(--error);
    }
    @media (max-width: 760px) {
      .profile-grid {
        grid-template-columns: 1fr;
      }
    }
  `,
})
export class ProfilePageComponent {
  private readonly auth = inject(CockpitAuthService);
  private readonly github = inject(GitHubAuditService);
  private readonly githubApp = inject(GitHubAppService);
  private readonly router = inject(Router);
  protected readonly theme = inject(CockpitThemeService);

  protected readonly installUrl = this.githubApp.installUrl;
  protected readonly user = this.auth.user;
  protected readonly githubId = computed(() => this.user()?.githubId);
  protected readonly githubAccount = resource({
    params: this.githubId,
    loader: ({ params, abortSignal }) =>
      this.github.account(params, abortSignal),
  });
  protected readonly appInstallations = resource({
    params: () => this.user()?.uid,
    loader: ({ params, abortSignal }) =>
      this.githubApp.listInstallations(params, abortSignal),
  });
  protected readonly linkedInstallations = computed<
    readonly GitHubAppInstallation[]
  >(() =>
    this.appInstallations.hasValue()
      ? this.appInstallations.value().installations
      : [],
  );
  protected readonly unverifiedInstallationIds = computed(() =>
    this.appInstallations.hasValue()
      ? (this.appInstallations.value().unverifiedInstallationIds ?? [])
      : [],
  );
  protected readonly linkingOn = computed(() =>
    this.appInstallations.hasValue()
      ? !!this.appInstallations.value().oauthClientId
      : false,
  );
  protected readonly signingOut = signal(false);
  protected readonly cacheNotice = signal('');

  protected readonly themeOptions: ReadonlyArray<{
    value: ThemeChoice;
    label: string;
    icon: string;
  }> = [
    { value: 'light', label: 'Light', icon: '☀️' },
    { value: 'dark', label: 'Dark', icon: '🌙' },
    { value: 'system', label: 'System', icon: '💻' },
  ];

  protected clearGitHubCache(): void {
    try {
      const storage = globalThis.localStorage;
      if (storage) {
        const toRemove: string[] = [];
        for (let i = 0; i < storage.length; i++) {
          const key = storage.key(i);
          if (key?.startsWith('sneat.cockpit.gh.v1:')) toRemove.push(key);
        }
        for (const key of toRemove) storage.removeItem(key);
      }
      this.cacheNotice.set('GitHub cache cleared.');
    } catch {
      this.cacheNotice.set('Browser storage is unavailable.');
    }
  }

  protected async signOut(): Promise<void> {
    if (this.signingOut()) return;
    this.signingOut.set(true);
    clearFreshSignIn();
    try {
      await this.auth.signOut();
      await this.router.navigate(['/login'], { replaceUrl: true });
    } finally {
      this.signingOut.set(false);
    }
  }
}
