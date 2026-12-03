import { ChangeDetectionStrategy, Component } from '@angular/core';
import { IonApp } from '@ionic/angular/ion-app';
import { IonRouterOutlet } from '@ionic/angular/ion-router-outlet';
import { BaseAppComponent } from '@sneat/app';
import { DeskHeaderComponent } from './shared/desk-header.component';

@Component({
  selector: 'desk-root',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [DeskHeaderComponent, IonApp, IonRouterOutlet],
  template: `
    <ion-app>
      <desk-header [outlet]="outlet" />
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
    }
  `,
})
export class App extends BaseAppComponent {}
