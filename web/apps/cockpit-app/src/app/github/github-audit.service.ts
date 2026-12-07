import { Injectable, effect, inject } from '@angular/core';
import { CockpitAuthService } from '../auth/cockpit-auth.service';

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
}

const API = 'https://api.github.com';
const PAGE_SIZE = 30;
const MAX_FILE_BYTES = 512 * 1024;
const BRANCH_COUNT_MIN_RATE_LIMIT = 15;
let lastRateLimitRemaining: number | null = null;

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
): Promise<Response> {
  const headers: Record<string, string> = {
    Accept: 'application/vnd.github+json',
  };
  if (token) headers['Authorization'] = 'Bearer ' + token;
  const response = await fetch(API + path, {
    method: 'GET',
    headers,
    signal,
    credentials: 'omit',
    redirect: 'error',
    referrerPolicy: 'no-referrer',
    cache: 'no-store',
  });
  const remainingHeader = response.headers.get('x-ratelimit-remaining');
  if (remainingHeader !== null) {
    const parsed = Number(remainingHeader);
    if (Number.isFinite(parsed)) lastRateLimitRemaining = parsed;
  }
  if (!response.ok) {
    if (response.status === 403 || response.status === 429) {
      if (
        response.status === 429 ||
        response.headers.get('x-ratelimit-remaining') === '0' ||
        response.headers.has('retry-after')
      )
        throw new Error(
          'GitHub rate limit reached. Try again after the limit resets.',
        );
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

async function pageOf<T>(
  path: string,
  page: number,
  signal?: AbortSignal,
  token?: string,
): Promise<Results<T>> {
  const response = await github(
    path +
      (path.includes('?') ? '&' : '?') +
      `per_page=${PAGE_SIZE}&page=${page}`,
    signal,
    token,
  );
  // Only derive a continuation flag. All request URLs are constructed here.
  return {
    rows: (await response.json()) as T[],
    more: /rel="next"/.test(response.headers.get('link') ?? ''),
  };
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

  async branchCount(
    owner: string,
    repo: string,
    signal?: AbortSignal,
  ): Promise<number | null> {
    const key = `${owner.toLowerCase()}/${repo.toLowerCase()}`;
    const cached = this.branchCountCache.get(key);
    if (cached !== undefined) return cached;
    if (
      lastRateLimitRemaining !== null &&
      lastRateLimitRemaining < BRANCH_COUNT_MIN_RATE_LIMIT
    ) {
      return null;
    }
    const response = await github(
      repository(owner, repo) + '/branches?per_page=1',
      signal,
    );
    const link = response.headers.get('link') ?? '';
    const lastMatch = /[?&]page=(\d+)[^>]*>;\s*rel="last"/.exec(link);
    let count: number;
    if (lastMatch) {
      count = Number(lastMatch[1]);
    } else {
      const rows = (await response.json()) as unknown[];
      count = Array.isArray(rows) ? rows.length : 0;
    }
    this.branchCountCache.set(key, count);
    return count;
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
      this.branchCountCache.set(
        `${owner.toLowerCase()}/${repo.toLowerCase()}`,
        result.rows.length,
      );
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

@Injectable()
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

  async account(id: string, signal?: AbortSignal): Promise<GitHubAccount> {
    if (!/^\d+$/.test(id))
      throw new Error(
        'Sign in to Cockpit with GitHub to explore your repositories.',
      );
    return (await github('/user/' + id, signal)).json();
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
  ): Promise<Results<GitHubAccount>> {
    const grant = this.membershipGrant;
    if (grant && this.auth.user()?.uid === grant.uid)
      return pageOf('/user/orgs', page, signal, grant.token);
    return pageOf('/users/' + segment(login) + '/orgs', page, signal);
  }

  async repos(
    account: GitHubAccount,
    page: number,
    signal?: AbortSignal,
  ): Promise<Results<GitHubRepo>> {
    const root = account.type === 'Organization' ? 'orgs' : 'users';
    const type = root === 'orgs' ? 'public' : 'owner';
    const result = await pageOf<GitHubRepo>(
      `/${root}/${segment(account.login)}/repos?sort=pushed&type=${type}`,
      page,
      signal,
    );
    return {
      ...result,
      rows: result.rows.filter(
        (r) =>
          r.private === false &&
          r.owner.login.toLowerCase() === account.login.toLowerCase(),
      ),
    };
  }
}
