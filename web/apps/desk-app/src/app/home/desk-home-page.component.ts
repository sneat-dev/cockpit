import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { RouterLink } from '@angular/router';
import { SneatApiBaseUrl, SneatApiService } from '@sneat/api-public';
import { DeskAuthService } from '../auth/desk-auth.service';
import { DESK_API_BASE_URL } from '../connect/desk-connect-api.service';
import { PublicDemoRepositoriesComponent } from '../shared/root/public-demo-repositories.component';
import { PublicRepositoryEntryComponent } from '../shared/root/public-repository-entry.component';
import { PersonalMachinesService } from './personal-machines.service';

@Component({
  selector: 'desk-home-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    RouterLink,
    PublicDemoRepositoriesComponent,
    PublicRepositoryEntryComponent,
  ],
  providers: [
    PersonalMachinesService,
    SneatApiService,
    { provide: SneatApiBaseUrl, useExisting: DESK_API_BASE_URL },
  ],
  templateUrl: './desk-home-page.component.html',
  styleUrl: './desk-home-page.component.scss',
})
export class DeskHomePageComponent {
  private readonly auth = inject(DeskAuthService);
  private readonly fleet = inject(PersonalMachinesService);
  protected readonly machines = rxResource({
    params: () => this.auth.user()?.uid,
    stream: ({ params }) => this.fleet.list(params),
  });
}
