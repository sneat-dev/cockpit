import {
  afterNextRender,
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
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
import { GitHubAppConfirmAccessComponent } from './github-app-confirm-access.component';
import { RepositorySearch } from '../shared/repository-search';
import { DetailPaneDirective } from '../shared/detail-pane.directive';
import { NgTemplateOutlet } from '@angular/common';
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
import { RepositoryPreviewService } from './repository-preview.service';
import { GitHubConnectComponent } from './github-connect.component';
import { RelevantSpecReviewComponent } from './relevant-spec-review.component';
import { RepositoryArtifactsComponent } from './repository-artifacts.component';

export interface OrgRepoGroup {
  readonly account: GitHubAccount;
  readonly rows: GitHubRepo[];
  readonly more: boolean;
  readonly error?: string;
  readonly loading?: boolean;
}

@Component({
  selector: 'cockpit-github-audit-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    NgTemplateOutlet,
    DetailPaneDirective,
    GitHubAppInstallCardComponent,
    GitHubAppConfirmAccessComponent,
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
  protected readonly previews = inject(RepositoryPreviewService);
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
      const scope = this.previews.scope();
      return uid && scope && this.directoryVisible()
        ? { uid, scope, refresh: this.refreshNonce() }
        : undefined;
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
  protected readonly unverifiedInstallationIds = computed(() =>
    this.appInstallations.hasValue()
      ? (this.appInstallations.value().unverifiedInstallationIds ?? [])
      : [],
  );
  protected readonly linkingOn = computed(() =>
    this.appInstallations.hasValue()
      ? !!this.appInstallations.value().oauthClientId
      : false,
  );

  protected readonly hasAppInstallations = computed(() =>
    this.linkedInstallations().some((inst) => !inst.suspended),
  );

  protected readonly appRepos = resource({
    params: () => {
      const uid = this.userUid();
      const scope = this.previews.scope();
      if (
        !uid ||
        !scope ||
        !this.directoryVisible() ||
        !this.hasAppInstallations()
      )
        return undefined;
      return { uid, scope, refresh: this.refreshNonce() };
    },
    loader: ({ params, abortSignal }) =>
      this.githubApp.listRepositories(params.uid, abortSignal),
  });
  protected retryApp() {
    if (this.appInstallations.error()) this.appInstallations.reload();
    else this.appRepos.reload();
  }
  protected readonly privateAccess = computed(() => {
    const data = this.appRepos.hasValue() ? this.appRepos.value() : null;
    return data?.repositories.some((repo) => repo.private === true)
      ? data
      : null;
  });

  protected togglePreviews(event: Event) {
    const box = event.target as HTMLInputElement;
    const data = this.privateAccess();
    if (box.checked && data) this.previews.save(data, true);
    else this.previews.clear();
    box.checked = !!this.previews.current();
  }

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

  protected readonly account = computed(() => {
    const id = this.githubId();
    if (this.self.hasValue()) return this.self.value();
    return id && !this.self.error() ? this.api.cachedAccount(id) : undefined;
  });
  protected readonly login = computed(() => this.account()?.login);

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

  protected readonly organizationPage = computed(() => {
    if (this.orgs.hasValue()) return this.orgs.value();
    const login = this.login();
    return login && !this.orgs.error()
      ? this.api.cachedOrganizations(login, this.orgPage())
      : undefined;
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
    const self = this.account();
    if (self) add(self);
    for (const org of this.organizationPage()?.rows ?? []) {
      add({ login: org.login, type: 'Organization' });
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

  private readonly requestedOrg = linkedSignal(() => {
    this.userUid();
    this.githubId();
    return this.queryParams().get('org')?.trim() || 'all';
  });
  private readonly checkingOwners = computed(
    () =>
      this.orgs.isLoading() ||
      this.appInstallations.isLoading() ||
      this.appRepos.isLoading(),
  );

  protected readonly selectedOrg = computed(() => {
    const requested = this.requestedOrg().toLowerCase();
    if (requested === 'all') return 'all';
    return (
      this.allAccounts().find((acc) => acc.login.toLowerCase() === requested)
        ?.login ?? (this.checkingOwners() ? this.requestedOrg() : 'all')
    );
  });

  protected readonly selectedAccount = computed<GitHubAccount | undefined>(
    () => {
      const org = this.selectedOrg();
      if (org === 'all') return undefined;
      return this.allAccounts().find((acc) => acc.login === org);
    },
  );

  protected readonly searchQuery = inject(RepositorySearch).query;
  protected readonly hideForks = signal(false);
  protected readonly branchCounts = signal<Record<string, number>>({});

  // A deep link can use different casing from the verified GitHub login.
  private readonly ownerKey = computed(() => this.selectedOrg().toLowerCase());

  protected readonly repoPage = linkedSignal(() => {
    this.ownerKey();
    return 1;
  });

  // Only public pages use the browser cache. An installation response
  // takes precedence, including when it authorizes zero repositories.
  private readonly installedRows = computed(() => {
    const byOwner = new Map<string, GitHubRepo[]>();
    const data = this.appRepos.hasValue() ? this.appRepos.value() : null;
    for (const inst of data?.installations ?? []) {
      if (!inst.suspended) byOwner.set(inst.account_login.toLowerCase(), []);
    }
    for (const repo of data?.repositories ?? []) {
      byOwner.get(repo.owner.toLowerCase())?.push(this.mapAppRepo(repo));
    }
    return byOwner;
  });

  private readonly retries = linkedSignal(() => {
    this.refreshNonce();
    return new Map<string, number>();
  });

  protected retryOwner(login: string) {
    this.retries.update((counts) =>
      new Map(counts).set(login, (counts.get(login) ?? 0) + 1),
    );
  }

  private readonly requests = computed(() => {
    const selected = this.selectedAccount();
    if (!selected && this.selectedOrg() !== 'all') return [];
    const accounts = selected ? [selected] : this.allAccounts();
    const page = selected ? this.repoPage() : 1;
    const refresh = this.refreshNonce();
    return accounts.map((account) => ({
      account,
      page,
      refresh,
      installed: this.installedRows().get(account.login.toLowerCase()),
      key: [
        this.githubId(),
        account.type,
        account.login,
        page,
        refresh,
        this.retries().get(account.login) ?? 0,
      ].join(':'),
    }));
  });

  private readonly publicPages = signal(new Map<string, OrgRepoGroup>());

  // Reconcile by owner so discovering another organization never restarts
  // a pending request or removes the results of a faster one.
  private watchPublicPages() {
    const jobs = new Map<string, AbortController>();
    inject(DestroyRef).onDestroy(() => {
      for (const job of jobs.values()) job.abort();
    });
    effect(() => {
      const requests = this.requests().filter((r) => !r.installed);
      const keys = new Set(requests.map((r) => r.key));
      for (const [key, job] of jobs) {
        if (keys.has(key)) continue;
        job.abort();
        jobs.delete(key);
        this.publicPages.update((pages) => {
          const next = new Map(pages);
          next.delete(key);
          return next;
        });
      }
      for (const { key, account, page, refresh } of requests) {
        if (jobs.has(key)) continue;
        const job = new AbortController();
        jobs.set(key, job);
        const publish = (group: OrgRepoGroup) => {
          if (!job.signal.aborted)
            this.publicPages.update((pages) => new Map(pages).set(key, group));
        };
        const cached = this.api.cachedRepos(account, page) ?? {
          rows: [],
          more: false,
        };
        publish({ account, ...cached, loading: true });
        this.api.repos(account, page, job.signal, refresh > 0).then(
          (result) => publish({ account, ...result }),
          (error) =>
            publish({
              account,
              rows: [],
              more: false,
              error:
                error instanceof Error
                  ? error.message
                  : 'Could not load repositories.',
            }),
        );
      }
    });
  }

  protected readonly groups = computed<OrgRepoGroup[]>(() =>
    this.requests().map(({ key, account, installed }) =>
      installed
        ? { account, rows: installed, more: false }
        : (this.publicPages().get(key) ?? {
            account,
            rows: [],
            more: false,
            loading: true,
          }),
    ),
  );
  protected readonly refreshing = computed(
    () =>
      this.self.isLoading() ||
      this.checkingOwners() ||
      this.groups().some((group) => group.loading),
  );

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
    for (const group of this.groups()) {
      const attention = group.rows.reduce(
        (sum, r) => sum + (r.open_issues_count ? r.open_issues_count : 0),
        0,
      );
      stats[group.account.login] = {
        repos: group.rows.length,
        more: group.more,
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
    const query = this.searchQuery().trim().toLowerCase();
    const hideForks = this.hideForks();
    return this.groups()
      .map((group) => {
        const filtered = this.applyFilters(group.rows, query, hideForks);
        return {
          ...group,
          filteredRows: filtered,
          totalCount: group.rows.length,
        };
      })
      .filter((group) => {
        if (this.selectedAccount() || (!query && !hideForks)) return true;
        return group.filteredRows.length > 0 || !!group.error;
      });
  });

  // Opening a different account should never refetch its first page.
  private readonly chosenOwner = linkedSignal(() => {
    this.userUid();
    this.githubId();
    this.orgPage();
    return '';
  });
  // Keep a deliberate collapse through background updates. A new search or
  // account scope should reveal matching repositories again.
  private readonly collapsed = linkedSignal(() => {
    this.githubId();
    this.orgPage();
    this.ownerKey();
    this.searchQuery();
    this.hideForks();
    return false;
  });
  protected readonly expandedOwner = computed(() => {
    if (this.collapsed()) return undefined;
    const groups = this.filteredGroups();
    const chosen = this.chosenOwner();
    return (
      groups.find((g) => g.account.login === chosen) ??
      groups.find((g) => g.filteredRows.length) ??
      groups[0]
    )?.account.login;
  });

  protected toggleOwner(login: string, button: HTMLButtonElement): void {
    this.projectLinks()?.close();
    this.repo.set(undefined);
    if (this.expandedOwner() === login) {
      this.collapsed.set(true);
      return;
    }
    this.collapsed.set(false);
    this.chosenOwner.set(login);
    // Collapsing a long preceding list moves the new heading above the viewport.
    afterNextRender(
      () => {
        if (button.isConnected) button.scrollIntoView({ block: 'nearest' });
      },
      { injector: this.injector },
    );
  }

  private readonly projectLinks = viewChild(ProjectLinksComponent);
  private readonly content = viewChild(IonContent);

  protected showActions(repo: GitHubRepo, event: Event) {
    this.repo.set(undefined);
    this.chosenOwner.set(repo.owner.login);
    this.projectLinks()?.open(repo, event);
  }

  protected readonly repo = linkedSignal<GitHubRepo | undefined>(() => {
    this.userUid();
    this.githubId();
    this.ownerKey();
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
            useApp:
              repo.private ||
              this.linkedInstallations().some(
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
      if (repo.private)
        throw new Error(
          'Could not load private branches through the GitHub App.',
        );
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
    this.watchPublicPages();
    effect(() => {
      this.searchQuery();
      this.hideForks();
      this.repoPage();
      void this.content()?.scrollToTop(0);
    });
    effect(() => {
      // A refresh can temporarily omit the selected App installation.
      // Only clear a detail after the updated directory has settled.
      const current = this.repo();
      const links = this.projectLinks();
      const action = links?.repo();
      if ((!current && !action) || this.refreshing()) return;
      const group = this.filteredGroups().find(
        (g) => g.account.login === this.expandedOwner(),
      );
      if (current && !group?.filteredRows.some((r) => this.isSelectedRepo(r)))
        this.repo.set(undefined);
      if (
        action &&
        !group?.filteredRows.some(
          (r) => (r.owner.login + '/' + r.name).toLowerCase() === action,
        )
      )
        links?.close();
    });
    effect(() => {
      // GitHubAuditService only returns public rows. Every private row must
      // still be present in the verified App response after a refresh.
      const active = this.repo();
      if (!active?.private || this.checkingOwners()) return;
      const verified = this.installedRows().get(
        active.owner.login.toLowerCase(),
      );
      if (!verified?.some((row) => row.name === active.name))
        this.repo.set(undefined);
    });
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
        (r.owner.login + '/' + r.name).toLowerCase().includes(query) ||
        (r.description?.toLowerCase().includes(query) ?? false)
      );
    });
  }

  protected selectOrg(org: string): void {
    if (org !== 'all') this.chosenOwner.set(org);
    this.requestedOrg.set(org);
    this.collapsed.set(false);
  }

  protected selectRepo(repo: GitHubRepo): void {
    this.chosenOwner.set(repo.owner.login);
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
