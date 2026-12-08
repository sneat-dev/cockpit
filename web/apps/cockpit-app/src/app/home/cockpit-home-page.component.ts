import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  afterNextRender,
  computed,
  inject,
  Injector,
  resource,
  signal,
  viewChild,
} from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { RouterLink } from '@angular/router';
import { CockpitAuthService } from '../auth/cockpit-auth.service';
import { GitHubAppInstallCardComponent } from '../github/github-app-install-card.component';
import {
  GitHubAppInstallation,
  GitHubAppService,
} from '../github/github-app.service';
import { GitHubAuditService } from '../github/github-audit.service';
import { PublicDemoRepositoriesComponent } from '../shared/root/public-demo-repositories.component';
import { PublicRepositoryEntryComponent } from '../shared/root/public-repository-entry.component';
import { MyMachinesComponent } from './my-machines.component';
import { PersonalMachinesService } from './personal-machines.service';

interface AttentionItem {
  readonly id: string;
  readonly severity: 'action' | 'info';
  readonly title: string;
  readonly description: string;
  readonly ctaLabel: string;
  readonly ctaLink: string;
  readonly external?: boolean;
}

interface GitHubOrgChip {
  readonly login: string;
  readonly kind: 'Personal' | 'Organization';
}

export interface LocalEffort {
  readonly id: string;
  readonly title: string;
  readonly scope?: string;
  readonly status: 'active' | 'completed';
  readonly createdAt: string;
}

export interface LocalSession {
  readonly id: string;
  readonly goal: string;
  readonly repo?: string;
  readonly agent: string;
  readonly status: 'running' | 'ended';
  readonly startedAt: string;
}

const EFFORTS_STORAGE_KEY = 'sneat.cockpit.efforts';
const EPICS_STORAGE_KEY = 'sneat.cockpit.epics';
const SESSIONS_STORAGE_KEY = 'sneat.cockpit.sessions';

@Component({
  selector: 'cockpit-home-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    RouterLink,
    GitHubAppInstallCardComponent,
    PublicDemoRepositoriesComponent,
    PublicRepositoryEntryComponent,
    MyMachinesComponent,
  ],
  providers: [PersonalMachinesService],
  templateUrl: './cockpit-home-page.component.html',
  styleUrl: './cockpit-home-page.component.scss',
})
export class CockpitHomePageComponent {
  private readonly auth = inject(CockpitAuthService);
  private readonly fleet = inject(PersonalMachinesService);
  private readonly github = inject(GitHubAuditService);
  private readonly githubApp = inject(GitHubAppService);

  protected readonly machines = rxResource({
    params: () => this.auth.user()?.uid,
    stream: ({ params }) => this.fleet.list(params),
  });

  protected readonly appInstallations = resource({
    params: () => this.auth.user()?.uid,
    loader: ({ params, abortSignal }) =>
      this.githubApp.listInstallations(params, abortSignal),
  });

  protected readonly linkedInstallations = computed<
    readonly GitHubAppInstallation[]
  >(() =>
    this.appInstallations.hasValue()
      ? this.appInstallations.value().installations
      : [],
  );

  protected readonly githubId = computed(() => this.auth.user()?.githubId);
  protected readonly githubConnected = computed(() => Boolean(this.githubId()));

  protected readonly githubAccount = resource({
    params: this.githubId,
    loader: ({ params, abortSignal }) => this.github.account(params, abortSignal),
  });

  protected readonly githubOrgs = resource({
    params: () =>
      this.githubAccount.hasValue()
        ? this.githubAccount.value().login
        : undefined,
    loader: ({ params, abortSignal }) =>
      this.github.organizations(params, 1, abortSignal),
  });

  protected readonly machineCount = computed<number | null>(() =>
    this.machines.hasValue() ? this.machines.value().length : null,
  );

  private readonly injector = inject(Injector);
  private readonly effortTitleInput =
    viewChild<ElementRef<HTMLInputElement>>('effortTitleInput');
  private readonly epicTitleInput =
    viewChild<ElementRef<HTMLInputElement>>('epicTitleInput');
  private readonly sessionGoalInput =
    viewChild<ElementRef<HTMLInputElement>>('sessionGoalInput');

  protected readonly efforts = signal<LocalEffort[]>(
    this.loadLocalItems<LocalEffort>(EFFORTS_STORAGE_KEY),
  );
  protected readonly creatingEffort = signal(false);
  protected readonly draftEffortTitle = signal('');
  protected readonly draftEffortScope = signal('');

  protected readonly epics = signal<LocalEffort[]>(
    this.loadLocalItems<LocalEffort>(EPICS_STORAGE_KEY),
  );
  protected readonly creatingEpic = signal(false);
  protected readonly draftEpicTitle = signal('');
  protected readonly draftEpicScope = signal('');

  protected readonly sessions = signal<LocalSession[]>(
    this.loadLocalItems<LocalSession>(SESSIONS_STORAGE_KEY),
  );
  protected readonly creatingSession = signal(false);
  protected readonly draftSessionGoal = signal('');
  protected readonly draftSessionRepo = signal('');
  protected readonly draftSessionAgent = signal('Claude Code');
  protected readonly sessionAgents = [
    'Claude Code',
    'Codex',
    'OpenCode',
    'Antigravity',
    'Terminal',
  ] as const;

  protected readonly activeEffortsCount = computed(
    () => this.efforts().filter((e) => e.status === 'active').length,
  );
  protected readonly activeEpicsCount = computed(
    () => this.epics().filter((e) => e.status === 'active').length,
  );
  protected readonly activeSessionsCount = computed(
    () => this.sessions().filter((s) => s.status === 'running').length,
  );

  protected openNewEffort(): void {
    this.creatingEffort.set(true);
    afterNextRender(
      () => {
        const input = this.effortTitleInput()?.nativeElement;
        input?.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
        input?.focus();
      },
      { injector: this.injector },
    );
  }

  protected cancelNewEffort(): void {
    this.creatingEffort.set(false);
    this.draftEffortTitle.set('');
    this.draftEffortScope.set('');
  }

  protected onDraftTitle(event: Event): void {
    this.draftEffortTitle.set((event.target as HTMLInputElement).value);
  }

  protected onDraftScope(event: Event): void {
    this.draftEffortScope.set((event.target as HTMLInputElement).value);
  }

  protected createEffort(event: Event): void {
    event.preventDefault();
    const title = this.draftEffortTitle().trim();
    if (!title) return;
    const scope = this.draftEffortScope().trim();
    const effort: LocalEffort = {
      id: `effort-${Date.now()}`,
      title,
      ...(scope ? { scope } : {}),
      status: 'active',
      createdAt: new Date().toISOString(),
    };
    this.efforts.update((list) => {
      const next = [effort, ...list];
      this.saveLocalItems(EFFORTS_STORAGE_KEY, next);
      return next;
    });
    this.cancelNewEffort();
  }

  protected toggleEffortStatus(id: string): void {
    this.efforts.update((list) => {
      const next = list.map((item) =>
        item.id === id
          ? {
              ...item,
              status: (item.status === 'active' ? 'completed' : 'active') as
                | 'active'
                | 'completed',
            }
          : item,
      );
      this.saveLocalItems(EFFORTS_STORAGE_KEY, next);
      return next;
    });
  }

  protected openNewEpic(): void {
    this.creatingEpic.set(true);
    afterNextRender(
      () => {
        const input = this.epicTitleInput()?.nativeElement;
        input?.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
        input?.focus();
      },
      { injector: this.injector },
    );
  }

  protected cancelNewEpic(): void {
    this.creatingEpic.set(false);
    this.draftEpicTitle.set('');
    this.draftEpicScope.set('');
  }

  protected onDraftEpicTitle(event: Event): void {
    this.draftEpicTitle.set((event.target as HTMLInputElement).value);
  }

  protected onDraftEpicScope(event: Event): void {
    this.draftEpicScope.set((event.target as HTMLInputElement).value);
  }

  protected createEpic(event: Event): void {
    event.preventDefault();
    const title = this.draftEpicTitle().trim();
    if (!title) return;
    const scope = this.draftEpicScope().trim();
    const epic: LocalEffort = {
      id: `epic-${Date.now()}`,
      title,
      ...(scope ? { scope } : {}),
      status: 'active',
      createdAt: new Date().toISOString(),
    };
    this.epics.update((list) => {
      const next = [epic, ...list];
      this.saveLocalItems(EPICS_STORAGE_KEY, next);
      return next;
    });
    this.cancelNewEpic();
  }

  protected toggleEpicStatus(id: string): void {
    this.epics.update((list) => {
      const next = list.map((item) =>
        item.id === id
          ? {
              ...item,
              status: (item.status === 'active' ? 'completed' : 'active') as
                | 'active'
                | 'completed',
            }
          : item,
      );
      this.saveLocalItems(EPICS_STORAGE_KEY, next);
      return next;
    });
  }

  protected openNewSession(): void {
    this.creatingSession.set(true);
    afterNextRender(
      () => {
        const input = this.sessionGoalInput()?.nativeElement;
        input?.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
        input?.focus();
      },
      { injector: this.injector },
    );
  }

  protected cancelNewSession(): void {
    this.creatingSession.set(false);
    this.draftSessionGoal.set('');
    this.draftSessionRepo.set('');
    this.draftSessionAgent.set('Claude Code');
  }

  protected onDraftSessionGoal(event: Event): void {
    this.draftSessionGoal.set((event.target as HTMLInputElement).value);
  }

  protected onDraftSessionRepo(event: Event): void {
    this.draftSessionRepo.set((event.target as HTMLInputElement).value);
  }

  protected onDraftSessionAgent(event: Event): void {
    this.draftSessionAgent.set((event.target as HTMLSelectElement).value);
  }

  protected startSession(event: Event): void {
    event.preventDefault();
    const goal = this.draftSessionGoal().trim();
    if (!goal) return;
    const repo = this.draftSessionRepo().trim();
    const session: LocalSession = {
      id: `session-${Date.now()}`,
      goal,
      ...(repo ? { repo } : {}),
      agent: this.draftSessionAgent(),
      status: 'running',
      startedAt: new Date().toISOString(),
    };
    this.sessions.update((list) => {
      const next = [session, ...list];
      this.saveLocalItems(SESSIONS_STORAGE_KEY, next);
      return next;
    });
    this.cancelNewSession();
  }

  protected toggleSessionStatus(id: string): void {
    this.sessions.update((list) => {
      const next = list.map((item) =>
        item.id === id
          ? {
              ...item,
              status: (item.status === 'running' ? 'ended' : 'running') as
                | 'running'
                | 'ended',
            }
          : item,
      );
      this.saveLocalItems(SESSIONS_STORAGE_KEY, next);
      return next;
    });
  }

  private loadLocalItems<T>(key: string): T[] {
    try {
      const raw = globalThis.localStorage?.getItem(key);
      if (!raw) return [];
      const parsed = JSON.parse(raw);
      return Array.isArray(parsed) ? (parsed as T[]) : [];
    } catch {
      return [];
    }
  }

  private saveLocalItems<T>(key: string, items: T[]): void {
    try {
      globalThis.localStorage?.setItem(key, JSON.stringify(items));
    } catch {
      // Ignore storage errors in restricted environments.
    }
  }

  protected readonly githubSpaces = computed<GitHubOrgChip[]>(() => {
    if (!this.githubAccount.hasValue()) return [];
    const personal: GitHubOrgChip = {
      login: this.githubAccount.value().login,
      kind: 'Personal',
    };
    const orgs: GitHubOrgChip[] = this.githubOrgs.hasValue()
      ? this.githubOrgs.value().rows.map((org) => ({
          login: org.login,
          kind: 'Organization' as const,
        }))
      : [];
    return [personal, ...orgs];
  });

  protected readonly orgCount = computed<number | null>(() => {
    if (!this.githubConnected()) return null;
    if (!this.githubAccount.hasValue()) return null;
    return this.githubSpaces().length;
  });

  protected readonly attentionItems = computed<AttentionItem[]>(() => {
    const items: AttentionItem[] = [];
    if (this.machines.hasValue() && this.machines.value().length === 0) {
      items.push({
        id: 'no-machine',
        severity: 'action',
        title: 'No workstation connected',
        description:
          'Connect a machine so wb can stream live worktrees, agent sessions, and attention alerts to Cockpit.',
        ctaLabel: 'Connect machine',
        ctaLink: '/connect',
      });
    }
    if (!this.githubConnected()) {
      items.push({
        id: 'no-github',
        severity: 'action',
        title: 'GitHub not connected',
        description:
          'Link your GitHub account to browse your organizations, repositories, and branches from Cockpit.',
        ctaLabel: 'Connect GitHub',
        ctaLink: '/repositories',
      });
    } else if (
      this.appInstallations.hasValue() &&
      this.appInstallations.value().configured &&
      this.appInstallations.value().installations.length === 0
    ) {
      items.push({
        id: 'install-github-app',
        severity: 'action',
        title: 'Install the Sneat.dev GitHub App',
        description:
          'Connect your organizations for private repos, 5,000+ req/hr, live CodeGrapher indexing, and real-time PR & check alerts.',
        ctaLabel: 'Install GitHub App',
        ctaLink: this.githubApp.installUrl,
        external: true,
      });
    }
    return items;
  });

  protected readonly attentionCount = computed(
    () => this.attentionItems().length,
  );
}
