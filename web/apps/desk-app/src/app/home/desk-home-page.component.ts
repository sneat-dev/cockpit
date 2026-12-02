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
import { DeskHeaderComponent } from '../shared/desk-header.component';

@Component({
  selector: 'desk-home-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    RouterLink,
    DeskHeaderComponent,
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
    <desk-header />
    <ion-content class="cardy">
      <div class="desk-page-container">
        <ion-card>
          <ion-item-divider color="light">
            <ion-label>GitHub repository audit</ion-label>
          </ion-item-divider>
          <ion-card-content>
            <p>Explore your public repositories and compare branches with their
              default branch. Sign in with GitHub to get started in the browser.</p>
            <ion-button routerLink="/github" data-testid="github-audit-link">
              Explore GitHub repositories
            </ion-button>
          </ion-card-content>
        </ion-card>
        <ion-card>
          <ion-item-divider color="light">
            <ion-icon
              name="desktop-outline"
              slot="start"
              aria-hidden="true"
              class="ion-margin-end"
            />
            <ion-label>Connect a development machine</ion-label>
          </ion-item-divider>
          <ion-card-content>
            <p class="desk-home-lead">
              Connect a workstation to your Sneat account and choose which spaces
              can see its published activity.
            </p>
            <p>
              <ion-text color="medium">
                On the workstation, run the connection command and approve the
                code on the connection page.
              </ion-text>
            </p>
            <pre class="desk-command desk-mono"><code>wb cockpit connect</code></pre>
            <p>Using an older Workbench release? See the <a href="https://sneat.dev/cockpit/docs/#connect">connection command for your version</a>.</p>
            <div class="desk-home-actions">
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
            <p>To view agents, worktrees and machine load locally, run <code>wb cockpit</code>.</p>
            <p><a href="https://sneat.dev/cockpit/docs/">Read the Cockpit setup guide</a></p>
          </ion-card-content>
        </ion-card>
      </div>
    </ion-content>
  `,
  styles: `
    .desk-home-lead {
      margin: 0 0 12px;
      font-size: 1rem;
    }

    .desk-command {
      margin: 12px 0 16px;
      padding: 12px 14px;
      border-radius: 8px;
      background: var(--ion-color-light);
      border: 1px solid var(--ion-color-step-150, rgba(0, 0, 0, 0.12));
      overflow-x: auto;
    }

    .desk-home-actions {
      margin-top: 8px;
    }
  `,
})
export class DeskHomePageComponent {}
