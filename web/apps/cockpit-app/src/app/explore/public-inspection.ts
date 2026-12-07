import {
  PublicGitHubReader,
  publicRepoRead,
  type GitHubRepo,
  type GitHubBranch,
  type Results,
} from '../github/github-audit.service';
import type { ReviewChoice } from '../github/github-spec-review';
import {
  repositoryHref,
  validOwner,
  validRepo,
  type PublicRevision,
  type RepositoryKey,
} from './github-target';

export interface PublicRepository extends GitHubRepo {
  id: number;
  visibility?: string;
  description: string | null;
  language: string | null;
}

export async function resolveRepository(
  reader: PublicGitHubReader,
  key: RepositoryKey,
  signal: AbortSignal,
): Promise<PublicRepository> {
  const response =
    'id' in key
      ? await reader.repositoryById(key.id, signal)
      : await publicRepoRead(key.owner, key.repo, '', signal);
  const repo = (await response.json()) as PublicRepository;
  if (
    repo?.private !== false ||
    (repo.visibility !== undefined && repo.visibility !== 'public')
  )
    throw new Error('Only public GitHub repositories can be explored here.');
  if (
    !validOwner(repo.owner?.login) ||
    !validRepo(repo.name) ||
    !Number.isSafeInteger(repo.id) ||
    repo.id < 1 ||
    ('id' in key
      ? repo.id !== Number(key.id)
      : repo.owner.login.toLowerCase() !== key.owner.toLowerCase() ||
        repo.name.toLowerCase() !== key.repo.toLowerCase())
  )
    throw new Error(
      'GitHub returned a different repository. Check the URL or ID and try again.',
    );
  return repo;
}

export interface Inspection {
  title: string;
  source?: string;
  sha?: string;
  headLabel?: string;
  branches?: Results<GitHubBranch>;
  selectedBranch?: string;
  defaultSha?: string;
  review?: ReviewChoice;
  summary?: string;
}

function shaOf(value: string) {
  if (typeof value !== 'string' || !/^[a-f\d]{40}$/i.test(value))
    throw new Error('GitHub did not return a valid commit for this revision.');
  return value.toLowerCase();
}

export async function inspectRevision(
  reader: PublicGitHubReader,
  repo: PublicRepository,
  revision: PublicRevision,
  signal: AbortSignal,
): Promise<Inspection> {
  const owner = repo.owner.login;
  const href = repositoryHref(owner, repo.name);
  if (revision.kind === 'commit') {
    const data = (await (
      await publicRepoRead(
        owner,
        repo.name,
        '/commits/' + revision.sha + '?per_page=1',
        signal,
      )
    ).json()) as {
      sha: string;
      commit: { message: string };
    };
    if (shaOf(data.sha) !== revision.sha)
      throw new Error(
        'GitHub returned a different commit. Retry this revision.',
      );
    return {
      title: 'Commit',
      summary: data.commit.message.split('\n')[0],
      source: href + '/commit/' + revision.sha,
      sha: revision.sha,
      defaultSha: revision.sha,
      review: revision,
    };
  }
  if (revision.kind === 'pull') {
    const pr = (await (
      await publicRepoRead(
        owner,
        repo.name,
        '/pulls/' + revision.number,
        signal,
      )
    ).json()) as {
      number: number;
      title: string;
      state: string;
      merged_at: string | null;
      base: { ref: string; repo: { full_name: string; private: boolean } };
      head: {
        ref: string;
        label: string;
        sha: string;
        repo: { private: boolean } | null;
      };
    };
    if (
      pr.number !== Number(revision.number) ||
      pr.base?.repo?.private !== false ||
      pr.base.repo.full_name.toLowerCase() !==
        (owner + '/' + repo.name).toLowerCase()
    )
      throw new Error(
        'GitHub returned a different pull request. Retry this revision.',
      );
    const publicHead = pr.head.repo?.private === false;
    return {
      title: 'Pull request #' + pr.number,
      summary: pr.title,
      source: href + '/pull/' + pr.number,
      headLabel: [
        pr.merged_at ? 'merged' : pr.state,
        pr.base.ref + ' ← ' + pr.head.label,
      ].join(' · '),
      review: publicHead ? revision : undefined,
    };
  }
  const branches =
    revision.kind === 'repository'
      ? await reader.branches(owner, repo.name, 1, signal)
      : undefined;
  if (branches && !branches.rows.length)
    return { title: 'No branches yet', branches };
  const branchName =
    revision.kind === 'branch' ? revision.branch : repo.default_branch;
  const branch =
    branches?.rows.find((b) => b.name === branchName) ??
    (await reader.branch(owner, repo.name, branchName, signal));
  if (branch.name !== branchName)
    throw new Error('GitHub returned a different branch. Retry this revision.');
  const sha = shaOf(branch.commit.sha);
  const defaultSha =
    branchName === repo.default_branch
      ? sha
      : shaOf(
          (await reader.branch(owner, repo.name, repo.default_branch, signal))
            .commit.sha,
        );
  const comparison =
    sha !== defaultSha
      ? await reader.compare(owner, repo.name, defaultSha, sha, signal)
      : undefined;
  return {
    title: branch.name,
    branches,
    selectedBranch: branch.name,
    sha,
    defaultSha,
    source:
      href +
      '/tree/' +
      branch.name.split('/').map(encodeURIComponent).join('/'),
    headLabel: branchName === repo.default_branch ? 'Default branch' : 'Branch',
    summary: comparison
      ? comparison.ahead_by +
        ' ahead · ' +
        comparison.behind_by +
        ' behind ' +
        repo.default_branch
      : undefined,
    review: {
      kind: 'branch',
      branch: branch.name,
      defaultBranch: repo.default_branch,
    },
  };
}
