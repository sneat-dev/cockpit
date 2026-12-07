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
import {
  ActivatedRoute,
  NavigationEnd,
  Router,
  RouterLink,
} from '@angular/router';
import { filter, map } from 'rxjs';
import { IonContent } from '@ionic/angular/ion-content';
import { PublicGitHubReader } from '../github/github-audit.service';
import { RepositoryArtifactsComponent } from '../github/repository-artifacts.component';
import { RelevantSpecReviewComponent } from '../github/relevant-spec-review.component';
import {
  GitHubTarget,
  parseGitHubTarget,
  repositoryHref,
} from './github-target';
import { inspectRevision, resolveRepository } from './public-inspection';

import {
  canonicalTarget,
  displayTarget,
  RepositoryIdentity,
  RepositoryNavigationService,
  repositoryCommands,
} from './repository-navigation.service';
import { SaveRepositoryButtonComponent } from '../github/save-repository-button.component';

interface RepositoryEntry {
  input: string;
  target?: GitHubTarget;
  error?: Error;
}

@Component({
  selector: 'cockpit-explore-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    IonContent,
    SaveRepositoryButtonComponent,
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
  // Ionic retains routed pages while transitioning and for back navigation.
  // Only the active instance owns the repository form, labels and API reads.
  private readonly currentRoute = toSignal(
    this.router.events.pipe(
      filter((event) => event instanceof NavigationEnd),
      map(() => this.router.routerState.snapshot.root.firstChild),
    ),
    { initialValue: this.route.snapshot },
  );
  protected readonly active = computed(
    () => this.currentRoute() === this.route.snapshot,
  );
  private readonly params = toSignal(this.route.queryParamMap, {
    initialValue: this.route.snapshot.queryParamMap,
  });
  private readonly path = toSignal(this.route.paramMap, {
    initialValue: this.route.snapshot.paramMap,
  });
  private readonly navigation = inject(RepositoryNavigationService);
  protected readonly isRepository = computed(() => this.path().has('host'));
  protected readonly repositoryCommands = repositoryCommands;
  private readonly requested = computed<RepositoryEntry>(() => {
    const path = this.path();
    const query = this.params();
    let input = query.get('url')?.trim() || '';
    try {
      if (!path.has('host'))
        return input ? { input, target: parseGitHubTarget(input) } : { input };
      const identity = {
        host: path.get('host') ?? '',
        org: path.get('org') ?? '',
        repo: path.get('repo') ?? '',
      };
      input =
        'https://' + [identity.host, identity.org, identity.repo].join('/');
      const target = canonicalTarget(identity, query);
      return { input: displayTarget(identity, target.revision), target };
    } catch (error) {
      return {
        input,
        error:
          error instanceof Error ? error : new Error('Invalid repository URL.'),
      };
    }
  });
  protected readonly entry = linkedSignal(() => this.requested().input);
  private readonly submission = signal(0);
  protected readonly selection = resource({
    params: () => {
      const entry = this.requested();
      return this.active() && entry.input
        ? { entry, submission: this.submission() }
        : undefined;
    },
    loader: async ({ params: { entry }, abortSignal }) => {
      if (entry.error) throw entry.error;
      const target = entry.target;
      if (!target) return undefined;
      const requestedUrl = this.router.url;
      const key = target.key;
      const cached =
        'owner' in key
          ? this.navigation.takeResolvedId(key.owner, key.repo)
          : undefined;
      const repo =
        cached ?? (await resolveRepository(this.reader, key, abortSignal));
      if ('id' in key) {
        if (!abortSignal.aborted && this.router.url === requestedUrl) {
          await this.navigation.replaceId(repo, this.route.snapshot);
        }
        return undefined;
      }
      const identity: RepositoryIdentity = {
        host: 'github.com',
        org: repo.owner.login,
        repo: repo.name,
      };
      return {
        repo,
        target,
        identity,
        href: repositoryHref(identity.org, identity.repo),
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
    if (
      url === this.requested().input ||
      this.router.isActive(this.navigation.destination(url), {
        paths: 'exact',
        queryParams: 'exact',
        matrixParams: 'ignored',
        fragment: 'ignored',
      })
    ) {
      this.submission.update((n) => n + 1);
      return;
    }
    void this.navigation.open(url);
  }
}
