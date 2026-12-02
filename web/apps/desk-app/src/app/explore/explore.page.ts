import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  linkedSignal,
  resource,
  signal,
} from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { IonContent } from '@ionic/angular/ion-content';
import { DeskHeaderComponent } from '../shared/desk-header.component';
import { PublicGitHubReader } from '../github/github-audit.service';
import { RepositoryArtifactsComponent } from '../github/repository-artifacts.component';
import { RelevantSpecReviewComponent } from '../github/relevant-spec-review.component';
import { parseGitHubTarget, repositoryHref } from './github-target';
import { inspectRevision, resolveRepository } from './public-inspection';

@Component({
  selector: 'desk-explore-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    DeskHeaderComponent,
    IonContent,
    RouterLink,
    RelevantSpecReviewComponent,
    RepositoryArtifactsComponent,
  ],
  templateUrl: './explore.page.html',
  styleUrl: './explore.page.scss',
})
export class ExplorePage {
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly reader = inject(PublicGitHubReader);
  private readonly params = toSignal(this.route.queryParamMap, {
    initialValue: this.route.snapshot.queryParamMap,
  });
  protected readonly query = computed(
    () => this.params().get('url')?.trim() || '',
  );
  protected readonly entry = linkedSignal(this.query);
  private readonly submission = signal(0);
  protected readonly selection = resource({
    params: () => {
      const input = this.query();
      return input ? { input, submission: this.submission() } : undefined;
    },
    loader: async ({ params: { input }, abortSignal }) => {
      const target = parseGitHubTarget(input);
      const repo = await resolveRepository(
        this.reader,
        target.key,
        abortSignal,
      );
      return {
        repo,
        target,
        href: repositoryHref(repo.owner.login, repo.name),
      };
    },
  });
  protected readonly details = resource({
    params: () =>
      this.selection.hasValue() ? this.selection.value() : undefined,
    loader: ({ params: { repo, target }, abortSignal }) =>
      inspectRevision(this.reader, repo, target.revision, abortSignal),
  });

  protected open(event: Event) {
    event.preventDefault();
    const url = this.entry().trim();
    if (url === this.query()) {
      this.submission.update((n) => n + 1);
      return;
    }
    void this.router.navigate(['/explore'], { queryParams: { url } });
  }

  protected readonly branchHref = (repo: string, branch: string) =>
    repo + '/tree/' + branch.split('/').map(encodeURIComponent).join('/');
}
