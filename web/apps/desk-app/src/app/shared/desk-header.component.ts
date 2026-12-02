import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  input,
  signal,
} from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { IonButton } from '@ionic/angular/ion-button';
import { IonButtons } from '@ionic/angular/ion-buttons';
import { IonHeader } from '@ionic/angular/ion-header';
import { IonIcon } from '@ionic/angular/ion-icon';
import { IonText } from '@ionic/angular/ion-text';
import { IonTitle } from '@ionic/angular/ion-title';
import { IonToolbar } from '@ionic/angular/ion-toolbar';
import {
  DeskAuthService,
  clearFreshSignIn,
} from '../auth/desk-auth.service';

@Component({
  selector: 'desk-header',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    RouterLink,
    IonHeader,
    IonToolbar,
    IonTitle,
    IonButtons,
    IonButton,
    IonIcon,
    IonText,
  ],
  template: `
    <ion-header>
      <ion-toolbar color="light" class="with-end-buttons">
        <ion-title>
          <a routerLink="/" class="desk-brand-link">
            Sneat Cockpit
            @if (pageTitle()) {
              <span class="desk-brand-sep" aria-hidden="true">/</span>
              <span class="desk-page-subtitle">{{ pageTitle() }}</span>
            }
          </a>
        </ion-title>
        @if (isAuthenticated()) {
          <ion-buttons slot="end">
            @if (!hideConnectLink()) {
              <ion-button routerLink="/connect" fill="clear" size="small" aria-label="Connect a machine">
                <ion-icon name="link-outline" slot="start" aria-hidden="true" />
                <span class="action-label">Connect</span>
              </ion-button>
            }
            @if (userLabel()) {
              <ion-text color="medium" class="desk-user-label">
                {{ userLabel() }}
              </ion-text>
            }
            <ion-button
              fill="clear"
              size="small"
              [disabled]="signingOut()"
              (click)="onSignOut()"
              aria-label="Sign out"
              data-testid="sign-out-button"
            >
              <ion-icon
                name="log-out-outline"
                slot="start"
                aria-hidden="true"
              />
              <span class="action-label">Sign out</span>
            </ion-button>
          </ion-buttons>
        }
      </ion-toolbar>
    </ion-header>
  `,
  styles: `
    :host {
      display: block;
      width: 100%;
      flex-shrink: 0;
    }

    .desk-brand-link {
      color: inherit;
      text-decoration: none;
      font-weight: 600;
      display: inline-flex;
      align-items: center;
      gap: 6px;
    }

    .desk-brand-sep,
    .desk-page-subtitle {
      font-weight: 400;
      opacity: 0.75;
    }

    .desk-user-label {
      font-size: 0.85rem;
      padding: 0 8px;
      display: none;
    }

    @media (max-width: 599px) {
      .desk-brand-sep, .desk-page-subtitle { display: none; }
    }
    @media (max-width: 479px) {
      .action-label { display: none; }
      ion-button { min-width: 44px; min-height: 44px; }
      ion-button ion-icon { margin-inline: 0; }
    }

    @media (min-width: 600px) {
      .desk-user-label {
        display: inline;
      }
    }
  `,
})
export class DeskHeaderComponent {
  private readonly auth = inject(DeskAuthService);
  private readonly router = inject(Router);

  readonly pageTitle = input<string | undefined>(undefined);
  readonly hideConnectLink = input<boolean>(false);

  protected readonly signingOut = signal(false);
  protected readonly isAuthenticated = computed(
    () => this.auth.status() === 'authenticated',
  );
  protected readonly userLabel = computed(() => {
    const user = this.auth.user();
    return user?.displayName || user?.email || '';
  });

  protected async onSignOut(): Promise<void> {
    if (this.signingOut()) return;
    this.signingOut.set(true);
    clearFreshSignIn();
    try {
      await this.auth.signOut();
      await this.router.navigate(['/login'], { replaceUrl: true });
    } finally {
      this.signingOut.set(false);
    }
  }
}
