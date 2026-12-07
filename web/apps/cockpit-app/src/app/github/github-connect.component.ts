import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  computed,
  inject,
  linkedSignal,
  output,
} from '@angular/core';
import { isSignInCancelled } from '@sneat/auth-core';
import { CockpitAuthService } from '../auth/cockpit-auth.service';

@Component({
  selector: 'cockpit-github-connect',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <p>
      Connect GitHub to your current Sneat account to choose your repositories
      and organizations.
    </p>
    <button type="button" (click)="connect()" [disabled]="pending()">
      {{ pending() ? 'Waiting for GitHub…' : 'Connect GitHub' }}
    </button>
    <div role="status" aria-atomic="true">
      @if (message()) {
        <p>{{ message() }}</p>
        @if (errorCode()) {
          <small
            >Connection code <code>{{ errorCode() }}</code></small
          >
        }
      }
    </div>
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
  private readonly auth = inject(CockpitAuthService);
  private readonly destroyRef = inject(DestroyRef);
  readonly connected = output<string>();
  private readonly uid = computed(() => this.auth.user()?.uid);
  protected readonly pending = linkedSignal({
    source: this.uid,
    computation: () => false,
  });
  protected readonly message = linkedSignal({
    source: this.uid,
    computation: () => '',
  });

  protected readonly errorCode = linkedSignal({
    source: this.uid,
    computation: () => '',
  });

  protected async connect(): Promise<void> {
    const uid = this.uid();
    if (!uid || this.pending()) return;
    this.pending.set(true);
    this.message.set('Confirm the connection in the GitHub window.');
    this.errorCode.set('');
    const reminder = setTimeout(() => {
      if (this.uid() === uid) {
        this.message.set(
          'Still waiting for GitHub. If the window closed and this message stays here, reload Cockpit and check whether GitHub is connected before trying again.',
        );
      }
    }, 15_000);
    const unregister = this.destroyRef.onDestroy(() => clearTimeout(reminder));
    try {
      await this.auth.linkGitHub();
      if (this.uid() === uid && !this.destroyRef.destroyed)
        this.connected.emit(uid);
    } catch (error) {
      if (this.uid() === uid) {
        const code =
          error && typeof error === 'object' && 'code' in error
            ? error.code
            : undefined;
        if (typeof code === 'string' && /^auth\/[a-z0-9-]{1,70}$/.test(code))
          this.errorCode.set(code);
        this.message.set(linkFailureMessage(error, code));
      }
    } finally {
      clearTimeout(reminder);
      if (!this.destroyRef.destroyed) unregister();
      if (this.uid() === uid) this.pending.set(false);
    }
  }
}

function linkFailureMessage(error: unknown, code: unknown): string {
  if (isSignInCancelled(error))
    return 'Connection cancelled. You can try again.';
  switch (code) {
    case 'auth/credential-already-in-use':
    case 'auth/email-already-in-use':
    case 'auth/account-exists-with-different-credential':
      return 'That GitHub identity or email is already in use by another Sneat account. Choose a different GitHub account or sign in to the existing Sneat account.';
    case 'auth/provider-already-linked':
      return 'GitHub is already connected to this account. Reload Cockpit to refresh the repository picker.';
    case 'auth/user-token-expired':
      return 'Your Sneat session expired. Sign in again, then reconnect GitHub.';
    case 'auth/popup-blocked':
      return 'Allow pop-ups for Cockpit and select Connect GitHub again.';
    default:
      return 'Cockpit could not confirm the GitHub connection. Try again.';
  }
}
