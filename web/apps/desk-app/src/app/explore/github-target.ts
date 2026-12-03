export type RepositoryKey = { owner: string; repo: string } | { id: string };
export type PublicRevision =
  | { kind: 'repository' }
  | { kind: 'branch'; branch: string }
  | { kind: 'pull'; number: string }
  | { kind: 'commit'; sha: string };
export type GitHubTarget = { key: RepositoryKey; revision: PublicRevision };

export const repositoryFormat =
  'Enter a GitHub repository URL, owner/repo or a positive numeric repository ID.';
export const validOwner = (value: string) =>
  typeof value === 'string' &&
  /^[a-z\d](?:[a-z\d-]{0,37}[a-z\d])?$/i.test(value);
export const validRepo = (value: string) =>
  typeof value === 'string' &&
  /^[a-z\d_.-]{1,100}$/i.test(value) &&
  value !== '.' &&
  value !== '..';

export function parseGitHubTarget(input: string): GitHubTarget {
  const trimmed = input.trim();
  const value = /^github\.com\//i.test(trimmed)
    ? 'https://' + trimmed
    : trimmed;
  if (!value || value.length > 2000) throw new Error(repositoryFormat);
  if (/^[1-9]\d*$/.test(value) && Number.isSafeInteger(Number(value)))
    return { key: { id: value }, revision: { kind: 'repository' } };

  const link = /^https:\/\/github\.com\//i.test(value);
  let pieces: string[];
  try {
    const path = link
      ? value.slice('https://github.com/'.length).split(/[?#]/, 1)[0]
      : value;
    pieces = path.replace(/\/$/, '').split('/').map(decodeURIComponent);
  } catch {
    throw new Error(repositoryFormat);
  }
  const [owner, repoPart, kind, ...rest] = pieces;
  const repo = (repoPart ?? '').replace(/\.git$/i, '');
  if (!validOwner(owner) || !validRepo(repo) || (!link && pieces.length !== 2))
    throw new Error(repositoryFormat);
  const key = { owner, repo };
  if (pieces.length === 2) return { key, revision: { kind: 'repository' } };
  return { key, revision: parseRevision(kind, rest) };
}

export function parseRevision(kind: string, rest: string[]): PublicRevision {
  const id = rest[0];
  if (kind === 'pull' && rest.length === 1 && /^[1-9]\d{0,8}$/.test(id))
    return { kind: 'pull', number: id };
  if (kind === 'commit' && rest.length === 1 && /^[a-f\d]{40}$/i.test(id))
    return { kind: 'commit', sha: id.toLowerCase() };
  if (kind === 'tree' && rest.length) {
    const branch = rest.join('/');
    if (
      branch.length <= 250 &&
      branch
        .split('/')
        .every(
          (part) => part && !part.startsWith('.') && !part.endsWith('.lock'),
        ) &&
      !branch.includes('..') &&
      !branch.includes('@{') &&
      !branch.endsWith('.') &&
      !/[\s~^:?*[\\]/.test(branch) &&
      Array.from(branch).every(
        (c) => c.charCodeAt(0) >= 32 && c.charCodeAt(0) !== 127,
      )
    )
      return { kind: 'branch', branch };
  }
  throw new Error(
    'Use a repository URL, /tree/branch, /pull/number or /commit/ followed by a full 40-character SHA.',
  );
}

export function repositoryHref(owner: string, repo: string): string {
  return (
    'https://github.com/' + [owner, repo].map(encodeURIComponent).join('/')
  );
}
