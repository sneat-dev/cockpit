import { DOCUMENT } from '@angular/common';
import {
  DestroyRef,
  Injectable,
  effect,
  inject,
  signal,
  untracked,
} from '@angular/core';
import { DefaultSneatAppApiBaseUrl, SneatApiBaseUrl } from '@sneat/api-public';
import { CockpitAuthService } from '../auth/cockpit-auth.service';

export type ThemeChoice = 'system' | 'light' | 'dark';

function isTheme(value: unknown): value is ThemeChoice {
  return value === 'system' || value === 'light' || value === 'dark';
}

const localKey = 'sneat.cockpit.theme';
type StoredChoice = { theme: ThemeChoice; pending: boolean };
type SyncState =
  | 'idle'
  | 'loading'
  | 'saving'
  | 'read-error'
  | 'write-error'
  | 'storage-error';

@Injectable({ providedIn: 'root' })
export class CockpitThemeAccountStore {
  private readonly auth = inject(CockpitAuthService);
  private readonly apiBaseUrl =
    inject(SneatApiBaseUrl, { optional: true }) ?? DefaultSneatAppApiBaseUrl;

  async request(
    uid: string,
    signal: AbortSignal,
    theme?: ThemeChoice,
  ): Promise<ThemeChoice | undefined> {
    const token = await this.auth.getAccountToken(uid);
    if (this.auth.user()?.uid !== uid || signal.aborted)
      throw new Error('Your Cockpit account changed.');
    const url =
      this.apiBaseUrl.replace(/\/+$/, '') + '/cockpit/preferences/theme';
    const response = await fetch(url, {
      method: theme ? 'PUT' : 'GET',
      headers: {
        Authorization: 'Bearer ' + token,
        ...(theme && { 'Content-Type': 'application/json' }),
      },
      body: theme ? JSON.stringify({ theme }) : undefined,
      signal,
      credentials: 'omit',
      redirect: 'error',
      cache: 'no-store',
    });
    if (!response.ok) throw new Error('Theme service unavailable.');
    const result = await response.json();
    if (
      result === null ||
      typeof result !== 'object' ||
      Array.isArray(result) ||
      (result.theme !== undefined && !isTheme(result.theme)) ||
      (theme !== undefined && result.theme !== theme)
    )
      throw new Error('Unexpected theme response.');
    return result.theme;
  }
}

@Injectable({ providedIn: 'root' })
export class CockpitThemeService {
  private readonly document = inject(DOCUMENT);
  private readonly win = this.document.defaultView;
  private readonly media = this.win?.matchMedia?.(
    '(prefers-color-scheme: dark)',
  );
  private readonly auth = inject(CockpitAuthService);
  private readonly account = inject(CockpitThemeAccountStore);
  private readonly choiceValue = signal<ThemeChoice>(this.localGuest());
  private readonly stateValue = signal<SyncState>('idle');
  readonly choice = this.choiceValue.asReadonly();
  readonly state = this.stateValue.asReadonly();
  private uid: string | null = null;
  private revision = 0;
  private session = new AbortController();
  private saves = Promise.resolve();

  constructor() {
    this.apply();
    const updateSystem = () => this.apply();
    this.media?.addEventListener('change', updateSystem);
    inject(DestroyRef).onDestroy(() => {
      this.session.abort();
      this.media?.removeEventListener('change', updateSystem);
    });
    effect(() => {
      const uid = this.auth.user()?.uid ?? null;
      untracked(() => this.enter(uid));
    });
  }

  set(value: string) {
    if (!isTheme(value)) return;
    this.enter(this.auth.user()?.uid ?? null);
    this.revision++;
    this.choiceValue.set(value);
    this.apply();
    const uid = this.uid;
    if (uid) {
      this.store(uid, { theme: value, pending: true });
      this.save(uid, value);
    } else {
      this.stateValue.set(
        this.store(null, { theme: value, pending: false })
          ? 'idle'
          : 'storage-error',
      );
    }
  }

  retry() {
    if (!this.uid || this.auth.user()?.uid !== this.uid) return;
    if (this.state() === 'read-error') void this.load(this.uid);
    else if (this.state() === 'write-error') this.save(this.uid, this.choice());
  }

  private enter(uid: string | null) {
    if (this.uid === uid) return;
    this.session.abort();
    this.session = new AbortController();
    this.saves = Promise.resolve();
    this.revision++;
    this.uid = uid;
    this.stateValue.set('idle');
    const cached = uid ? this.localAccount(uid) : undefined;
    this.choiceValue.set(cached?.theme ?? this.localGuest());
    this.apply();
    if (uid && cached?.pending) this.save(uid, cached.theme);
    else if (uid) void this.load(uid);
  }

  private apply() {
    const choice = this.choice();
    const dark =
      choice === 'dark' ||
      (choice === 'system' && this.media?.matches === true);
    this.document.documentElement.dataset['theme'] = dark ? 'dark' : 'light';
    this.document.documentElement.classList.toggle('ion-palette-dark', dark);
  }

  private current(uid: string, revision: number) {
    return (
      this.auth.user()?.uid === uid &&
      this.uid === uid &&
      this.revision === revision &&
      !this.session.signal.aborted
    );
  }

  private async load(uid: string) {
    const revision = this.revision;
    this.stateValue.set('loading');
    try {
      const theme = await this.account.request(uid, this.session.signal);
      if (!this.current(uid, revision)) return;
      this.choiceValue.set(theme ?? this.localGuest());
      this.apply();
      this.store(uid, { theme: this.choice(), pending: false });
      this.stateValue.set('idle');
    } catch {
      if (this.current(uid, revision)) this.stateValue.set('read-error');
    }
  }

  private save(uid: string, theme: ThemeChoice) {
    const revision = this.revision;
    const signal = this.session.signal;
    this.stateValue.set('saving');
    // Keep rapid writes in order. A completed older PUT cannot replace a newer choice.
    this.saves = this.saves.then(async () => {
      if (!this.current(uid, revision)) return;
      try {
        await this.account.request(uid, signal, theme);
        if (!this.current(uid, revision)) return;
        this.store(uid, { theme, pending: false });
        this.stateValue.set('idle');
      } catch {
        if (this.current(uid, revision)) this.stateValue.set('write-error');
      }
    });
  }

  private localGuest(): ThemeChoice {
    try {
      const value = this.win?.localStorage.getItem(localKey);
      return isTheme(value) ? value : 'system';
    } catch {
      return 'system';
    }
  }

  private localAccount(uid: string): StoredChoice | undefined {
    try {
      const raw = this.win?.localStorage.getItem(localKey + ':' + uid);
      if (!raw) return;
      const parsed = JSON.parse(raw);
      return isTheme(parsed?.theme)
        ? { theme: parsed.theme, pending: parsed.pending === true }
        : undefined;
    } catch {
      return undefined;
    }
  }

  private store(uid: string | null, value: StoredChoice): boolean {
    try {
      if (!this.win) return false;
      if (uid)
        this.win.localStorage.setItem(
          localKey + ':' + uid,
          JSON.stringify(value),
        );
      else this.win.localStorage.setItem(localKey, value.theme);
      return true;
    } catch {
      return false;
    }
  }
}
