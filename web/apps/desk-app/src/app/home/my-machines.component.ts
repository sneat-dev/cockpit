import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { RouterLink } from '@angular/router';
import { SneatApiBaseUrl, SneatApiService } from '@sneat/api-public';
import { DeskAuthService } from '../auth/desk-auth.service';
import { DESK_API_BASE_URL } from '../connect/desk-connect-api.service';
import { PersonalMachinesService } from './personal-machines.service';

@Component({
  selector: 'desk-my-machines',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [RouterLink],
  providers: [
    PersonalMachinesService,
    SneatApiService,
    { provide: SneatApiBaseUrl, useExisting: DESK_API_BASE_URL },
  ],
  templateUrl: './my-machines.component.html',
  styleUrl: './my-machines.component.scss',
})
export class MyMachinesComponent {
  private readonly auth = inject(DeskAuthService);
  private readonly fleet = inject(PersonalMachinesService);
  protected readonly machines = rxResource({
    params: () => this.auth.user()?.uid,
    stream: ({ params }) => this.fleet.list(params),
  });
}
