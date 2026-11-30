import { ChangeDetectionStrategy, Component } from '@angular/core';
import { RouterLink } from '@angular/router';
import { IonButton } from '@ionic/angular/ion-button';
import { IonCard } from '@ionic/angular/ion-card';
import { IonCardContent } from '@ionic/angular/ion-card-content';
import { IonContent } from '@ionic/angular/ion-content';
import { IonIcon } from '@ionic/angular/ion-icon';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonText } from '@ionic/angular/ion-text';
import { ConsoleHeaderComponent } from '../shared/console-header.component';

@Component({
  selector: 'console-home-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    RouterLink,
    ConsoleHeaderComponent,
    IonContent,
    IonCard,
    IonCardContent,
    IonItemDivider,
    IonLabel,
    IonText,
    IonButton,
    IonIcon,
  ],
  template: `
    <console-header />
    <ion-content class="cardy">
      <div class="console-page-container">
        <ion-card>
          <ion-item-divider color="light">
            <ion-icon
              name="desktop-outline"
              slot="start"
              aria-hidden="true"
              class="ion-margin-end"
            />
            <ion-label>Connected machines appear here</ion-label>
          </ion-item-divider>
          <ion-card-content>
            <p class="console-home-lead">
              Your fleet overview, machines, repositories, tasks, and pull
              requests will appear here as Console fleet views come online.
            </p>
            <p>
              <ion-text color="medium">
                To connect a workstation now, run the following command in your
                terminal and approve the code on the connection page:
              </ion-text>
            </p>
            <pre class="console-command console-mono"><code>wb console connect</code></pre>
            <div class="console-home-actions">
              <ion-button
                routerLink="/connect"
                color="primary"
                fill="solid"
                expand="block"
                data-testid="home-connect-link"
              >
                <ion-icon name="link-outline" slot="start" aria-hidden="true" />
                Approve a machine connection
              </ion-button>
            </div>
          </ion-card-content>
        </ion-card>
      </div>
    </ion-content>
  `,
  styles: `
    .console-home-lead {
      margin: 0 0 12px;
      font-size: 1rem;
    }

    .console-command {
      margin: 12px 0 16px;
      padding: 12px 14px;
      border-radius: 8px;
      background: var(--ion-color-light);
      border: 1px solid var(--ion-color-step-150, rgba(0, 0, 0, 0.12));
      overflow-x: auto;
    }

    .console-home-actions {
      margin-top: 8px;
    }
  `,
})
export class ConsoleHomePageComponent {}
