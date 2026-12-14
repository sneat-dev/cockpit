import { RepositoryPreviewService } from './github/repository-preview.service';
import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { IonApp } from '@ionic/angular/ion-app';
import { IonRouterOutlet } from '@ionic/angular/ion-router-outlet';
import { BaseAppComponent } from '@sneat/app';
import { CockpitHeaderComponent } from './shared/cockpit-header.component';

@Component({
  selector: 'cockpit-root',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [CockpitHeaderComponent, IonApp, IonRouterOutlet],
  template: `
    <ion-app>
      <cockpit-header [outlet]="outlet" />
      <div class="page-viewport">
        <ion-router-outlet #outlet id="main" />
      </div>
    </ion-app>
  `,
  styles: `
    ion-app {
      display: flex;
      flex-direction: column;
    }

    .page-viewport {
      position: relative;
      flex: 1;
      min-height: 0;
      overflow: hidden;
    }
  `,
})
export class App extends BaseAppComponent {
  constructor() {
    super();
    // Observe sign-out and expiry even outside the directory.
    inject(RepositoryPreviewService);
  }
}
