import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { RouterLink } from '@angular/router';

/**
 * Asks to confirm installations that were linked before GitHub sign-in was
 * required, or says that they are paused while the server has linking off.
 */
@Component({
  selector: 'cockpit-github-app-confirm-access',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [RouterLink],
  template: `
    @if (!linkingOn() && installationIds().length > 0) {
      <p class="confirm" data-testid="github-app-links-paused">
        Repositories from your connected GitHub App are paused while we improve
        access checks. Public repositories still work.
      </p>
    }
    @for (id of linkingOn() ? installationIds() : []; track id) {
      <p class="confirm" data-testid="github-app-confirm-access">
        <span>
          Confirm on GitHub that you can access installation
          <code>#{{ id }}</code> to see its repositories again.
        </span>
        <a
          routerLink="/github-app/setup"
          [queryParams]="{ installation_id: id }"
        >
          Confirm access <span aria-hidden="true">→</span>
        </a>
      </p>
    }
  `,
  styles: `
    .confirm {
      display: flex;
      flex-wrap: wrap;
      justify-content: space-between;
      gap: 0.4rem 1rem;
      margin: 0 0 0.75rem;
      padding: 0.75rem 0.95rem;
      border-radius: 0.65rem;
      background: var(--cockpit-surface);
      color: var(--cockpit-text);
      font-size: 0.9rem;
    }

    a {
      color: var(--accent);
      font-weight: 640;
    }
  `,
})
export class GitHubAppConfirmAccessComponent {
  readonly installationIds = input<readonly number[]>([]);
  readonly linkingOn = input(false);
}
