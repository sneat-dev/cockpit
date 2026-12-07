import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  input,
  signal,
} from '@angular/core';
import type { RepositoryIdentity } from '../explore/repository-navigation.service';
import { SavedRepositoriesService } from './saved-repositories.service';

@Component({
  selector: 'cockpit-save-repository-button',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <button
      type="button"
      [disabled]="saved.loading() || saved.busy()"
      [attr.aria-label]="
        describeRepository()
          ? action() + ' ' + identity().org + '/' + identity().repo
          : null
      "
      (click)="toggle()"
    >
      {{ action() }}
    </button>
    @if (showError() && attempted() && saved.pending()) {
      <p role="status">Changes saved on this device. Account sync pending.</p>
    }
    @if (showError() && attempted() && saved.error()) {
      <p role="status">{{ saved.error() }}</p>
    }
  `,
  styles: `
    button {
      min-height: 2.75rem;
      padding: 0.4rem 0.75rem;
      border: 1px solid var(--cockpit-border);
      border-radius: 0.5rem;
      background: var(--cockpit-surface-raised);
      color: var(--cockpit-text);
      font: inherit;
      cursor: pointer;
    }
    button:disabled {
      opacity: 0.65;
      cursor: wait;
    }
    button:focus-visible {
      outline: 2px solid var(--cockpit-focus);
      outline-offset: 3px;
    }
    p {
      margin: 0.35rem 0 0;
    }
  `,
})
export class SaveRepositoryButtonComponent {
  protected readonly saved = inject(SavedRepositoriesService);
  readonly identity = input.required<RepositoryIdentity>();
  readonly showError = input(true);
  readonly describeRepository = input(false);
  protected readonly attempted = signal(false);
  protected readonly isSaved = computed(() =>
    this.saved.isSaved(this.identity()),
  );
  protected readonly action = computed(() =>
    this.isSaved() ? 'Remove from repositories' : 'Add to repositories',
  );

  protected toggle(): void {
    this.attempted.set(true);
    const identity = this.identity();
    if (this.isSaved()) void this.saved.remove(identity);
    else void this.saved.add(identity);
  }
}
