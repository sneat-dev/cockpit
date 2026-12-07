import { beforeEach, afterEach, describe, expect, it, vi } from 'vitest';
import { type GitHubAuditService } from './github-audit.service';
import { reviewSpecs } from './github-spec-review';

const tip = 'a'.repeat(40),
  head = 'b'.repeat(40),
  common = 'c'.repeat(40);
const spec = 'spec/features/orders/README.md',
  retired = 'spec/features/old/README.md';
const controller = new AbortController();
const fetcher = vi.fn<typeof fetch>();
const ok = (body: unknown, more = false) =>
  new Response(JSON.stringify(body), {
    headers: more ? { link: '<https://irrelevant.invalid>; rel="next"' } : {},
  });
const side = (owner: string, sha: string) => ({
  sha,
  repo: { name: 'demo', owner: { login: owner }, private: false },
});
const pull = () => ({
  number: 7,
  changed_files: 2,
  base: side('base', tip),
  head: side('fork', head),
});
const readTree = vi.fn(async (_owner: string, _repo: string, sha: string) => ({
  tree: (sha === common ? [retired] : [spec, 'order.go']).map((path) => ({
    path,
    type: 'blob',
    sha,
  })),
  truncated: false,
}));
const readTextFile = vi.fn(
  async (_owner: string, _repo: string, _sha: string, path: string) =>
    path === 'order.go'
      ? '// specscore:implements feature/orders#req:create\npackage order'
      : '# Spec',
);
const branch = vi.fn(async (_owner: string, _repo: string, name: string) => ({
  commit: { sha: name === 'main' ? tip : head },
}));
const api = { readTree, readTextFile, branch } as unknown as GitHubAuditService;

beforeEach(() => {
  vi.clearAllMocks();
  vi.stubGlobal('fetch', fetcher);
});
afterEach(() => vi.unstubAllGlobals());

describe('pinned GitHub reviews', () => {
  function forkRequests(change = false) {
    let identities = 0;
    fetcher.mockImplementation(async (input, init) => {
      expect(init?.signal).toBe(controller.signal);
      expect(init?.headers).not.toHaveProperty('Authorization');
      const u = new URL(String(input));
      if (u.pathname.endsWith('/pulls/7')) {
        const pr = pull();
        if (++identities === 2 && change) pr.head.sha = tip;
        return ok(pr);
      }
      if (u.pathname.endsWith('/files'))
        return u.searchParams.get('page') === '1'
          ? ok(
              [
                {
                  filename: 'order.go',
                  status: 'modified',
                  patch: '@@ -4 +4 @@\n-1\n+2',
                },
              ],
              true,
            )
          : ok([{ filename: retired, status: 'removed' }]);
      if (u.pathname.includes('/compare/'))
        return ok({ merge_base_commit: { sha: common }, files: [] });
      throw new Error('Unexpected public read ' + u.pathname);
    });
  }
  it('uses the refreshed public fork identity for links and merge-base tree for removals across file pages', async () => {
    forkRequests();
    const result = await reviewSpecs(
      api,
      'base',
      'demo',
      { kind: 'pull', number: '7' },
      controller.signal,
    );
    expect(result.head).toMatchObject({ owner: 'fork', sha: head });
    expect(result.target?.sha).toBe(tip);
    expect(result.base?.sha).toBe(common);
    expect(result.rows.map((r) => r.source).sort()).toEqual([
      'https://github.com/base/demo/blob/' + common + '/' + retired,
      'https://github.com/fork/demo/blob/' + head + '/' + spec,
    ]);
    expect(result.rows.find((r) => r.path === spec)?.sourcePaths).toContain(
      'order.go',
    );
    expect(result.notes.join(' ')).toContain('omitted patch');
    expect(
      fetcher.mock.calls.filter(([url]) => String(url).endsWith('/pulls/7')),
    ).toHaveLength(2);
  });
  it('rejects mixed responses when a pull request moves and refuses a private or deleted fork before contents are read', async () => {
    forkRequests(true);
    await expect(
      reviewSpecs(
        api,
        'base',
        'demo',
        { kind: 'pull', number: '7' },
        controller.signal,
      ),
    ).rejects.toThrow('changed during');
    for (const repo of [
      null,
      { ...side('private', head).repo, private: true },
    ]) {
      readTree.mockClear();
      fetcher.mockResolvedValueOnce(
        ok({ ...pull(), head: { sha: head, repo } }),
      );
      await expect(
        reviewSpecs(
          api,
          'base',
          'demo',
          { kind: 'pull', number: '7' },
          controller.signal,
        ),
      ).rejects.toThrow('accessible public');
      expect(readTree).not.toHaveBeenCalled();
    }
  });
  it('uses the shared ancestor for a diverged branch and exposes GitHub tree/compare and whole-file limits', async () => {
    readTree.mockResolvedValueOnce({ tree: [], truncated: true });
    fetcher.mockResolvedValueOnce(
      ok({
        merge_base_commit: { sha: common },
        files: Array.from({ length: 300 }, (_, i) => ({
          filename: 'file' + i,
          status: 'added',
        })),
      }),
    );
    const result = await reviewSpecs(
      api,
      'base',
      'demo',
      { kind: 'branch', branch: 'topic', defaultBranch: 'main' },
      controller.signal,
    );
    expect(result.notes.join(' ')).toMatch(/partial.*truncated.*Whole-file/);
    expect(readTree).toHaveBeenCalledWith(
      'base',
      'demo',
      common,
      controller.signal,
    );
    expect(result.rows).toHaveLength(0);
  });
  it('compares merges to their first parent and recognizes an initial commit without a baseline', async () => {
    fetcher
      .mockResolvedValueOnce(
        ok({ sha: head, parents: [{ sha: common }, { sha: tip }], files: [] }),
      )
      .mockResolvedValueOnce(
        ok({ merge_base_commit: { sha: common }, files: [] }),
      );
    await reviewSpecs(
      api,
      'base',
      'demo',
      { kind: 'commit', sha: head },
      controller.signal,
    );
    expect(String(fetcher.mock.calls[1][0])).toContain(common + '...' + head);
    fetcher.mockResolvedValueOnce(
      ok({
        sha: head,
        parents: [],
        files: [{ filename: spec, status: 'added' }],
      }),
    );
    const result = await reviewSpecs(
      api,
      'base',
      'demo',
      { kind: 'commit', sha: head },
      controller.signal,
    );
    expect(result.base).toBeUndefined();
    expect(result.rows[0].sha).toBe(head);
  });
});
