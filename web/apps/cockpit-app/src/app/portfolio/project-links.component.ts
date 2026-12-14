import {
  Component,
  computed,
  inject,
  resource,
  signal,
  viewChild,
  ElementRef,
  ChangeDetectionStrategy,
  effect,
} from '@angular/core';
import { RouterLink } from '@angular/router';
import { FormsModule } from '@angular/forms';
import { CockpitAuthService } from '../auth/cockpit-auth.service';
import type { GitHubRepo } from '../github/github-audit.service';
import {
  SpacePortfolio,
  readSnapshot,
  PortfolioContext,
} from './space-portfolio';
import { checkProposal, Proposal, projectRepository, target } from './decision';
import { downloadReview } from './download';

interface Project {
  key: string;
  name: string;
  repositories: string[];
  digest: string;
}
const fullName = (r: GitHubRepo) => r.owner.login + '/' + r.name;

@Component({
  selector: 'cockpit-project-links',
  imports: [RouterLink, FormsModule],
  templateUrl: './project-links.component.html',
  styleUrl: './project-links.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ProjectLinksComponent {
  private readonly cloud = inject(SpacePortfolio);
  private readonly auth = inject(CockpitAuthService);
  private readonly identity = computed(() => {
    const user = this.auth.user();
    return user?.githubId && this.auth.status() === 'authenticated'
      ? { uid: user.uid, githubId: user.githubId }
      : undefined;
  });
  protected readonly spaces = resource({
    params: () => this.identity(),
    loader: ({ abortSignal }) => this.cloud.spaces(abortSignal),
  });
  protected readonly choices = computed(() =>
    this.spaces.hasValue() ? this.spaces.value() : [],
  );
  protected readonly context = inject(PortfolioContext);
  protected readonly spaceId = computed(
    () => this.context.initial(this.choices())?.id ?? '',
  );
  protected readonly space = computed(() =>
    this.choices().find((s) => s.id === this.spaceId()),
  );
  protected readonly portfolio = resource({
    params: () => {
      const space = this.space(),
        identity = this.identity();
      return space?.id && identity ? { space, identity } : undefined;
    },
    loader: async ({ params, abortSignal }) => {
      const snapshot = await this.cloud.request(
        params.space,
        'open',
        undefined,
        '',
        abortSignal,
      );
      if (snapshot.problem) throw Error('Portfolio unavailable');
      const source = snapshot.source;
      if (!source) return null;
      const db = await readSnapshot(snapshot, abortSignal);
      const projects: Project[] = [];
      const index = new Map<string, Project[]>();
      for (const item of db.items()) {
        const catalog = item.catalog;
        if (
          item.kind !== 'Project' ||
          !catalog?.repositories ||
          !catalog.digest
        )
          continue;
        const project = {
          key: catalog.ref.slice('project/'.length),
          name: item.name,
          repositories: catalog.repositories,
          digest: catalog.digest,
        };
        projects.push(project);
        for (const repo of project.repositories) {
          const rows = index.get(repo) ?? [];
          rows.push(project);
          index.set(repo, rows);
        }
      }
      projects.sort((a, b) => a.name.localeCompare(b.name));
      return {
        source,
        projects,
        index,
        skipped: db.skipped,
        identity: params.identity,
        spaceId: params.space.id,
      };
    },
  });
  protected readonly data = computed(() => {
    const d = this.portfolio.hasValue() ? this.portfolio.value() : undefined;
    return d && d.identity === this.identity() && d.spaceId === this.spaceId()
      ? d
      : undefined;
  });
  protected readonly loading = computed(
    () => this.spaces.isLoading() || this.portfolio.isLoading(),
  );
  protected readonly failed = computed(
    () => !!this.spaces.error() || !!this.portfolio.error(),
  );
  protected readonly dialog =
    viewChild.required<ElementRef<HTMLDialogElement>>('actions');
  protected readonly repo = signal('');
  protected readonly assigning = signal(false);
  protected readonly selected = signal('');
  protected readonly query = signal('');
  protected readonly downloaded = signal(false);
  protected readonly target = target;
  protected readonly assigned = computed(
    () => this.data()?.index.get(this.repo()) ?? [],
  );
  protected readonly projects = computed(() => {
    const q = this.query().trim().toLowerCase();
    return (
      this.data()?.projects.filter((p) =>
        (p.name + ' ' + p.key).toLowerCase().includes(q),
      ) ?? []
    );
  });
  protected readonly proposal = computed(() => {
    const d = this.data(),
      key = this.selected(),
      repo = this.repo();
    if (!d || !key || !repo || this.loading()) return;
    const project = d.projects.find((p) => p.key === key);
    if (
      key !== '@new' &&
      (!project ||
        this.assigned().includes(project) ||
        project.repositories.length > 100)
    )
      return;
    if (
      key === '@new' &&
      (this.assigned().some((p) => p.repositories[0] === repo) ||
        d.projects.some((p) => p.key === repo.replace('/', '--')))
    )
      return;
    const change: Proposal = {
      kind: 'Project',
      key: project?.key ?? repo.replace('/', '--'),
      repository: d.source.org + '/' + d.source.repo,
      repositoryId: d.source.repositoryId,
      linkedRepository: repo,
      expected: project?.digest ?? null,
      githubId: d.identity.githubId,
    };
    checkProposal(change);
    return change;
  });
  constructor() {
    effect(() => {
      this.identity();
      this.spaceId();
      this.close();
    });
  }
  memberships(row: GitHubRepo) {
    return this.data()?.index.get(fullName(row).toLowerCase()) ?? [];
  }
  open(row: GitHubRepo, event: Event) {
    event.preventDefault();
    this.reset();
    try {
      this.repo.set(projectRepository(fullName(row)));
    } catch {
      return;
    }
    this.dialog().nativeElement.showModal();
  }
  protected reset() {
    this.repo.set('');
    this.assigning.set(false);
    this.selected.set('');
    this.query.set('');
    this.downloaded.set(false);
  }
  protected close() {
    this.dialog().nativeElement.close();
    this.reset();
  }
  protected refresh() {
    this.close();
    if (this.spaces.error() || !this.space()?.id) this.spaces.reload();
    else this.portfolio.reload();
  }
  protected download() {
    const p = this.proposal();
    if (!p || p.githubId !== this.identity()?.githubId) return;
    downloadReview(p);
    this.downloaded.set(true);
  }
}
