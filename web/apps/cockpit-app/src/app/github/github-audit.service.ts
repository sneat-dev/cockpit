import { Injectable, effect, inject } from '@angular/core';
import { validOwner, validRepo } from '../explore/github-target';
import { CockpitAuthService } from '../auth/cockpit-auth.service';
import { parseRetryAfterSeconds } from '../connect/cockpit-connect.models';

export interface GitHubAccount {
  login: string;
  type: 'User' | 'Organization';
}
export interface GitHubRepo {
  name: string;
  owner: { login: string };
  description?: string | null;
  language?: string | null;
  open_issues_count?: number;
  stargazers_count?: number;
  forks_count?: number;
  private: boolean;
  archived: boolean;
  fork: boolean;
  default_branch: string;
  pushed_at: string | null;
}
export interface GitHubBranch {
  name: string;
  protected: boolean;
  commit: { sha: string };
}
export interface BranchComparison {
  ahead_by: number;
  behind_by: number;
}
export interface RepoTree {
  tree: { path: string; type: string; sha: string; size?: number }[];
  truncated: boolean;
}
export interface Results<T> {
  rows: T[];
  more: boolean;
  /** Set when GitHub's rate limit refused the read and `rows` are cached ones. */
  outdated?: boolean;
}
/** GitHub's limit for anonymous reads. All of them share it. */
export interface PublicReadLimit {
  /** The end of the limit in milliseconds, when GitHub names one. */
  readonly until?: number;
}
export interface PublicReadLimitWatch {
  /** The limit with the latest known end, once a read was refused. */
  current(): PublicReadLimit | undefined;
  stop(): void;
}

const API = 'https://api.github.com';
const PAGE_SIZE = 30;
const MAX_FILE_BYTES = 512 * 1024;
const CACHE_PREFIX = 'sneat.cockpit.gh.v1:';
const CACHE_TTL_MS = 10 * 60 * 1000;

interface CachedEntry<T> {
  readonly data: T;
  readonly etag?: string;
  readonly savedAt: number;
}

function readCache<T>(key: string): CachedEntry<T> | undefined {
  try {
    const raw = globalThis.localStorage?.getItem(CACHE_PREFIX + key);
    if (!raw) return undefined;
    const parsed = JSON.parse(raw) as CachedEntry<T>;
    if (
      parsed &&
      typeof parsed === 'object' &&
      Number.isSafeInteger(parsed.savedAt) &&
      parsed.savedAt <= Date.now() &&
      'data' in parsed
    ) {
      return parsed;
    }
  } catch {
    // Ignore unavailable or corrupt storage.
  }
  return undefined;
}

// Reuse existing public pages during revalidation. This does not renew
// their 10-minute freshness window or their ETags.
function preview<T>(key: string) {
  const entry = readCache<T>(key);
  if (
    !entry ||
    entry.savedAt > Date.now() ||
    Date.now() - entry.savedAt >= 86_400_000
  )
    return undefined;
  return entry.data;
}

function publicRepo(account: GitHubAccount) {
  return (r: GitHubRepo) =>
    r?.private === false &&
    validRepo(r.name) &&
    validOwner(r.owner?.login) &&
    r.owner.login.toLowerCase() === account.login.toLowerCase() &&
    (r.description == null || typeof r.description === 'string');
}

function writeCache<T>(key: string, data: T, etag?: string): void {
  try {
    const entry: CachedEntry<T> = {
      data,
      ...(etag ? { etag } : {}),
      savedAt: Date.now(),
    };
    globalThis.localStorage?.setItem(CACHE_PREFIX + key, JSON.stringify(entry));
  } catch {
    // Ignore quota or restricted storage errors.
  }
}

const limitListeners = new Set<(limit: PublicReadLimit) => void>();

/**
 * Learns that GitHub refused an anonymous read at the moment when the refusal
 * arrives. The error of that read needs several more steps to reach its caller,
 * and a cached answer can replace it. Search has a limit of its own.
 */
export function watchPublicReadLimit(): PublicReadLimitWatch {
  let current: PublicReadLimit | undefined;
  const listener = ({ until }: PublicReadLimit) => {
    current = {
      until: Math.max(current?.until ?? 0, until ?? 0) || undefined,
    };
  };
  limitListeners.add(listener);
  return {
    current: () => current,
    stop: () => limitListeners.delete(listener),
  };
}

function readLimit(response: Response): PublicReadLimit {
  // A secondary limit sends Retry-After. Its x-ratelimit-reset then describes
  // the hourly limit, which may not be used up.
  const retryAfterSec = parseRetryAfterSeconds(
    response.headers.get('retry-after'),
  );
  const resetMs =
    retryAfterSec === null
      ? Number(response.headers.get('x-ratelimit-reset')) * 1000
      : Date.now() + retryAfterSec * 1000;
  return Number.isFinite(resetMs) && resetMs > 0 ? { until: resetMs } : {};
}

export function rateLimitMessage({ until }: PublicReadLimit): string {
  if (until) {
    const diffMin = Math.max(1, Math.ceil((until - Date.now()) / 60_000));
    const time = new Date(until).toLocaleTimeString([], {
      hour: '2-digit',
      minute: '2-digit',
    });
    return `GitHub rate limit reached. Resets at ${time} (in ${diffMin} min).`;
  }
  return 'GitHub rate limit reached. Try again after the limit resets.';
}

function segment(value: string): string {
  if (!value || value === '.' || value === '..')
    throw new Error('Invalid GitHub path.');
  return encodeURIComponent(value);
}

function commit(value: string): string {
  if (!/^[a-f0-9]{40}$/i.test(value))
    throw new Error('Invalid commit identifier.');
  return value;
}

function repository(owner: string, repo: string): string {
  return `/repos/${segment(owner)}/${segment(repo)}`;
}

async function github(
  path: string,
  signal?: AbortSignal,
  token?: string,
  etag?: string,
): Promise<Response> {
  const headers: Record<string, string> = {
    Accept: 'application/vnd.github+json',
  };
  if (token) headers['Authorization'] = 'Bearer ' + token;
  if (etag) headers['If-None-Match'] = etag;
  const response = await fetch(API + path, {
    method: 'GET',
    headers,
    signal,
    credentials: 'omit',
    redirect: 'error',
    referrerPolicy: 'no-referrer',
    cache: path.startsWith('/search/') ? 'default' : 'no-store',
  });
  if (response.status === 304) return response;
  if (!response.ok) {
    if (response.status === 403 || response.status === 429) {
      if (
        response.status === 429 ||
        response.headers.get('x-ratelimit-remaining') === '0' ||
        response.headers.has('retry-after')
      ) {
        const limit = readLimit(response);
        if (!token && !path.startsWith('/search/'))
          limitListeners.forEach((listener) => listener(limit));
        throw new Error(rateLimitMessage(limit));
      }
      throw new Error('GitHub restricted access to this resource.');
    }
    if (response.status === 404)
      throw new Error(
        'This GitHub resource is unavailable or no longer public.',
      );
    if (response.status === 409)
      throw new Error(
        'GitHub has no available history for this resource. The repository may be empty.',
      );
    if (response.status === 401 && !token)
      throw new Error(
        'GitHub did not allow anonymous access to this resource.',
      );
    if (response.status === 401)
      throw new Error(
        'GitHub authorization has expired. Authorize organization access again.',
      );
    throw new Error('GitHub could not complete this read. Try again.');
  }
  return response;
}

async function cachedUser(
  cacheKey: string,
  path: string,
  options?: {
    signal?: AbortSignal;
    token?: string;
    forceRefresh?: boolean;
  },
): Promise<GitHubAccount> {
  const entry = readCache<GitHubAccount>(cacheKey);
  const cached = entry && validOwner(entry.data?.login) ? entry : undefined;
  if (
    cached &&
    !options?.forceRefresh &&
    Date.now() - cached.savedAt < CACHE_TTL_MS
  ) {
    return cached.data;
  }
  try {
    const response = await github(
      path,
      options?.signal,
      options?.token,
      cached?.etag,
    );
    if (response.status === 304 && cached) {
      writeCache(cacheKey, cached.data, cached.etag);
      return cached.data;
    }
    const data = (await response.json()) as GitHubAccount;
    if (!validOwner(data?.login)) throw new Error('Invalid GitHub account.');
    writeCache(cacheKey, data, response.headers.get('etag') ?? undefined);
    return data;
  } catch (err) {
    if (cached && err instanceof Error && /rate limit/i.test(err.message)) {
      return cached.data;
    }
    throw err;
  }
}

async function pageOf<T>(
  path: string,
  page: number,
  signal?: AbortSignal,
  token?: string,
  cacheKey?: string,
  forceRefresh?: boolean,
  include?: (row: T) => boolean,
): Promise<Results<T>> {
  const fullPath =
    path +
    (path.includes('?') ? '&' : '?') +
    `per_page=${PAGE_SIZE}&page=${page}`;
  const entry = cacheKey ? readCache<Results<T>>(cacheKey) : undefined;
  const cached = Array.isArray(entry?.data?.rows) ? entry : undefined;
  if (cached && include) cached.data.rows = cached.data.rows.filter(include);
  if (cached && !forceRefresh && Date.now() - cached.savedAt < CACHE_TTL_MS) {
    return cached.data;
  }
  try {
    const response = await github(fullPath, signal, token, cached?.etag);
    if (response.status === 304 && cached) {
      if (cacheKey) writeCache(cacheKey, cached.data, cached.etag);
      return cached.data;
    }
    // Only derive a continuation flag. All request URLs are constructed here.
    const result: Results<T> = {
      rows: (await response.json()) as T[],
      more: /rel="next"/.test(response.headers.get('link') ?? ''),
    };
    if (include) result.rows = result.rows.filter(include);
    if (cacheKey) {
      writeCache(cacheKey, result, response.headers.get('etag') ?? undefined);
    }
    return result;
  } catch (err) {
    if (cached && err instanceof Error && /rate limit/i.test(err.message)) {
      return { ...cached.data, outdated: true };
    }
    throw err;
  }
}

export function publicRepoRead(
  owner: string,
  repo: string,
  endpoint: string,
  signal: AbortSignal,
): Promise<Response> {
  return github(repository(owner, repo) + endpoint, signal);
}

// Shared, anonymous transport for repository inspection in both entry points.
@Injectable({ providedIn: 'root' })
export class PublicGitHubReader {
  private readonly branchCountCache = new Map<string, number>();

  async repositoryById(id: string, signal: AbortSignal): Promise<Response> {
    if (!/^[1-9]\d*$/.test(id) || !Number.isSafeInteger(Number(id)))
      throw new Error('Enter a positive numeric GitHub repository ID.');
    return github('/repositories/' + id, signal);
  }

  getCachedBranchCount(owner: string, repo: string): number | null {
    const key = `${owner.toLowerCase()}/${repo.toLowerCase()}`;
    const mem = this.branchCountCache.get(key);
    if (mem !== undefined) return mem;
    const stored = readCache<number>('branch-count:' + key);
    if (stored !== undefined) {
      this.branchCountCache.set(key, stored.data);
      return stored.data;
    }
    return null;
  }

  async branches(
    owner: string,
    repo: string,
    page: number,
    signal?: AbortSignal,
  ): Promise<Results<GitHubBranch>> {
    const result = await pageOf<GitHubBranch>(
      repository(owner, repo) + '/branches',
      page,
      signal,
    );
    if (page === 1 && !result.more) {
      const key = `${owner.toLowerCase()}/${repo.toLowerCase()}`;
      this.branchCountCache.set(key, result.rows.length);
      writeCache('branch-count:' + key, result.rows.length);
    }
    return result;
  }

  async branch(
    owner: string,
    repo: string,
    name: string,
    signal?: AbortSignal,
  ): Promise<GitHubBranch> {
    return (
      await github(
        repository(owner, repo) + '/branches/' + segment(name),
        signal,
      )
    ).json();
  }

  async compare(
    owner: string,
    repo: string,
    base: string,
    head: string,
    signal?: AbortSignal,
  ): Promise<BranchComparison> {
    const response = await github(
      repository(owner, repo) +
        `/compare/${commit(base)}...${commit(head)}?per_page=1`,
      signal,
    );
    const { ahead_by, behind_by } = (await response.json()) as BranchComparison;
    if (
      ![ahead_by, behind_by].every((n) => Number.isSafeInteger(n) && n >= 0)
    ) {
      throw new Error('GitHub did not report a comparable commit history.');
    }
    return { ahead_by, behind_by };
  }

  async readParent(
    owner: string,
    repo: string,
    sha: string,
    signal?: AbortSignal,
  ): Promise<string | undefined> {
    const result = (await (
      await github(
        repository(owner, repo) + '/git/commits/' + commit(sha),
        signal,
      )
    ).json()) as { parents: { sha: string }[] };
    return result.parents[0]?.sha;
  }

  async readTree(
    owner: string,
    repo: string,
    sha: string,
    signal?: AbortSignal,
  ): Promise<RepoTree> {
    return (
      await github(
        repository(owner, repo) + '/git/trees/' + commit(sha) + '?recursive=1',
        signal,
      )
    ).json();
  }

  async readTextFile(
    owner: string,
    repo: string,
    sha: string,
    path: string,
    signal?: AbortSignal,
  ): Promise<string> {
    const result = (await (
      await github(
        repository(owner, repo) +
          '/contents/' +
          path.split('/').map(segment).join('/') +
          '?ref=' +
          commit(sha),
        signal,
      )
    ).json()) as {
      type: string;
      size: number;
      content: string;
      encoding: string;
    };
    if (
      result.type !== 'file' ||
      result.encoding !== 'base64' ||
      result.size > MAX_FILE_BYTES ||
      typeof result.content !== 'string' ||
      result.content.length > MAX_FILE_BYTES * 1.5
    )
      throw new Error(
        'File is unavailable or exceeds the 512 KiB preview limit.',
      );
    const bytes = Uint8Array.from(atob(result.content), (c) => c.charCodeAt(0));
    return new TextDecoder('utf-8', { fatal: true }).decode(bytes);
  }
}

@Injectable({ providedIn: 'root' })
export class GitHubAuditService extends PublicGitHubReader {
  private readonly auth = inject(CockpitAuthService);
  private membershipGrant?: { uid: string; token: string };

  constructor() {
    super();
    effect(() => {
      if (this.membershipGrant?.uid !== this.auth.user()?.uid)
        this.membershipGrant = undefined;
    });
  }

  // Three small public searches per batch of owners. Never send
  // organization grants to search, or treat a timed-out search as a total.
  private lastTotals?: { scope: string; at: number; values: (number | null)[] };

  async publicTotals(
    login: string,
    organizations: string[],
    signal: AbortSignal,
  ) {
    if (![login, ...organizations].every(validOwner))
      throw new Error('Invalid GitHub owner.');
    const batches = ['user:' + login];
    for (const org of organizations) {
      const term = 'org:' + org;
      const last = batches.length - 1;
      const next = batches[last] + ' ' + term;
      // Leave space for the longest filter and cap the number of qualifiers.
      if (next.length > 230 || next.split(' ').length > 16) batches.push(term);
      else batches[last] = next;
    }
    if (batches.length > 3)
      throw new Error('Too many organizations for a combined GitHub search.');
    const scope = batches.join('|');
    const cached = this.lastTotals;
    if (cached?.scope === scope && Date.now() - cached.at < CACHE_TTL_MS)
      return cached.values;
    const values = await Promise.all(
      [
        ['repositories', 'fork:true'],
        ['issues', 'is:open is:issue'],
        ['issues', 'is:open is:pr'],
      ].map(async ([endpoint, filter]) => {
        let total = 0;
        for (const batch of batches) {
          signal.throwIfAborted();
          try {
            const query = encodeURIComponent(batch + ' ' + filter);
            const response = await github(
              '/search/' + endpoint + '?per_page=1&q=' + query,
              signal,
            );
            const data = await response.json();
            if (
              data.incomplete_results !== false ||
              !Number.isSafeInteger(data.total_count) ||
              data.total_count < 0
            )
              return null;
            total += data.total_count;
          } catch (error) {
            if (error instanceof Error && /rate limit/i.test(error.message))
              throw error;
            return null;
          }
        }
        return total;
      }),
    );
    signal.throwIfAborted();
    if (!values.includes(null))
      this.lastTotals = { scope, at: Date.now(), values };
    return values;
  }

  cachedAccount(id: string) {
    const account = preview<GitHubAccount>(`user:${id}`);
    return account && validOwner(account.login) ? account : undefined;
  }

  cachedOrganizations(login: string, page: number) {
    const data = preview<Results<GitHubAccount>>(
      `orgs:pub:${login.toLowerCase()}:${page}`,
    );
    return Array.isArray(data?.rows)
      ? {
          rows: data.rows.filter((org) => validOwner(org?.login)),
          more: data.more === true,
        }
      : undefined;
  }

  cachedRepos(account: GitHubAccount, page: number) {
    const root = account.type === 'Organization' ? 'orgs' : 'users';
    const data = preview<Results<GitHubRepo>>(
      `repos:${root}:${account.login.toLowerCase()}:${page}`,
    );
    return Array.isArray(data?.rows)
      ? {
          rows: data.rows.filter(publicRepo(account)),
          more: data.more === true,
        }
      : undefined;
  }

  async account(
    id: string,
    signal?: AbortSignal,
    forceRefresh?: boolean,
  ): Promise<GitHubAccount> {
    if (!/^\d+$/.test(id))
      throw new Error(
        'Sign in to Cockpit with GitHub to explore your repositories.',
      );
    return cachedUser(`user:${id}`, '/user/' + id, {
      signal,
      forceRefresh,
    });
  }

  async authorizeOrganizations(): Promise<void> {
    const uid = this.auth.user()?.uid;
    if (!uid) throw new Error('Sign in to Cockpit first.');
    const token = await this.auth.authorizeGitHubOrganizations();
    if (this.auth.user()?.uid !== uid)
      throw new Error('Your Cockpit account changed.');
    this.membershipGrant = { uid, token };
  }

  organizations(
    login: string,
    page: number,
    signal?: AbortSignal,
    forceRefresh?: boolean,
  ): Promise<Results<GitHubAccount>> {
    const grant = this.membershipGrant;
    if (grant && this.auth.user()?.uid === grant.uid)
      return pageOf(
        '/user/orgs',
        page,
        signal,
        grant.token,
        `orgs:auth:${grant.uid}:${page}`,
        forceRefresh,
        (org: GitHubAccount) => validOwner(org?.login),
      );
    return pageOf(
      '/users/' + segment(login) + '/orgs',
      page,
      signal,
      undefined,
      `orgs:pub:${login.toLowerCase()}:${page}`,
      forceRefresh,
      (org: GitHubAccount) => validOwner(org?.login),
    );
  }

  async repos(
    account: GitHubAccount,
    page: number,
    signal?: AbortSignal,
    forceRefresh?: boolean,
  ): Promise<Results<GitHubRepo>> {
    const root = account.type === 'Organization' ? 'orgs' : 'users';
    const type = root === 'orgs' ? 'public' : 'owner';
    return pageOf<GitHubRepo>(
      `/${root}/${segment(account.login)}/repos?sort=pushed&type=${type}`,
      page,
      signal,
      undefined,
      `repos:${root}:${account.login.toLowerCase()}:${page}`,
      forceRefresh,
      publicRepo(account),
    );
  }
}
