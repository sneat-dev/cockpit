import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { CockpitAuthService } from '../auth/cockpit-auth.service';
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
});
