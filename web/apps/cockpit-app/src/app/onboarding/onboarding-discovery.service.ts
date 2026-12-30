import { Injectable, inject } from '@angular/core';
import {
  GitHubAccount,
  GitHubAuditService,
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
  RehearsePreview,
  RehearseTarget,
  buildRehearsePreview,
} from './rehearse-preview';
import {
  DiscoveredRepo,
  OnboardingAnalysis,
  analyzeDiscoveredFleet,
} from './onboarding-analyzer';

/** Maximum recently active repositories scanned per bounded onboarding pass. */
export const MAX_ONBOARDING_REPOS = 12;

/** Bounded parallel repository inspection concurrency to stay fast without bursting rate limits. */
export const SCAN_CONCURRENCY = 4;

/** Runs one GitHub read of a scan, unless the scan has stopped at the limit. */
type ScanRead = <T>(request: () => Promise<T>) => Promise<T>;

export interface ScanProgressUpdate {
  readonly scanned: number;
  readonly total: number;
  readonly partial: OnboardingAnalysis;
}

/**
 * Read-only GitHub discovery orchestrator for Effort 004c (CG-8).
 *
 * Strictly performs GET reads through GitHubAuditService:
 *  - Zero repository writes
 *  - Skips archived repositories by default
 *  - Bounded to MAX_ONBOARDING_REPOS most recently pushed repositories
 *  - Reports a repository with a failed read as unread, never as empty
 *  - Stops at GitHub's rate limit
 */
@Injectable()
export class OnboardingDiscoveryService {
  private readonly github = inject(GitHubAuditService);

  async scanAccount(
    account: GitHubAccount,
    options: {
      includeArchived?: boolean;
      maxRepos?: number;
      onProgress?: (update: ScanProgressUpdate) => void;
    } = {},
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

    const archivedPlaceholders: DiscoveredRepo[] = archivedCountRepos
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
      }));

    // Bounded concurrency pool with progressive streaming so the UI renders
    // meaningful results as soon as the first repositories finish scanning.
    const inspected: DiscoveredRepo[] = [];
    const failed = new Set<GitHubRepo>();
    // A limit on the list itself leaves cached rows, which nothing can check now.
    let limitMessage = repoPage.limitMessage;
    const analyze = (unread: Iterable<GitHubRepo>) =>
      analyzeDiscoveredFleet([...inspected, ...archivedPlaceholders], {
        includeArchived,
        unreadRepos: [...unread].map((r) => `${r.owner.login}/${r.name}`),
        limitMessage,
      });
    // The read that meets the limit stops the scan at once, because another
    // worker's answer can arrive in the same turn.
    const read: ScanRead = async (request) => {
      if (limitMessage) throw new Error(limitMessage);
      try {
        return await request();
      } catch (error) {
        if (
          error instanceof Error &&
          /rate limit/i.test(error.message) &&
          // A later answer may lack the reset time. Keep a known one.
          !limitMessage?.includes('Resets at')
        ) {
          limitMessage = error.message;
        }
        throw error;
      }
    };
    let nextIndex = 0;
    const workerCount = Math.min(SCAN_CONCURRENCY, candidates.length);
    const workers = Array.from({ length: workerCount }, async () => {
      while (nextIndex < candidates.length && !limitMessage) {
        if (signal?.aborted) return;
        const repo = candidates[nextIndex++];
        try {
          inspected.push(await this.inspectRepo(repo, read, signal));
        } catch {
          if (signal?.aborted) return;
          failed.add(repo);
        }
        options.onProgress?.({
          scanned: inspected.length + failed.size,
          total: candidates.length,
          partial: analyze(failed),
        });
      }
    });
    await Promise.all(workers);

    return analyze(
      candidates.filter((r, i) => failed.has(r) || i >= nextIndex),
    );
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

  /**
   * Read-only 1-click Rehearse acceptance scenarios preview (Effort 007 / IG-4).
   * Reads up to 6 bounded `_tests/*.md` files on demand and degrades quietly if unreadable.
   */
  async loadRehearsePreview(
    target: RehearseTarget,
    signal?: AbortSignal,
  ): Promise<RehearsePreview> {
    const [owner, name] = target.fullName.split('/');
    if (!owner || !name) {
      return buildRehearsePreview(target.fullName, []);
    }
    const files = await Promise.all(
      target.scenarioPaths.slice(0, 6).map(async (path) => {
        try {
          const markdown = await this.github.readTextFile(
            owner,
            name,
            target.sha,
            path,
            signal,
          );
          return { path, markdown };
        } catch {
          return { path, markdown: '' };
        }
      }),
    );
    return buildRehearsePreview(target.fullName, files);
  }

  /** Rejects when any read fails, so that no partial answer counts as zero. */
  private async inspectRepo(
    repo: GitHubRepo,
    read: ScanRead,
    signal?: AbortSignal,
  ): Promise<DiscoveredRepo> {
    const owner = repo.owner.login;
    const name = repo.name;
    const { rows: branches } = await read(() =>
      this.github.branches(owner, name, 1, signal),
    );

    const defaultBranchObj = branches.find(
      (b) => b.name === repo.default_branch,
    );
    let treePaths: string[] = [];
    let specscoreYaml: string | undefined;

    const sha = defaultBranchObj?.commit?.sha;
    if (sha) {
      const tree = await read(() =>
        this.github.readTree(owner, name, sha, signal),
      );
      treePaths = tree.tree.map((entry) => entry.path);

      if (treePaths.includes('specscore.yaml')) {
        specscoreYaml = await read(() =>
          this.github.readTextFile(owner, name, sha, 'specscore.yaml', signal),
        );
      }
    }

    return {
      owner,
      name,
      fullName: `${owner}/${name}`,
      defaultBranch: repo.default_branch,
      defaultBranchSha: sha,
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
