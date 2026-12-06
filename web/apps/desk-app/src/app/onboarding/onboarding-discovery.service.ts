import { Injectable, inject } from '@angular/core';
import {
  GitHubAccount,
  GitHubAuditService,
  GitHubBranch,
  GitHubRepo,
} from '../github/github-audit.service';
import {
  CodeGrapherPreview,
  CodeGrapherTarget,
  buildCodeGrapherPreview,
} from './codegrapher-preview';
import {
  DataTugPreview,
  DataTugTarget,
  buildDataTugPreview,
} from './datatug-preview';
import {
  DiscoveredRepo,
  OnboardingAnalysis,
  analyzeDiscoveredFleet,
} from './onboarding-analyzer';

/** Maximum recently active repositories scanned per bounded onboarding pass. */
export const MAX_ONBOARDING_REPOS = 12;

/**
 * Read-only GitHub discovery orchestrator for Effort 004c (CG-8).
 *
 * Strictly performs GET reads through GitHubAuditService:
 *  - Zero repository writes
 *  - Skips archived repositories by default
 *  - Bounded to MAX_ONBOARDING_REPOS most recently pushed repositories
 */
@Injectable()
export class OnboardingDiscoveryService {
  private readonly github = inject(GitHubAuditService);

  async scanAccount(
    account: GitHubAccount,
    options: { includeArchived?: boolean; maxRepos?: number } = {},
    signal?: AbortSignal,
  ): Promise<OnboardingAnalysis> {
    const includeArchived = options.includeArchived ?? false;
    const maxRepos = Math.max(
      1,
      Math.min(options.maxRepos ?? MAX_ONBOARDING_REPOS, MAX_ONBOARDING_REPOS),
    );
    const repoPage = await this.github.repos(account, 1, signal);
    const archivedCountRepos = repoPage.rows.filter((r) => r.archived);
    const candidates = (
      includeArchived
        ? repoPage.rows
        : repoPage.rows.filter((r) => !r.archived)
    ).slice(0, maxRepos);

    const inspected = await Promise.all(
      candidates.map((repo) => this.inspectRepo(repo, signal)),
    );

    const allRepos: DiscoveredRepo[] = [
      ...inspected,
      ...archivedCountRepos
        .filter(() => !includeArchived)
        .map((r) => ({
          owner: r.owner.login,
          name: r.name,
          fullName: `${r.owner.login}/${r.name}`,
          defaultBranch: r.default_branch,
          archived: true,
          fork: r.fork,
          pushedAt: r.pushed_at,
          branches: [],
          treePaths: [],
        })),
    ];

    return analyzeDiscoveredFleet(allRepos, { includeArchived });
  }

  /**
   * Read-only 1-click CodeGrapher symbol hotspot preview for one repository
   * (Effort 006). Reads only bounded `files.ingr` / `nodes.ingr` blobs on demand
   * and degrades gracefully when either artifact is missing or unreadable (I3).
   */
  async loadCodeGrapherPreview(
    target: CodeGrapherTarget,
    signal?: AbortSignal,
  ): Promise<CodeGrapherPreview> {
    const [owner, name] = target.fullName.split('/');
    if (!owner || !name) {
      return buildCodeGrapherPreview(target.fullName);
    }
    const readOptional = async (path?: string): Promise<string | undefined> => {
      if (!path) return undefined;
      try {
        return await this.github.readTextFile(
          owner,
          name,
          target.sha,
          path,
          signal,
        );
      } catch {
        return undefined;
      }
    };
    const [filesIngr, nodesIngr] = await Promise.all([
      readOptional(target.filesPath),
      readOptional(target.nodesPath),
    ]);
    return buildCodeGrapherPreview(target.fullName, filesIngr, nodesIngr);
  }

  /**
   * Read-only 1-click DataTug reality-check preview for one repository
   * (Effort 008 / IG-3). Reads only the bounded DataTug project JSON descriptor
   * and masks any sensitive/credential/PII keys before returning.
   */
  async loadDataTugPreview(
    target: DataTugTarget,
    signal?: AbortSignal,
  ): Promise<DataTugPreview> {
    const [owner, name] = target.fullName.split('/');
    if (!owner || !name) {
      return buildDataTugPreview(target.fullName, target.projectPath);
    }
    let rawJson: string | undefined;
    try {
      rawJson = await this.github.readTextFile(
        owner,
        name,
        target.sha,
        target.projectPath,
        signal,
      );
    } catch {
      rawJson = undefined;
    }
    return buildDataTugPreview(target.fullName, target.projectPath, rawJson);
  }

  private async inspectRepo(
    repo: GitHubRepo,
    signal?: AbortSignal,
  ): Promise<DiscoveredRepo> {
    const owner = repo.owner.login;
    const name = repo.name;
    let branches: GitHubBranch[];
    try {
      const page = await this.github.branches(owner, name, 1, signal);
      branches = page.rows;
    } catch {
      branches = [];
    }

    const defaultBranchObj = branches.find(
      (b) => b.name === repo.default_branch,
    );
    let treePaths: string[] = [];
    let specscoreYaml: string | undefined;

    if (defaultBranchObj?.commit?.sha) {
      try {
        const tree = await this.github.readTree(
          owner,
          name,
          defaultBranchObj.commit.sha,
          signal,
        );
        treePaths = tree.tree.map((entry) => entry.path);
      } catch {
        treePaths = [];
      }

      if (treePaths.includes('specscore.yaml')) {
        try {
          specscoreYaml = await this.github.readTextFile(
            owner,
            name,
            defaultBranchObj.commit.sha,
            'specscore.yaml',
            signal,
          );
        } catch {
          specscoreYaml = undefined;
        }
      }
    }

    return {
      owner,
      name,
      fullName: `${owner}/${name}`,
      defaultBranch: repo.default_branch,
      defaultBranchSha: defaultBranchObj?.commit?.sha,
      archived: repo.archived,
      fork: repo.fork,
      pushedAt: repo.pushed_at,
      branches: branches.map((b) => ({
        name: b.name,
        isDefault: b.name === repo.default_branch,
        protected: b.protected,
      })),
      treePaths,
      specscoreYaml,
    };
  }
}
