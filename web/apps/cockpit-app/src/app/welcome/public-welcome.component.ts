import { ChangeDetectionStrategy, Component } from '@angular/core';
import { RouterLink } from '@angular/router';
import { repositoryCommands } from '../explore/repository-navigation.service';
import { PublicDemoRepositoriesComponent } from '../shared/root/public-demo-repositories.component';
import { PublicRepositoryEntryComponent } from '../shared/root/public-repository-entry.component';
import { GitHubSignInComponent } from '../auth/github-sign-in.component';

const revision = '93e8b5a827d14ef4ac10cd20709af7c708c82c54';
const repo = 'code-grapher/codegrapher';
const feature = 'spec/features/specscore-source-traceability';

// This example is the pinned result of a public GitHub review. Opening it does
// not need account access or spend a visitor's GitHub API quota.
@Component({
  selector: 'cockpit-public-welcome',
  imports: [GitHubSignInComponent, PublicDemoRepositoriesComponent, PublicRepositoryEntryComponent, RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './public-welcome.component.html',
  styleUrl: './public-welcome.component.scss',
})
export class PublicWelcomeComponent {
  protected readonly repo = repo;
  protected readonly revision = revision;
  protected readonly commitRepository = repositoryCommands({
    host: 'github.com', org: 'code-grapher', repo: 'codegrapher',
  });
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
}
