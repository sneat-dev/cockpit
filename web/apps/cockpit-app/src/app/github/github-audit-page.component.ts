import {
  afterNextRender,
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  Injector,
  computed,
  inject,
  linkedSignal,
  resource,
  signal,
  viewChild,
} from '@angular/core';
import { RouterLink } from '@angular/router';
import { IonContent } from '@ionic/angular/ion-content';
import { GitHubSignInComponent } from '../auth/github-sign-in.component';
import { repositoryCommands } from '../explore/repository-navigation.service';
import { PublicRepositoryEntryComponent } from '../shared/root/public-repository-entry.component';
import { CockpitAuthService } from '../auth/cockpit-auth.service';
import {
  GitHubAccount,
  GitHubAuditService,
  GitHubBranch,
  GitHubRepo,
} from './github-audit.service';
import { RepositoryArtifactsComponent } from './repository-artifacts.component';

import { GitHubConnectComponent } from './github-connect.component';
import { RelevantSpecReviewComponent } from './relevant-spec-review.component';
import { SaveRepositoryButtonComponent } from './save-repository-button.component';
import { SavedRepositoriesComponent } from './saved-repositories.component';

@Component({
  selector: 'cockpit-github-audit-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    GitHubConnectComponent,
    GitHubSignInComponent,
    RouterLink,
    PublicRepositoryEntryComponent,
    SaveRepositoryButtonComponent,
    SavedRepositoriesComponent,
    IonContent,
    RepositoryArtifactsComponent,
    RelevantSpecReviewComponent,
  ],
  providers: [GitHubAuditService],
  templateUrl: './github-audit-page.component.html',
  styleUrl: './github-audit-page.component.scss',
})
export class GitHubAuditPageComponent {
  private readonly api = inject(GitHubAuditService);
  private readonly auth = inject(CockpitAuthService);
  protected readonly status = this.auth.status;
  protected readonly repositoryCommands = repositoryCommands;
  protected readonly connectedUid = signal('');
  protected readonly identity = (repo: GitHubRepo) => ({
    host: 'github.com',
    org: repo.owner.login,
    repo: repo.name,
  });
  protected readonly justConnectedGitHub = computed(
    () => !!this.connectedUid() && this.auth.user()?.uid === this.connectedUid() && !!this.githubId(),
  );
  protected readonly githubId = computed(() => this.auth.user()?.githubId);
  protected readonly self = resource({
    params: this.githubId,
    loader: ({ params, abortSignal }) => this.api.account(params, abortSignal),
  });
  protected readonly login = computed(() =>
    this.self.hasValue() ? this.self.value().login : undefined,
  );
  protected readonly orgPage = linkedSignal(() => {
    this.login();
    return 1;
  });
  protected readonly extraOrgs = linkedSignal(() => {
    this.login();
    return false;
  });
  protected readonly authorizing = signal(false);
  protected readonly authorizationError = signal('');
  protected readonly orgs = resource({
    params: () => {
      const login = this.login();
      return login
        ? { login, page: this.orgPage(), expanded: this.extraOrgs() }
        : undefined;
    },
    loader: ({ params, abortSignal }) =>
      this.api.organizations(params.login, params.page, abortSignal),
  });

  protected readonly account = linkedSignal<GitHubAccount | undefined>(() =>
    this.self.hasValue() ? this.self.value() : undefined,
  );
  protected readonly repoPage = linkedSignal(() => {
    this.account();
    return 1;
  });
  protected readonly repos = resource({
    params: () => {
      const account = this.account();
      return account ? { account, page: this.repoPage() } : undefined;
    },
    loader: ({ params, abortSignal }) =>
      this.api.repos(params.account, params.page, abortSignal),
  });
  protected readonly repo = linkedSignal<GitHubRepo | undefined>(() => {
    this.account();
    this.repoPage();
    return undefined;
  });
  protected readonly branchPage = linkedSignal(() => {
    this.repo();
    return 1;
  });
  protected readonly branches = resource({
    params: () => {
      const repo = this.repo();
      return repo ? { repo, page: this.branchPage() } : undefined;
    },
    loader: ({ params: { repo, page }, abortSignal }) =>
      this.api.branches(repo.owner.login, repo.name, page, abortSignal),
  });
  protected readonly selectedBranch = linkedSignal<GitHubBranch | undefined>(
    () => {
      this.repo();
      this.branchPage();
      return undefined;
    },
  );
  protected readonly defaultBranch = resource({
    params: () => {
      const repo = this.repo(),
        branch = this.selectedBranch();
      return repo && branch ? { repo, branch } : undefined;
    },
    loader: ({ params: { repo, branch }, abortSignal }) => {
      if (branch.name === repo.default_branch) return Promise.resolve(branch);
      return this.api.branch(
        repo.owner.login,
        repo.name,
        repo.default_branch,
        abortSignal,
      );
    },
  });
  protected readonly comparison = resource({
    params: () => {
      const repo = this.repo(),
        branch = this.selectedBranch(),
        base = this.defaultBranch.hasValue()
          ? this.defaultBranch.value()
          : undefined;
      return repo && branch && base ? { repo, branch, base } : undefined;
    },
    loader: ({ params: { repo, branch, base }, abortSignal }) => {
      if (base.commit.sha === branch.commit.sha)
        return Promise.resolve({ ahead_by: 0, behind_by: 0 });
      return this.api.compare(
        repo.owner.login,
        repo.name,
        base.commit.sha,
        branch.commit.sha,
        abortSignal,
      );
    },
  });

  private readonly injector = inject(Injector);
  private readonly branchHeading =
    viewChild<ElementRef<HTMLElement>>('branchHeading');
  private readonly auditPanel =
    viewChild<ElementRef<HTMLElement>>('auditPanel');

  protected selectRepo(repo: GitHubRepo): void {
    this.repo.set(repo);
    afterNextRender(() => this.branchHeading()?.nativeElement.focus(), {
      injector: this.injector,
    });
  }

  protected selectBranch(branch: GitHubBranch): void {
    this.selectedBranch.set(branch);
    afterNextRender(() => this.auditPanel()?.nativeElement.focus(), {
      injector: this.injector,
    });
  }

  protected async authorize(): Promise<void> {
    this.authorizing.set(true);
    this.authorizationError.set('');
    try {
      await this.api.authorizeOrganizations();
      this.orgPage.set(1);
      this.extraOrgs.set(true);
      this.orgs.reload();
    } catch {
      this.authorizationError.set(
        'Organization access was not authorized. You can continue with public memberships.',
      );
    } finally {
      this.authorizing.set(false);
    }
  }
}
