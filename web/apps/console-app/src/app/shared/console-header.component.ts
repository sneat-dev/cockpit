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
  ConsoleAuthService,
  clearFreshSignIn,
} from '../auth/console-auth.service';

@Component({
  selector: 'console-header',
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
          <a routerLink="/" class="console-brand-link">
            Sneat Dev Console
            @if (pageTitle()) {
              <span class="console-brand-sep" aria-hidden="true">/</span>
              <span class="console-page-subtitle">{{ pageTitle() }}</span>
            }
          </a>
        </ion-title>
        @if (isAuthenticated()) {
          <ion-buttons slot="end">
            @if (!hideConnectLink()) {
              <ion-button routerLink="/connect" fill="clear" size="small">
                <ion-icon name="link-outline" slot="start" aria-hidden="true" />
                Connect
              </ion-button>
            }
            @if (userLabel()) {
              <ion-text color="medium" class="console-user-label">
                {{ userLabel() }}
              </ion-text>
            }
            <ion-button
              fill="clear"
              size="small"
              [disabled]="signingOut()"
              (click)="onSignOut()"
              data-testid="sign-out-button"
            >
              <ion-icon
                name="log-out-outline"
                slot="start"
                aria-hidden="true"
              />
              Sign out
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

    .console-brand-link {
      color: inherit;
      text-decoration: none;
      font-weight: 600;
      display: inline-flex;
      align-items: center;
      gap: 6px;
    }

    .console-brand-sep,
    .console-page-subtitle {
      font-weight: 400;
      opacity: 0.75;
    }

    .console-user-label {
      font-size: 0.85rem;
      padding: 0 8px;
      display: none;
    }

    @media (min-width: 600px) {
      .console-user-label {
        display: inline;
      }
    }
  `,
})
export class ConsoleHeaderComponent {
  private readonly auth = inject(ConsoleAuthService);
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
