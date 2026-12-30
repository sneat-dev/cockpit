import { computed, signal } from '@angular/core';
import { checkProposal, Proposal } from './decision';
import type { FocusFile, Inventory, Item } from './inventory';

export class PortfolioFocus {
  readonly sources = signal(new Map<string, FocusFile>());
  readonly root = signal('');
  private readonly drafts = signal(new Map<string, string[]>());
  readonly selected = computed(() => this.sources().get(this.root()));
  readonly order = computed(
    () => this.drafts().get(this.root()) ?? this.selected()?.items ?? [],
  );
  readonly dirty = computed(() => this.drafts().has(this.root()));
  /** Whether any source has a draft order, also one that is not selected. */
  readonly unsaved = computed(() => this.drafts().size > 0);
  readonly rank = computed(
    () => new Map(this.order().map((ref, i) => [ref, i + 1])),
  );
  readonly message = signal('');
  readonly adding = signal('');
  readonly destination = signal('');
  readonly reviewing = signal(false);
  readonly custom = signal(false);
  readonly options;
  readonly rows;
  readonly remaining;
  readonly proposal;
  constructor(items: () => Item[], githubId: () => string | undefined) {
    this.options = computed(
      () =>
        new Map(
          items().flatMap((i) =>
            i.catalog && i.catalog.root === this.root()
              ? [[i.catalog.ref, i] as const]
              : [],
          ),
        ),
    );
    this.rows = computed(() =>
      this.order().map((ref) => ({ ref, item: this.options().get(ref) })),
    );
    this.remaining = computed(() =>
      [...this.options()].filter(([ref]) => !this.rank().has(ref)),
    );
    this.proposal = computed(() => {
      const repository = this.destination().trim().toLowerCase(),
        id = githubId(),
        file = this.selected();
      if (
        !this.dirty() ||
        !this.reviewing() ||
        !id ||
        !file ||
        file.invalid ||
        !repository
      )
        return {};
      const p: Proposal = {
        kind: 'Focus',
        key: 'focus',
        repository,
        githubId: id,
        expected: file.digest,
        items: this.order(),
      };
      try {
        checkProposal(p);
      } catch {
        return { error: 'Enter the GitHub owner/repository.' };
      }
      const parts = this.root().toLowerCase().split('/');
      if (
        !this.custom() &&
        (parts.at(-1) !== repository.split('/')[1] ||
          (parts.length >= 3 && parts.slice(-2).join('/') !== repository))
      )
        return { mismatch: true };
      if (this.rows().some((row) => !row.item))
        return {
          error:
            'Check missing references in the original checkout before saving. A partial scan may omit valid entries.',
        };
      return { change: p };
    });
  }
  load(inventory?: Inventory) {
    this.sources.set(new Map(inventory?.focus));
    this.drafts.set(new Map());
    this.select(this.sources().size === 1 ? [...this.sources().keys()][0] : '');
  }
  discard() {
    this.drafts.set(new Map());
    this.reviewing.set(false);
    this.message.set('');
  }
  select(root: string) {
    this.root.set(root);
    this.message.set('');
    this.adding.set('');
    this.destination.set('');
    this.custom.set(false);
    this.reviewing.set(false);
  }
  private readonly linked = computed(() => {
    const map = new Map<string, number>();
    this.rows().forEach(({ item }, position) => {
      const link = (key: string) => {
        if (!map.has(key)) map.set(key, position + 1);
      };
      for (const id of item?.catalog?.projects ?? []) link('project/' + id);
      for (const id of item?.catalog?.websites ?? [])
        link(this.root() + '/portfolio/websites/$records/' + id + '.yaml');
    });
    return map;
  });
  linkedPriority(item: Item) {
    if (item.kind === 'Website' && item.record && !item.ambiguous)
      return this.linked().get(item.record.path);
    if (item.kind === 'Project' && item.catalog?.root === this.root())
      return this.linked().get(item.catalog.ref);
    return undefined;
  }
  sortIndex(item: Item) {
    return this.priority(item) ?? 100 + (this.linkedPriority(item) ?? Infinity);
  }
  priority(item: Item) {
    return item.catalog?.root === this.root()
      ? this.rank().get(item.catalog.ref)
      : undefined;
  }
  private update(next: string[], message: string) {
    const source = this.selected();
    if (!source || source.invalid) return;
    const drafts = new Map(this.drafts());
    if (JSON.stringify(next) === JSON.stringify(source.items))
      drafts.delete(this.root());
    else drafts.set(this.root(), next);
    this.drafts.set(drafts);
    this.message.set(message);
    this.reviewing.set(false);
    this.adding.set('');
  }
  move(from: number, to: number) {
    const list = [...this.order()];
    if (from === to || !list[from] || !list[to]) return;
    const [ref] = list.splice(from, 1);
    list.splice(to, 0, ref);
    this.update(
      list,
      (this.options().get(ref)?.name ?? ref) + ' moved to position ' + (to + 1),
    );
  }
  add() {
    const ref = this.adding();
    if (
      !this.options().has(ref) ||
      this.rank().has(ref) ||
      this.order().length >= 100
    )
      return;
    this.update([...this.order(), ref], 'Added to In focus');
  }
  remove(ref: string) {
    this.update(
      this.order().filter((k) => k !== ref),
      'Removed from In focus only',
    );
  }
  reset() {
    this.update(this.selected()?.items ?? [], 'Restored the scanned order');
  }
}
