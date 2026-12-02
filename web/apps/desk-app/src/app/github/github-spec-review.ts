import {
  GitHubAuditService,
  publicRepoRead,
  type RepoTree,
} from './github-audit.service';
import {
  resolveRelevantSpecs,
  type RelevantChangedFile,
} from './relevant-specs';

export type ReviewChoice =
  | { kind: 'branch'; branch: string; defaultBranch: string }
  | { kind: 'commit'; sha: string }
  | { kind: 'pull'; number: string };

type Revision = { owner: string; repo: string; sha: string };
type PullSide = {
  sha: string;
  repo: { private: boolean; name: string; owner: { login: string } } | null;
};
type Pull = {
  number: number;
  base: PullSide;
  head: PullSide;
  changed_files: number;
};
const MAX_PAGES = 3;
const PAGE_SIZE = 100;
const MAX_BODIES = 12;
const MAX_BODY_BYTES = 128 * 1024;

function sha(value: string) {
  if (!/^[a-f0-9]{40}$/i.test(value))
    throw new Error('Enter a full 40-character commit SHA.');
  return value.toLowerCase();
}

function pullSide(side: PullSide): Revision {
  if (!side.repo || side.repo.private !== false)
    throw new Error(
      'The pull request must have an accessible public base and head repository.',
    );
  return {
    owner: side.repo.owner.login,
    repo: side.repo.name,
    sha: sha(side.sha),
  };
}

async function paginatedFiles(
  ref: Revision,
  endpoint: string,
  signal: AbortSignal,
  kind: 'pull' | 'commit',
) {
  const files: RelevantChangedFile[] = [];
  let more = false;
  let parents: { sha: string }[] = [];
  for (let page = 1; page <= MAX_PAGES; page++) {
    const response = await publicRepoRead(
      ref.owner,
      ref.repo,
      endpoint + '?per_page=' + PAGE_SIZE + '&page=' + page,
      signal,
    );
    const data = await response.json();
    if (kind === 'commit') {
      if (sha(data.sha) !== ref.sha)
        throw new Error('GitHub returned a different commit.');
      parents = data.parents;
    }
    const items = kind === 'pull' ? data : data.files;
    if (!Array.isArray(items))
      throw new Error('GitHub did not return the changed files.');
    files.push(...items);
    more = /rel="next"/.test(response.headers.get('link') ?? '');
    if (!more) break;
  }
  return { files, more, parents };
}

async function compare(base: Revision, head: Revision, signal: AbortSignal) {
  const response = await publicRepoRead(
    base.owner,
    base.repo,
    '/compare/' + base.sha + '...' + head.sha + '?per_page=1&page=1',
    signal,
  );
  const data = await response.json();
  if (!Array.isArray(data.files))
    throw new Error('GitHub did not return comparison files.');
  return {
    mergeBase: { ...base, sha: sha(data.merge_base_commit.sha) },
    files: data.files as RelevantChangedFile[],
  };
}

export async function reviewSpecs(
  api: GitHubAuditService,
  owner: string,
  repo: string,
  choice: ReviewChoice,
  signal: AbortSignal,
) {
  let target: Revision | undefined, base: Revision | undefined, head: Revision;
  let files: RelevantChangedFile[], capped: boolean;
  let confirm: (() => Promise<void>) | undefined;
  if (choice.kind === 'pull') {
    if (!/^[1-9]\d{0,8}$/.test(choice.number))
      throw new Error('Enter a positive pull request number.');
    const endpoint = '/pulls/' + choice.number;
    const getPull = async (): Promise<Pull> =>
      (await publicRepoRead(owner, repo, endpoint, signal)).json();
    const pull = await getPull();
    target = pullSide(pull.base);
    head = pullSide(pull.head);
    if (
      pull.number !== Number(choice.number) ||
      target.owner.toLowerCase() !== owner.toLowerCase() ||
      target.repo.toLowerCase() !== repo.toLowerCase()
    )
      throw new Error('GitHub returned a different pull request.');
    const [page, comparison] = await Promise.all([
      paginatedFiles(target, endpoint + '/files', signal, 'pull'),
      compare(target, head, signal),
    ]);
    files = page.files;
    base = comparison.mergeBase;
    capped = page.more || files.length < pull.changed_files;
    const identity = (pr: Pull) =>
      JSON.stringify([
        pr.number,
        pullSide(pr.base),
        pullSide(pr.head),
        pr.changed_files,
      ]);
    confirm = async () => {
      if (identity(await getPull()) !== identity(pull))
        throw new Error(
          'This pull request changed during the review. Run it again for the updated revisions.',
        );
    };
  } else if (choice.kind === 'branch') {
    const [baseBranch, headBranch] = await Promise.all([
      api.branch(owner, repo, choice.defaultBranch, signal),
      api.branch(owner, repo, choice.branch, signal),
    ]);
    target = { owner, repo, sha: sha(baseBranch.commit.sha) };
    head = { owner, repo, sha: sha(headBranch.commit.sha) };
    const comparison = await compare(target, head, signal);
    base = comparison.mergeBase;
    files = comparison.files;
    capped = files.length >= 300;
  } else {
    head = { owner, repo, sha: sha(choice.sha.trim()) };
    const page = await paginatedFiles(
      head,
      '/commits/' + head.sha,
      signal,
      'commit',
    );
    files = page.files;
    capped = page.more;
    if (page.parents.length)
      base = { owner, repo, sha: sha(page.parents[0].sha) };
    if (base && page.parents.length > 1) {
      // A merge commit can have a combined diff. Request its first-parent delta explicitly.
      files = (await compare(base, head, signal)).files;
      capped = files.length >= 300;
    }
  }

  const notes: string[] = [];
  if (capped)
    notes.push(
      'Changed-file coverage is partial. Cockpit inspects up to 300 files.',
    );
  const readTree = (ref: Revision) =>
    api.readTree(ref.owner, ref.repo, ref.sha, signal);
  const [baseTree, headTree] = await Promise.all([
    base ? readTree(base) : Promise.resolve({ tree: [], truncated: false }),
    readTree(head),
  ]);
  if (baseTree.truncated || headTree.truncated)
    notes.push(
      'GitHub truncated a revision tree. Some specification documents could not be verified.',
    );
  const blobs = (tree: RepoTree) =>
    new Map(
      tree.tree.filter((t) => t.type === 'blob').map((t) => [t.path, t.size]),
    );
  const before = blobs(baseTree),
    after = blobs(headTree);
  let bodies = 0,
    skipped = 0;
  async function body(
    ref: Revision,
    path: string,
    tree: Map<string, number | undefined>,
  ) {
    if (
      !tree.has(path) ||
      (tree.get(path) ?? 0) > MAX_BODY_BYTES ||
      bodies >= MAX_BODIES
    ) {
      skipped++;
      return;
    }
    bodies++;
    try {
      const content = await api.readTextFile(
        ref.owner,
        ref.repo,
        ref.sha,
        path,
        signal,
      );
      if (
        new TextEncoder().encode(content).length <= MAX_BODY_BYTES &&
        !content.includes('\u0000')
      )
        return content;
    } catch (error) {
      if (signal.aborted) throw error;
      if (error instanceof Error && error.message.includes('rate limit'))
        throw error;
    }
    skipped++;
    return;
  }
  for (const file of files) {
    signal.throwIfAborted();
    if (file.status !== 'removed')
      file.headContent = await body(head, file.filename, after);
    if (base && ['removed', 'renamed'].includes(file.status))
      file.baseContent = await body(
        base,
        file.previous_filename ?? file.filename,
        before,
      );
  }
  if (skipped)
    notes.push(
      'Whole-file references may be missing for ' +
        skipped +
        ' file versions. Cockpit reads up to 12 text files of 128 KiB each.',
    );
  const noPatch = files.filter((f) => typeof f.patch !== 'string').length;
  if (noPatch)
    notes.push('GitHub omitted patch text for ' + noPatch + ' changed files.');
  if (files.some((f) => f.patch && f.patch.length > 512 * 1024))
    notes.push(
      'Patches larger than 512 KiB were excluded from line-reference matching.',
    );
  const rows = resolveRelevantSpecs({
    owner: head.owner,
    repo: head.repo,
    baseOwner: base?.owner,
    baseRepo: base?.repo,
    headSha: head.sha,
    baseSha: base?.sha,
    headPaths: new Set(after.keys()),
    basePaths: new Set(before.keys()),
    files,
  }).map((row) => {
    const ref = row.side === 'base' ? base : head;
    if (!ref)
      throw new Error('Missing source revision for the selected document.');
    const slug = [ref.owner, ref.repo].map(encodeURIComponent).join('/');
    const path = row.path.split('/').map(encodeURIComponent);
    const blob = 'https://github.com/' + slug + '/blob/' + row.sha + '/';
    return {
      ...row,
      source: blob + path.join('/'),
      evidence: row.sourcePaths.map((name) => ({
        name,
        href: blob + name.split('/').map(encodeURIComponent).join('/'),
      })),
      studio:
        row.kind === 'feature'
          ? 'https://specscore.studio/app/github.com/' +
            slug +
            '/' +
            path.slice(0, -1).join('/') +
            '?op=explore&ref=' +
            row.sha
          : undefined,
    };
  });
  await confirm?.();
  signal.throwIfAborted();
  return { head, base, target, files: files.length, rows, notes };
}
