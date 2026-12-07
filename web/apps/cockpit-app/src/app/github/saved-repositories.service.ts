import { DOCUMENT } from '@angular/common';
import {
  computed,
  DestroyRef,
  effect,
  inject,
  Injectable,
  signal,
  untracked,
} from '@angular/core';
import { DefaultSneatAppApiBaseUrl, SneatApiBaseUrl } from '@sneat/api-public';
import { CockpitAuthService } from '../auth/cockpit-auth.service';
import { validOwner, validRepo } from '../explore/github-target';
import type { RepositoryIdentity } from '../explore/repository-navigation.service';

export type SavedRepository = RepositoryIdentity;
type Snapshot = { version: number; repositories: SavedRepository[] };
type Intent = { repository: SavedRepository; save: boolean; id: string };
const limit = 100;
const endpointPath = '/cockpit/preferences/repositories';
const limitMessage = 'You can save up to 100 repositories.';
const offlineMessage =
  'Account sync is unavailable. Retry when you are connected.';
const empty = (): Snapshot => ({ version: 0, repositories: [] });
const keyOf = (r: SavedRepository) => [r.host, r.org, r.repo].join('/');

function normalized(
  r: Partial<SavedRepository> | null | undefined,
): SavedRepository | undefined {
  const clean = (v: unknown) =>
    typeof v === 'string' ? v.trim().toLowerCase() : '';
  const host = clean(r?.host),
    org = clean(r?.org),
    repo = clean(r?.repo);
  return host === 'github.com' && validOwner(org) && validRepo(repo)
    ? { host, org, repo }
    : undefined;
}

function parseStored<T>(raw: string | null): T | null {
  if (!raw) return null;
  try {
    return JSON.parse(raw) as T;
  } catch {
    return null;
  }
}

function snapshot(v: Partial<Snapshot> | null): Snapshot | undefined {
  if (
    !v ||
    !Number.isSafeInteger(v.version) ||
    Number(v.version) < 0 ||
    !Array.isArray(v.repositories) ||
    v.repositories.length > limit
  )
    return undefined;
  const refs = v.repositories.map(normalized);
  if (refs.some((r) => !r)) return undefined;
  const repositories = refs as SavedRepository[];
  if (new Set(repositories.map(keyOf)).size !== refs.length) return undefined;
  return { version: Number(v.version), repositories };
}

@Injectable({ providedIn: 'root' })
export class SavedRepositoriesService {
  private readonly auth = inject(CockpitAuthService);
  private readonly win = inject(DOCUMENT).defaultView;
  private readonly apiBaseUrl =
    inject(SneatApiBaseUrl, { optional: true }) ?? DefaultSneatAppApiBaseUrl;
  private readonly scope = computed(() => {
    if (this.auth.status() === 'authenticating') return undefined;
    return this.auth.status() === 'authenticated'
      ? this.auth.user()?.uid
      : null;
  });
  private readonly active = signal<string | null | undefined>(undefined);
  private readonly list = signal<SavedRepository[]>([]);
  private readonly unsynced = signal(0);
  private readonly working = signal(false);
  private readonly message = signal('');
  private readonly current = computed(() => this.scope() === this.active());
  readonly repositories = computed(() => (this.current() ? this.list() : []));
  readonly pending = computed(() => (this.current() ? this.unsynced() : 0));
  readonly error = computed(() => (this.current() ? this.message() : ''));
  readonly busy = computed(() => this.current() && this.working());
  readonly loading = computed(
    () =>
      this.scope() === undefined ||
      !this.current() ||
      (this.busy() && !this.list().length && !this.pending()),
  );
  private session = new AbortController();
  private task?: Promise<void>;
  private get prefix() {
    const uid = this.active();
    return (
      'sneat.cockpit.repositories.v1:' +
      (uid ? 'user:' + encodeURIComponent(uid) : 'guest') +
      ':'
    );
  }

  constructor() {
    effect(() => {
      const uid = this.scope();
      untracked(() => this.enter(uid));
    });
    const online = () => this.reload();
    const storage = (e: StorageEvent) => {
      if (
        this.scope() !== undefined &&
        this.current() &&
        (!e.key || e.key.startsWith(this.prefix))
      )
        this.render();
    };
    this.win?.addEventListener('online', online);
    this.win?.addEventListener('storage', storage);
    inject(DestroyRef).onDestroy(() => {
      this.session.abort();
      this.win?.removeEventListener('online', online);
      this.win?.removeEventListener('storage', storage);
    });
  }

  isSaved(r: SavedRepository): boolean {
    const ref = normalized(r);
    return (
      !!ref && this.repositories().some((item) => keyOf(item) === keyOf(ref))
    );
  }

  add(r: SavedRepository) {
    return this.change(r, true);
  }
  remove(r: SavedRepository) {
    return this.change(r, false);
  }
  reload(): void {
    this.enter(this.scope());
    this.message.set('');
    this.render();
    void this.sync();
  }

  private enter(uid: string | null | undefined) {
    if (this.active() === uid) return;
    this.session.abort();
    this.session = new AbortController();
    this.task = undefined;
    this.working.set(false);
    this.message.set('');
    this.active.set(uid);
    this.list.set([]);
    this.unsynced.set(0);
    if (uid !== undefined) {
      this.render();
      void this.sync();
    }
  }

  private get store(): Storage {
    if (!this.win?.localStorage)
      throw new Error('Browser storage unavailable.');
    return this.win.localStorage;
  }

  private readSnapshot(): Snapshot {
    const raw = this.store.getItem(this.prefix + 'snapshot');
    return snapshot(parseStored<Snapshot>(raw)) ?? empty();
  }

  private intents(): Intent[] {
    const prefix = this.prefix + 'item:';
    const result: Intent[] = [];
    for (let i = 0; i < this.store.length; i++) {
      const key = this.store.key(i);
      if (!key?.startsWith(prefix)) continue;
      const item = parseStored<Intent>(this.store.getItem(key));
      const repository = normalized(item?.repository);
      if (
        item &&
        repository &&
        key === prefix + keyOf(repository) &&
        typeof item.save === 'boolean' &&
        typeof item.id === 'string'
      ) {
        result.push({ ...item, repository });
      }
    }
    return result;
  }

  private render() {
    if (this.active() === undefined) return;
    try {
      const refs = new Map(
        this.readSnapshot().repositories.map((r) => [keyOf(r), r]),
      );
      const intents = this.intents();
      for (const i of intents) {
        const key = keyOf(i.repository);
        if (i.save) refs.set(key, i.repository);
        else refs.delete(key);
      }
      this.list.set(
        [...refs.values()].sort((a, b) => keyOf(a).localeCompare(keyOf(b))),
      );
      this.unsynced.set(this.active() ? intents.length : 0);
    } catch {
      this.message.set(
        'Saved repositories could not be read from this browser.',
      );
    }
  }

  private async change(r: SavedRepository, save: boolean): Promise<boolean> {
    this.enter(this.scope());
    const ref = normalized(r);
    if (!ref || this.scope() === undefined) return false;
    this.render();
    if (this.isSaved(ref) === save) return true;
    if (save && this.list().length >= limit) {
      this.message.set(limitMessage);
      return false;
    }
    const uid = this.active();
    try {
      const key = this.prefix + 'item:' + keyOf(ref);
      if (uid && this.pending() >= limit * 2 && !this.store.getItem(key)) {
        this.message.set(
          'Sync your pending changes before editing more repositories.',
        );
        return false;
      }
      if (!uid && !save) this.store.removeItem(key);
      else
        this.store.setItem(
          key,
          JSON.stringify({ repository: ref, save, id: crypto.randomUUID() }),
        );
    } catch {
      this.message.set('Your browser could not save this change.');
      return false;
    }
    this.message.set('');
    this.render();
    await this.sync();
    return this.scope() === uid && this.isSaved(ref) === save;
  }

  private sync(): Promise<void> {
    const uid = this.active(),
      session = this.session;
    if (!uid || this.scope() !== uid) return Promise.resolve();
    if (this.task) return this.task;
    this.working.set(true);
    this.message.set('');
    // One active replay per account across tabs prevents an older mutation
    // from arriving after another tab has already confirmed its replacement.
    const replay = () => this.flush(uid, session.signal);
    const locks = this.win?.navigator.locks;
    const run = locks
      ? locks.request(this.prefix + 'sync', { signal: session.signal }, replay)
      : replay();
    this.task = run
      .catch(() => {
        if (this.scope() === uid && !session.signal.aborted)
          this.message.set(offlineMessage);
      })
      .finally(() => {
        if (session === this.session) {
          this.task = undefined;
          this.working.set(false);
        }
      });
    return this.task;
  }

  private async flush(uid: string, signal: AbortSignal) {
    const check = () => {
      if (uid !== this.scope() || signal.aborted)
        throw new Error('Account changed.');
    };
    const token = await this.auth.getAccountToken(uid);
    const endpoint = this.apiBaseUrl.replace(/\/+$/, '') + endpointPath;
    const request = async (item?: Intent) => {
      check();
      const query =
        item && !item.save
          ? '?' + new URLSearchParams({ ...item.repository })
          : '';
      const response = await fetch(endpoint + query, {
        method: item ? (item.save ? 'PUT' : 'DELETE') : 'GET',
        headers: {
          Authorization: 'Bearer ' + token,
          ...(item?.save && { 'Content-Type': 'application/json' }),
        },
        body: item?.save ? JSON.stringify(item.repository) : undefined,
        credentials: 'omit',
        cache: 'no-store',
        redirect: 'error',
        signal: AbortSignal.any([signal, AbortSignal.timeout(15000)]),
      });
      check();
      if (item?.save && response.status === 409) {
        this.message.set(limitMessage);
        return;
      }
      if (!response.ok) throw new Error('Account sync unavailable.');
      const next = snapshot(await response.json());
      check();
      if (
        !next ||
        (item &&
          next.repositories.some((r) => keyOf(r) === keyOf(item.repository)) !==
            item.save)
      ) {
        throw new Error('Unexpected repository response.');
      }
      if (next.version >= this.readSnapshot().version)
        this.store.setItem(this.prefix + 'snapshot', JSON.stringify(next));
    };
    await request();
    check();
    this.render();
    for (;;) {
      // Make room before adding replacements to an account at its limit.
      const queue = this.intents();
      const item = queue.find((op) => !op.save) ?? queue[0];
      if (!item) return;
      await request(item);
      check();
      const key = this.prefix + 'item:' + keyOf(item.repository);
      if (parseStored<Intent>(this.store.getItem(key))?.id === item.id)
        this.store.removeItem(key);
      this.render();
    }
  }
}
