import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  ViewEncapsulation,
  computed,
  effect,
  inject,
  linkedSignal,
  viewChild,
} from '@angular/core';
import { ActivatedRoute, Router } from '@angular/router';
import { toSignal } from '@angular/core/rxjs-interop';
import { IonCard } from '@ionic/angular/ion-card';
import { IonCardContent } from '@ionic/angular/ion-card-content';
import { IonContent } from '@ionic/angular/ion-content';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonSpinner } from '@ionic/angular/ion-spinner';
import { IonText } from '@ionic/angular/ion-text';
import { SneatAuthStateService } from '@sneat/auth-core';
import { GitHubSignInComponent } from '../auth/github-sign-in.component';
import {
  AUTH_PANEL_UI_CONFIG,
  AuthPanelComponent,
  type AuthPanelUiConfig,
} from '@sneat/auth-ui';
import {
  DeskAuthService,
  consumePendingReturnUrl,
  markFreshSignIn,
  readPendingReturnUrl,
  sanitizeReturnUrl,
  savePendingReturnUrl,
} from '../auth/desk-auth.service';
import { DeskHeaderComponent } from '../shared/desk-header.component';

@Component({
  selector: 'desk-login-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  providers: [
    {
      provide: AUTH_PANEL_UI_CONFIG,
      useValue: {
        quickLoginProviders: [
          'google.com',
          'apple.com',
          'microsoft.com',
          'facebook.com',
        ],
      } satisfies AuthPanelUiConfig,
    },
  ],
  imports: [
    DeskHeaderComponent,
    AuthPanelComponent,
    GitHubSignInComponent,
    IonContent,
    IonCard,
    IonCardContent,
    IonItemDivider,
    IonLabel,
    IonSpinner,
    IonText,
  ],
  template: `
    <desk-header pageTitle="Sign in" [hideConnectLink]="true" />
    <ion-content>
      <div class="desk-page-container">
        @if (isAuthenticating()) {
          <ion-card>
            <ion-item-divider color="light">
              <ion-label>Signing in</ion-label>
            </ion-item-divider>
            <ion-card-content class="desk-loading-row">
              <ion-spinner name="lines" aria-hidden="true" />
              <ion-text color="medium">Checking your sign-in…</ion-text>
            </ion-card-content>
          </ion-card>
        } @else {
          <ion-card>
            <ion-item-divider color="light">
              <ion-label>Sign in to Sneat Cockpit</ion-label>
            </ion-item-divider>
            <ion-card-content>
              @if (isConnectReturn()) {
                <p class="desk-return-note">
                  <ion-text color="medium">
                    Sign in with your Sneat account to review and approve your
                    machine connection. Your connection code will be kept.
                  </ion-text>
                </p>
              }
              @if (isAuditReturn()) {
                <p class="desk-return-note">
                  Choose your GitHub account or organization, then select a
                  repository to review.
                </p>
              }
              @if (isGitHubRecovery()) {
                <p class="desk-return-note" role="status">
                  Sign in with the method you used for your Sneat account.
                  Cockpit will open the repository picker so you can connect
                  GitHub.
                </p>
              }
              @if (hasSneatAuthPanel || isAuditReturn()) {
                @if (!isGitHubRecovery()) {
                  <desk-github-sign-in
                    [openAudit]="false"
                    (showOtherMethods)="openOtherMethods($event)"
                  />
                }
                @if (hasSneatAuthPanel) {
                  <details
                    #other
                    class="desk-other-sign-in"
                    [open]="otherOptions()"
                    (toggle)="otherOptions.set(other.open)"
                  >
                    <summary #otherMethods>Other sign-in options</summary>
                    @if (otherOptions()) {
                      <sneat-auth-panel [showIntro]="false" />
                    }
                  </details>
                }
              } @else {
                <p data-testid="signed-out-message">
                  <ion-text color="medium">
                    You are signed out. Sign in with your Sneat account to
                    continue.
                  </ion-text>
                </p>
              }
              <p>
                <a href="https://sneat.dev/cockpit/">About Sneat Cockpit</a>
              </p>
            </ion-card-content>
          </ion-card>
        }
      </div>
    </ion-content>
  `,
  // The shared auth panel and Ionic controls inherit this route's palette.
  encapsulation: ViewEncapsulation.None,
  styleUrl: './desk-login-page.component.scss',
})
export class DeskLoginPageComponent {
  private readonly auth = inject(DeskAuthService);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly sneatAuth = inject(SneatAuthStateService, {
    optional: true,
  });

  protected readonly hasSneatAuthPanel = this.sneatAuth !== null;
  private readonly params = toSignal(this.route.queryParamMap, {
    initialValue: this.route.snapshot.queryParamMap,
  });
  protected readonly otherOptions = linkedSignal(
    () => this.params().get('method') === 'other',
  );
  protected readonly isGitHubRecovery = computed(
    () => this.params().get('githubRecovery') === '1' && this.isAuditReturn(),
  );
  private readonly returnUrl = computed(() => {
    const requested = this.params().get('returnUrl');
    return requested
      ? sanitizeReturnUrl(requested)
      : (readPendingReturnUrl() ?? '/');
  });
  private navigated = false;
  private sawSignedOut = false;

  protected readonly isAuthenticating = computed(
    () => this.auth.status() === 'authenticating',
  );
  protected readonly isConnectReturn = computed(() =>
    this.returnUrl().startsWith('/connect'),
  );

  protected readonly isAuditReturn = computed(
    () => this.returnUrl().split('?')[0] === '/github',
  );

  private readonly otherMethods =
    viewChild<ElementRef<HTMLElement>>('otherMethods');

  protected openOtherMethods(focus: boolean): void {
    this.otherOptions.set(true);
    if (focus) this.otherMethods()?.nativeElement.focus();
  }

  constructor() {
    effect(() => {
      const status = this.auth.status();
      const resolved = this.returnUrl();
      if (status !== 'authenticated') {
        this.navigated = false;
        if (status === 'notAuthenticated') {
          this.sawSignedOut = true;
          if (resolved !== '/') savePendingReturnUrl(resolved);
        }
      } else if (!this.navigated) {
        this.navigated = true;
        const pending = consumePendingReturnUrl();
        // Only a connection that actually went through sign-in should suppress
        // a second automatic reauthentication after a 401.
        if (
          resolved.split('?')[0] === '/connect' &&
          (this.sawSignedOut || pending === resolved)
        ) {
          markFreshSignIn();
        }
        this.sawSignedOut = false;
        void this.router.navigateByUrl(resolved, { replaceUrl: true });
      }
    });
  }
}
