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
      expect(analysis.limit).toBeUndefined();
      expect(analysis.stats.scannedRepos).toBe(2);
      expect(analysis.stats.activeNonDefaultBranches).toBe(2);
      expect(analysis.stats.specCoveragePercent).toBe(100);
      expect(updates.at(-1)?.scanned).toBe(3);
    },
  );
});

describe('OnboardingDiscoveryService at the GitHub limit, with the real reader', () => {
  const account: GitHubAccount = { login: 'sneat-dev', type: 'Organization' };
  const NOW = Date.parse('2026-12-30T12:00:00Z');
  const SHA = 'a'.repeat(40);
  const transport = vi.fn<typeof fetch>();

  beforeEach(() => {
    localStorage.clear();
    vi.useFakeTimers({ toFake: ['Date'], now: NOW });
    vi.stubGlobal('fetch', transport);
    TestBed.configureTestingModule({
      providers: [
        OnboardingDiscoveryService,
        GitHubAuditService,
        { provide: CockpitAuthService, useValue: { user: signal(null) } },
      ],
    });
  });
  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
    transport.mockReset();
    localStorage.clear();
  });

  /** Names a request by its kind and repository, for example "tree app". */
  function requestName(url: Parameters<typeof fetch>[0]): string {
    const [, root, , name, ...rest] = new URL(String(url)).pathname.split('/');
    if (root !== 'repos') return name;
    const kind = { branches: 'branches', git: 'tree', contents: 'file' }[
      rest[0]
    ];
    return `${kind} ${name}`;
  }
  const requests = () => transport.mock.calls.map(([url]) => requestName(url));

  function payload(request: string, repos: GitHubRepo[]): unknown {
    switch (request.split(' ')[0]) {
      case 'repos':
        return repos.map((repo) => ({ ...repo, private: false }));
      case 'branches':
        return ['main', 'feat/x'].map((name) => ({
          name,
          protected: false,
          commit: { sha: SHA },
        }));
      case 'tree':
        return { tree: [{ path: 'specscore.yaml' }], truncated: false };
      case 'file':
        return {
          type: 'file',
          encoding: 'base64',
          size: 22,
          content: btoa('project:\n  id: sneat\n'),
        };
    }
    throw new Error(`Unexpected request ${request}.`);
  }
  const answered = (request: string, repos: GitHubRepo[] = []) =>
    new Response(JSON.stringify(payload(request, repos)));
  const refused = (retryAfter?: string) =>
    new Response(null, {
      status: 429,
      headers: retryAfter ? { 'retry-after': retryAfter } : {},
    });

  function deferred<T>() {
    let resolve: (value: T) => void = () => undefined;
    const promise = new Promise<T>((done) => (resolve = done));
    return { promise, resolve };
  }
  async function waitForRequests(expected: string[]): Promise<void> {
    await vi.waitFor(() =>
      expect(requests()).toEqual(expect.arrayContaining(expected)),
    );
    // Waiting moves the faked clock.
    vi.setSystemTime(NOW);
  }
  // Only Date is faked, so this lets every settled promise run to its end.
  const nextTurn = () => new Promise((resolve) => setTimeout(resolve));
  const scan = (onProgress?: (update: ScanProgressUpdate) => void) =>
    TestBed.inject(OnboardingDiscoveryService).scanAccount(account, {
      onProgress,
    });

  const KINDS = ['branches', 'tree', 'file'] as const;
  it.each(
    KINDS.flatMap((refusedKind) =>
      KINDS.flatMap((answeredKind) =>
        (['before', 'after'] as const).map(
          (order) => [answeredKind, order, refusedKind] as const,
        ),
      ),
    ),
  )(
    'starts no request when %s arrives just %s %s is refused in the same turn',
    async (answeredKind, order, refusedKind) => {
      const names = ['refused', 'answered', 'held-1', 'held-2', 'next'];
      const repos = names.map((name) => makeRepo(name));
      const refusal = deferred<Response>();
      const answer = deferred<unknown>();
      const release = deferred<void>();
      const answeredRequest = `${answeredKind} answered`;
      transport.mockImplementation(async (url) => {
        const request = requestName(url);
        const response = answered(request, repos);
        // The body settles last, so nothing delays the follow-up request.
        if (request === answeredRequest)
          return Object.assign(response, { json: () => answer.promise });
        if (request.startsWith('branches held')) await release.promise;
        return request === `${refusedKind} refused`
          ? refusal.promise
          : response;
      });

      const result = scan();
      await waitForRequests([
        answeredRequest,
        `${refusedKind} refused`,
        'branches held-1',
        'branches held-2',
      ]);
      await nextTurn();
      const before = requests();
      const settle = [
        () => answer.resolve(payload(answeredRequest, repos)),
        () => refusal.resolve(refused('120')),
      ];
      if (order === 'after') settle.reverse();
      settle.forEach((run) => run());
      await nextTurn();
      expect(requests()).toEqual(before);

      release.resolve();
      const analysis = await result;
      expect(requests()).toEqual(before);
      // The content of specscore.yaml is the last read of a repository.
      const complete = answeredKind === 'file' ? ['answered'] : [];
      expect(analysis.stats.scannedRepos).toBe(complete.length);
      expect(analysis.unreadRepos).toEqual(
        names
          .filter((name) => !complete.includes(name))
          .map((name) => `sneat-dev/${name}`),
      );
      expect(analysis.limit).toEqual({ until: NOW + 120_000 });
    },
  );

  it('keeps what it read before the limit and counts every other repository as unread', async () => {
    const repos = Array.from({ length: 12 }, (_, i) => makeRepo(`r-${i}`));
    const firstIsRead = deferred<void>();
    transport.mockImplementation(async (url) => {
      const request = requestName(url);
      if (request === 'repos' || request.endsWith(' r-0'))
        return answered(request, repos);
      await firstIsRead.promise;
      return refused('120');
    });
    const analysis = await scan(() => firstIsRead.resolve());

    // The complete repository, and those in flight when the limit was hit.
    expect(
      requests().filter((request) => request.startsWith('branches')),
    ).toHaveLength(1 + SCAN_CONCURRENCY);
    expect(analysis.limit).toEqual({ until: NOW + 120_000 });
    expect(analysis.listOutdated).toBeFalsy();
    expect(analysis.stats.scannedRepos).toBe(1);
    expect(analysis.unreadRepos).toEqual(
      repos.slice(1).map((r) => `sneat-dev/${r.name}`),
    );
  });

  it('stops when another anonymous read on the page meets the limit', async () => {
    const repos = ['a', 'b'].map((name) => makeRepo(name));
    const release = deferred<void>();
    transport.mockImplementation(async (url) => {
      const request = requestName(url);
      if (request === 'orgs') return refused('120');
      if (request !== 'repos') await release.promise;
      return answered(request, repos);
    });
    const result = scan();
    await waitForRequests(['branches a', 'branches b']);
    await expect(
      TestBed.inject(GitHubAuditService).organizations('alex', 1),
    ).rejects.toThrow('rate limit');
    release.resolve();

    const analysis = await result;
    expect(requests()).toEqual(['repos', 'branches a', 'branches b', 'orgs']);
    expect(analysis.unreadRepos).toEqual(['sneat-dev/a', 'sneat-dev/b']);
    expect(analysis.limit).toEqual({ until: NOW + 120_000 });
  });

  it.each([
    ['60', '120'],
    ['120', '60'],
    ['120', undefined],
    [undefined, '120'],
  ])(
    'keeps the latest deadline when refusals name %s and %s seconds',
    async (first, second) => {
      const repos = ['a', 'b'].map((name) => makeRepo(name));
      const refusals = [deferred<Response>(), deferred<Response>()];
      transport.mockImplementation(async (url) => {
        const request = requestName(url);
        if (request === 'repos') return answered(request, repos);
        return refusals[request === 'branches a' ? 0 : 1].promise;
      });
      const result = scan();
      await waitForRequests(['branches a', 'branches b']);
      refusals[0].resolve(refused(first));
      refusals[1].resolve(refused(second));
      expect((await result).limit).toEqual({ until: NOW + 120_000 });
    },
  );

  it.each([
    ['a filled', ['a', 'b']],
    ['an empty', []],
  ])(
    'reports the limit on the repository list and reads nothing from %s cached list',
    async (_, names) => {
      const repos = names.map((name) => makeRepo(name));
      transport.mockImplementation(async (url) =>
        answered(requestName(url), repos),
      );
      await TestBed.inject(GitHubAuditService).repos(account, 1);
      vi.setSystemTime(NOW + 11 * 60_000);
      transport.mockImplementation(async () => refused('120'));

      const analysis = await scan();
      expect(requests()).toEqual(['repos', 'repos']);
      expect(analysis.limit).toEqual({ until: NOW + 13 * 60_000 });
      expect(analysis.listOutdated).toBe(true);
      expect(analysis.unreadRepos).toEqual(
        names.map((name) => `sneat-dev/${name}`),
      );
      expect(analysis.stats.scannedRepos).toBe(0);
    },
  );
});
