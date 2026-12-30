import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { CockpitAuthService } from '../auth/cockpit-auth.service';
import { GitHubAuditService, watchPublicReadLimit } from './github-audit.service';

const head = 'a'.repeat(40);
const uid = signal({ uid: 'user-1', githubId: '123' });
const transport = vi.fn<typeof fetch>();
const ok = (value: unknown) =>
  Promise.resolve(new Response(JSON.stringify(value), { status: 200 }));

describe('GitHub audit access', () => {
  let api: GitHubAuditService;
  beforeEach(() => {
    localStorage.clear();
    uid.set({ uid: 'user-1', githubId: '123' });
    vi.stubGlobal('fetch', transport);
    TestBed.configureTestingModule({
      providers: [
        GitHubAuditService,
        {
          provide: CockpitAuthService,
          useValue: {
            user: uid,
            authorizeGitHubOrganizations: async () => 'memberships-only',
          },
        },
      ],
    });
    api = TestBed.inject(GitHubAuditService);
  });
  afterEach(() => {
    vi.unstubAllGlobals();
    transport.mockReset();
  });

  it('keeps public issue and PR searches separate and ignores incomplete counts', async () => {
    await api.authorizeOrganizations();
    const signal = new AbortController().signal;
    transport
      .mockImplementationOnce(() =>
        ok({ total_count: 42, incomplete_results: false }),
      )
      .mockImplementationOnce(() =>
        ok({ total_count: 6, incomplete_results: true }),
      )
      .mockImplementationOnce(() =>
        ok({ total_count: 0, incomplete_results: false }),
      );
    expect(await api.publicTotals('alex', ['example'], signal)).toEqual([
      42,
      null,
      0,
    ]);
    const queries = transport.mock.calls.map(([url, init]) => {
      expect(init?.headers).not.toHaveProperty('Authorization');
      return new URL(String(url)).searchParams.get('q');
    });
    expect(queries).toEqual([
      'user:alex org:example fork:true',
      'user:alex org:example is:open is:issue',
      'user:alex org:example is:open is:pr',
    ]);
    transport.mockImplementation(() =>
      ok({ total_count: 2, incomplete_results: false }),
    );
    for (let n = 0; n < 2; n++)
      expect(await api.publicTotals('alex', ['example'], signal)).toEqual([
        2, 2, 2,
      ]);
    expect(transport).toHaveBeenCalledTimes(6);
    await expect(
      api.publicTotals('alex', ['bad org:other'], signal),
    ).rejects.toThrow();
  });

  it('batches long searches and bounds anonymous requests without partial totals', async () => {
    const signal = new AbortController().signal;
    const orgs = Array.from(
      { length: 10 },
      (_, i) => 'example-with-a-long-org-name-' + i,
    );
    transport.mockImplementation(() =>
      ok({ total_count: 7, incomplete_results: false }),
    );
    expect(await api.publicTotals('alex', orgs, signal)).toEqual([14, 14, 14]);
    expect(transport).toHaveBeenCalledTimes(6);
    for (const [url] of transport.mock.calls)
      expect(new URL(String(url)).searchParams.get('q')?.length).toBeLessThan(
        256,
      );
    await expect(
      api.publicTotals(
        'alex',
        Array.from({ length: 60 }, (_, i) => 'org' + i),
        signal,
      ),
    ).rejects.toThrow('Too many');
    expect(transport).toHaveBeenCalledTimes(6);
  });

  it('uses the organization credential only for the current member and official membership endpoint', async () => {
    transport.mockImplementation(() => ok([]));
    await api.authorizeOrganizations();
    await api.organizations('alex', 1);
    await api.repos({ login: 'private-membership', type: 'Organization' }, 1);
    uid.set({ uid: 'different-user', githubId: '999' });
    await api.organizations('another', 1);
    const [org, repos, other] = transport.mock.calls;
    expect(org[0]).toBe('https://api.github.com/user/orgs?per_page=30&page=1');
    expect(org[1]?.headers).toHaveProperty(
      'Authorization',
      'Bearer memberships-only',
    );
    for (const call of [repos, other]) {
      expect(call[1]?.headers).not.toHaveProperty('Authorization');
      expect(call[1]).toMatchObject({
        method: 'GET',
        credentials: 'omit',
        redirect: 'error',
      });
    }
    expect(other[0]).toContain('/users/another/orgs?');
  });

  it('constructs same-origin public resource reads, decodes UTF-8, and never opens download URLs', async () => {
    transport.mockImplementation(() =>
      ok({
        type: 'file',
        encoding: 'base64',
        size: 2,
        content: 'w6k=',
        download_url: 'https://elsewhere.invalid/data',
      }),
    );
    expect(await api.readTextFile('o', 'r', head, 'dir/a #?.md')).toBe('é');
    expect(transport.mock.calls[0][0]).toBe(
      'https://api.github.com/repos/o/r/contents/dir/a%20%23%3F.md?ref=' + head,
    );
    await expect(api.readTextFile('o', 'r', head, '../secret')).rejects.toThrow(
      'Invalid GitHub path',
    );
    await expect(api.readTree('o', 'r', 'main')).rejects.toThrow(
      'Invalid commit identifier',
    );
    await expect(api.account('path/segments')).rejects.toThrow();
    expect(transport).toHaveBeenCalledTimes(1);
  });

  it('reports the preview cap and private or unavailable files without returning credentials', async () => {
    transport
      .mockImplementationOnce(() =>
        ok({
          type: 'file',
          size: 1024 * 1024,
          encoding: 'base64',
          content: 'AAAA',
        }),
      )
      .mockImplementationOnce(async () => new Response(null, { status: 404 }));
    await expect(api.readTextFile('o', 'r', head, 'big.yaml')).rejects.toThrow(
      '512 KiB',
    );
    await expect(api.readParent('o', 'r', head)).rejects.toThrow(
      'unavailable or no longer public',
    );
  });

  it('drops private or cross-owner rows and constructs the next page locally', async () => {
    transport.mockResolvedValue(
      new Response(
        JSON.stringify([
          { name: 'visible', owner: { login: 'ONE' }, private: false },
          { name: 'private', owner: { login: 'one' }, private: true },
          { name: 'other', owner: { login: 'other' }, private: false },
        ]),
        { headers: { link: '<https://unexpected.invalid/>; rel="next"' } },
      ),
    );
    const page = await api.repos({ login: 'one', type: 'User' }, 1);
    expect(page.rows.map((r) => r.name)).toEqual(['visible']);
    expect(page.more).toBe(true);
    const saved = localStorage.getItem('sneat.cockpit.gh.v1:repos:users:one:1');
    expect(JSON.parse(saved ?? '{}').data.rows).toEqual(page.rows);
    expect(api.cachedRepos({ login: 'one', type: 'User' }, 1)).toEqual(page);
    expect(transport.mock.calls[0][0]).toContain(
      '/users/one/repos?sort=pushed&type=owner&per_page=30&page=1',
    );
  });

  it('caches repos in localStorage, revalidates with ETag 304 on forceRefresh, and falls back to cache on rate limit', async () => {
    const repoRow = {
      name: 'cached-repo',
      owner: { login: 'alex' },
      private: false,
      archived: false,
      fork: false,
      default_branch: 'main',
      pushed_at: '2026-12-07T00:00:00Z',
    };
    transport.mockResolvedValueOnce(
      new Response(JSON.stringify([repoRow]), {
        status: 200,
        headers: { etag: '"v1"' },
      }),
    );
    const first = await api.repos({ login: 'alex', type: 'User' }, 1);
    expect(first.rows.map((r) => r.name)).toEqual(['cached-repo']);
    expect(transport).toHaveBeenCalledTimes(1);

    // Within TTL, returns cached data with zero network calls.
    const second = await api.repos({ login: 'alex', type: 'User' }, 1);
    expect(second.rows.map((r) => r.name)).toEqual(['cached-repo']);
    expect(transport).toHaveBeenCalledTimes(1);

    // forceRefresh sends If-None-Match and honors 304 Not Modified.
    transport.mockResolvedValueOnce(new Response(null, { status: 304 }));
    const third = await api.repos(
      { login: 'alex', type: 'User' },
      1,
      undefined,
      true,
    );
    expect(third.rows.map((r) => r.name)).toEqual(['cached-repo']);
    expect(transport.mock.calls[1][1]?.headers).toHaveProperty(
      'If-None-Match',
      '"v1"',
    );

    // Rate-limit on refresh falls back to cached data seamlessly.
    transport.mockResolvedValueOnce(
      new Response(null, {
        status: 403,
        headers: { 'x-ratelimit-remaining': '0' },
      }),
    );
    const fourth = await api.repos(
      { login: 'alex', type: 'User' },
      1,
      undefined,
      true,
    );
    expect(fourth.rows.map((r) => r.name)).toEqual(['cached-repo']);
    expect(fourth.outdated).toBe(true);

    // The mark belongs to that one answer. It is not stored with the rows.
    const fifth = await api.repos({ login: 'alex', type: 'User' }, 1);
    expect(fifth.rows.map((r) => r.name)).toEqual(['cached-repo']);
    expect(fifth.outdated).toBeUndefined();
  });

  it.each([
    ['seconds', '120', 'Resets at 12:02 PM (in 2 min).'],
    ['a date', 'Wed, 30 Dec 2026 12:05:00 GMT', 'Resets at 12:05 PM (in 5 min).'],
    ['an unusable value', 'soon', 'Resets at 12:50 PM (in 50 min).'],
    ['nothing', undefined, 'Resets at 12:50 PM (in 50 min).'],
  ])(
    'takes the end of the limit from Retry-After first when it holds %s',
    async (_, retryAfter, expected) => {
      vi.useFakeTimers({ now: Date.parse('2026-12-30T12:00:00Z') });
      const time = vi
        .spyOn(Date.prototype, 'toLocaleTimeString')
        .mockImplementation(function (this: Date) {
          return `${this.getUTCHours()}:${String(this.getUTCMinutes()).padStart(2, '0')} PM`;
        });
      try {
        transport.mockResolvedValueOnce(
          new Response(null, {
            status: 403,
            headers: {
              'x-ratelimit-remaining': '0',
              'x-ratelimit-reset': String(
                Date.parse('2026-12-30T12:50:00Z') / 1000,
              ),
              ...(retryAfter ? { 'retry-after': retryAfter } : {}),
            },
          }),
        );
        await expect(api.branches('alex', 'app', 1)).rejects.toThrow(
          `GitHub rate limit reached. ${expected}`,
        );
      } finally {
        time.mockRestore();
        vi.useRealTimers();
      }
    },
  );

  it('tells a watcher about a refused anonymous read, but not about a search or a read with a credential', async () => {
    transport.mockImplementation(
      async () =>
        new Response(null, { status: 429, headers: { 'retry-after': '120' } }),
    );
    const watch = watchPublicReadLimit();
    const stopped = watchPublicReadLimit();
    try {
      stopped.stop();
      await expect(
        api.publicTotals('alex', [], new AbortController().signal),
      ).rejects.toThrow('rate limit');
      await api.authorizeOrganizations();
      await expect(api.organizations('alex', 1)).rejects.toThrow('rate limit');
      expect(watch.current()).toBeUndefined();

      const earliest = Date.now() + 120_000;
      await expect(api.branches('alex', 'app', 1)).rejects.toThrow(
        'rate limit',
      );
      expect(watch.current()?.until).toBeGreaterThanOrEqual(earliest);
      expect(stopped.current()).toBeUndefined();
    } finally {
      watch.stop();
    }
  });

  it('names no time when GitHub reports none', async () => {
    transport.mockResolvedValueOnce(new Response(null, { status: 429 }));
    await expect(api.branches('alex', 'app', 1)).rejects.toThrow(
      'GitHub rate limit reached. Try again after the limit resets.',
    );
  });
});

describe('branch comparison', () => {
  it('only reports an ahead/behind count when both counts were returned', async () => {
    const api = TestBed.configureTestingModule({
      providers: [
        GitHubAuditService,
        { provide: CockpitAuthService, useValue: { user: signal(null) } },
      ],
    }).inject(GitHubAuditService);
    const fetch = vi.spyOn(globalThis, 'fetch');
    try {
      fetch.mockResolvedValueOnce(
        new Response(JSON.stringify({ ahead_by: undefined, behind_by: 0 })),
      );
      await expect(api.compare('o', 'r', head, head)).rejects.toThrow(
        'comparable commit history',
      );
    } finally {
      fetch.mockRestore();
    }
  });
});
