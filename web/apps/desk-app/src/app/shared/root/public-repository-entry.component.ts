import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  input,
} from '@angular/core';
import { Router } from '@angular/router';

@Component({
  selector: 'desk-public-repository-entry',
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './public-repository-entry.component.html',
  styleUrl: './public-repository-entry.component.scss',
})
export class PublicRepositoryEntryComponent {
  private readonly router = inject(Router);
  readonly signedIn = input(false);
  protected readonly fieldId = computed(() =>
    this.signedIn() ? 'home-repository' : 'public-repository',
  );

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
    void this.router.navigate(['/explore'], { queryParams: { url } });
  }
}
