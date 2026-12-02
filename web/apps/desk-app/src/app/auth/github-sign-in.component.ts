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
    <div role="status" aria-atomic="true" class="sign-in-feedback">
      @if (message()) {
        <div class="notice" [class.notice-action]="recoveryRequired()">
          @if (recoveryRequired()) {
            <strong>Sign in to your existing Sneat account</strong>
            @if (recoveryEmail(); as email) {
              <p class="recovery-email">
                Email to use <b>{{ email }}</b>
              </p>
            }
          }
          <p>{{ message() }}</p>
          @if (errorCode()) {
            <small
              >Sign-in code <code>{{ errorCode() }}</code></small
            >
          }
        </div>
      }
    </div>
    @if (offerRecovery() && openAudit()) {
      <a
        class="recovery-link"
        routerLink="/login"
        [queryParams]="{
          returnUrl: '/github',
          method: 'other',
          githubRecovery: recoveryRequired() ? '1' : null,
        }"
      >
        {{
          recoveryRequired()
            ? 'Sign in to your existing account'
            : 'Use another sign-in method'
        }}
      </a>
    }
  `,
  styles: `
    .notice {
      max-width: 46ch;
      margin-top: 0.75rem;
    }
    .notice-action {
      border-inline-start: 3px solid currentColor;
      padding-inline-start: 0.8rem;
    }
    .notice p {
      margin: 0;
    }
    .recovery-email {
      overflow-wrap: anywhere;
    }
    .sign-in-feedback small,
    .recovery-link {
      display: block;
      margin-top: 0.4rem;
    }
    .recovery-link {
      width: fit-content;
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
  protected readonly recoveryRequired = signal(false);
  protected readonly recoveryEmail = signal('');
  protected readonly offerRecovery = signal(false);

  protected async signIn(): Promise<void> {
    if (this.pending()) return;
    this.pending.set(true);
    this.message.set('Finish signing in in the GitHub window.');
    this.recoveryRequired.set(false);
    this.recoveryEmail.set('');
    this.offerRecovery.set(false);
    this.errorCode.set('');
    const enteredFrom = this.router.url;
    const reminder = setTimeout(() => {
      this.offerRecovery.set(true);
      this.message.set(
        'Still waiting for GitHub. If the window has already closed, you can choose another sign-in method.',
      );
    }, 15_000);
    const unregister = this.destroyRef.onDestroy(() => clearTimeout(reminder));
    try {
      await this.auth.signInWithGitHub();
      this.offerRecovery.set(false);
      this.message.set('GitHub sign-in complete. Opening Cockpit…');
      if (this.openAudit() && this.router.url === enteredFrom) {
        await this.router.navigateByUrl('/github');
      }
    } catch (error) {
      this.offerRecovery.set(true);
      const failure = signInFailureFromError(error, 'github.com');
      const code = failure.code ?? '';
      if (/^auth\/[a-z0-9-]{1,70}$/.test(code)) this.errorCode.set(code);
      if (code === 'auth/account-exists-with-different-credential') {
        this.recoveryRequired.set(true);
        const email = (error as { customData?: { email?: unknown } })
          ?.customData?.email;
        if (typeof email === 'string' && /^[^\s@]+@[^\s@]+$/.test(email)) {
          this.recoveryEmail.set(email);
        }
        this.message.set(
          'GitHub uses the same email as an existing Sneat account. Use your usual sign-in method, such as Google. In the repository picker, select Connect GitHub if prompted.',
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
