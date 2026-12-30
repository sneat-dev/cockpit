import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router, UrlTree, provideRouter } from '@angular/router';
import {
  CockpitAuthService,
  CockpitAuthStatus,
  CockpitAuthUser,
} from '../auth/cockpit-auth.service';
import { OnboardingAnalysis } from './onboarding-analyzer';
import { OnboardingDiscoveryService } from './onboarding-discovery.service';
import { OnboardingPageComponent } from './onboarding-page.component';
import { GitHubAuditService } from '../github/github-audit.service';

describe('OnboardingPageComponent (Effort 004c)', () => {
  it('renders privacy summary, local bridge, and sign-in option when signed out', () => {
    TestBed.configureTestingModule({
      imports: [OnboardingPageComponent],
      providers: [
        provideRouter([]),
        {
          provide: CockpitAuthService,
          useValue: {
            status: signal('notAuthenticated'),
            user: signal(null),
          },
        },
      ],
    });

    const fixture = TestBed.createComponent(OnboardingPageComponent);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;

    expect(
      el.querySelector('[data-testid="privacy-trust-summary"]')?.textContent,
    ).toContain('Private by default');
    expect(
      el.querySelector('[data-testid="local-bridge"]')?.textContent,
    ).toContain('wb cockpit connect');
  });

  it('requires explicit confirmation for suggested projects and efforts while performing zero writes', async () => {
    const sampleAnalysis: OnboardingAnalysis = {
      stats: {
        scannedRepos: 2,
        skippedArchivedRepos: 1,
        activeNonDefaultBranches: 2,
        reposWithSpecsCore: 1,
        reposWithCodeGrapher: 0,
        reposWithDataTug: 0,
        reposWithRehearse: 0,
        specCoveragePercent: 50,
      },
      projects: [
        {
          id: 'specscore:sneat-dev',
          name: 'Sneat Dev',
          repositories: ['sneat-dev/cockpit', 'sneat-dev/wb'],
          provenance: 'specscore.yaml',
          rationale: 'Declared in sneat-dev/wb/specscore.yaml',
          visibility: 'private',
          confirmed: false,
          dismissed: false,
        },
      ],
      efforts: [
        {
          id: 'inferred:branch:github-onboarding',
          title: 'Github Onboarding',
          provenance: 'inferred',
          repositories: ['sneat-dev/cockpit'],
          branches: ['feat/github-onboarding'],
          evidence: ['sneat-dev/cockpit@feat/github-onboarding'],
          visibility: 'private',
          confirmed: false,
          dismissed: false,
        },
      ],
      attention: [
        {
          id: 'confirm-projects',
          severity: 'informational',
          title: 'Confirm 1 suggested logical project',
          detail: 'Remains private until confirmed.',
        },
      ],
      capabilities: [
        {
          id: 'specscore',
          title: 'SpecsCore Relevant Specs',
          summary: 'Link active branches to SpecsCore.',
          matchedRepos: ['sneat-dev/wb'],
        },
        {
          id: 'codegrapher',
          title: 'CodeGrapher Symbol Graph',
          summary: 'CodeGrapher index artifacts detected.',
          matchedRepos: ['code-grapher/codegrapher'],
        },
        {
          id: 'datatug',
          title: 'DataTug Read-Only Reality Checks',
          summary: 'DataTug project markers detected.',
          matchedRepos: ['datatug/datatug-demo-project'],
        },
        {
          id: 'rehearse',
          title: 'Rehearse Acceptance Scenarios',
          summary: 'Executable scenarios detected.',
          matchedRepos: ['specscore/specscore-cli'],
        },
      ],
      codegrapherTargets: [
        {
          fullName: 'code-grapher/codegrapher',
          sha: 'abc123',
          filesPath: 'codegraph/files/files.ingr',
          nodesPath: 'codegraph/nodes/nodes.ingr',
        },
      ],
      unreadRepos: [],
      datatugTargets: [
        {
          fullName: 'datatug/datatug-demo-project',
          sha: 'def456',
          projectPath: 'demo-project-1/datatug-project.json',
        },
      ],
      rehearseTargets: [
        {
          fullName: 'specscore/specscore-cli',
          sha: 'ghi789',
          scenarioPaths: ['spec/features/effort/_tests/lint.md'],
        },
      ],
    };

    const scanAccount = vi.fn().mockResolvedValue(sampleAnalysis);
    const loadRehearsePreview = vi.fn().mockResolvedValue({
      repository: 'specscore/specscore-cli',
      available: true,
      scenarioCount: 1,
      verifiedCriteria: ['effort#ac:acyclic'],
      scenarios: [
        {
          path: 'spec/features/effort/_tests/lint.md',
          title: 'Verify Effort Lint',
          verifies: ['effort#ac:acyclic'],
          expect: 'pass',
          stepCount: 2,
          stepKinds: ['bash', 'sql'],
        },
      ],
    });
    const loadDataTugPreview = vi.fn().mockResolvedValue({
      repository: 'datatug/datatug-demo-project',
      projectPath: 'demo-project-1/datatug-project.json',
      available: true,
      projectId: 'chinook-ops',
      title: 'Chinook Operations',
      access: 'private',
      environments: ['local', 'prod', 'staging'],
      dbModels: [{ id: 'chinook', schemas: 1, tables: 11, views: 2 }],
      catalogBindings: [
        { environment: 'staging', catalog: 'chinook-stg', reference: 'chinook-v1' },
      ],
      databases: [{ id: 'chinook-pg', title: 'Chinook PostgreSQL' }],
      maskedFieldCount: 2,
      securityBoundaryNote:
        'Read-only metadata projection (secureread & labelguard): protected PII/secret fields are masked.',
    });
    const loadCodeGrapherPreview = vi.fn().mockResolvedValue({
      repository: 'code-grapher/codegrapher',
      available: true,
      totalFiles: 3,
      totalSymbols: 2,
      languages: [{ language: 'go', files: 3 }],
      kindCounts: [{ kind: 'function', count: 2 }],
      hotspotFiles: [
        {
          path: 'internal/engine/graph.go',
          language: 'go',
          symbolCount: 24,
          sizeBytes: 8420,
        },
        {
          path: 'web/tree.ts',
          language: 'typescript',
          symbolCount: 9,
          sizeBytes: 2100,
        },
      ],
      symbols: [
        {
          name: 'BuildGraph',
          qualifiedName: 'engine.BuildGraph',
          kind: 'function',
          filePath: 'internal/engine/graph.go',
          line: 42,
          exported: true,
        },
        {
          name: 'RenderTree',
          qualifiedName: 'ui.RenderTree',
          kind: 'function',
          filePath: 'web/tree.ts',
          line: 12,
          exported: true,
        },
      ],
      truncated: false,
    });
    const account = vi
      .fn()
      .mockResolvedValue({ login: 'alex', type: 'User' as const });
    const organizations = vi
      .fn()
      .mockResolvedValue({ rows: [], more: false });

    TestBed.configureTestingModule({
      imports: [OnboardingPageComponent],
      providers: [
        provideRouter([]),
        {
          provide: CockpitAuthService,
          useValue: {
            status: signal('authenticated'),
            user: signal({ uid: 'u1', githubId: '12345' }),
          },
        },
      ],
    });
    TestBed.overrideComponent(OnboardingPageComponent, {
      set: {
        providers: [
          {
            provide: GitHubAuditService,
            useValue: { account, organizations },
          },
          {
            provide: OnboardingDiscoveryService,
            useValue: {
              scanAccount,
              loadCodeGrapherPreview,
              loadDataTugPreview,
              loadRehearsePreview,
            },
          },
        ],
      },
    });

    const fixture = TestBed.createComponent(OnboardingPageComponent);
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();

    const el = fixture.nativeElement as HTMLElement;
    expect(scanAccount).toHaveBeenCalledOnce();
    expect(
      el.querySelector('[data-testid="suggested-projects"]')?.textContent,
    ).toContain('specscore.yaml');
    expect(
      el.querySelector('[data-testid="inferred-efforts"]')?.textContent,
    ).toContain('inferred');
    expect(
      el.querySelector('[data-testid="contextual-capabilities"]')?.textContent,
    ).toContain('SpecsCore Relevant Specs');

    // Explicit user click confirms the suggested project.
    const confirmBtn = el.querySelector(
      '[data-testid="suggested-projects"] button.primary-btn',
    ) as HTMLButtonElement | null;
    expect(confirmBtn).toBeTruthy();
    // The page says that the choice is not stored.
    for (const id of ['suggested-projects', 'inferred-efforts']) {
      expect(
        el.querySelector(`[data-testid="${id}"] .panel-note`)?.textContent,
      ).toContain('for this visit only');
    }
    confirmBtn?.click();
    fixture.detectChanges();
    expect(
      el.querySelector('[data-testid="suggested-projects"]')?.textContent,
    ).toContain('Confirmed');

    // 1-click CodeGrapher symbol hotspot inspection & live symbol search (Effort 006).
    const inspectBtn = el.querySelector(
      '[data-testid="codegrapher-inspect-btn"]',
    ) as HTMLButtonElement | null;
    expect(inspectBtn).toBeTruthy();
    inspectBtn?.click();
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(loadCodeGrapherPreview).toHaveBeenCalledOnce();
    expect(
      el.querySelector('[data-testid="codegrapher-ego-graph"]'),
    ).toBeTruthy();
    expect(
      el.querySelectorAll('[data-testid="ego-graph-hotspot"]'),
    ).toHaveLength(2);
    expect(
      el.querySelector('[data-testid="codegrapher-hotspots"]')?.textContent,
    ).toContain('internal/engine/graph.go');
    expect(
      el.querySelector('[data-testid="codegrapher-symbols"]')?.textContent,
    ).toContain('BuildGraph');

    // Keyboard-focusing a hotspot node highlights its connected symbols and filters the live list.
    const graphHotspot = el.querySelector(
      '[data-testid="ego-graph-hotspot"][data-file-path="internal/engine/graph.go"]',
    ) as SVGGElement | null;
    expect(graphHotspot).toBeTruthy();
    graphHotspot?.dispatchEvent(new FocusEvent('focus'));
    fixture.detectChanges();
    expect(
      el.querySelector('[data-testid="ego-graph-callout"]')?.textContent,
    ).toContain('internal/engine/graph.go');
    expect(
      el.querySelector('[data-testid="codegrapher-symbols"]')?.textContent,
    ).toContain('BuildGraph');
    expect(
      el.querySelector('[data-testid="codegrapher-symbols"]')?.textContent,
    ).not.toContain('RenderTree');
    graphHotspot?.dispatchEvent(new FocusEvent('blur'));
    fixture.detectChanges();

    // Clicking a hotspot node pins the filter; clicking "Show all files" clears it.
    graphHotspot?.dispatchEvent(new MouseEvent('click', { bubbles: true }));
    fixture.detectChanges();
    expect(
      el.querySelector('[data-testid="codegrapher-file-filter-badge"]')
        ?.textContent,
    ).toContain('internal/engine/graph.go');
    expect(
      el.querySelector('[data-testid="codegrapher-symbols"]')?.textContent,
    ).not.toContain('RenderTree');

    const clearBtn = el.querySelector(
      '[data-testid="ego-graph-clear-btn"]',
    ) as HTMLButtonElement | null;
    expect(clearBtn).toBeTruthy();
    clearBtn?.click();
    fixture.detectChanges();
    expect(
      el.querySelector('[data-testid="codegrapher-symbols"]')?.textContent,
    ).toContain('RenderTree');

    const searchInput = el.querySelector(
      '[data-testid="codegrapher-symbol-search"]',
    ) as HTMLInputElement | null;
    expect(searchInput).toBeTruthy();
    if (searchInput) {
      searchInput.value = 'RenderTree';
      searchInput.dispatchEvent(new Event('input'));
    }
    fixture.detectChanges();
    const symbolText =
      el.querySelector('[data-testid="codegrapher-symbols"]')?.textContent ?? '';
    expect(symbolText).toContain('RenderTree');
    expect(symbolText).not.toContain('BuildGraph');

    // 1-click DataTug read-only reality check preview (Effort 008 / IG-3).
    const dtBtn = el.querySelector(
      '[data-testid="datatug-inspect-btn"]',
    ) as HTMLButtonElement | null;
    expect(dtBtn).toBeTruthy();
    dtBtn?.click();
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(loadDataTugPreview).toHaveBeenCalledOnce();
    expect(
      el.querySelector('[data-testid="datatug-preview"]')?.textContent,
    ).toContain('2 sensitive fields masked');
    expect(
      el.querySelector('[data-testid="datatug-environments"]')?.textContent,
    ).toContain('staging');
    expect(
      el.querySelector('[data-testid="datatug-models"]')?.textContent,
    ).toContain('11 tables');

    // 1-click Rehearse acceptance scenarios preview (Effort 007 / IG-4).
    const rhBtn = el.querySelector(
      '[data-testid="rehearse-inspect-btn"]',
    ) as HTMLButtonElement | null;
    expect(rhBtn).toBeTruthy();
    rhBtn?.click();
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(loadRehearsePreview).toHaveBeenCalledOnce();
    expect(
      el.querySelector('[data-testid="rehearse-scenarios"]')?.textContent,
    ).toContain('Verify Effort Lint');
    expect(
      el.querySelector('[data-testid="rehearse-scenarios"]')?.textContent,
    ).toContain('effort#ac:acyclic');
  });

  it('degrades CodeGrapher ego-graph cleanly when index artifacts are absent (I3)', async () => {
    const analysis: OnboardingAnalysis = {
      stats: {
        scannedRepos: 1,
        skippedArchivedRepos: 0,
        activeNonDefaultBranches: 0,
        reposWithSpecsCore: 0,
        reposWithCodeGrapher: 1,
        reposWithDataTug: 0,
        reposWithRehearse: 0,
        specCoveragePercent: 0,
      },
      projects: [],
      efforts: [],
      attention: [],
      capabilities: [
        {
          id: 'codegrapher',
          title: 'CodeGrapher Symbol Graph',
          summary: 'CodeGrapher index artifacts detected.',
          matchedRepos: ['acme/empty-graph'],
        },
      ],
      codegrapherTargets: [
        {
          fullName: 'acme/empty-graph',
          sha: 'abc123',
        },
      ],
      datatugTargets: [],
      rehearseTargets: [],
      unreadRepos: [],
    };

    const loadCodeGrapherPreview = vi.fn().mockResolvedValue({
      repository: 'acme/empty-graph',
      available: false,
      totalFiles: 0,
      totalSymbols: 0,
      languages: [],
      kindCounts: [],
      hotspotFiles: [],
      symbols: [],
      truncated: false,
    });

    TestBed.configureTestingModule({
      imports: [OnboardingPageComponent],
      providers: [
        provideRouter([]),
        {
          provide: CockpitAuthService,
          useValue: {
            status: signal('authenticated'),
            user: signal({ uid: 'u1', githubId: '12345' }),
          },
        },
      ],
    });
    TestBed.overrideComponent(OnboardingPageComponent, {
      set: {
        providers: [
          {
            provide: GitHubAuditService,
            useValue: {
              account: vi
                .fn()
                .mockResolvedValue({ login: 'alex', type: 'User' as const }),
              organizations: vi
                .fn()
                .mockResolvedValue({ rows: [], more: false }),
            },
          },
          {
            provide: OnboardingDiscoveryService,
            useValue: {
              scanAccount: vi.fn().mockResolvedValue(analysis),
              loadCodeGrapherPreview,
              loadDataTugPreview: vi.fn(),
              loadRehearsePreview: vi.fn(),
            },
          },
        ],
      },
    });

    const fixture = TestBed.createComponent(OnboardingPageComponent);
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();

    const el = fixture.nativeElement as HTMLElement;
    const inspectBtn = el.querySelector(
      '[data-testid="codegrapher-inspect-btn"]',
    ) as HTMLButtonElement | null;
    inspectBtn?.click();
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(
      el.querySelector('[data-testid="codegrapher-ego-graph"]'),
    ).toBeNull();
    expect(
      el.querySelector('[data-testid="codegrapher-preview"]')?.textContent,
    ).toContain('No readable CodeGrapher');
  });

  const ALEX = { login: 'alex', type: 'User' as const };

  function emptyAnalysis(
    overrides: Partial<OnboardingAnalysis> = {},
    scannedRepos = 0,
  ): OnboardingAnalysis {
    return {
      stats: {
        scannedRepos,
        skippedArchivedRepos: 0,
        activeNonDefaultBranches: 0,
        reposWithSpecsCore: 0,
        reposWithCodeGrapher: 0,
        reposWithDataTug: 0,
        reposWithRehearse: 0,
        specCoveragePercent: 0,
      },
      projects: [],
      efforts: [],
      attention: [],
      capabilities: [],
      codegrapherTargets: [],
      datatugTargets: [],
      rehearseTargets: [],
      unreadRepos: [],
      ...overrides,
    };
  }

  async function render(options: {
    status?: CockpitAuthStatus;
    user?: CockpitAuthUser | null;
    auth?: object;
    account?: ReturnType<typeof vi.fn>;
    orgs?: object[];
    analysis?: OnboardingAnalysis;
  }) {
    const status = signal<CockpitAuthStatus>(options.status ?? 'authenticated');
    const user = signal<CockpitAuthUser | null>(
      options.user === undefined
        ? { uid: 'u1', githubId: '12345' }
        : options.user,
    );
    const scanAccount = vi
      .fn()
      .mockResolvedValue(options.analysis ?? emptyAnalysis());
    TestBed.configureTestingModule({
      imports: [OnboardingPageComponent],
      providers: [
        provideRouter([]),
        {
          provide: CockpitAuthService,
          useValue: { status, user, ...options.auth },
        },
      ],
    });
    TestBed.overrideComponent(OnboardingPageComponent, {
      set: {
        providers: [
          {
            provide: GitHubAuditService,
            useValue: {
              account: options.account ?? vi.fn().mockResolvedValue(ALEX),
              organizations: vi
                .fn()
                .mockResolvedValue({ rows: options.orgs ?? [], more: false }),
            },
          },
          { provide: OnboardingDiscoveryService, useValue: { scanAccount } },
        ],
      },
    });
    const fixture = TestBed.createComponent(OnboardingPageComponent);
    const settle = async () => {
      fixture.detectChanges();
      await fixture.whenStable();
      fixture.detectChanges();
    };
    await settle();
    const el = fixture.nativeElement as HTMLElement;
    const find = <T extends HTMLElement>(selector: string): T => {
      const element = el.querySelector<T>(selector);
      if (!element) throw new Error(`Missing ${selector}.`);
      return element;
    };
    return { fixture, el, find, settle, status, user, scanAccount };
  }

  it('shows totals as unknown when no repository could be read, and says when the limit resets', async () => {
    const { find } = await render({
      analysis: emptyAnalysis({
        unreadRepos: ['alex/a', 'alex/b'],
        limit: { until: Date.now() + 120_000 },
      }),
    });
    const stats = find('[data-testid="fleet-stats"]').textContent ?? '';
    expect(stats.match(/Unknown/g)).toHaveLength(2);
    expect(stats).not.toContain('0%');
    const note = find('[data-testid="unread-repositories"]');
    expect(note.getAttribute('role')).toBe('status');
    expect(note.textContent).toMatch(
      /GitHub rate limit reached\. Resets at .+ \(in 2 min\)\./,
    );
    expect(note.textContent).toContain('2 of 2 repositories');
    expect(note.textContent).toContain('alex/a, alex/b');
    for (const id of ['suggested-projects', 'inferred-efforts']) {
      expect(find(`[data-testid="${id}"]`).textContent).toContain(
        'Unknown: no repository could be read.',
      );
    }
  });

  it.each([
    ['an empty', []],
    ['a filled', ['alex/a', 'alex/b']],
  ])(
    'shows every total as unknown when the limit left only %s older list',
    async (_, unreadRepos) => {
      const analysis = emptyAnalysis({
        unreadRepos,
        limit: {},
        listOutdated: true,
      });
      const { find } = await render({
        analysis: {
          ...analysis,
          stats: { ...analysis.stats, skippedArchivedRepos: 7 },
        },
      });
      const note = find('[data-testid="unread-repositories"]').textContent;
      expect(note).toContain('Try again after the limit resets.');
      expect(note).toContain(
        'The current list of repositories could not be read',
      );
      // The size of an older list is not the number of repositories now.
      expect(note).not.toMatch(/\d of \d/);
      if (unreadRepos.length > 0) expect(note).toContain('alex/a, alex/b');
      const stats = find('[data-testid="fleet-stats"]').textContent ?? '';
      expect(stats.match(/Unknown/g)).toHaveLength(3);
      expect(stats).not.toContain('7');
    },
  );

  it('says nothing about a limit that stopped no read of the scan', async () => {
    const { el } = await render({ analysis: emptyAnalysis({ limit: {} }, 1) });
    expect(el.querySelector('[data-testid="unread-repositories"]')).toBeNull();
  });

  it('keeps the totals of the repositories that were read and names the rest', async () => {
    const { find } = await render({
      analysis: emptyAnalysis({ unreadRepos: ['alex/b'] }, 3),
    });
    const stats = find('[data-testid="fleet-stats"]').textContent ?? '';
    expect(stats).not.toContain('Unknown');
    expect(stats).toContain('0%');
    expect(
      find('[data-testid="unread-repositories"]').textContent,
    ).toContain('1 of 4 repositories');
  });

  it('counts the unread repositories against all candidates while the scan runs', async () => {
    const { fixture, find, user, scanAccount } = await render({
      user: { uid: 'u1' },
    });
    let finish: (analysis: OnboardingAnalysis) => void = () => undefined;
    scanAccount.mockImplementation((_account, { onProgress }) => {
      onProgress({
        scanned: 1,
        total: 12,
        partial: emptyAnalysis({ unreadRepos: ['alex/a'] }),
      });
      return new Promise((resolve) => (finish = resolve));
    });
    const note = () => {
      fixture.detectChanges();
      return find('[data-testid="unread-repositories"]').textContent;
    };
    user.set({ uid: 'u1', githubId: '12345' });
    await vi.waitFor(() => expect(note()).toContain('1 of 12 repositories'));

    finish(emptyAnalysis({ unreadRepos: ['alex/a', 'alex/b'] }, 10));
    await vi.waitFor(() => expect(note()).toContain('2 of 12 repositories'));
  });

  it('shows no unread note when every repository was read', async () => {
    const { el } = await render({ analysis: emptyAnalysis({}, 1) });
    expect(el.querySelector('[data-testid="unread-repositories"]')).toBeNull();
  });

  it('offers to connect GitHub to an account without it, then scans', async () => {
    const linkGitHub = vi.fn();
    const { el, find, settle, user, scanAccount } = await render({
      user: { uid: 'u1' },
      auth: { linkGitHub },
    });
    linkGitHub.mockImplementation(async () =>
      user.set({ uid: 'u1', githubId: '12345' }),
    );
    expect(scanAccount).not.toHaveBeenCalled();
    find<HTMLButtonElement>('cockpit-github-connect button').click();
    await settle();
    expect(linkGitHub).toHaveBeenCalledOnce();
    expect(el.querySelector('cockpit-github-connect')).toBeNull();
    expect(scanAccount).toHaveBeenCalledOnce();
  });

  it('explains a failed account lookup and scans after Retry', async () => {
    const account = vi
      .fn()
      .mockRejectedValueOnce(new Error('GitHub could not complete this read.'))
      .mockResolvedValue(ALEX);
    const { el, find, settle, scanAccount } = await render({ account });
    const problem = find('[data-testid="account-lookup-error"]');
    expect(problem.getAttribute('role')).toBe('alert');
    expect(problem.textContent).toContain(
      'GitHub could not complete this read.',
    );
    expect(scanAccount).not.toHaveBeenCalled();

    problem.querySelector('button')?.click();
    await settle();
    expect(account).toHaveBeenCalledTimes(2);
    expect(el.querySelector('[data-testid="account-lookup-error"]')).toBeNull();
    expect(scanAccount).toHaveBeenCalledOnce();
  });

  it('stays on the page after signing in here and starts the scan', async () => {
    const signInWithGitHub = vi.fn();
    const { find, settle, status, user, scanAccount } = await render({
      status: 'notAuthenticated',
      user: null,
      auth: { signInWithGitHub },
    });
    signInWithGitHub.mockImplementation(async () => {
      status.set('authenticated');
      user.set({ uid: 'u1', githubId: '12345' });
    });
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigateByUrl');
    find<HTMLButtonElement>('cockpit-github-sign-in button').click();
    await settle();
    expect(signInWithGitHub).toHaveBeenCalledOnce();
    expect(navigate).not.toHaveBeenCalled();
    expect(scanAccount).toHaveBeenCalledOnce();
  });

  it('opens the other sign-in methods and returns here when GitHub finds an existing account', async () => {
    const signInWithGitHub = vi.fn().mockRejectedValue({
      code: 'auth/account-exists-with-different-credential',
    });
    const { find, settle } = await render({
      status: 'notAuthenticated',
      user: null,
      auth: { signInWithGitHub },
    });
    const other = '/login?returnUrl=%2Fonboarding&method=other';
    expect(
      find('[data-testid="other-sign-in-link"]').getAttribute('href'),
    ).toBe(other);
    const router = TestBed.inject(Router);
    const navigate = vi.spyOn(router, 'navigateByUrl').mockResolvedValue(true);
    find<HTMLButtonElement>('cockpit-github-sign-in button').click();
    await settle();
    expect(navigate).not.toHaveBeenCalled();
    find<HTMLButtonElement>('cockpit-github-sign-in button.primary').click();
    await settle();
    expect(navigate).toHaveBeenCalledOnce();
    expect(router.serializeUrl(navigate.mock.calls[0][0] as UrlTree)).toBe(
      other,
    );
  });

  it('marks only the selected account as pressed', async () => {
    const { el, settle } = await render({
      orgs: [{ login: 'sneat-dev', type: 'Organization' }],
    });
    const pills = [...el.querySelectorAll<HTMLButtonElement>('.pill')];
    const pressed = () => pills.map((p) => p.getAttribute('aria-pressed'));
    expect(pressed()).toEqual(['true', 'false']);
    pills[1].click();
    await settle();
    expect(pressed()).toEqual(['false', 'true']);
  });
});
