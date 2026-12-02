import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { GitHubSignInComponent } from '../auth/github-sign-in.component';

const revision = '93e8b5a827d14ef4ac10cd20709af7c708c82c54';
const repo = 'code-grapher/codegrapher';
const feature = 'spec/features/specscore-source-traceability';

// This example is the pinned result of a public GitHub review. Opening it does
// not need account access or spend a visitor's GitHub API quota.
@Component({
  selector: 'desk-public-welcome',
  imports: [GitHubSignInComponent, RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './public-welcome.component.html',
  styleUrl: './public-welcome.component.scss',
})
export class PublicWelcomeComponent {
  private readonly router = inject(Router);
  protected readonly repo = repo;
  protected readonly commitUrl = `https://github.com/${repo}/commit/${revision}`;
  protected readonly sourceBase = `https://github.com/${repo}/blob/${revision}/`;
  protected readonly studioUrl = `https://specscore.studio/app/github.com/${repo}/${feature}?op=explore&ref=${revision}`;
  protected readonly evidenceFiles = [
    'indexer/sync_test.go',
    'spec/features/README.md',
    `${feature}/README.md`,
    'trace/trace.go',
    'trace/trace_test.go',
  ];

  protected explore(event: SubmitEvent, field: HTMLInputElement): void {
    event.preventDefault();
    const url = field.value.trim();
    if (!url) {
      field.setCustomValidity('Enter a GitHub URL, owner/repo or repository ID.');
      field.reportValidity();
      return;
    }
    void this.router.navigate(['/explore'], { queryParams: { url } });
  }
}
