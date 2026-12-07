import { ChangeDetectionStrategy, Component } from '@angular/core';
import { RouterLink } from '@angular/router';
import { PublicDemoRepositoriesComponent } from '../shared/root/public-demo-repositories.component';
import { PublicRepositoryEntryComponent } from '../shared/root/public-repository-entry.component';
import { MyMachinesComponent } from './my-machines.component';

@Component({
  selector: 'cockpit-home-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [RouterLink, PublicDemoRepositoriesComponent, PublicRepositoryEntryComponent, MyMachinesComponent],
  templateUrl: './cockpit-home-page.component.html',
  styleUrl: './cockpit-home-page.component.scss',
})
export class CockpitHomePageComponent {}
