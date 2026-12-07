import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { RouterLink } from '@angular/router';
import { SneatApiBaseUrl, SneatApiService } from '@sneat/api-public';
import { CockpitAuthService } from '../auth/cockpit-auth.service';
import { COCKPIT_API_BASE_URL } from '../connect/cockpit-connect-api.service';
import { PersonalMachinesService } from './personal-machines.service';

@Component({
  selector: 'cockpit-my-machines',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [RouterLink],
  providers: [
    PersonalMachinesService,
    SneatApiService,
    { provide: SneatApiBaseUrl, useExisting: COCKPIT_API_BASE_URL },
  ],
  templateUrl: './my-machines.component.html',
  styleUrl: './my-machines.component.scss',
})
export class MyMachinesComponent {
  private readonly auth = inject(CockpitAuthService);
  private readonly fleet = inject(PersonalMachinesService);
  protected readonly machines = rxResource({
    params: () => this.auth.user()?.uid,
    stream: ({ params }) => this.fleet.list(params),
  });
}
