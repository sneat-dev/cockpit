import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  inject,
  input,
  output,
  signal,
} from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { IonIcon } from '@ionic/angular/ion-icon';
import { isSignInCancelled, signInFailureFromError } from '@sneat/auth-core';
import { logoGithub } from 'ionicons/icons';
import { DeskAuthService } from './desk-auth.service';

@Component({
  selector: 'desk-github-sign-in',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [IonIcon, RouterLink],
  template: `
    <button type="button" (click)="signIn()" [disabled]="pending()">
      <ion-icon [icon]="githubIcon" aria-hidden="true" />
      {{ pending() ? 'Waiting for GitHub…' : 'Continue with GitHub' }}
    </button>
    @if (message()) {
      <div role="status" class="sign-in-feedback">
        <p>{{ message() }}</p>
        @if (errorCode()) {
          <small
            >Sign-in code: <code>{{ errorCode() }}</code></small
          >
        }
        @if (openAudit()) {
          <a
            routerLink="/login"
            [queryParams]="{ returnUrl: '/github', method: 'other' }"
          >
            Use another sign-in method
          </a>
        }
      </div>
    }
  `,
  styles: `
    .sign-in-feedback small,
    .sign-in-feedback a {
      display: block;
      margin-top: 0.4rem;
    }
    .sign-in-feedback a {
      color: inherit;
      text-decoration: underline;
    }
    :host {
      display: block;
    }
    button {
      display: inline-flex;
      align-items: center;
      justify-content: center;
      gap: 0.55rem;
      min-height: 46px;
      padding: 0.7rem 1.15rem;
      border: 1px solid transparent;
      border-radius: 0.55rem;
      background: #193d51;
      color: white;
      font: inherit;
      font-weight: 650;
      line-height: 1.3;
      cursor: pointer;
    }
    button:hover {
      background: #24556e;
    }
    button:focus-visible {
      outline: 3px solid #4679bd;
      outline-offset: 3px;
    }
    button:disabled {
      cursor: progress;
    }
    ion-icon {
      font-size: 1.2em;
    }
    p {
      margin: 0.6rem 0 0;
      max-width: 46ch;
    }
    @media (prefers-color-scheme: dark) {
      button {
        background: #b7e5df;
        color: #122831;
      }
      button:hover {
        background: #d3f4ef;
      }
      button:focus-visible {
        outline-color: #9ac8fc;
      }
    }
  `,
})
export class GitHubSignInComponent {
  private readonly destroyRef = inject(DestroyRef);
  private readonly auth = inject(DeskAuthService);
  private readonly router = inject(Router);
  // The login route already handles its return URL when auth state changes.
  readonly openAudit = input(true);
  readonly showOtherMethods = output<void>();
  protected readonly githubIcon = logoGithub;
  protected readonly pending = signal(false);
  protected readonly message = signal('');
  protected readonly errorCode = signal('');

  protected async signIn(): Promise<void> {
    if (this.pending()) return;
    this.pending.set(true);
    this.message.set('');
    this.errorCode.set('');
    const enteredFrom = this.router.url;
    const reminder = setTimeout(() => {
      this.message.set(
        'Still waiting for GitHub. If the window has already closed, you can choose another sign-in method.',
      );
    }, 30_000);
    const unregister = this.destroyRef.onDestroy(() => clearTimeout(reminder));
    try {
      await this.auth.signInWithGitHub();
      if (this.openAudit() && this.router.url === enteredFrom) {
        await this.router.navigateByUrl('/github');
      }
    } catch (error) {
      const failure = signInFailureFromError(error, 'github.com');
      const code = failure.code ?? '';
      if (/^auth\/[a-z0-9-]{1,70}$/.test(code)) this.errorCode.set(code);
      if (code === 'auth/account-exists-with-different-credential') {
        this.message.set(
          'Your email already belongs to a Sneat account. Sign in with the method you used before, then open the GitHub audit to connect GitHub.',
        );
        this.showOtherMethods.emit();
      } else {
        this.message.set(
          isSignInCancelled(error)
            ? 'The GitHub window closed before Cockpit received a sign-in result. Try again or choose another sign-in method.'
            : [failure.summary, ...failure.hints].join(' '),
        );
      }
    } finally {
      clearTimeout(reminder);
      if (!this.destroyRef.destroyed) unregister();
      this.pending.set(false);
    }
  }
}
