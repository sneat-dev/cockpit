import {
  focusItems,
  projectRepositories,
  Action,
  Intent,
  SiteDecision,
  websiteActions,
  decisionFields,
  hostName as host,
} from './decision';
export type { Intent } from './decision';
import { parseDocument } from 'yaml';

export const kinds = [
  'Idea',
  'Seed',
  'Direction',
  'Website',
  'Product',
  'Project',
  'Repository',
  'Renewal',
] as const;
export type Kind = (typeof kinds)[number];
export type Phase = 'Dormant' | 'Ended' | 'Other';
export interface Item {
  id: string;
  kind: Kind;
  name: string;
  phase: Phase;
  status: string;
  source: string;
  reason?: string;
  date?: string;
  dateLabel?: string;
  archived?: boolean;
  context?: string;
  expiry?: string;
  autoRenew?: boolean;
  record?: {
    path: string;
    digest: string;
    invalid?: boolean;
    decision?: SiteDecision;
  };
  ambiguous?: boolean;
  unlinked?: boolean;
  repositoryKey?: string;
  catalog?: {
    root: string;
    ref: string;
    projects?: string[];
    repositories?: string[];
    digest?: string;
    websites?: string[];
  };
}

export type Role = 'Unconfirmed' | 'Owned' | 'Managed' | 'Excluded';
export interface Decision {
  action: Action;
  reason: string;
}

export interface Review {
  role: Role;
  decision?: Decision;
  intent?: Intent;
}
export function actions(item: Item): Decision['action'][] {
  if (item.kind === 'Renewal') return [];
  if (item.kind === 'Website') return [...websiteActions];
  if (item.kind === 'Repository') return ['Keep', 'Revisit'];
  return ['Park', 'End', 'Revisit', 'Keep'];
}
function phaseFor(state: string): Phase {
  return /^(retired|ended|dead|discontinued)$/i.test(state)
    ? 'Ended'
    : /^(dormant|parked)$/i.test(state)
      ? 'Dormant'
      : 'Other';
}

export function describeDecision(item: Item, review: Review) {
  return [
    [item.kind, item.name, review.role].join(' · '),
    item.source,
    item.expiry && 'Reported expiry · ' + item.expiry,
    [item.status, item.date, item.archived && 'Archived', item.reason]
      .filter(Boolean)
      .join(' · '),
    review.decision &&
      [review.decision.action, review.decision.reason].join(' — '),
    review.intent && 'Renewal preference — ' + review.intent,
  ]
    .filter(Boolean)
    .join('\n');
}

function object(value: unknown): Record<string, unknown> {
  if (!value || typeof value !== 'object' || Array.isArray(value))
    throw new Error('Expected a mapping');
  return value as Record<string, unknown>;
}

function yaml(text: string) {
  const doc = parseDocument(text, { schema: 'core' });
  if (doc.errors.length) throw new Error('Malformed YAML');
  return object(doc.toJS({ maxAliasCount: 0 }));
}
function label(value: unknown) {
  return typeof value === 'string' ? value.trim().slice(0, 400) : '';
}
function list(value: unknown) {
  return Array.isArray(value) ? value.map(label).filter(Boolean) : [];
}

export type FocusFile = {
  items: string[];
  digest: string | null;
  invalid?: boolean;
};
export class Inventory {
  readonly focus = new Map<string, FocusFile>();
  private readonly rows = new Map<string, Item>();
  private readonly sites = new Map<string, Set<string>>();
  skipped = 0;
  partial = false;

  items() {
    const definitions = new Map<string, Item | null>();
    const curated = new Map<string, Item | null>();
    for (const row of this.rows.values()) {
      if (!row.repositoryKey) continue;
      const map = row.catalog ? curated : definitions;
      map.set(row.repositoryKey, map.has(row.repositoryKey) ? null : row);
    }
    const links = new Set<string>();
    for (const { kind, catalog } of this.rows.values()) {
      if (!catalog || kind !== 'Product') continue;
      for (const key of catalog.projects ?? [])
        links.add(
          catalog.root + '/portfolio/projects/$records/' + key + '.yaml',
        );
      for (const key of catalog.websites ?? [])
        links.add(
          catalog.root + '/portfolio/websites/$records/' + key + '.yaml',
        );
    }
    return [...this.rows.values()]
      .filter(
        (i) =>
          !i.repositoryKey ||
          i.catalog ||
          !curated.get(i.repositoryKey) ||
          !definitions.get(i.repositoryKey),
      )
      .map((item) => {
        if (
          item.catalog &&
          item.repositoryKey &&
          curated.get(item.repositoryKey)
        ) {
          const config = definitions.get(item.repositoryKey);
          if (config)
            item = {
              ...item,
              context: [config.name, config.source, item.context].join(' · '),
            };
        }
        const source =
          item.kind === 'Project' && item.catalog
            ? item.source
            : item.kind === 'Website'
              ? item.record?.path
              : undefined;
        return source && !links.has(source)
          ? { ...item, unlinked: true }
          : item;
      })
      .sort((a, b) => a.name.localeCompare(b.name) || a.id.localeCompare(b.id));
  }
  private add(item: Omit<Item, 'id'>, key = item.source) {
    const id = item.kind + '|' + key;
    if (this.rows.size >= 20000 && !this.rows.has(id)) {
      this.partial = true;
      return;
    }
    this.rows.set(id, { ...item, id });
  }
  repository(path: string) {
    this.add({
      kind: 'Repository',
      name: path,
      source: path,
      phase: 'Other',
      status: 'Local checkout',
    });
  }
  site(
    value: string,
    source: string,
    state = '',
    context = '',
    expiry = '',
    record?: Item['record'],
  ) {
    const name = host(value);
    if (!name) return;
    const sources = this.sites.get(name) ?? new Set<string>();
    if (!sources.size && this.sites.size >= 20000) {
      this.partial = true;
      return;
    }
    sources.add([source, state, context].filter(Boolean).join(' · '));
    this.sites.set(name, sources);
    const previous = this.rows.get('Website|' + name);
    const conflict =
      previous?.status === 'Conflicting states' ||
      !!(
        state &&
        previous &&
        previous.status !== 'Unverified' &&
        previous.status !== state
      );
    const status = conflict
      ? 'Conflicting states'
      : state || previous?.status || 'Unverified';
    const ambiguous = previous?.ambiguous || !!(previous?.record && record);
    const saved = ambiguous ? undefined : (record ?? previous?.record);
    const phase = phaseFor(status);
    this.add(
      {
        kind: 'Website',
        name,
        status,
        phase,
        source: [...sources].join('\n'),
        expiry: expiry || previous?.expiry,
        ambiguous,
        record: saved,
        reason: saved?.decision?.reason,
      },
      name,
    );
  }

  read(path: string, text: string, digest = '') {
    try {
      this.parse(path, text, digest);
    } catch {
      this.skipped++;
    }
  }

  private parse(path: string, text: string, digest: string) {
    if (path.endsWith('/portfolio/focus.yaml')) {
      const root = path.slice(0, -'/portfolio/focus.yaml'.length);
      this.focus.set(root, { items: [], digest, invalid: true });
      const items = focusItems(yaml(text));
      this.focus.set(root, { items, digest });
      return;
    }
    const match =
      /^(.+)\/portfolio\/(products|projects)\/\$records\/([a-z0-9][a-z0-9._-]{0,249})\.yaml$/.exec(
        path,
      );
    if (match) {
      const [, root, collection, key] = match;
      const data = yaml(text);
      const product = collection === 'products';
      const name = label(product ? data['name'] : data['repository']);
      if (!name || (!product && data['path'] !== 'specscore.yaml'))
        throw Error('Missing product or project identity');
      const websites = Array.isArray(data['websites'])
        ? data['websites'].map((x) => label(object(x)['id']))
        : [];
      const projects = list(data['projects']);
      const repositories = product ? undefined : projectRepositories(data);
      const ref = (product ? 'product/' : 'project/') + key;
      this.add({
        kind: product ? 'Product' : 'Project',
        name,
        phase: 'Other',
        status: 'Portfolio',
        source: path,
        repositoryKey: product ? undefined : name.toLowerCase(),
        catalog: { root, ref, websites, projects, repositories, digest },
        context:
          [...websites, ...projects, ...(repositories?.slice(1) ?? [])].join(
            ' · ',
          ) || ref,
      });
      if (!this.focus.has(root))
        this.focus.set(root, { items: [], digest: null });
      return;
    }
    if (path.endsWith('/specscore.yaml')) {
      const project = object(yaml(text)['project']);
      const org = label(project['org']),
        repo = label(project['repo']);
      const repositoryKey =
        project['host'] === 'github.com' &&
        org &&
        repo &&
        !org.includes('/') &&
        !repo.includes('/') &&
        path.split('/').slice(-3, -1).join('/').toLowerCase() ===
          (org + '/' + repo).toLowerCase()
          ? (org + '/' + repo).toLowerCase()
          : undefined;
      this.add({
        kind: 'Project',
        name: label(project['title']) || path.split('/').at(-2) || path,
        source: path,
        phase: 'Other',
        repositoryKey,
        status: 'SpecsCore',
      });
    } else if (/\/spec\/ideas\/((archived|seeds)\/)?[^/]+\.md$/.test(path)) {
      const header = text.split(/^## /m, 1)[0];
      const field = (key: string) =>
        new RegExp('^[*][*]' + key + ':[*][*][ \\t]*(.+)$', 'm')
          .exec(header)?.[1]
          ?.trim() || '';
      const name = /^# Idea:[ \t]*(.+)$/m.exec(text)?.[1]?.trim();
      if (
        path.includes('/spec/ideas/seeds/') ||
        /^type: sidekick-seed\s*$/m.test(header)
      ) {
        const title = /^# (.+)$/m.exec(header)?.[1]?.trim();
        if (!title) throw new Error('Missing seed title');
        const status = /^status: (.+)$/m.exec(header)?.[1]?.trim() || 'Seed';
        this.add({
          kind: 'Seed',
          name: title,
          source: path,
          status,
          phase:
            status === 'Rejected'
              ? 'Ended'
              : status === 'Stale'
                ? 'Dormant'
                : 'Other',
          archived: path.includes('/spec/ideas/archived/'),
        });
        return;
      }
      const status = field('Status');
      if (!name || !status) throw new Error('Missing Idea metadata');
      const parked = field('Parked') === 'true';
      const archived =
        path.includes('/spec/ideas/archived/') || field('Archived') === 'true';
      const phase =
        status === 'Rejected'
          ? 'Ended'
          : parked || status === 'Stale'
            ? 'Dormant'
            : 'Other';
      this.add({
        kind: 'Idea',
        name,
        source: path,
        record: { path, digest },
        status: parked ? 'Parked · ' + status : status,
        phase,
        archived,
        date: field('Parked Date') || field('Date'),
        dateLabel: field('Parked Date') ? 'Parked' : 'Created',
        reason: [
          field('Parked Reason'),
          field('Archive Note'),
          field('Rejection Reason'),
          /^## Resolution\r?\n([\s\S]*?)(?=^## |^---|\s*$(?![\s\S]))/m
            .exec(text)?.[1]
            ?.trim()
            .slice(-1500),
        ]
          .filter(Boolean)
          .join(' · '),
      });
    } else if (path.endsWith('/docs/graveyard/README.md')) {
      for (const row of text.split('\n')) {
        const match =
          /^\|\s*\[([^\]]+)\]\(([^)]+)\)\s*\|([^|]+)\|([^|]+)\|(.+)\|\s*$/.exec(
            row,
          );
        if (!match) continue;
        const [, name, ref, state, date, reason] = match;
        const phase = /\b(dead|ended|retired)\b/i.test(state)
          ? 'Ended'
          : /\b(parked|dormant)\b/i.test(state)
            ? 'Dormant'
            : 'Other';
        this.add({
          kind: 'Direction',
          name,
          status: state.trim(),
          source: path + ' · ' + ref,
          date: date.trim(),
          dateLabel: 'Parked',
          reason: reason.trim(),
          phase,
        });
      }
    } else if (path.endsWith('/domains/README.md')) {
      for (const row of text.split('\n')) {
        const cell = /^\|\s*([^|]+)\|/.exec(row)?.[1];
        if (cell)
          this.site(
            cell.replace(/^\[([^\]]+)\]\(.*$/, '$1').replace(/[*\x60]/g, ''),
            path,
          );
      }
    } else if (/\/data\/(sites|domains)\.json$/.test(path)) {
      const input = object(JSON.parse(text));
      const domains = path.endsWith('domains.json');
      for (const [site, row] of Object.entries(
        domains ? object(input['domains']) : input,
      )) {
        const expiry =
          domains && row && typeof row === 'object'
            ? label(object(row)['expiration_date']).slice(0, 10)
            : '';
        this.site(
          site,
          path,
          '',
          domains ? label(input['generated_at']).slice(0, 10) : '',
          validDate(expiry) ? expiry : '',
        );
      }
    } else if (path.endsWith('/data/ecosystem-map.yaml')) {
      const data = yaml(text);
      if (!Array.isArray(data['products'])) throw new Error('Missing products');
      for (const row of data['products']) {
        const product = object(row);
        const id = label(product['id']);
        if (!id) {
          this.skipped++;
          continue;
        }
        const name = label(product['brand']) || id;
        const domains = list(product['domains']);
        this.add({
          kind: 'Product',
          name,
          source: path + ' · ' + id,
          status: label(product['maturity']) || 'Mapped',
          phase: phaseFor(label(product['maturity'])),
          context: [...list(product['repos']), ...domains].join(' · '),
        });
        for (const site of domains) this.site(site, path, '', name);
      }
    } else if (path.includes('/portfolio/websites/$records/')) {
      const data = yaml(text);
      const site = label(data['domain']) || label(data['host']);
      if (!host(site)) throw new Error('Missing host');
      const record: NonNullable<Item['record']> = { path, digest };
      if (data['decision'] !== undefined) {
        try {
          record.decision = decisionFields(data['decision']);
        } catch {
          record.invalid = true;
        }
      }
      this.site(site, path, label(data['state']), '', '', record);
    }
  }
}

export function validDate(value: unknown): value is string {
  return (
    typeof value === 'string' &&
    /^\d{4}-\d{2}-\d{2}$/.test(value) &&
    Number.isFinite(Date.parse(value)) &&
    new Date(value).toISOString().slice(0, 10) === value
  );
}
