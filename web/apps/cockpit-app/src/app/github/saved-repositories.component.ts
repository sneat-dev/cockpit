import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { RouterLink } from '@angular/router';
import { CockpitAuthService } from '../auth/cockpit-auth.service';
import { repositoryCommands } from '../explore/repository-navigation.service';
import { SavedRepositoriesService } from './saved-repositories.service';
import { SaveRepositoryButtonComponent } from './save-repository-button.component';

@Component({
  selector: 'cockpit-saved-repositories',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [RouterLink, SaveRepositoryButtonComponent],
  template: `
    <section aria-labelledby="saved-repositories-heading">
      <h2 id="saved-repositories-heading">Saved repositories</h2>
      @if (auth.status() === 'notAuthenticated') {
        <p>Repositories saved while signed out stay in this browser.</p>
      }
      @if (saved.pending()) {
        <p role="status">Changes saved on this device. Account sync pending.</p>
      }
      @if (saved.error()) {
        <p role="status">{{ saved.error() }}</p>
        <button type="button" (click)="saved.reload()">
          {{ saved.pending() ? 'Retry sync' : 'Reload saved repositories' }}
        </button>
      }
      @if (saved.loading()) {
        <p role="status">Loading saved repositories…</p>
      } @else if (saved.repositories().length) {
        <ul>
          @for (
            repo of saved.repositories();
            track repo.host + '/' + repo.org + '/' + repo.repo
          ) {
            <li>
              <a [routerLink]="repositoryCommands(repo)"
                >{{ repo.org }}/{{ repo.repo }}</a
              >
              <cockpit-save-repository-button
                [identity]="repo"
                [showError]="false"
                [describeRepository]="true"
              />
            </li>
          }
        </ul>
      } @else if (!saved.error()) {
        <p>
          Open a repository and choose <strong>Add to repositories</strong> to
          keep it here.
        </p>
      }
    </section>
  `,
  styles: `
    section {
      margin-block: 1.5rem;
      padding: 1rem 1.2rem;
      border: 1px solid var(--cockpit-border);
      border-radius: 0.75rem;
      background: var(--cockpit-surface-raised);
    }
    h2 {
      margin: 0 0 0.5rem;
      font-size: 1.25rem;
    }
    p {
      margin: 0.5rem 0;
    }
    ul {
      list-style: none;
      padding: 0;
      margin: 0;
    }
    li {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: 0.5rem 1rem;
      margin-block: 0.5rem;
    }
    a {
      color: var(--cockpit-link);
      overflow-wrap: anywhere;
    }
    button {
      color: var(--cockpit-link);
      background: transparent;
      padding: 0;
      text-decoration: underline;
      font: inherit;
    }
  `,
})
export class SavedRepositoriesComponent {
  protected readonly auth = inject(CockpitAuthService);
  protected readonly saved = inject(SavedRepositoriesService);
  protected readonly repositoryCommands = repositoryCommands;
}
