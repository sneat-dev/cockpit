import {
  ChangeDetectionStrategy,
  Component,
  inject,
  input,
} from '@angular/core';
import { RepositoryNavigationService } from '../../explore/repository-navigation.service';

@Component({
  selector: 'cockpit-public-repository-entry',
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './public-repository-entry.component.html',
  styleUrl: './public-repository-entry.component.scss',
})
export class PublicRepositoryEntryComponent {
  private readonly navigation = inject(RepositoryNavigationService);
  readonly signedIn = input(false);
  readonly fieldId = input('public-repository');

  protected explore(event: SubmitEvent, field: HTMLInputElement): void {
    event.preventDefault();
    const url = field.value.trim();
    if (!url) {
      field.setCustomValidity(
        'Enter a GitHub URL, owner/repo or repository ID.',
      );
      field.reportValidity();
      return;
    }
    void this.navigation.open(url);
  }
}
