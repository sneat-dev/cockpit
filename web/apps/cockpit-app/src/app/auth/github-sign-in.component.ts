import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  ElementRef,
  Injector,
  afterNextRender,
  inject,
  input,
  output,
  signal,
  viewChild,
} from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { IonIcon } from '@ionic/angular/ion-icon';
import { isSignInCancelled, signInFailureFromError } from '@sneat/auth-core';
import { logoGithub } from 'ionicons/icons';
import { CockpitAuthService } from './cockpit-auth.service';

@Component({
  selector: 'cockpit-github-sign-in',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [IonIcon, RouterLink],
  template: `
    @if (recoveryRequired()) {
      <section class="recovery-card" aria-labelledby="github-recovery-heading">
        <h2 #recoveryHeading id="github-recovery-heading" tabindex="-1">
          Sign in to your existing Sneat account
        </h2>
        @if (recoveryEmail(); as email) {
          <p class="recovery-email">
            Email to use <b>{{ email }}</b>
          </p>
        }
        <p>{{ message() }}</p>
        <div class="recovery-actions">
          @if (openAudit()) {
            <a
              class="primary"
              routerLink="/login"
              [queryParams]="{
                returnUrl: '/repositories',
                method: 'other',
                githubRecovery: '1',
              }"
            >
              Sign in to your existing account
            </a>
          } @else {
            <button
              type="button"
              class="primary"
              (click)="showOtherMethods.emit(true)"
            >
              Choose a sign-in method
            </button>
          }
          <button type="button" class="secondary" (click)="signIn()">
            Retry after switching GitHub accounts
          </button>
        </div>
        <small
          >Sign-in code <code>{{ errorCode() }}</code></small
        >
      </section>
    } @else {
      <button
        type="button"
        class="primary"
        (click)="signIn()"
        [disabled]="pending()"
      >
        <ion-icon [icon]="githubIcon" aria-hidden="true" />
        {{ pending() ? 'Waiting for GitHub…' : 'Continue with GitHub' }}
      </button>
    }
    <div role="status" aria-atomic="true" class="sign-in-feedback">
      @if (message() && !recoveryRequired()) {
        <p>{{ message() }}</p>
        @if (errorCode()) {
          <small
            >Sign-in code <code>{{ errorCode() }}</code></small
          >
        }
      }
    </div>
    @if (offerRecovery() && openAudit() && !recoveryRequired()) {
      <a
        class="recovery-link"
        routerLink="/login"
        [queryParams]="{ returnUrl: '/repositories', method: 'other' }"
      >
        Use another sign-in method
      </a>
    }
  `,
  styles: `
    .recovery-card {
      max-width: 32rem;
      padding: clamp(0.9rem, 3vw, 1.4rem);
      border: 1px solid #827648;
      border-inline-start-width: 5px;
      border-radius: 0.65rem;
      background: #fff5d8;
      color: #302813;
    }
    .recovery-card h2 {
      margin: 0;
      font-size: 1.3rem;
      font-weight: 700;
      line-height: 1.25;
    }
    .recovery-card h2:focus-visible {
      outline: 2px solid currentColor;
      outline-offset: 3px;
    }
    .recovery-card p,
    .sign-in-feedback p {
      max-width: 50ch;
      margin: 0.65rem 0 0;
    }
    .recovery-email {
      overflow-wrap: anywhere;
    }
    small,
    .recovery-link {
      display: block;
      margin-top: 0.55rem;
    }
    .recovery-actions {
      display: flex;
      flex-wrap: wrap;
      gap: 0.35rem 0.85rem;
      margin-top: 0.85rem;
      align-items: center;
    }
    .secondary,
    .recovery-link {
      color: inherit;
      text-decoration: underline;
      width: fit-content;
    }
    .secondary {
      min-height: 44px;
      padding: 0;
      background: transparent;
      font: inherit;
      text-align: start;
      cursor: pointer;
    }
    :host {
      display: block;
    }
    .primary {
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
      text-align: center;
      text-decoration: none;
      font-weight: 650;
      line-height: 1.3;
      cursor: pointer;
    }
    .primary:hover {
      background: #24556e;
    }
    .primary:focus-visible,
    .secondary:focus-visible {
      outline: 3px solid #4679bd;
      outline-offset: 3px;
    }
    button:disabled {
      cursor: progress;
    }
    ion-icon {
      font-size: 1.2em;
    }
    :host-context(html[data-theme='dark']) .recovery-card {
      background: #332a19;
      color: #fff0c8;
      border-color: #bda768;
    }
    :host-context(html[data-theme='dark']) .primary {
      background: #b7e5df;
      color: #122831;
    }
    :host-context(html[data-theme='dark']) .primary:hover {
      background: #d3f4ef;
    }
    :host-context(html[data-theme='dark']) .primary:focus-visible,
    :host-context(html[data-theme='dark']) .secondary:focus-visible {
      outline-color: #9ac8fc;
    }
  `,
})
export class GitHubSignInComponent {
  private readonly destroyRef = inject(DestroyRef);
  private readonly injector = inject(Injector);
  private readonly recoveryHeading =
    viewChild<ElementRef<HTMLHeadingElement>>('recoveryHeading');
  private readonly auth = inject(CockpitAuthService);
  private readonly router = inject(Router);
  // The login route already handles its return URL when auth state changes.
  readonly openAudit = input(true);
  readonly showOtherMethods = output<boolean>();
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
        await this.router.navigateByUrl('/repositories');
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
          this.openAudit()
            ? 'Use your usual sign-in method for this account, such as Google. Cockpit will then open the repository picker.'
            : 'Choose your usual sign-in method below, such as Google. Then select Connect GitHub in the repository picker if prompted.',
        );
        this.showOtherMethods.emit(false);
        afterNextRender(() => this.recoveryHeading()?.nativeElement.focus(), {
          injector: this.injector,
        });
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
