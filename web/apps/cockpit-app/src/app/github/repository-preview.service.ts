import {
  computed,
  DestroyRef,
  effect,
  inject,
  Injectable,
  signal,
  untracked,
} from '@angular/core';
import { CockpitAuthService } from '../auth/cockpit-auth.service';
import { validOwner, validRepo } from '../explore/github-target';
import type {
  GitHubAppInstallation,
  GitHubAppRepositoriesResponse,
} from './github-app.service';

const prefix = 'sneat.cockpit.repoPreview.v1:';
const lifetime = 24 * 60 * 60 * 1000;
const limit = 100;
interface Name {
  owner: string;
  name: string;
}
interface Preview {
  savedAt: number;
  rows: Name[];
}

function valid(row: Name) {
  return validOwner(row?.owner) && validRepo(row?.name);
}

function activeOwners(installations: GitHubAppInstallation[]) {
  return new Set(
    installations
      .filter((i) => !i.suspended)
      .map((i) => i.account_login.toLowerCase()),
  );
}

// The record itself is the consent. Neither a refresh nor a late response
// can opt the device in after the entry has been cleared.
@Injectable({ providedIn: 'root' })
export class RepositoryPreviewService {
  private readonly auth = inject(CockpitAuthService);
  readonly scope = computed(() => {
    const user = this.auth.user();
    return this.auth.status() === 'authenticated' && user?.uid && user.githubId
      ? prefix + user.uid + ':' + user.githubId
      : undefined;
  });
  private readonly stored = signal<{ key: string; data: Preview } | undefined>(
    undefined,
  );
  readonly current = computed(() => {
    const entry = this.stored();
    return entry && entry.key === this.scope() ? entry.data : undefined;
  });
  readonly failed = signal(false);

  constructor() {
    effect(() => {
      const key = this.scope();
      if (this.auth.status() === 'authenticating') return;
      untracked(() => this.restore(key));
    });
    effect((onCleanup) => {
      const entry = this.current();
      if (!entry) return;
      const expire = () => {
        if (this.current() === entry && Date.now() >= entry.savedAt + lifetime)
          this.clear();
      };
      const timer = setTimeout(
        expire,
        Math.max(0, entry.savedAt + lifetime - Date.now()),
      );
      document.addEventListener('visibilitychange', expire);
      onCleanup(() => {
        clearTimeout(timer);
        document.removeEventListener('visibilitychange', expire);
      });
    });
    const changed = (event: StorageEvent) => {
      if (event.key === null || event.key === this.scope())
        this.restore(this.scope());
    };
    globalThis.addEventListener('storage', changed);
    inject(DestroyRef).onDestroy(() =>
      globalThis.removeEventListener('storage', changed),
    );
  }

  private restore(key: string | undefined) {
    this.stored.set(undefined);
    this.failed.set(false);
    try {
      for (let index = localStorage.length - 1; index >= 0; index--) {
        const other = localStorage.key(index);
        if (other?.startsWith(prefix) && other !== key)
          localStorage.removeItem(other);
      }
      if (!key) return;
      const raw = localStorage.getItem(key);
      if (raw === null) return;
      const data: Preview = JSON.parse(raw);
      const age = Date.now() - data.savedAt;
      if (
        Number.isSafeInteger(data.savedAt) &&
        age >= 0 &&
        age < lifetime &&
        Array.isArray(data.rows) &&
        data.rows.length > 0 &&
        data.rows.length <= limit &&
        Object.keys(data).length === 2 &&
        data.rows.every((row) => valid(row) && Object.keys(row).length === 2)
      ) {
        this.stored.set({ key, data });
      } else this.clear();
    } catch {
      this.clear();
    }
  }

  clear() {
    const key = this.scope();
    this.stored.set(undefined);
    try {
      if (key) localStorage.removeItem(key);
    } catch {
      this.failed.set(true);
    }
  }

  checkOwners(installations: GitHubAppInstallation[]) {
    const owners = activeOwners(installations);
    if (this.current()?.rows.some((r) => !owners.has(r.owner.toLowerCase())))
      this.clear();
  }

  save(response: GitHubAppRepositoriesResponse, optIn = false) {
    const key = this.scope();
    if (!key) return;
    const previous = this.current();
    if (!optIn && !previous) return;
    if (!optIn && previous && Date.now() - previous.savedAt >= lifetime) {
      this.clear();
      return;
    }
    const owners = activeOwners(response.installations);
    const rows: Name[] = [];
    for (const repo of response.repositories) {
      if (
        repo.private === true &&
        valid(repo) &&
        owners.has(repo.owner.toLowerCase())
      ) {
        rows.push({ owner: repo.owner, name: repo.name });
        if (rows.length === limit) break;
      }
    }
    if (!rows.length) {
      this.clear();
      return;
    }
    const data = { savedAt: Date.now(), rows };
    try {
      // A different tab may have opted out before its storage event arrives.
      if (!optIn && !(key in localStorage)) {
        this.stored.set(undefined);
        return;
      }
      localStorage.setItem(key, JSON.stringify(data));
      this.stored.set({ key, data });
      this.failed.set(false);
    } catch {
      this.clear();
      this.failed.set(true);
    }
  }
}
