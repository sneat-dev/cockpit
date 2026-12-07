import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { RouterLink } from '@angular/router';
import { CockpitAuthService } from '../auth/cockpit-auth.service';
import { MyMachinesComponent } from './my-machines.component';

@Component({
  selector: 'cockpit-machines-page',
  imports: [MyMachinesComponent, RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <main class="page-width">
      <h1>Machines</h1>
      @switch (status()) {
        @case ('authenticated') {
          <cockpit-my-machines />
        }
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
  `,
  styleUrl: './machines-page.component.scss',
})
export class MachinesPageComponent {
  protected readonly status = inject(CockpitAuthService).status;
}
