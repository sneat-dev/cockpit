import {
  ChangeDetectionStrategy,
  Component,
  inject,
  viewChild,
} from '@angular/core';
import { RouterLink } from '@angular/router';
import { CockpitAuthService } from '../auth/cockpit-auth.service';
import { CockpitHomePageComponent } from './cockpit-home-page.component';

@Component({
  selector: 'cockpit-machines-page',
  imports: [CockpitHomePageComponent, RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (status() === 'authenticated') {
      <cockpit-home-page [machinesOnly]="true" />
    } @else {
      <main class="page-width">
        <h1>Machines</h1>
        @switch (status()) {
          @case ('notAuthenticated') {
            <p>
              Log in to view the development machines connected to your Sneat
              account.
            </p>
            <a routerLink="/login" [queryParams]="{ returnUrl: '/machines' }"
              >Log in to view my machines</a
            >
          }
          @default {
            <p role="status">Checking your sign-in…</p>
          }
        }
      </main>
    }
  `,
  styleUrl: './machines-page.component.scss',
})
export class MachinesPageComponent {
  private readonly workspace = viewChild(CockpitHomePageComponent);
  ionViewWillEnter() {
    this.workspace()?.ionViewWillEnter();
  }
  ionViewWillLeave() {
    this.workspace()?.ionViewWillLeave();
  }
  protected readonly status = inject(CockpitAuthService).status;
}
