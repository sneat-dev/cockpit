import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  afterNextRender,
  computed,
  inject,
  input,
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
import { DatePipe, NgTemplateOutlet } from '@angular/common';
import { DetailPaneDirective } from '../shared/detail-pane.directive';
import { PersonalMachinesService } from './personal-machines.service';

interface AttentionItem {
  readonly id: string;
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
    DatePipe,
    NgTemplateOutlet,
    DetailPaneDirective,
  ],
  providers: [PersonalMachinesService],
  templateUrl: './cockpit-home-page.component.html',
  styleUrl: './cockpit-home-page.component.scss',
})
export class CockpitHomePageComponent {
  readonly machinesOnly = input(false);
  protected readonly detail = signal('');
  protected readonly one = signal(false);
  protected readonly folded = signal<string[]>([]);
  protected readonly current = signal('Needs attention');
  protected readonly groups = computed(() =>
    this.machinesOnly()
      ? ['My machines', 'Sessions']
      : [
          'Needs attention',
          'Blockers',
          'Sessions',
          'My machines',
          'Repositories',
          'Efforts',
          'Epics',
          'History',
        ],
  );
  protected expanded(group: string) {
    return this.one()
      ? this.current() === group
      : !this.folded().includes(group);
  }
  protected toggleGroup(group: string) {
    this.current.set(group);
    if (!this.one())
      this.folded.update((list) =>
        list.includes(group)
          ? list.filter((g) => g !== group)
          : [...list, group],
      );
  }
  protected mode(one: boolean) {
    if (!this.groups().includes(this.current()))
      this.current.set(this.groups()[0]);
    this.folded.set([]);
    this.one.set(one);
  }
  protected show(key: string) {
    this.detail.set(key);
    afterNextRender(
      () => {
        const pane = this.inspector()?.nativeElement;
        if (pane) {
          pane.scrollTop = 0;
          if (!key.startsWith('new-')) pane.focus({ preventScroll: true });
        }
      },
      { injector: this.injector },
    );
  }
  private readonly inspector = viewChild<ElementRef<HTMLElement>>('inspector');
  protected readonly localError = signal(false);
  private readonly auth = inject(CockpitAuthService);
  private readonly fleet = inject(PersonalMachinesService);
  private readonly github = inject(GitHubAuditService);
  private readonly githubApp = inject(GitHubAppService);

  protected readonly machines = rxResource({
    params: () => this.auth.user()?.uid,
    stream: ({ params }) => this.fleet.list(params),
  });

  protected readonly appInstallations = resource({
    params: () => (this.machinesOnly() ? undefined : this.auth.user()?.uid),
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

  protected readonly githubId = computed(() =>
    this.machinesOnly() ? undefined : this.auth.user()?.githubId,
  );
  protected readonly githubConnected = computed(() => Boolean(this.githubId()));

  protected readonly githubAccount = resource({
    params: this.githubId,
    loader: ({ params, abortSignal }) =>
      this.github.account(params, abortSignal),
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

  protected readonly rows = computed(() =>
    this.machines.hasValue() ? this.machines.value() : [],
  );
  protected readonly alerts = computed(() =>
    this.rows().filter(
      (m) =>
        m.state !== 'online' ||
        Boolean(m.error) ||
        !m.summary ||
        m.summary.failing_checks > 0,
    ),
  );
  protected readonly distribution = computed(() =>
    Array.from(new Set(this.rows().map((m) => m.state)), (name) => ({
      name,
      count: this.rows().filter((m) => m.state === name).length,
    })),
  );
  protected readonly agents = computed(() =>
    this.rows().flatMap((machine) =>
      machine.agents.map((agent) => ({
        ...agent,
        machine,
        key: 'agent-' + JSON.stringify([machine.id, agent.id]),
      })),
    ),
  );
  protected readonly machine = computed(() =>
    this.rows().find((m) => 'machine-' + m.id === this.detail()),
  );
  protected readonly agent = computed(() =>
    this.agents().find((a) => a.key === this.detail()),
  );
  protected readonly setup = computed(() =>
    this.attentionItems().find((item) => item.id === this.detail()),
  );
  protected readonly session = computed(() =>
    this.sessions().find((item) => item.id === this.detail()),
  );
  protected readonly work = computed(() =>
    [...this.efforts(), ...this.epics()].find(
      (item) => item.id === this.detail(),
    ),
  );
  protected readonly history = computed(() =>
    [
      ...this.sessions().map((s) => ({
        id: s.id,
        title: s.goal,
        at: s.startedAt,
        kind: 'Session note',
      })),
      ...[...this.efforts(), ...this.epics()].map((e) => ({
        id: e.id,
        title: e.title,
        at: e.createdAt,
        kind: e.id.startsWith('epic-') ? 'Epic' : 'Effort',
      })),
    ].sort((a, b) => b.at.localeCompare(a.at)),
  );
  protected readonly counts = computed<Record<string, string | number>>(() => ({
    'Needs attention': this.machines.hasValue()
      ? this.alerts().length + this.attentionItems().length
      : this.attentionItems().length || '—',
    Blockers: 'Coming soon',
    Sessions:
      this.machines.hasValue() && this.rows().every((m) => m.summary)
        ? this.reportedCount()
        : this.reportedCount() || '—',
    'My machines': this.machineCount() ?? '—',
    Repositories: this.orgCount() ?? 'GitHub',
    Efforts: this.activeEffortsCount(),
    Epics: this.activeEpicsCount(),
    History: this.history().length,
  }));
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

  protected readonly draftEffortTitle = signal('');
  protected readonly draftEffortScope = signal('');

  protected readonly epics = signal<LocalEffort[]>(
    this.loadLocalItems<LocalEffort>(EPICS_STORAGE_KEY),
  );

  protected readonly draftEpicTitle = signal('');
  protected readonly draftEpicScope = signal('');

  protected readonly sessions = signal<LocalSession[]>(
    this.loadLocalItems<LocalSession>(SESSIONS_STORAGE_KEY),
  );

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
  protected readonly reportedCount = computed(() =>
    this.rows().reduce(
      (total, machine) =>
        total + machine.states.reduce((count, state) => count + state.count, 0),
      0,
    ),
  );
  private returning = false;
  ionViewWillEnter() {
    if (this.returning) {
      this.machines.reload();
      this.appInstallations.reload();
    }
    this.returning = false;
  }
  ionViewWillLeave() {
    this.returning = true;
    this.detail.set('');
  }

  protected openNewEffort(): void {
    this.show('new-effort');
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
    this.show('');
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
                'active' | 'completed',
            }
          : item,
      );
      this.saveLocalItems(EFFORTS_STORAGE_KEY, next);
      return next;
    });
  }

  protected openNewEpic(): void {
    this.show('new-epic');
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
    this.show('');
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
                'active' | 'completed',
            }
          : item,
      );
      this.saveLocalItems(EPICS_STORAGE_KEY, next);
      return next;
    });
  }

  protected openNewSession(): void {
    this.show('new-session');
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
    this.show('');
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
                'running' | 'ended',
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
      this.localError.set(true);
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
        title: 'No workstation connected',
        description:
          'Publish a snapshot from Workbench to see machine health and agent activity.',
        ctaLabel: 'Connect machine',
        ctaLink: '/connect',
      });
    }
    if (!this.githubConnected()) {
      items.push({
        id: 'no-github',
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
        title: 'Install the Sneat.dev GitHub App',
        description:
          'Choose which repositories Cockpit can read, including private repositories.',
        ctaLabel: 'Install GitHub App',
        ctaLink: this.githubApp.installUrl,
        external: true,
      });
    }
    return items;
  });
}
