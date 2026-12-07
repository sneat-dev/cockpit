import {
  Component,
  CUSTOM_ELEMENTS_SCHEMA,
  computed,
  DestroyRef,
  effect,
  inject,
  input,
  signal,
} from '@angular/core';
import { PublicGitHubReader } from './github-audit.service';
import {
  type Artifact,
  compareRows,
  discover,
  graphFiles,
  parseRows,
  recordCells,
  recordsPath,
  specSummary,
} from './repository-artifact-data';

@Component({
  selector: 'cockpit-repository-artifacts',
  standalone: true,
  schemas: [CUSTOM_ELEMENTS_SCHEMA],
  templateUrl: './repository-artifacts.component.html',
  styles: [
    `
      :host {
        display: block;
        margin-block: 1.5rem;
      }
      header {
        display: flex;
        flex-wrap: wrap;
        align-items: center;
        gap: 0.8rem;
      }
      h3,
      p {
        margin: 0.6rem 0;
      }
      .controls {
        display: flex;
        flex-wrap: wrap;
        gap: 0.5rem;
        align-items: center;
        margin-block: 0.6rem;
      }
      button,
      select {
        font: inherit;
        padding: 0.45rem 0.65rem;
        border: 1px solid currentColor;
        border-radius: 0.35rem;
        color: inherit;
        background: var(--ion-background-color, Canvas);
        max-inline-size: 100%;
      }
      button {
        cursor: pointer;
      }
      button:disabled {
        opacity: 0.65;
      }
      .table {
        overflow: auto;
        max-height: 24rem;
      }
      table {
        border-collapse: collapse;
        font-size: 0.92em;
        width: 100%;
      }
      th,
      td {
        padding: 0.4rem 0.6rem;
        border-bottom: 1px solid #8888;
        text-align: start;
        overflow-wrap: anywhere;
        vertical-align: top;
      }
      a {
        text-decoration: underline;
      }
      .links {
        display: flex;
        flex-wrap: wrap;
        gap: 0.8rem;
      }
      code {
        overflow-wrap: anywhere;
      }
    `,
  ],
})
export class RepositoryArtifactsComponent {
  readonly owner = input.required<string>();
  readonly repo = input.required<string>();
  readonly branch = input.required<string>();
  readonly sha = input.required<string>();
  readonly defaultBranch = input.required<string>();
  readonly defaultSha = input.required<string>();
  readonly privateRepo = input.required<boolean>();
  private readonly api = inject(PublicGitHubReader);
  private request?: AbortController;
  readonly inventory = signal<Artifact[] | null>(null);
  readonly truncated = signal(false);
  readonly selected = signal<Artifact | null>(null);
  readonly message = signal('');
  readonly busy = signal(false);
  readonly spec = signal<ReturnType<typeof specSummary> | null>(null);
  readonly graph = signal<ReturnType<typeof graphFiles> | null>(null);
  readonly table = signal<ReturnType<typeof recordCells> | null>(null);
  readonly diff = signal<ReturnType<typeof compareRows> | null>(null);
  readonly baseline = signal('');
  readonly choices = computed(
    () => this.inventory()?.filter((a) => a.kind === this.kind()) ?? [],
  );
  readonly kind = signal<Artifact['kind']>('spec');
  readonly github = computed(
    () =>
      'https://github.com/' +
      [
        this.owner(),
        this.repo(),
        'blob',
        this.sha(),
        ...(this.selected()?.path.split('/') ?? []),
      ]
        .map(encodeURIComponent)
        .join('/'),
  );
  readonly comparisonBase = signal('');
  readonly specialist = computed(() => {
    const repo = [this.owner(), this.repo()].map(encodeURIComponent).join('/');
    const artifact = this.selected();
    if (artifact?.kind === 'spec')
      return (
        'https://specscore.studio/app/github.com/' +
        repo +
        '/' +
        artifact.path
          .split('/')
          .slice(0, -1)
          .map(encodeURIComponent)
          .join('/') +
        '?op=explore&ref=' +
        encodeURIComponent(this.sha())
      );
    return 'https://codegrapher.dev/github.com/' + repo;
  });
  constructor() {
    inject(DestroyRef).onDestroy(() => this.request?.abort());
    effect(() => {
      this.owner();
      this.repo();
      this.branch();
      this.sha();
      this.defaultSha();
      this.privateRepo();
      this.request?.abort();
      this.inventory.set(null);
      this.selected.set(null);
      this.busy.set(false);
      this.message.set('');
      this.truncated.set(false);
      this.comparisonBase.set('');
      this.clear();
    });
  }
  private clear() {
    this.spec.set(null);
    this.graph.set(null);
    this.table.set(null);
    this.diff.set(null);
    this.baseline.set('');
  }
  private async run(work: (signal: AbortSignal) => Promise<void>) {
    this.request?.abort();
    if (this.privateRepo()) return;
    this.request = new AbortController();
    const { signal } = this.request;
    this.busy.set(true);
    this.message.set('');
    try {
      await work(signal);
    } catch (e) {
      if (!signal.aborted)
        this.message.set(
          e instanceof Error
            ? e.message
            : 'Could not read repository artifacts.',
        );
    } finally {
      if (!signal.aborted) this.busy.set(false);
    }
  }
  scan() {
    this.comparisonBase.set('');
    this.inventory.set(null);
    this.selected.set(null);
    this.clear();
    return this.run(async (signal) => {
      const tree = await this.api.readTree(
        this.owner(),
        this.repo(),
        this.sha(),
        signal,
      );
      if (signal.aborted) return;
      const artifacts = discover(
        tree.tree.filter((t) => t.type === 'blob').map((t) => t.path),
      );
      this.truncated.set(tree.truncated);
      this.kind.set(artifacts[0]?.kind ?? 'spec');
      this.inventory.set(artifacts);
      const base =
        this.sha() === this.defaultSha()
          ? await this.api.readParent(
              this.owner(),
              this.repo(),
              this.sha(),
              signal,
            )
          : this.defaultSha();
      if (!signal.aborted) this.comparisonBase.set(base ?? '');
    });
  }
  selectKind(kind: Artifact['kind']) {
    this.request?.abort();
    this.busy.set(false);
    this.message.set('');
    this.clear();
    this.selected.set(null);
    this.kind.set(kind);
  }
  async open(path: string) {
    const artifact = this.choices().find((a) => a.path === path);
    if (!artifact) return;
    this.selected.set(artifact);
    this.clear();
    await this.run(async (signal) => {
      const read = (sha: string, path: string) =>
        this.api.readTextFile(this.owner(), this.repo(), sha, path, signal);
      const sha = this.sha(),
        text = await read(sha, path);
      if (signal.aborted) return;
      if (artifact.kind === 'spec') {
        this.spec.set(specSummary(text));
        return;
      }
      if (artifact.kind === 'graph') {
        this.graph.set(graphFiles(text));
        return;
      }
      const current = parseRows(await read(sha, recordsPath(text, path)));
      if (signal.aborted) return;
      this.table.set(recordCells(current));
      const base =
        this.comparisonBase() ||
        (sha !== this.defaultSha()
          ? this.defaultSha()
          : await this.api.readParent(this.owner(), this.repo(), sha, signal));
      if (signal.aborted) return;
      if (!base) {
        this.message.set('This commit has no comparison baseline.');
        return;
      }
      this.baseline.set(base);
      try {
        const previousDefinition = await read(base, path);
        const previous = parseRows(
          await read(base, recordsPath(previousDefinition, path)),
        );
        if (!signal.aborted) this.diff.set(compareRows(previous, current));
      } catch (e) {
        if (!signal.aborted)
          this.message.set(
            'Baseline comparison unavailable. ' +
              (e instanceof Error ? e.message : ''),
          );
      }
    });
  }
}
