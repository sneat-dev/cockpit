import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  linkedSignal,
} from '@angular/core';
import { isSignInCancelled } from '@sneat/auth-core';
import { DeskAuthService } from '../auth/desk-auth.service';

@Component({
  selector: 'desk-github-connect',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <p>
      Connect GitHub to your current Sneat account to choose your repositories
      and organizations.
    </p>
    <button type="button" (click)="connect()" [disabled]="pending()">
      {{ pending() ? 'Waiting for GitHub…' : 'Connect GitHub' }}
    </button>
    <p aria-live="polite">{{ message() }}</p>
  `,
  styles: `
    button {
      background: var(--ion-text-color);
      color: var(--ion-background-color);
      padding: 0.65rem 1rem;
      border-radius: 0.4rem;
      font: inherit;
      font-weight: 600;
      cursor: pointer;
    }
    button:disabled {
      cursor: progress;
    }
    button:focus-visible {
      outline: 2px solid currentColor;
      outline-offset: -4px;
    }
  `,
})
export class GitHubConnectComponent {
  private readonly auth = inject(DeskAuthService);
  private readonly uid = computed(() => this.auth.user()?.uid);
  protected readonly pending = linkedSignal({
    source: this.uid,
    computation: () => false,
  });
  protected readonly message = linkedSignal({
    source: this.uid,
    computation: () => '',
  });

  protected async connect(): Promise<void> {
    const uid = this.uid();
    if (!uid || this.pending()) return;
    this.pending.set(true);
    this.message.set('');
    try {
      await this.auth.linkGitHub();
    } catch (error) {
      if (this.uid() === uid) this.message.set(linkFailureMessage(error));
    } finally {
      if (this.uid() === uid) this.pending.set(false);
    }
  }
}

function linkFailureMessage(error: unknown): string {
  if (isSignInCancelled(error))
    return 'Connection cancelled. You can try again.';
  const code =
    error && typeof error === 'object' && 'code' in error
      ? error.code
      : undefined;
  switch (code) {
    case 'auth/credential-already-in-use':
    case 'auth/email-already-in-use':
    case 'auth/account-exists-with-different-credential':
      return 'That GitHub identity or email is already in use by another Sneat account. Choose a different GitHub account or sign in to the existing Sneat account.';
    case 'auth/popup-blocked':
      return 'Allow pop-ups for Cockpit and select Connect GitHub again.';
    default:
      return 'Cockpit could not confirm the GitHub connection. Try again.';
  }
}
