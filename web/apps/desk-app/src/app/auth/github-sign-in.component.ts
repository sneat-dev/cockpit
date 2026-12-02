import {
  ChangeDetectionStrategy,
  Component,
  inject,
  input,
  signal,
} from '@angular/core';
import { Router } from '@angular/router';
import { IonIcon } from '@ionic/angular/ion-icon';
import { isSignInCancelled, signInFailureFromError } from '@sneat/auth-core';
import { logoGithub } from 'ionicons/icons';
import { DeskAuthService } from './desk-auth.service';

@Component({
  selector: 'desk-github-sign-in',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [IonIcon],
  template: `
    <button type="button" (click)="signIn()" [disabled]="pending()">
      <ion-icon [icon]="githubIcon" aria-hidden="true" />
      {{ pending() ? 'Waiting for GitHub…' : 'Continue with GitHub' }}
    </button>
    @if (message()) {
      <p role="status">{{ message() }}</p>
    }
  `,
  styles: `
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
  private readonly auth = inject(DeskAuthService);
  private readonly router = inject(Router);
  // The login route already handles its return URL when auth state changes.
  readonly openAudit = input(true);
  protected readonly githubIcon = logoGithub;
  protected readonly pending = signal(false);
  protected readonly message = signal('');

  protected async signIn(): Promise<void> {
    if (this.pending()) return;
    this.pending.set(true);
    this.message.set('');
    const enteredFrom = this.router.url;
    try {
      await this.auth.signInWithGitHub();
      if (this.openAudit() && this.router.url === enteredFrom) {
        await this.router.navigateByUrl('/github');
      }
    } catch (error) {
      const failure = signInFailureFromError(error, 'github.com');
      this.message.set(
        isSignInCancelled(error)
          ? 'Sign-in was cancelled. You can try again.'
          : [failure.summary, ...failure.hints].join(' '),
      );
    } finally {
      this.pending.set(false);
    }
  }
}
