import {
  afterNextRender,
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  Injector,
  computed,
  effect,
  inject,
  linkedSignal,
  resource,
  signal,
  viewChild,
} from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { IonContent } from '@ionic/angular/ion-content';
import { ProjectLinksComponent } from '../portfolio/project-links.component';
import { GitHubSignInComponent } from '../auth/github-sign-in.component';
import { CockpitAuthService } from '../auth/cockpit-auth.service';
import { repositoryCommands } from '../explore/repository-navigation.service';
import { PublicRepositoryEntryComponent } from '../shared/root/public-repository-entry.component';
import { GitHubAppInstallCardComponent } from './github-app-install-card.component';
import {
  GitHubAppInstallation,
  GitHubAppRepository,
  GitHubAppService,
} from './github-app.service';
import {
  GitHubAccount,
  GitHubAuditService,
  GitHubBranch,
  GitHubRepo,
} from './github-audit.service';
import { GitHubConnectComponent } from './github-connect.component';
import { RelevantSpecReviewComponent } from './relevant-spec-review.component';
import { RepositoryArtifactsComponent } from './repository-artifacts.component';

export interface OrgRepoGroup {
  readonly account: GitHubAccount;
  readonly rows: GitHubRepo[];
  readonly more: boolean;
  readonly error?: string;
}

@Component({
  selector: 'cockpit-github-audit-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    GitHubAppInstallCardComponent,
    ProjectLinksComponent,
    GitHubConnectComponent,
    GitHubSignInComponent,
    RouterLink,
    PublicRepositoryEntryComponent,
    IonContent,
    RepositoryArtifactsComponent,
    RelevantSpecReviewComponent,
  ],
  templateUrl: './github-audit-page.component.html',
  styleUrl: './github-audit-page.component.scss',
})
export class GitHubAuditPageComponent {
  private readonly api = inject(GitHubAuditService);
  private readonly githubApp = inject(GitHubAppService);
  private readonly auth = inject(CockpitAuthService);
  private readonly route = inject(ActivatedRoute);
  private readonly queryParams = toSignal(this.route.queryParamMap, {
    initialValue: this.route.snapshot.queryParamMap,
  });

  protected readonly directoryVisible = signal(true);
  ionViewWillEnter() {
    this.directoryVisible.set(true);
  }
  ionViewWillLeave() {
    this.directoryVisible.set(false);
  }
  protected readonly status = this.auth.status;
  protected readonly userUid = computed(() => this.auth.user()?.uid);
  protected readonly repositoryCommands = repositoryCommands;
  protected readonly connectedUid = signal('');
  protected readonly dismissedConnectedNotice = signal(false);

  protected readonly appInstallations = resource({
    params: () => {
      const uid = this.userUid();
      return uid ? { uid, refresh: this.refreshNonce() } : undefined;
    },
    loader: ({ params, abortSignal }) =>
      this.githubApp.listInstallations(params.uid, abortSignal),
  });

  protected readonly linkedInstallations = computed<
    readonly GitHubAppInstallation[]
  >(() =>
    this.appInstallations.hasValue()
      ? this.appInstallations.value().installations
      : [],
  );

  protected readonly hasAppInstallations = computed(() =>
    this.linkedInstallations().some((inst) => !inst.suspended),
  );

  protected readonly appRepos = resource({
    params: () => {
      const uid = this.userUid();
      if (!uid || !this.hasAppInstallations()) return undefined;
      return { uid, refresh: this.refreshNonce() };
    },
    loader: ({ params, abortSignal }) =>
      this.githubApp.listRepositories(params.uid, abortSignal),
  });
  protected readonly identity = (repo: GitHubRepo) => ({
    host: 'github.com',
    org: repo.owner.login,
    repo: repo.name,
  });

  protected readonly justConnectedGitHub = computed(
    () =>
      !this.dismissedConnectedNotice() &&
      !!this.connectedUid() &&
      this.auth.user()?.uid === this.connectedUid() &&
      !!this.githubId(),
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
  protected readonly refreshNonce = signal(0);

  protected readonly orgs = resource({
    params: () => {
      const login = this.login();
      return login
        ? {
            login,
            page: this.orgPage(),
            expanded: this.extraOrgs(),
            refresh: this.refreshNonce(),
          }
        : undefined;
    },
    loader: ({ params, abortSignal }) =>
      this.api.organizations(
        params.login,
        params.page,
        abortSignal,
        params.refresh > 0,
      ),
  });

  protected readonly allAccounts = computed<GitHubAccount[]>(() => {
    const accounts: GitHubAccount[] = [];
    const seen = new Set<string>();
    const add = (acc: GitHubAccount) => {
      const key = acc.login.toLowerCase();
      if (!seen.has(key)) {
        seen.add(key);
        accounts.push(acc);
      }
    };
    if (this.self.hasValue()) {
      add(this.self.value());
    }
    if (this.orgs.hasValue()) {
      for (const org of this.orgs.value().rows) {
        add({ login: org.login, type: 'Organization' });
      }
    }
    const appRepos = this.appRepos.hasValue() ? this.appRepos.value() : null;
    if (appRepos) {
      for (const inst of appRepos.installations) {
        if (!inst.suspended) {
          add({ login: inst.account_login, type: inst.account_type });
        }
      }
    }
    return accounts;
  });

  protected readonly extraAppAccounts = computed<GitHubAccount[]>(() => {
    const publicLogins = new Set<string>();
    if (this.self.hasValue()) {
      publicLogins.add(this.self.value().login.toLowerCase());
    }
    if (this.orgs.hasValue()) {
      for (const org of this.orgs.value().rows) {
        publicLogins.add(org.login.toLowerCase());
      }
    }
    return this.allAccounts().filter(
      (acc) => !publicLogins.has(acc.login.toLowerCase()),
    );
  });

  private mapAppRepo(repo: GitHubAppRepository): GitHubRepo {
    return {
      name: repo.name,
      owner: { login: repo.owner },
      description: repo.description ?? null,
      language: repo.language ?? null,
      open_issues_count: repo.open_issues_count,
      stargazers_count: repo.stargazers_count,
      private: repo.private,
      archived: repo.archived,
      fork: repo.fork,
      default_branch: repo.default_branch,
      pushed_at: repo.pushed_at ?? null,
    };
  }

  protected readonly selectedOrg = linkedSignal<string>(() => {
    const requested = this.queryParams().get('org')?.trim();
    const accounts = this.allAccounts();
    if (
      requested &&
      accounts.some(
        (acc) => acc.login.toLowerCase() === requested.toLowerCase(),
      )
    ) {
      return (
        accounts.find(
          (acc) => acc.login.toLowerCase() === requested.toLowerCase(),
        )?.login ?? 'all'
      );
    }
    return 'all';
  });

  protected readonly selectedAccount = computed<GitHubAccount | undefined>(
    () => {
      const org = this.selectedOrg();
      if (org === 'all') return undefined;
      return this.allAccounts().find((acc) => acc.login === org);
    },
  );

  protected readonly searchQuery = signal('');
  protected readonly hideForks = signal(false);
  protected readonly branchCounts = signal<Record<string, number>>({});

  protected readonly repoPage = linkedSignal(() => {
    this.selectedOrg();
    return 1;
  });

  protected readonly groupedRepos = resource({
    params: () => {
      if (this.selectedOrg() !== 'all') return undefined;
      if (!this.self.hasValue() || this.orgs.isLoading()) return undefined;
      return {
        accounts: this.allAccounts(),
        expanded: this.extraOrgs(),
        orgPage: this.orgPage(),
        refresh: this.refreshNonce(),
        appData: this.appRepos.hasValue() ? this.appRepos.value() : null,
      };
    },
    loader: async ({ params, abortSignal }): Promise<OrgRepoGroup[]> => {
      const appByOwner = new Map<string, GitHubRepo[]>();
      if (params.appData) {
        for (const repo of params.appData.repositories) {
          const key = repo.owner.toLowerCase();
          const list = appByOwner.get(key) ?? [];
          list.push(this.mapAppRepo(repo));
          appByOwner.set(key, list);
        }
      }
      const installedOwners = new Set(
        (params.appData?.installations ?? [])
          .filter((inst) => !inst.suspended)
          .map((inst) => inst.account_login.toLowerCase()),
      );

      const settled = await Promise.allSettled(
        params.accounts.map((account) => {
          const ownerKey = account.login.toLowerCase();
          if (installedOwners.has(ownerKey)) {
            return Promise.resolve({
              rows: appByOwner.get(ownerKey) ?? [],
              more: false,
            });
          }
          return this.api.repos(account, 1, abortSignal, params.refresh > 0);
        }),
      );
      return params.accounts.map((account, index) => {
        const result = settled[index];
        if (result.status === 'fulfilled') {
          return {
            account,
            rows: result.value.rows,
            more: result.value.more,
          };
        }
        const message =
          result.reason instanceof Error
            ? result.reason.message
            : 'Could not load repositories for this organization.';
        return {
          account,
          rows: [],
          more: false,
          error: message,
        };
      });
    },
  });

  protected readonly singleOrgRepos = resource({
    params: () => {
      const account = this.selectedAccount();
      return account
        ? {
            account,
            page: this.repoPage(),
            refresh: this.refreshNonce(),
            appData: this.appRepos.hasValue() ? this.appRepos.value() : null,
          }
        : undefined;
    },
    loader: ({ params, abortSignal }) => {
      const ownerKey = params.account.login.toLowerCase();
      const installed = (params.appData?.installations ?? []).some(
        (inst) =>
          !inst.suspended && inst.account_login.toLowerCase() === ownerKey,
      );
      if (installed && params.appData) {
        return Promise.resolve({
          rows: params.appData.repositories
            .filter((r) => r.owner.toLowerCase() === ownerKey)
            .map((r) => this.mapAppRepo(r)),
          more: false,
        });
      }
      return this.api.repos(
        params.account,
        params.page,
        abortSignal,
        params.refresh > 0,
      );
    },
  });

  protected readonly hasActiveFilters = computed(
    () => this.searchQuery().trim().length > 0 || this.hideForks(),
  );

  protected readonly orgStats = computed<
    Record<string, { repos: number; more: boolean; attention: number }>
  >(() => {
    const stats: Record<
      string,
      { repos: number; more: boolean; attention: number }
    > = {};
    if (this.groupedRepos.hasValue()) {
      for (const group of this.groupedRepos.value()) {
        const attention =
          (group.error ? 1 : 0) +
          group.rows.reduce(
            (sum, r) => sum + (r.open_issues_count ? r.open_issues_count : 0),
            0,
          );
        stats[group.account.login] = {
          repos: group.rows.length,
          more: group.more,
          attention,
        };
      }
    }
    const single = this.selectedAccount();
    if (single && this.singleOrgRepos.hasValue()) {
      const value = this.singleOrgRepos.value();
      const attention = value.rows.reduce(
        (sum, r) => sum + (r.open_issues_count ? r.open_issues_count : 0),
        0,
      );
      stats[single.login] = {
        repos: value.rows.length,
        more: value.more,
        attention,
      };
    }
    return stats;
  });

  protected readonly totalOrgStats = computed(() => {
    const entries = Object.values(this.orgStats());
    if (!entries.length) return null;
    return {
      repos: entries.reduce((sum, s) => sum + s.repos, 0),
      more: entries.some((s) => s.more),
      attention: entries.reduce((sum, s) => sum + s.attention, 0),
    };
  });

  protected readonly filteredGroups = computed(() => {
    if (!this.groupedRepos.hasValue()) return [];
    const query = this.searchQuery().trim().toLowerCase();
    const hideForks = this.hideForks();
    return this.groupedRepos
      .value()
      .map((group) => {
        const filtered = this.applyFilters(group.rows, query, hideForks);
        return {
          ...group,
          filteredRows: filtered,
          totalCount: group.rows.length,
        };
      })
      .filter((group) => {
        if (!query && !hideForks) return true;
        return group.filteredRows.length > 0 || !!group.error;
      });
  });

  protected readonly filteredSingleOrgRepos = computed(() => {
    if (!this.singleOrgRepos.hasValue()) return [];
    return this.applyFilters(
      this.singleOrgRepos.value().rows,
      this.searchQuery().trim().toLowerCase(),
      this.hideForks(),
    );
  });

  protected readonly repo = linkedSignal<GitHubRepo | undefined>(() => {
    this.selectedOrg();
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
      return repo
        ? {
            repo,
            page: this.branchPage(),
            uid: this.userUid(),
            useApp: this.linkedInstallations().some(
              (inst) =>
                !inst.suspended &&
                inst.account_login.toLowerCase() ===
                  repo.owner.login.toLowerCase(),
            ),
          }
        : undefined;
    },
    loader: async ({ params: { repo, page, uid, useApp }, abortSignal }) => {
      if (useApp && uid) {
        const appResult = await this.githubApp.listBranches(
          uid,
          repo.owner.login,
          repo.name,
          page,
          abortSignal,
        );
        if (appResult) {
          return {
            rows: appResult.branches.map((b) => ({
              name: b.name,
              protected: b.protected,
              commit: { sha: b.commit_sha },
            })),
            more: appResult.has_more,
          };
        }
      }
      return this.api.branches(repo.owner.login, repo.name, page, abortSignal);
    },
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

  constructor() {
    effect(() => {
      const active = this.repo();
      if (!active || !this.branches.hasValue() || this.branchPage() !== 1)
        return;
      const value = this.branches.value();
      if (!value.more) {
        const key = this.repoKey(active);
        this.branchCounts.update((counts) =>
          counts[key] === value.rows.length
            ? counts
            : { ...counts, [key]: value.rows.length },
        );
      }
    });
  }

  protected refreshRepos(): void {
    this.refreshNonce.update((n) => n + 1);
  }

  protected repoKey(repo: GitHubRepo): string {
    return `${repo.owner.login.toLowerCase()}/${repo.name.toLowerCase()}`;
  }

  protected branchCountFor(repo: GitHubRepo): number | null {
    const live = this.branchCounts()[this.repoKey(repo)];
    if (live !== undefined) return live;
    return this.api.getCachedBranchCount(repo.owner.login, repo.name);
  }

  protected formatPushAge(iso: string | null): string {
    if (!iso) return 'No pushes';
    const pushedMs = Date.parse(iso);
    if (!Number.isFinite(pushedMs)) return iso.slice(0, 10);
    const diffDays = Math.floor((Date.now() - pushedMs) / 86_400_000);
    if (diffDays <= 0) return 'today';
    if (diffDays < 30) return `${diffDays}d ago`;
    const diffMonths = Math.floor(diffDays / 30);
    if (diffMonths < 12) return `${diffMonths}mo ago`;
    return iso.slice(0, 10);
  }

  private applyFilters(
    rows: GitHubRepo[],
    query: string,
    hideForks: boolean,
  ): GitHubRepo[] {
    return rows.filter((r) => {
      if (hideForks && r.fork) return false;
      if (!query) return true;
      return (
        r.name.toLowerCase().includes(query) ||
        r.owner.login.toLowerCase().includes(query) ||
        (r.description?.toLowerCase().includes(query) ?? false)
      );
    });
  }

  protected selectOrg(org: string): void {
    this.selectedOrg.set(org);
  }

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

  protected isSelectedRepo(candidate: GitHubRepo): boolean {
    const active = this.repo();
    return (
      active?.name === candidate.name &&
      active?.owner.login === candidate.owner.login
    );
  }

  protected onSearchInput(event: Event): void {
    this.searchQuery.set((event.target as HTMLInputElement).value);
  }

  protected toggleHideForks(): void {
    this.hideForks.update((value) => !value);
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
