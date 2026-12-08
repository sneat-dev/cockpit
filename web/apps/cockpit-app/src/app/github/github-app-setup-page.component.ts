import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  inject,
  signal,
} from '@angular/core';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { CockpitAuthService } from '../auth/cockpit-auth.service';
import { GitHubAppInstallation, GitHubAppService } from './github-app.service';

@Component({
  selector: 'cockpit-github-app-setup-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [RouterLink],
  template: `
    <main class="setup-shell">
      <section class="setup-card" aria-labelledby="setup-heading">
        @if (state() === 'loading') {
          <span class="eyebrow">Sneat.dev GitHub App</span>
          <h1 id="setup-heading">Connecting your GitHub installation…</h1>
          <p class="subtitle" role="status">
            Verifying installation <code>#{{ installationId() }}</code> with
            GitHub and linking it to your Sneat account.
          </p>
        } @else if (state() === 'success' && linked(); as inst) {
          <span class="eyebrow success">Connected</span>
          <h1 id="setup-heading">
            Connected {{ inst.account_login }} via Sneat.dev GitHub App
          </h1>
          <p class="subtitle">
            @if (setupAction() === 'update') {
              Your repository selection for
              <strong>{{ inst.account_login }}</strong> has been updated.
            } @else {
              Your {{ inst.account_type.toLowerCase() }}
              <strong>{{ inst.account_login }}</strong> is now linked to Sneat
              Cockpit with 5,000+ req/hr API access and live webhook updates.
            }
          </p>
          <div class="actions">
            <a class="primary-btn" routerLink="/repositories">
              Open Repositories <span aria-hidden="true">→</span>
            </a>
            <a class="secondary-btn" routerLink="/">Go to Overview</a>
          </div>
        } @else {
          <span class="eyebrow error">Setup incomplete</span>
          <h1 id="setup-heading">Could not link GitHub App installation</h1>
          <p class="subtitle" role="alert">{{ errorMessage() }}</p>
          <div class="actions">
            @if (installationId()) {
              <button type="button" class="primary-btn" (click)="retry()">
                Retry
              </button>
            }
            <a
              class="secondary-btn"
              [href]="installUrl"
              target="_blank"
              rel="noopener noreferrer"
            >
              Open GitHub App settings
            </a>
            <a class="secondary-btn" routerLink="/repositories">
              Back to Repositories
            </a>
          </div>
        }
      </section>
    </main>
  `,
  styles: `
    :host {
      display: block;
      height: 100%;
      overflow-y: auto;
      background: var(--cockpit-surface);
      color: var(--cockpit-text);
      font: 1rem/1.5 system-ui, sans-serif;
    }

    .setup-shell {
      min-height: 100%;
      display: grid;
      place-items: center;
      padding: 2rem 1rem;
    }

    .setup-card {
      width: min(100%, 34rem);
      padding: 1.75rem;
      border-radius: 1rem;
      border: 1px solid var(--cockpit-border);
      background: var(--cockpit-surface-raised);
      display: grid;
      gap: 0.9rem;
    }

    .eyebrow {
      display: inline-flex;
      width: fit-content;
      padding: 0.16rem 0.6rem;
      border-radius: 999px;
      font-size: 0.74rem;
      font-weight: 700;
      text-transform: uppercase;
      letter-spacing: 0.04em;
      background: color-mix(in srgb, var(--cockpit-accent, #2563eb) 14%, transparent);
      color: var(--cockpit-accent, #2563eb);
    }

    .eyebrow.success {
      background: color-mix(in srgb, #16a34a 15%, transparent);
      color: #15803d;
    }

    .eyebrow.error {
      background: color-mix(in srgb, #dc2626 14%, transparent);
      color: #b91c1c;
    }

    h1,
    p {
      margin: 0;
    }

    h1 {
      font-size: 1.35rem;
      font-weight: 720;
      letter-spacing: -0.025em;
      line-height: 1.25;
    }

    .subtitle {
      font-size: 0.94rem;
      color: var(--cockpit-text-muted);
    }

    .actions {
      display: flex;
      flex-wrap: wrap;
      gap: 0.65rem;
      margin-top: 0.35rem;
    }

    .primary-btn,
    .secondary-btn {
      display: inline-flex;
      align-items: center;
      justify-content: center;
      gap: 0.4rem;
      min-height: 2.4rem;
      padding: 0.45rem 1rem;
      border-radius: 0.55rem;
      font: inherit;
      font-size: 0.9rem;
      font-weight: 640;
      text-decoration: none;
      cursor: pointer;
    }

    .primary-btn {
      border: 1px solid var(--cockpit-text);
      background: var(--cockpit-text);
      color: var(--cockpit-surface-raised);
    }

    .secondary-btn {
      border: 1px solid var(--cockpit-border);
      background: var(--cockpit-surface);
      color: var(--cockpit-text);
    }
  `,
})
export class GitHubAppSetupPageComponent {
  private readonly route = inject(ActivatedRoute);
  private readonly auth = inject(CockpitAuthService);
  private readonly githubApp = inject(GitHubAppService);

  protected readonly installUrl = this.githubApp.installUrl;
  protected readonly setupAction = computed(
    () => this.route.snapshot.queryParamMap.get('setup_action') ?? 'install',
  );
  protected readonly installationId = computed<number | null>(() => {
    const raw = this.route.snapshot.queryParamMap.get('installation_id');
    if (!raw || !/^\d+$/.test(raw.trim())) return null;
    const parsed = Number(raw.trim());
    return Number.isSafeInteger(parsed) && parsed > 0 ? parsed : null;
  });

  protected readonly state = signal<'loading' | 'success' | 'error'>('loading');
  protected readonly linked = signal<GitHubAppInstallation | null>(null);
  protected readonly errorMessage = signal('');
  private readonly attempt = signal(0);

  constructor() {
    effect((onCleanup) => {
      const uid = this.auth.user()?.uid;
      const instId = this.installationId();
      this.attempt();

      if (!instId) {
        this.state.set('error');
        this.errorMessage.set(
          'Missing or invalid installation_id from GitHub. Install or reconfigure the Sneat.dev GitHub App to continue.',
        );
        return;
      }
      if (!uid) {
        this.state.set('loading');
        return;
      }

      const controller = new AbortController();
      onCleanup(() => controller.abort());
      this.state.set('loading');
      this.errorMessage.set('');

      void this.githubApp
        .linkInstallation(uid, instId, controller.signal)
        .then((result) => {
          if (controller.signal.aborted) return;
          this.linked.set(result);
          this.state.set('success');
        })
        .catch((err: unknown) => {
          if (controller.signal.aborted) return;
          this.state.set('error');
          this.errorMessage.set(
            err instanceof Error
              ? err.message
              : 'Could not link the Sneat.dev GitHub App right now.',
          );
        });
    });
  }

  protected retry(): void {
    this.attempt.update((n) => n + 1);
  }
}
