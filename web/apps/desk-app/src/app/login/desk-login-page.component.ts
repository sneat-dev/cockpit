import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  inject,
} from '@angular/core';
import { ActivatedRoute, Router } from '@angular/router';
import { IonCard } from '@ionic/angular/ion-card';
import { IonCardContent } from '@ionic/angular/ion-card-content';
import { IonContent } from '@ionic/angular/ion-content';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonSpinner } from '@ionic/angular/ion-spinner';
import { IonText } from '@ionic/angular/ion-text';
import { SneatAuthStateService } from '@sneat/auth-core';
import { AuthPanelComponent } from '@sneat/auth-ui';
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
  imports: [
    DeskHeaderComponent,
    AuthPanelComponent,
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
    <ion-content class="cardy">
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
              @if (hasSneatAuthPanel) {
                <sneat-auth-panel [showIntro]="!isConnectReturn()" />
              } @else {
                <p data-testid="signed-out-message">
                  <ion-text color="medium">
                    You are signed out. Sign in with your Sneat account to
                    continue.
                  </ion-text>
                </p>
              }
              <p><a href="https://sneat.dev/cockpit/">About Sneat Cockpit</a></p>
            </ion-card-content>
          </ion-card>
        }
      </div>
    </ion-content>
  `,
  styles: `
    .desk-loading-row {
      display: flex;
      align-items: center;
      gap: 12px;
    }

    .desk-return-note {
      margin: 0 0 12px;
    }
  `,
})
export class DeskLoginPageComponent {
  private readonly auth = inject(DeskAuthService);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly sneatAuth = inject(SneatAuthStateService, {
    optional: true,
  });

  protected readonly hasSneatAuthPanel = this.sneatAuth !== null;
  private readonly returnUrl: string;
  private navigated = false;

  protected readonly isAuthenticating = computed(
    () => this.auth.status() === 'authenticating',
  );
  protected readonly isConnectReturn = computed(() =>
    this.returnUrl.startsWith('/connect'),
  );

  constructor() {
    const queryReturn = this.route.snapshot.queryParamMap.get('returnUrl');
    const resolved = queryReturn
      ? sanitizeReturnUrl(queryReturn)
      : (readPendingReturnUrl() ?? '/');
    this.returnUrl = resolved;
    if (resolved !== '/') {
      savePendingReturnUrl(resolved);
    }

    effect(() => {
      if (this.auth.status() === 'authenticated' && !this.navigated) {
        this.navigated = true;
        markFreshSignIn();
        const target = consumePendingReturnUrl() ?? this.returnUrl;
        void this.router.navigateByUrl(target, { replaceUrl: true });
      }
    });
  }
}
