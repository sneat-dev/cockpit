import { parse as parseYaml } from 'yaml';
import { parseGitHubTarget } from '../explore/github-target';
import { PublicReadLimit } from '../github/github-audit.service';
import { CodeGrapherTarget, findCodeGrapherFiles } from './codegrapher-preview';
import { DataTugTarget, findDataTugProjectFile } from './datatug-preview';
import { RehearseTarget, findRehearseScenarioFiles } from './rehearse-preview';

export interface DiscoveredBranch {
  readonly name: string;
  readonly isDefault: boolean;
  readonly protected: boolean;
}

export interface DiscoveredRepo {
  readonly owner: string;
  readonly name: string;
  readonly fullName: string;
  readonly defaultBranch: string;
  readonly defaultBranchSha?: string;
  readonly archived: boolean;
  readonly fork: boolean;
  readonly pushedAt: string | null;
  readonly branches: readonly DiscoveredBranch[];
  readonly treePaths: readonly string[];
  readonly specscoreYaml?: string;
}

export interface EcosystemMarkers {
  readonly hasSpecscore: boolean;
  readonly hasCodeGrapher: boolean;
  readonly hasDataTug: boolean;
  readonly hasRehearse: boolean;
  readonly manifests: readonly string[];
  readonly effortSlugs: readonly string[];
  readonly planSlugs: readonly string[];
}

export interface SpecscoreProjectConfig {
  readonly id?: string;
  readonly name?: string;
  readonly repositories: readonly string[];
  readonly projects: readonly string[];
}

export type SuggestionProvenance = 'specscore.yaml' | 'specscore' | 'inferred';

export interface SuggestedProject {
  readonly id: string;
  readonly name: string;
  readonly repositories: readonly string[];
  readonly provenance: SuggestionProvenance;
  readonly rationale: string;
  readonly visibility: 'private';
  readonly confirmed: boolean;
  readonly dismissed: boolean;
}

export interface SuggestedEffort {
  readonly id: string;
  readonly title: string;
  readonly provenance: SuggestionProvenance;
  readonly repositories: readonly string[];
  readonly branches: readonly string[];
  readonly evidence: readonly string[];
  readonly visibility: 'private';
  readonly confirmed: boolean;
  readonly dismissed: boolean;
}

export interface AttentionItem {
  readonly id: string;
  readonly severity: 'action_required' | 'informational';
  readonly title: string;
  readonly detail: string;
  readonly repository?: string;
}

export interface ContextualCapability {
  readonly id: 'specscore' | 'codegrapher' | 'datatug' | 'rehearse';
  readonly title: string;
  readonly summary: string;
  readonly matchedRepos: readonly string[];
}

/**
 * Development-oriented fleet stats (I13: strictly repository, branch, and spec
 * health metrics — never individual developer rankings or commit/token scores).
 */
export interface OnboardingFleetStats {
  readonly scannedRepos: number;
  readonly skippedArchivedRepos: number;
  readonly activeNonDefaultBranches: number;
  readonly reposWithSpecsCore: number;
  readonly reposWithCodeGrapher: number;
  readonly reposWithDataTug: number;
  readonly reposWithRehearse: number;
  readonly specCoveragePercent: number;
}

export interface OnboardingAnalysis {
  readonly stats: OnboardingFleetStats;
  readonly projects: readonly SuggestedProject[];
  readonly efforts: readonly SuggestedEffort[];
  readonly attention: readonly AttentionItem[];
  readonly capabilities: readonly ContextualCapability[];
  readonly codegrapherTargets: readonly CodeGrapherTarget[];
  readonly datatugTargets: readonly DataTugTarget[];
  readonly rehearseTargets: readonly RehearseTarget[];
  /** Repositories with a failed read. No total and no suggestion counts them. */
  readonly unreadRepos: readonly string[];
  /** GitHub's limit when it stopped the scan. */
  readonly limit?: PublicReadLimit;
  /** The limit refused the repository list, and an older one took its place. */
  readonly listOutdated?: boolean;
}

const DEFAULT_IGNORED_BRANCHES = new Set([
  'main',
  'master',
  'develop',
  'dev',
  'gh-pages',
]);

/** Gives `owner/repo` for a GitHub URL, and any other value unchanged. */
function repositoryIdentity(value: string): string {
  try {
    const { key } = parseGitHubTarget(value);
    return 'owner' in key ? `${key.owner}/${key.repo}` : value;
  } catch {
    return value;
  }
}

export function parseSpecscoreProject(
  yamlText?: string,
): SpecscoreProjectConfig | null {
  if (!yamlText?.trim()) return null;
  try {
    const parsed = parseYaml(yamlText) as Record<string, unknown> | null;
    if (!parsed || typeof parsed !== 'object') return null;
    const project = parsed['project'] as Record<string, unknown> | undefined;
    const rawRepos = Array.isArray(project?.['repositories'])
      ? project['repositories']
      : [];
    const repositories: string[] = [];
    for (const entry of rawRepos) {
      if (typeof entry === 'string' && entry.trim()) {
        repositories.push(repositoryIdentity(entry.trim()));
      } else if (entry && typeof entry === 'object') {
        const repoVal = (entry as Record<string, unknown>)['repo'];
        if (typeof repoVal === 'string' && repoVal.trim()) {
          repositories.push(repositoryIdentity(repoVal.trim()));
        }
      }
    }
    const rawProjects = Array.isArray(project?.['projects'])
      ? project['projects']
      : Array.isArray(parsed['projects'])
        ? parsed['projects']
        : [];
    const projects = rawProjects
      .filter((p): p is string => typeof p === 'string' && p.trim().length > 0)
      .map((p) => p.trim());
    const id =
      typeof project?.['id'] === 'string' ? project['id'].trim() : undefined;
    const name =
      typeof project?.['name'] === 'string'
        ? project['name'].trim()
        : undefined;
    if (!id && !name && repositories.length === 0 && projects.length === 0) {
      return null;
    }
    return { id, name, repositories, projects };
  } catch {
    return null;
  }
}

export function detectEcosystemMarkers(
  paths: readonly string[],
): EcosystemMarkers {
  let hasSpecscore = false;
  let hasCodeGrapher = false;
  let hasDataTug = false;
  let hasRehearse = false;
  const manifests = new Set<string>();
  const effortSlugs = new Set<string>();
  const planSlugs = new Set<string>();

  for (const rawPath of paths) {
    const p = rawPath.replace(/^\/+/, '');
    if (p === 'specscore.yaml' || p.startsWith('spec/')) hasSpecscore = true;
    if (p.startsWith('.codegraph/') || p.endsWith('.ingr'))
      hasCodeGrapher = true;
    if (
      p === 'datatug.json' ||
      p === 'datatug-proj.json' ||
      p === 'datatug-project.json' ||
      p.endsWith('/datatug-project.json') ||
      p.endsWith('/datatug.json') ||
      p.endsWith('.datatug.json')
    )
      hasDataTug = true;
    if (p.includes('/_tests/') && p.endsWith('.md')) hasRehearse = true;

    if (
      p === 'go.mod' ||
      p === 'package.json' ||
      p === 'Cargo.toml' ||
      p === 'pyproject.toml'
    ) {
      manifests.add(p);
    }

    const effortMatch = /^spec\/efforts\/([a-z0-9-]+)\/README\.md$/i.exec(p);
    if (effortMatch) effortSlugs.add(effortMatch[1]);

    const planMatch = /^spec\/plans\/([a-z0-9-]+)\/README\.md$/i.exec(p);
    if (planMatch) planSlugs.add(planMatch[1]);
  }

  return {
    hasSpecscore,
    hasCodeGrapher,
    hasDataTug,
    hasRehearse,
    manifests: [...manifests].sort(),
    effortSlugs: [...effortSlugs].sort(),
    planSlugs: [...planSlugs].sort(),
  };
}

function normalizeBranchSlug(branchName: string): string {
  return branchName
    .toLowerCase()
    .replace(/^(feat|feature|fix|chore|stream|effort|task|wb)\//, '')
    .replace(/[^a-z0-9-]+/g, '-')
    .replace(/^-+|-+$/g, '');
}

function titleFromSlug(slug: string): string {
  return slug
    .split(/[-_]+/)
    .filter(Boolean)
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1))
    .join(' ');
}

function inferGroupPrefix(repo: DiscoveredRepo): string {
  const parts = repo.name.toLowerCase().split('-').filter(Boolean);
  if (parts.length >= 2 && parts[0].length >= 3) {
    return `${repo.owner.toLowerCase()}/${parts[0]}`;
  }
  return repo.owner.toLowerCase();
}

export function analyzeDiscoveredFleet(
  allRepos: readonly DiscoveredRepo[],
  options: {
    includeArchived?: boolean;
    unreadRepos?: readonly string[];
    limit?: PublicReadLimit;
    listOutdated?: boolean;
  } = {},
): OnboardingAnalysis {
  const includeArchived = options.includeArchived ?? false;
  const skippedArchivedRepos = includeArchived
    ? 0
    : allRepos.filter((r) => r.archived).length;
  const activeRepos = includeArchived
    ? [...allRepos]
    : allRepos.filter((r) => !r.archived);

  const markersByRepo = new Map<string, EcosystemMarkers>();
  const specscoreRepos: string[] = [];
  const codegrapherRepos: string[] = [];
  const codegrapherTargets: CodeGrapherTarget[] = [];
  const datatugRepos: string[] = [];
  const datatugTargets: DataTugTarget[] = [];
  const rehearseRepos: string[] = [];
  const rehearseTargets: RehearseTarget[] = [];
  let activeNonDefaultBranches = 0;

  for (const repo of activeRepos) {
    const markers = detectEcosystemMarkers(repo.treePaths);
    markersByRepo.set(repo.fullName, markers);
    if (markers.hasSpecscore) specscoreRepos.push(repo.fullName);
    if (markers.hasCodeGrapher) {
      codegrapherRepos.push(repo.fullName);
      if (repo.defaultBranchSha) {
        const { filesPath, nodesPath } = findCodeGrapherFiles(repo.treePaths);
        if (filesPath || nodesPath) {
          codegrapherTargets.push({
            fullName: repo.fullName,
            sha: repo.defaultBranchSha,
            filesPath,
            nodesPath,
          });
        }
      }
    }
    if (markers.hasDataTug) {
      datatugRepos.push(repo.fullName);
      if (repo.defaultBranchSha) {
        const projectPath = findDataTugProjectFile(repo.treePaths);
        if (projectPath) {
          datatugTargets.push({
            fullName: repo.fullName,
            sha: repo.defaultBranchSha,
            projectPath,
          });
        }
      }
    }
    if (markers.hasRehearse) {
      rehearseRepos.push(repo.fullName);
      if (repo.defaultBranchSha) {
        const scenarioPaths = findRehearseScenarioFiles(repo.treePaths);
        if (scenarioPaths.length > 0) {
          rehearseTargets.push({
            fullName: repo.fullName,
            sha: repo.defaultBranchSha,
            scenarioPaths,
          });
        }
      }
    }
    activeNonDefaultBranches += repo.branches.filter(
      (b) => !b.isDefault && !DEFAULT_IGNORED_BRANCHES.has(b.name),
    ).length;
  }

  // 1. Logical Project suggestions: deterministic specscore.yaml first (ARG-09),
  //    then prefix/org clustering for remaining repos (explicitly tagged inferred).
  const projects: SuggestedProject[] = [];
  const assignedRepos = new Set<string>();
  const unread = new Set(options.unreadRepos?.map((r) => r.toLowerCase()));

  for (const repo of activeRepos) {
    const cfg = parseSpecscoreProject(repo.specscoreYaml);
    if (!cfg) continue;
    const members = new Set<string>([
      repo.fullName,
      ...cfg.repositories.filter((r) => !unread.has(r.toLowerCase())),
    ]);
    for (const m of members) assignedRepos.add(m);
    const id = (cfg.id || cfg.name || repo.name)
      .toLowerCase()
      .replace(/[^a-z0-9-]+/g, '-');
    projects.push({
      id: `specscore:${id}`,
      name: cfg.name || cfg.id || titleFromSlug(repo.name),
      repositories: [...members].sort(),
      provenance: 'specscore.yaml',
      rationale: `Declared in ${repo.fullName}/specscore.yaml`,
      visibility: 'private',
      confirmed: false,
      dismissed: false,
    });
  }

  const inferredGroups = new Map<string, string[]>();
  for (const repo of activeRepos) {
    if (assignedRepos.has(repo.fullName)) continue;
    const key = inferGroupPrefix(repo);
    const list = inferredGroups.get(key) ?? [];
    list.push(repo.fullName);
    inferredGroups.set(key, list);
  }
  for (const [key, repos] of [...inferredGroups.entries()].sort(([a], [b]) =>
    a.localeCompare(b),
  )) {
    const label = key.includes('/') ? key.split('/')[1] : key;
    projects.push({
      id: `inferred:${key}`,
      name: titleFromSlug(label),
      repositories: [...repos].sort(),
      provenance: 'inferred',
      rationale:
        repos.length > 1
          ? `Inferred from shared prefix "${key}" across ${repos.length} repositories`
          : `Inferred from repository owner "${key}"`,
      visibility: 'private',
      confirmed: false,
      dismissed: false,
    });
  }

  // 2. Efforts & Tasks: explicit SpecsCore efforts/plans first, then cross-repo branch clusters.
  const efforts: SuggestedEffort[] = [];
  const seenEffortIds = new Set<string>();

  for (const repo of activeRepos) {
    const markers = markersByRepo.get(repo.fullName);
    if (!markers) continue;
    for (const slug of markers.effortSlugs) {
      const id = `specscore:effort:${slug}`;
      if (seenEffortIds.has(id)) continue;
      seenEffortIds.add(id);
      efforts.push({
        id,
        title: titleFromSlug(slug),
        provenance: 'specscore',
        repositories: [repo.fullName],
        branches: [],
        evidence: [`${repo.fullName}/spec/efforts/${slug}/README.md`],
        visibility: 'private',
        confirmed: false,
        dismissed: false,
      });
    }
    for (const slug of markers.planSlugs) {
      const id = `specscore:plan:${slug}`;
      if (seenEffortIds.has(id)) continue;
      seenEffortIds.add(id);
      efforts.push({
        id,
        title: titleFromSlug(slug),
        provenance: 'specscore',
        repositories: [repo.fullName],
        branches: [],
        evidence: [`${repo.fullName}/spec/plans/${slug}/README.md`],
        visibility: 'private',
        confirmed: false,
        dismissed: false,
      });
    }
  }

  const branchClusters = new Map<
    string,
    { repos: Set<string>; branches: Set<string>; evidence: string[] }
  >();
  for (const repo of activeRepos) {
    for (const branch of repo.branches) {
      if (branch.isDefault || DEFAULT_IGNORED_BRANCHES.has(branch.name))
        continue;
      const slug = normalizeBranchSlug(branch.name);
      if (!slug) continue;
      const entry = branchClusters.get(slug) ?? {
        repos: new Set<string>(),
        branches: new Set<string>(),
        evidence: [],
      };
      entry.repos.add(repo.fullName);
      entry.branches.add(branch.name);
      entry.evidence.push(`${repo.fullName}@${branch.name}`);
      branchClusters.set(slug, entry);
    }
  }
  for (const [slug, cluster] of [...branchClusters.entries()].sort(([a], [b]) =>
    a.localeCompare(b),
  )) {
    efforts.push({
      id: `inferred:branch:${slug}`,
      title: titleFromSlug(slug),
      provenance: 'inferred',
      repositories: [...cluster.repos].sort(),
      branches: [...cluster.branches].sort(),
      evidence: [...cluster.evidence].sort(),
      visibility: 'private',
      confirmed: false,
      dismissed: false,
    });
  }

  // 3. Prioritized "Needs You" attention digest (first 60s).
  const attention: AttentionItem[] = [];
  for (const repo of activeRepos) {
    const nonDefault = repo.branches.filter(
      (b) => !b.isDefault && !DEFAULT_IGNORED_BRANCHES.has(b.name),
    );
    if (nonDefault.length >= 3) {
      attention.push({
        id: `branches:${repo.fullName}`,
        severity: 'action_required',
        title: `${repo.fullName} has ${nonDefault.length} active non-default branches`,
        detail: `Review or group in-flight branches (${nonDefault
          .slice(0, 3)
          .map((b) => b.name)
          .join(', ')}) into an Effort.`,
        repository: repo.fullName,
      });
    }
  }
  const inferredProjectCount = projects.filter(
    (p) => p.provenance === 'inferred',
  ).length;
  if (inferredProjectCount > 0) {
    attention.push({
      id: 'confirm-projects',
      severity: 'informational',
      title: `Confirm ${inferredProjectCount} suggested logical project${inferredProjectCount === 1 ? '' : 's'}`,
      detail:
        'Suggested projects are private to you. Confirm and Dismiss last for this visit only.',
    });
  }
  const inferredEffortCount = efforts.filter(
    (e) => e.provenance === 'inferred',
  ).length;
  if (inferredEffortCount > 0) {
    attention.push({
      id: 'confirm-efforts',
      severity: 'informational',
      title: `Review ${inferredEffortCount} inferred in-flight effort${inferredEffortCount === 1 ? '' : 's'}`,
      detail:
        'Clustered from active Git branches; pin the ones you are actively coordinating.',
    });
  }

  // 4. Contextual I9 capability cards — shown ONLY when matching markers exist.
  const capabilities: ContextualCapability[] = [];
  if (specscoreRepos.length > 0) {
    capabilities.push({
      id: 'specscore',
      title: 'SpecsCore Relevant Specs',
      summary:
        'Link active branches and commits directly to SpecsCore Features, Efforts, and Decisions.',
      matchedRepos: specscoreRepos.sort(),
    });
  }
  if (codegrapherRepos.length > 0) {
    capabilities.push({
      id: 'codegrapher',
      title: 'CodeGrapher Symbol Graph',
      summary:
        'CodeGrapher index artifacts detected — inspect file symbol hotspots and search symbols read-only in one click.',
      matchedRepos: codegrapherRepos.sort(),
    });
  }
  if (datatugRepos.length > 0) {
    capabilities.push({
      id: 'datatug',
      title: 'DataTug Read-Only Reality Checks',
      summary:
        'DataTug project markers detected — inspect environments, DB models, and catalog bindings read-only with PII/secret masking.',
      matchedRepos: datatugRepos.sort(),
    });
  }
  if (rehearseRepos.length > 0) {
    capabilities.push({
      id: 'rehearse',
      title: 'Rehearse Acceptance Scenarios',
      summary:
        'Executable `_tests/*.md` scenarios detected — inspect verified `#ac:` criteria and step counts read-only in one click.',
      matchedRepos: rehearseRepos.sort(),
    });
  }

  const scannedRepos = activeRepos.length;
  const specCoveragePercent =
    scannedRepos === 0
      ? 0
      : Math.round((specscoreRepos.length / scannedRepos) * 100);

  return {
    stats: {
      scannedRepos,
      skippedArchivedRepos,
      activeNonDefaultBranches,
      reposWithSpecsCore: specscoreRepos.length,
      reposWithCodeGrapher: codegrapherRepos.length,
      reposWithDataTug: datatugRepos.length,
      reposWithRehearse: rehearseRepos.length,
      specCoveragePercent,
    },
    projects,
    efforts,
    attention,
    capabilities,
    codegrapherTargets: codegrapherTargets.sort((a, b) =>
      a.fullName.localeCompare(b.fullName),
    ),
    datatugTargets: datatugTargets.sort((a, b) =>
      a.fullName.localeCompare(b.fullName),
    ),
    rehearseTargets: rehearseTargets.sort((a, b) =>
      a.fullName.localeCompare(b.fullName),
    ),
    unreadRepos: options.unreadRepos ?? [],
    limit: options.limit,
    listOutdated: options.listOutdated,
  };
}
