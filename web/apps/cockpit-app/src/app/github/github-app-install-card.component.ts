import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  input,
} from '@angular/core';
import { GitHubAppInstallation, GitHubAppService } from './github-app.service';

@Component({
  selector: 'cockpit-github-app-install-card',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (hasInstallations()) {
      <section
        class="connected-bar"
        aria-label="Sneat.dev GitHub App status"
        data-testid="github-app-connected-bar"
      >
        <div class="connected-info">
          <span class="status-dot" aria-hidden="true"></span>
          <span class="connected-label">Sneat.dev GitHub App connected</span>
          <span class="org-chips">
            @for (inst of installations(); track inst.installation_id) {
              <span class="org-chip" [class.suspended]="inst.suspended">
                {{ inst.account_login }}{{ inst.suspended ? ' (suspended)' : '' }}
              </span>
            }
          </span>
        </div>
        <a
          class="manage-link"
          [href]="installUrl"
          target="_blank"
          rel="noopener noreferrer"
        >
          Manage repositories or add an organization
          <span aria-hidden="true">→</span>
        </a>
      </section>
    } @else if (compact()) {
      <section
        class="install-card compact"
        aria-labelledby="gh-app-compact-heading"
        data-testid="github-app-install-card-compact"
      >
        <div class="compact-head">
          <span class="app-badge" aria-hidden="true">GitHub App</span>
          <h3 id="gh-app-compact-heading">Install the Sneat.dev GitHub App</h3>
          <p class="compact-copy">
            Unlock public &amp; private repos with 5,000+ req/hr, live
            CodeGrapher indexing, and real-time PR &amp; check alerts.
          </p>
        </div>
        <div class="compact-actions">
          <a
            class="primary-cta"
            [href]="installUrl"
            target="_blank"
            rel="noopener noreferrer"
          >
            Install Sneat.dev GitHub App <span aria-hidden="true">→</span>
          </a>
          <span class="trust-note">
            Read-only access · You choose which orgs and repos to share.
          </span>
        </div>
      </section>
    } @else {
      <section
        class="install-card"
        aria-labelledby="gh-app-install-heading"
        data-testid="github-app-install-card"
      >
        <div class="card-header">
          <div>
            <span class="app-badge">Recommended · GitHub App</span>
            <h2 id="gh-app-install-heading">
              Install the Sneat.dev GitHub App
            </h2>
            <p class="lead">
              Connect your GitHub organizations and repositories to unlock the
              full Sneat Dev workflow:
            </p>
          </div>
          <a
            class="primary-cta"
            [href]="installUrl"
            target="_blank"
            rel="noopener noreferrer"
          >
            Install Sneat.dev GitHub App <span aria-hidden="true">→</span>
          </a>
        </div>

        <ul class="benefits-grid">
          <li class="benefit-item">
            <span class="benefit-icon" aria-hidden="true">◈</span>
            <div>
              <strong>All your repositories by org</strong>
              <p>
                Public and private repos with 5,000+ req/hr (no anonymous rate
                limits).
              </p>
            </div>
          </li>
          <li class="benefit-item">
            <span class="benefit-icon" aria-hidden="true">⎇</span>
            <div>
              <strong>Dependency &amp; branch analysis</strong>
              <p>
                Track ahead/behind status, open PRs, and cross-repo
                dependencies.
              </p>
            </div>
          </li>
          <li class="benefit-item">
            <span class="benefit-icon" aria-hidden="true">◎</span>
            <div>
              <strong>Live CodeGrapher code graphs</strong>
              <p>
                Automatically indexed on push so you can explore architecture
                visually.
              </p>
            </div>
          </li>
          <li class="benefit-item">
            <span class="benefit-icon" aria-hidden="true">✓</span>
            <div>
              <strong>Specs Core &amp; Needs attention</strong>
              <p>
                Real-time alerts for failing checks, PR reviews, and spec
                changes.
              </p>
            </div>
          </li>
        </ul>

        <footer class="card-footer">
          <span class="trust-pill">
            <span class="shield-dot" aria-hidden="true"></span>
            Read-only access · You choose which organizations and repositories
            to share.
          </span>
        </footer>
      </section>
    }
  `,
  styles: `
    :host {
      display: block;
    }

    .install-card {
      position: relative;
      display: grid;
      gap: 1rem;
      padding: 1.25rem 1.35rem;
      border-radius: 0.9rem;
      border: 1px solid
        color-mix(in srgb, var(--cockpit-accent, #2563eb) 32%, var(--cockpit-border));
      background: linear-gradient(
        135deg,
        color-mix(in srgb, var(--cockpit-accent, #2563eb) 7%, var(--cockpit-surface-raised)),
        var(--cockpit-surface-raised) 65%
      );
      color: var(--cockpit-text);
    }

    .install-card.compact {
      padding: 0.95rem 1.05rem;
      gap: 0.75rem;
    }

    .card-header {
      display: flex;
      flex-wrap: wrap;
      align-items: flex-start;
      justify-content: space-between;
      gap: 0.9rem 1.25rem;
    }

    .app-badge {
      display: inline-flex;
      align-items: center;
      padding: 0.16rem 0.55rem;
      border-radius: 999px;
      font-size: 0.72rem;
      font-weight: 700;
      letter-spacing: 0.03em;
      text-transform: uppercase;
      color: var(--cockpit-accent, #2563eb);
      background: color-mix(in srgb, var(--cockpit-accent, #2563eb) 13%, transparent);
      margin-bottom: 0.45rem;
    }

    h2,
    h3,
    p {
      margin: 0;
    }

    h2 {
      font-size: 1.15rem;
      font-weight: 720;
      letter-spacing: -0.02em;
      line-height: 1.25;
    }

    h3 {
      font-size: 0.98rem;
      font-weight: 700;
      letter-spacing: -0.015em;
    }

    .lead,
    .compact-copy {
      margin-top: 0.3rem;
      font-size: 0.9rem;
      color: var(--cockpit-text-muted);
      line-height: 1.45;
    }

    .compact-copy {
      font-size: 0.85rem;
    }

    .primary-cta {
      display: inline-flex;
      align-items: center;
      justify-content: center;
      gap: 0.45rem;
      min-height: 2.4rem;
      padding: 0.5rem 1.05rem;
      border-radius: 0.55rem;
      background: var(--cockpit-text);
      color: var(--cockpit-surface-raised);
      font-size: 0.9rem;
      font-weight: 650;
      text-decoration: none;
      white-space: nowrap;
      transition: opacity 0.15s ease, transform 0.15s ease;
    }

    .primary-cta:hover {
      opacity: 0.9;
    }

    .benefits-grid {
      list-style: none;
      margin: 0;
      padding: 0;
      display: grid;
      grid-template-columns: repeat(2, minmax(0, 1fr));
      gap: 0.7rem 1.1rem;
    }

    .benefit-item {
      display: flex;
      align-items: flex-start;
      gap: 0.6rem;
      padding: 0.65rem 0.75rem;
      border-radius: 0.65rem;
      border: 1px solid var(--cockpit-border);
      background: color-mix(in srgb, var(--cockpit-surface) 75%, transparent);
    }

    .benefit-icon {
      flex: none;
      display: inline-grid;
      place-items: center;
      width: 1.55rem;
      height: 1.55rem;
      border-radius: 0.4rem;
      font-size: 0.85rem;
      font-weight: 700;
      color: var(--cockpit-accent, #2563eb);
      background: color-mix(in srgb, var(--cockpit-accent, #2563eb) 12%, transparent);
    }

    .benefit-item strong {
      display: block;
      font-size: 0.88rem;
      font-weight: 660;
      line-height: 1.3;
    }

    .benefit-item p {
      margin-top: 0.18rem;
      font-size: 0.82rem;
      color: var(--cockpit-text-muted);
      line-height: 1.4;
    }

    .card-footer,
    .compact-actions {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      justify-content: space-between;
      gap: 0.6rem 0.9rem;
    }

    .trust-pill {
      display: inline-flex;
      align-items: center;
      gap: 0.45rem;
      font-size: 0.82rem;
      color: var(--cockpit-text-muted);
    }

    .trust-note {
      font-size: 0.78rem;
      color: var(--cockpit-text-muted);
    }

    .shield-dot,
    .status-dot {
      width: 0.5rem;
      height: 0.5rem;
      border-radius: 999px;
      background: #16a34a;
      flex: none;
    }

    .connected-bar {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      justify-content: space-between;
      gap: 0.65rem 1rem;
      padding: 0.65rem 0.95rem;
      border-radius: 0.7rem;
      border: 1px solid var(--cockpit-border);
      background: var(--cockpit-surface-raised);
      font-size: 0.86rem;
    }

    .connected-info {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: 0.5rem;
    }

    .connected-label {
      font-weight: 640;
      color: var(--cockpit-text);
    }

    .org-chips {
      display: inline-flex;
      flex-wrap: wrap;
      gap: 0.35rem;
    }

    .org-chip {
      padding: 0.12rem 0.5rem;
      border-radius: 999px;
      border: 1px solid var(--cockpit-border);
      background: var(--cockpit-surface);
      font-size: 0.78rem;
      font-weight: 600;
      color: var(--cockpit-text);
    }

    .org-chip.suspended {
      opacity: 0.65;
    }

    .manage-link {
      color: var(--cockpit-accent, #2563eb);
      font-weight: 620;
      text-decoration: none;
      white-space: nowrap;
    }

    .manage-link:hover {
      text-decoration: underline;
    }

    @media (max-width: 720px) {
      .benefits-grid {
        grid-template-columns: 1fr;
      }
    }
  `,
})
export class GitHubAppInstallCardComponent {
  private readonly githubApp = inject(GitHubAppService);

  readonly compact = input(false);
  readonly installations = input<readonly GitHubAppInstallation[]>([]);

  protected readonly installUrl = this.githubApp.installUrl;
  protected readonly hasInstallations = computed(
    () => this.installations().length > 0,
  );
}
