import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { CockpitAuthService } from '../auth/cockpit-auth.service';
import {
  GitHubAccount,
  GitHubAuditService,
  GitHubRepo,
} from '../github/github-audit.service';
import {
  OnboardingDiscoveryService,
  SCAN_CONCURRENCY,
  ScanProgressUpdate,
} from './onboarding-discovery.service';

function makeRepo(name: string, archived = false): GitHubRepo {
  return {
    name,
    owner: { login: 'sneat-dev' },
    default_branch: 'main',
    archived,
    fork: false,
    pushed_at: '2026-12-06T20:00:00Z',
  } as GitHubRepo;
}

describe('OnboardingDiscoveryService (UX & Perf Wave B)', () => {
  const account: GitHubAccount = { login: 'sneat-dev', type: 'Organization' };

  it('bounds concurrent repo inspections to SCAN_CONCURRENCY and streams progressive updates', async () => {
    const repoList = Array.from({ length: 9 }, (_, i) => makeRepo(`repo-${i}`));
    repoList.push(makeRepo('old-archived', true));

    let inFlight = 0;
    let maxInFlight = 0;

    const github = {
      repos: vi.fn().mockResolvedValue({ rows: repoList, more: false }),
      branches: vi.fn().mockImplementation(async (_owner: string, name: string) => {
        inFlight++;
        maxInFlight = Math.max(maxInFlight, inFlight);
        await new Promise((resolve) => setTimeout(resolve, 10));
        inFlight--;
        return {
          rows: [
            { name: 'main', protected: true, commit: { sha: `sha-${name}` } },
            { name: `feat/${name}`, protected: false, commit: { sha: `feat-${name}` } },
          ],
          more: false,
        };
      }),
      readTree: vi.fn().mockResolvedValue({
        tree: [{ path: 'specscore.yaml' }, { path: 'README.md' }],
      }),
      readTextFile: vi.fn().mockResolvedValue('project:\n  id: sneat\n  name: Sneat\n'),
    };

    TestBed.configureTestingModule({
      providers: [
        OnboardingDiscoveryService,
        { provide: GitHubAuditService, useValue: github },
      ],
    });
    const service = TestBed.inject(OnboardingDiscoveryService);
    const updates: ScanProgressUpdate[] = [];

    const analysis = await service.scanAccount(account, {
      onProgress: (update) => updates.push(update),
    });

    expect(maxInFlight).toBeGreaterThan(1);
    expect(maxInFlight).toBeLessThanOrEqual(SCAN_CONCURRENCY);
    expect(updates).toHaveLength(9);
    expect(updates[0].scanned).toBe(1);
    expect(updates[0].total).toBe(9);
    expect(updates[8].scanned).toBe(9);
    expect(analysis.stats.scannedRepos).toBe(9);
    expect(analysis.stats.skippedArchivedRepos).toBe(1);
    expect(analysis.stats.reposWithSpecsCore).toBe(9);
  });

  it('stops dispatching new repositories when AbortSignal is aborted', async () => {
    const controller = new AbortController();
    const repoList = Array.from({ length: 8 }, (_, i) => makeRepo(`r-${i}`));

    const github = {
      repos: vi.fn().mockResolvedValue({ rows: repoList, more: false }),
      branches: vi.fn().mockImplementation(async () => {
        controller.abort();
        return { rows: [], more: false };
      }),
      readTree: vi.fn(),
      readTextFile: vi.fn(),
    };

    TestBed.configureTestingModule({
      providers: [
        OnboardingDiscoveryService,
        { provide: GitHubAuditService, useValue: github },
      ],
    });
    const service = TestBed.inject(OnboardingDiscoveryService);
    const analysis = await service.scanAccount(account, {}, controller.signal);

    expect(github.branches.mock.calls.length).toBeLessThanOrEqual(SCAN_CONCURRENCY);
    expect(analysis.stats.scannedRepos).toBeLessThanOrEqual(SCAN_CONCURRENCY);
  });

  it('degrades gracefully when GitHub read calls fail for previews and repo inspection', async () => {
    const github = {
      repos: vi.fn().mockResolvedValue({ rows: [makeRepo('broken')], more: false }),
      branches: vi.fn().mockRejectedValue(new Error('rate limited')),
      readTree: vi.fn().mockRejectedValue(new Error('not found')),
      readTextFile: vi.fn().mockRejectedValue(new Error('forbidden')),
    };

    TestBed.configureTestingModule({
      providers: [
        OnboardingDiscoveryService,
        { provide: GitHubAuditService, useValue: github },
      ],
    });
    const service = TestBed.inject(OnboardingDiscoveryService);

    const analysis = await service.scanAccount(account);
    expect(analysis.stats.scannedRepos).toBe(0);
    expect(analysis.unreadRepos).toEqual(['sneat-dev/broken']);

    const cg = await service.loadCodeGrapherPreview({
      fullName: 'sneat-dev/broken',
      sha: 'abc',
      filesPath: 'codegraph/files/files.ingr',
      nodesPath: 'codegraph/nodes/nodes.ingr',
    });
    expect(cg.available).toBe(false);

    const cgBadName = await service.loadCodeGrapherPreview({
      fullName: 'invalid',
      sha: 'abc',
    });
    expect(cgBadName.available).toBe(false);

    const dt = await service.loadDataTugPreview({
      fullName: 'sneat-dev/broken',
      sha: 'abc',
      projectPath: 'datatug-project.json',
    });
    expect(dt.available).toBe(false);

    const dtBadName = await service.loadDataTugPreview({
      fullName: 'invalid',
      sha: 'abc',
      projectPath: 'datatug-project.json',
    });
    expect(dtBadName.available).toBe(false);

    const rh = await service.loadRehearsePreview({
      fullName: 'sneat-dev/broken',
      sha: 'abc',
      scenarioPaths: ['spec/features/x/_tests/s.md'],
    });
    expect(rh.available).toBe(false);

    const rhBadName = await service.loadRehearsePreview({
      fullName: 'invalid',
      sha: 'abc',
      scenarioPaths: ['spec/features/x/_tests/s.md'],
    });
    expect(rhBadName.available).toBe(false);
  });

  it('loads CodeGrapher, DataTug, and Rehearse previews on demand', async () => {
    const github = {
      readTextFile: vi.fn().mockImplementation(async (_o: string, _n: string, _s: string, path: string) => {
        if (path.endsWith('files.ingr')) {
          return [
            '# INGR.io | files: $ID, content_hash, language, size:int, node_count:int, errors',
            '"src/app.ts"',
            '"h1"',
            '"typescript"',
            '1200',
            '5',
            'null',
          ].join('\n');
        }
        if (path.endsWith('nodes.ingr')) {
          return [
            '# INGR.io | nodes: $ID, kind, name, qualified_name, file_path, language, start_line:int, is_exported:bool',
            '"fn:1"',
            '"function"',
            '"Boot"',
            '"app.Boot"',
            '"src/app.ts"',
            '"typescript"',
            '10',
            'true',
          ].join('\n');
        }
        if (path.endsWith('datatug-project.json')) {
          return JSON.stringify({
            id: 'demo',
            title: 'Demo DB',
            access: 'private',
            environments: { staging: { dsn: 'postgres://secret@host/db' } },
            dbModels: [{ id: 'core', schemas: [{ tables: [{ name: 'users' }] }] }],
          });
        }
        return '# Scenario: Verify Health\n**Verifies:** health#ac:ok\n**Expect:** pass\n```bash\necho ok\n```\n';
      }),
    };

    TestBed.configureTestingModule({
      providers: [
        OnboardingDiscoveryService,
        { provide: GitHubAuditService, useValue: github },
      ],
    });
    const service = TestBed.inject(OnboardingDiscoveryService);

    const cg = await service.loadCodeGrapherPreview({
      fullName: 'sneat-dev/app',
      sha: 'sha1',
      filesPath: 'codegraph/files/files.ingr',
      nodesPath: 'codegraph/nodes/nodes.ingr',
    });
    expect(cg.available).toBe(true);
    expect(cg.totalFiles).toBe(1);
    expect(cg.totalSymbols).toBe(1);

    const dt = await service.loadDataTugPreview({
      fullName: 'sneat-dev/app',
      sha: 'sha1',
      projectPath: 'datatug-project.json',
    });
    expect(dt.available).toBe(true);
    expect(dt.maskedFieldCount).toBe(1);
    expect(JSON.stringify(dt)).not.toContain('postgres://secret');

    const rh = await service.loadRehearsePreview({
      fullName: 'sneat-dev/app',
      sha: 'sha1',
      scenarioPaths: ['spec/features/health/_tests/ok.md'],
    });
    expect(rh.available).toBe(true);
    expect(rh.scenarioCount).toBe(1);
    expect(rh.verifiedCriteria).toContain('health#ac:ok');
  });

  const LIMIT = 'GitHub rate limit reached. Resets at 14:05 (in 12 min).';
  const NO_TIME =
    'GitHub rate limit reached. Try again after the limit resets.';

  function scan(github: object, onProgress?: (u: ScanProgressUpdate) => void) {
    TestBed.configureTestingModule({
      providers: [
        OnboardingDiscoveryService,
        { provide: GitHubAuditService, useValue: github },
      ],
    });
    return TestBed.inject(OnboardingDiscoveryService).scanAccount(account, {
      onProgress,
    });
  }

  const branchRows = (name: string) => ({
    rows: [
      { name: 'main', protected: true, commit: { sha: `sha-${name}` } },
      { name: `feat/${name}`, protected: false, commit: { sha: `f-${name}` } },
    ],
    more: false,
  });

  it.each(['branches', 'readTree', 'readTextFile'])(
    'leaves a repository out of the totals and the share when its %s read fails',
    async (failing) => {
      const read =
        (method: string, answer: (name: string) => unknown) =>
        async (_owner: string, name: string) => {
          if (method === failing && name === 'broken')
            throw new Error('GitHub could not complete this read.');
          return answer(name);
        };
      const updates: ScanProgressUpdate[] = [];
      const analysis = await scan(
        {
          repos: vi.fn().mockResolvedValue({
            rows: [makeRepo('good'), makeRepo('broken'), makeRepo('fine')],
            more: false,
          }),
          branches: read('branches', branchRows),
          readTree: read('readTree', () => ({
            tree: [{ path: 'specscore.yaml' }],
          })),
          readTextFile: read('readTextFile', () => 'project:\n  id: sneat\n'),
        },
        (update) => updates.push(update),
      );

      expect(analysis.unreadRepos).toEqual(['sneat-dev/broken']);
      expect(analysis.limitMessage).toBeUndefined();
      expect(analysis.stats.scannedRepos).toBe(2);
      expect(analysis.stats.activeNonDefaultBranches).toBe(2);
      expect(analysis.stats.specCoveragePercent).toBe(100);
      expect(updates.at(-1)?.scanned).toBe(3);
    },
  );

  it('stops at the GitHub limit, reports the reset, and counts every unread repository', async () => {
    const repoList = Array.from({ length: 12 }, (_, i) => makeRepo(`r-${i}`));
    let finishFirst: () => void = () => undefined;
    const firstIsRead = new Promise<void>((resolve) => (finishFirst = resolve));
    const branches = vi.fn(async (_owner: string, name: string) => {
      if (name === 'r-0') return branchRows(name);
      await firstIsRead;
      throw new Error(LIMIT);
    });
    const analysis = await scan(
      {
        repos: vi.fn().mockResolvedValue({ rows: repoList, more: false }),
        branches,
        readTree: vi.fn().mockResolvedValue({ tree: [{ path: 'README.md' }] }),
        readTextFile: vi.fn(),
      },
      () => finishFirst(),
    );

    // The complete repository, and those in flight when the limit was hit.
    expect(branches).toHaveBeenCalledTimes(1 + SCAN_CONCURRENCY);
    expect(analysis.limitMessage).toBe(LIMIT);
    expect(analysis.stats.scannedRepos).toBe(1);
    expect(analysis.unreadRepos).toEqual(
      repoList.slice(1).map((r) => `sneat-dev/${r.name}`),
    );
  });

  it.each([
    ['branch list', 'after the limit', 'readTree'],
    ['branch list', 'with the limit', 'readTree'],
    ['branch list', 'just before the limit', 'readTree'],
    ['file tree', 'after the limit', 'readTextFile'],
    ['file tree', 'with the limit', 'readTextFile'],
    ['file tree', 'just before the limit', 'readTextFile'],
  ] as const)(
    'asks for nothing more when another %s arrives %s',
    async (_, order, next) => {
      const gates = new Map<string, (value: unknown) => void>();
      const wait = (key: string) =>
        new Promise<unknown>((resolve) => gates.set(key, resolve));
      let hitLimit: (error: Error) => void = () => undefined;
      const tree = { tree: [{ path: 'specscore.yaml' }] };
      const github = {
        repos: vi.fn().mockResolvedValue({
          rows: [makeRepo('limited'), makeRepo('slow'), makeRepo('done')],
          more: false,
        }),
        branches: vi.fn((_owner: string, name: string) => {
          if (name === 'limited')
            return new Promise((_, reject) => (hitLimit = reject));
          return name === 'slow' && next === 'readTree'
            ? wait('slow')
            : Promise.resolve(branchRows(name));
        }),
        readTree: vi.fn((_owner: string, name: string) =>
          name === 'slow' && next === 'readTextFile'
            ? wait('slow')
            : Promise.resolve(tree),
        ),
        readTextFile: vi.fn().mockResolvedValue('project:\n  id: sneat\n'),
      };
      const scanned: number[] = [];
      const result = scan(github, (update) => scanned.push(update.scanned));

      // 'done' is complete and 'slow' waits for its answer when the limit hits.
      await vi.waitFor(() => {
        expect(gates.has('slow')).toBe(true);
        expect(scanned).toEqual([1]);
      });
      const before = github[next].mock.calls.length;
      const answer = () =>
        gates.get('slow')?.(next === 'readTree' ? branchRows('slow') : tree);
      if (order === 'just before the limit') answer();
      hitLimit(new Error(LIMIT));
      if (order === 'after the limit')
        await vi.waitFor(() => expect(scanned).toEqual([1, 2]));
      answer();

      const analysis = await result;
      expect(github[next].mock.calls.length).toBe(before);
      expect(analysis.limitMessage).toBe(LIMIT);
      expect(analysis.unreadRepos).toEqual([
        'sneat-dev/limited',
        'sneat-dev/slow',
      ]);
      expect(analysis.stats.scannedRepos).toBe(1);
    },
  );

  it('stops on the limit that the real reader reports and shows its Retry-After', async () => {
    localStorage.clear();
    const transport = vi.fn<typeof fetch>(async (url) =>
      String(url).includes('/orgs/')
        ? new Response(
            JSON.stringify(
              ['a', 'b'].map((name) => ({ ...makeRepo(name), private: false })),
            ),
          )
        : new Response(null, {
            status: 403,
            headers: { 'retry-after': '120' },
          }),
    );
    vi.stubGlobal('fetch', transport);
    try {
      TestBed.configureTestingModule({
        providers: [
          OnboardingDiscoveryService,
          GitHubAuditService,
          { provide: CockpitAuthService, useValue: { user: signal(null) } },
        ],
      });
      const analysis = await TestBed.inject(
        OnboardingDiscoveryService,
      ).scanAccount(account);
      expect(analysis.limitMessage).toContain('(in 2 min)');
      expect(analysis.unreadRepos).toEqual(['sneat-dev/a', 'sneat-dev/b']);
    } finally {
      vi.unstubAllGlobals();
      localStorage.clear();
    }
  });

  it.each([
    ['keeps the known reset time', [LIMIT, NO_TIME], LIMIT],
    ['takes a reset time that arrives later', [NO_TIME, LIMIT], LIMIT],
  ])('%s when several limit answers differ', async (_, messages, expected) => {
    const rejects: ((error: Error) => void)[] = [];
    const result = scan({
      repos: vi.fn().mockResolvedValue({
        rows: [makeRepo('a'), makeRepo('b')],
        more: false,
      }),
      branches: vi.fn(
        () => new Promise((_resolve, reject) => rejects.push(reject)),
      ),
    });
    await vi.waitFor(() => expect(rejects).toHaveLength(2));
    messages.forEach((message, i) => rejects[i](new Error(message)));
    expect((await result).limitMessage).toBe(expected);
  });

  it.each([
    ['a filled', ['a', 'b']],
    ['an empty', []],
  ])(
    'reports the limit on the repository list and reads nothing from %s cached list',
    async (_, names) => {
      localStorage.clear();
      vi.useFakeTimers({
        toFake: ['Date'],
        now: Date.parse('2026-12-30T12:00:00Z'),
      });
      const transport = vi.fn<typeof fetch>().mockResolvedValueOnce(
        new Response(
          JSON.stringify(
            names.map((name) => ({ ...makeRepo(name), private: false })),
          ),
        ),
      );
      vi.stubGlobal('fetch', transport);
      try {
        TestBed.configureTestingModule({
          providers: [
            OnboardingDiscoveryService,
            GitHubAuditService,
            { provide: CockpitAuthService, useValue: { user: signal(null) } },
          ],
        });
        await TestBed.inject(GitHubAuditService).repos(account, 1);
        vi.setSystemTime(Date.parse('2026-12-30T12:11:00Z'));
        transport.mockImplementation(
          async () =>
            new Response(null, {
              status: 403,
              headers: { 'retry-after': '120' },
            }),
        );

        const analysis = await TestBed.inject(
          OnboardingDiscoveryService,
        ).scanAccount(account);
        expect(transport).toHaveBeenCalledTimes(2);
        expect(analysis.limitMessage).toContain('(in 2 min)');
        expect(analysis.unreadRepos).toEqual(
          names.map((name) => `sneat-dev/${name}`),
        );
        expect(analysis.stats.scannedRepos).toBe(0);
      } finally {
        vi.useRealTimers();
        vi.unstubAllGlobals();
        localStorage.clear();
      }
    },
  );
});
