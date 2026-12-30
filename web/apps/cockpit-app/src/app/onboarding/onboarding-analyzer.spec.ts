import {
  DiscoveredRepo,
  analyzeDiscoveredFleet,
  detectEcosystemMarkers,
  parseSpecscoreProject,
} from './onboarding-analyzer';

describe('onboarding-analyzer (Effort 004c / CG-8)', () => {
  it('prefers deterministic specscore.yaml project.repositories over inferred clustering (ARG-09)', () => {
    const repos: DiscoveredRepo[] = [
      {
        owner: 'sneat-dev',
        name: 'wb',
        fullName: 'sneat-dev/wb',
        defaultBranch: 'main',
        archived: false,
        fork: false,
        pushedAt: '2026-12-06T12:00:00Z',
        branches: [
          { name: 'main', isDefault: true, protected: true },
          { name: 'feat/github-onboarding', isDefault: false, protected: false },
        ],
        treePaths: [
          'go.mod',
          'specscore.yaml',
          'spec/efforts/core-mvp/README.md',
          '.codegraph/nodes.ingr',
          'spec/features/cli/_tests/smoke.md',
        ],
        specscoreYaml: `
project:
  id: sneat-dev
  name: Sneat Dev
  repositories:
    - repo: sneat-dev/wb
    - repo: sneat-dev/cockpit
`,
      },
      {
        owner: 'sneat-co',
        name: 'cockpit',
        fullName: 'sneat-dev/cockpit',
        defaultBranch: 'main',
        archived: false,
        fork: false,
        pushedAt: '2026-12-06T11:00:00Z',
        branches: [
          { name: 'main', isDefault: true, protected: true },
          { name: 'feat/github-onboarding', isDefault: false, protected: false },
          { name: 'fix/auth-header', isDefault: false, protected: false },
          { name: 'chore/deps-update', isDefault: false, protected: false },
        ],
        treePaths: ['package.json', 'spec/plans/onboarding-v1/README.md'],
      },
      {
        owner: 'datatug',
        name: 'datatug-cli',
        fullName: 'datatug/datatug-cli',
        defaultBranch: 'main',
        archived: false,
        fork: false,
        pushedAt: '2026-12-06T10:00:00Z',
        branches: [{ name: 'main', isDefault: true, protected: true }],
        treePaths: ['go.mod', 'datatug.json'],
      },
      {
        owner: 'datatug',
        name: 'datatug-core',
        fullName: 'datatug/datatug-core',
        defaultBranch: 'main',
        archived: false,
        fork: false,
        pushedAt: '2026-12-06T09:00:00Z',
        branches: [{ name: 'main', isDefault: true, protected: true }],
        treePaths: ['go.mod'],
      },
      {
        owner: 'sneat-dev',
        name: 'old-archived',
        fullName: 'sneat-dev/old-archived',
        defaultBranch: 'main',
        archived: true,
        fork: false,
        pushedAt: '2024-01-01T00:00:00Z',
        branches: [{ name: 'stale-branch', isDefault: false, protected: false }],
        treePaths: ['specscore.yaml'],
      },
    ];

    const result = analyzeDiscoveredFleet(repos);

    // Bounded scan skips archived repos by default (32).
    expect(result.stats.scannedRepos).toBe(4);
    expect(result.stats.skippedArchivedRepos).toBe(1);
    expect(result.stats.activeNonDefaultBranches).toBe(4);
    expect(result.stats.reposWithSpecsCore).toBe(2);
    expect(result.stats.reposWithCodeGrapher).toBe(1);
    expect(result.stats.reposWithDataTug).toBe(1);
    expect(result.stats.reposWithRehearse).toBe(1);
    expect(result.stats.specCoveragePercent).toBe(50);

    // Deterministic specscore.yaml project comes first and claims both wb & cockpit.
    const sneatProj = result.projects.find((p) => p.name === 'Sneat Dev');
    expect(sneatProj).toBeDefined();
    expect(sneatProj?.provenance).toBe('specscore.yaml');
    expect(sneatProj?.repositories).toEqual(['sneat-dev/cockpit', 'sneat-dev/wb']);
    expect(sneatProj?.visibility).toBe('private');
    expect(sneatProj?.confirmed).toBe(false);

    // Remaining datatug-* repos cluster into an inferred project.
    const datatugProj = result.projects.find((p) => p.provenance === 'inferred');
    expect(datatugProj?.repositories).toEqual([
      'datatug/datatug-cli',
      'datatug/datatug-core',
    ]);
    expect(datatugProj?.confirmed).toBe(false);
    expect(datatugProj?.visibility).toBe('private');

    // Cross-repo branch `feat/github-onboarding` clusters into ONE inferred effort with provenance.
    const crossRepoEffort = result.efforts.find(
      (e) => e.id === 'inferred:branch:github-onboarding',
    );
    expect(crossRepoEffort?.provenance).toBe('inferred');
    expect(crossRepoEffort?.repositories).toEqual([
      'sneat-dev/cockpit',
      'sneat-dev/wb',
    ]);
    expect(crossRepoEffort?.confirmed).toBe(false);

    // Explicit SpecsCore effort and plan are surfaced with provenance: 'specscore'.
    expect(
      result.efforts.some(
        (e) => e.id === 'specscore:effort:core-mvp' && e.provenance === 'specscore',
      ),
    ).toBe(true);
    expect(
      result.efforts.some(
        (e) => e.id === 'specscore:plan:onboarding-v1' && e.provenance === 'specscore',
      ),
    ).toBe(true);

    // "Needs You" flags sneat-dev/cockpit (3 non-default branches) + confirmation prompts.
    expect(
      result.attention.some(
        (a) => a.id === 'branches:sneat-dev/cockpit' && a.severity === 'action_required',
      ),
    ).toBe(true);

    // All 4 contextual I9 capabilities matched.
    expect(result.capabilities.map((c) => c.id)).toEqual([
      'specscore',
      'codegrapher',
      'datatug',
      'rehearse',
    ]);
  });

  it('omits contextual I9 capability prompts when no matching markers exist and never ranks individuals (I13)', () => {
    const plainRepo: DiscoveredRepo = {
      owner: 'acme',
      name: 'plain-app',
      fullName: 'acme/plain-app',
      defaultBranch: 'main',
      archived: false,
      fork: false,
      pushedAt: '2026-12-06T00:00:00Z',
      branches: [{ name: 'main', isDefault: true, protected: true }],
      treePaths: ['README.md', 'package.json'],
    };
    const result = analyzeDiscoveredFleet([plainRepo]);

    expect(result.capabilities).toEqual([]);
    expect(result.stats.specCoveragePercent).toBe(0);
    // Negative I13 check: stats keys contain zero author/developer/ranking metrics.
    const statKeys = Object.keys(result.stats).join(',');
    expect(statKeys).not.toMatch(/author|developer|user|rank|leaderboard|productivity/i);
  });

  it('handles malformed or empty specscore.yaml gracefully', () => {
    expect(parseSpecscoreProject(undefined)).toBeNull();
    expect(parseSpecscoreProject(':::invalid: [yaml')).toBeNull();
    expect(parseSpecscoreProject('foo: bar')).toBeNull();
    expect(detectEcosystemMarkers(['go.mod']).manifests).toEqual(['go.mod']);
  });

  it.each([
    'Acme/Unread',
    'https://github.com/acme/unread',
    'github.com/acme/unread.git',
  ])('leaves %s out of the project that declares it when it is unread', (repo) => {
    const declaring: DiscoveredRepo = {
      owner: 'acme',
      name: 'hub',
      fullName: 'acme/hub',
      defaultBranch: 'main',
      archived: false,
      fork: false,
      pushedAt: '2026-12-06T00:00:00Z',
      branches: [{ name: 'main', isDefault: true, protected: true }],
      treePaths: ['specscore.yaml'],
      specscoreYaml: `project:
  id: hub
  repositories:
    - repo: ${repo}
    - https://github.com/acme/app
    - https://example.com/acme/elsewhere
`,
    };
    const app: DiscoveredRepo = {
      ...declaring,
      name: 'app',
      fullName: 'acme/app',
      treePaths: [],
      specscoreYaml: undefined,
    };
    const result = analyzeDiscoveredFleet([declaring, app], {
      unreadRepos: ['acme/unread'],
    });
    // One identity also keeps 'acme/app' out of a second, inferred project.
    expect(result.projects.map((p) => p.repositories)).toEqual([
      ['acme/app', 'acme/hub', 'https://example.com/acme/elsewhere'],
    ]);
  });
});
