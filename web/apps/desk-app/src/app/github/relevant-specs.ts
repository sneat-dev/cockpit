/** GitHub's changed-file metadata, optionally enriched with complete text at the two pins. */
export interface RelevantChangedFile {
  filename: string;
  previous_filename?: string;
  status: string;
  patch?: string;
  baseContent?: string;
  headContent?: string;
}

export interface RelevantSpec {
  kind: 'feature' | 'idea' | 'plan' | 'decision';
  path: string;
  sha: string;
  side: 'base' | 'head';
  reasons: string[];
  sourcePaths: string[];
}

interface Inputs {
  owner: string;
  repo: string;
  baseOwner?: string;
  baseRepo?: string;
  baseSha?: string;
  headSha: string;
  files: readonly RelevantChangedFile[];
  basePaths: ReadonlySet<string>;
  headPaths: ReadonlySet<string>;
}

const pin = /^[a-f0-9]{40}$/i;
const feature = /^spec\/features\/(?:[a-zA-Z0-9][\w.-]*\/)+README\.md$/;
const maxTextSize = 512 * 1024;

function safeRepoPath(path: string): boolean {
  return (
    !!path &&
    !/[\\%?#]/.test(path) &&
    Array.from(path).every(
      (char) => char.charCodeAt(0) >= 32 && char.charCodeAt(0) !== 127,
    ) &&
    path
      .split('/')
      .every(
        (part) =>
          !!part &&
          part !== '.' &&
          part !== '..' &&
          part.toLowerCase() !== '.git',
      )
  );
}

function artifactKind(path: string): RelevantSpec['kind'] | undefined {
  if (feature.test(path)) return 'feature';
  if (/^spec\/ideas\/(?:archived\/)?[a-z0-9][a-z0-9-]*\.md$/.test(path))
    return 'idea';
  if (/^spec\/decisions\/(?:archived\/)?[a-z0-9][a-z0-9-]*\.md$/.test(path))
    return 'decision';
  if (
    /^spec\/plans\/(?:[a-z0-9][a-z0-9-]*\.md|(?:[a-z0-9][a-z0-9-]*\/)+README\.md)$/.test(
      path,
    ) &&
    path !== 'spec/plans/archived/README.md'
  )
    return 'plan';
  return undefined;
}

function featureReadme(path: string): string | undefined {
  const full = path.endsWith('README.md')
    ? path
    : path.replace(/\/$/, '') + '/README.md';
  return safeRepoPath(full) && feature.test(full) ? full : undefined;
}

// This is the feature-only subset of SpecScore pkg/sourceref's comment-first
// grammar. A directive identifies a feature; only a language index could
// establish that the surrounding symbol actually implements or verifies it.
function directivePath(
  line: string,
  repository: string,
  upstream: string,
): string | undefined {
  const comment = /^\s*(?:\/\/|#|--|\/\*|\*|%|;)\s*(\S.*)$/.exec(line)?.[1];
  if (!comment) return;
  const typed = /^specscore:(implements|verifies|references)\s+(\S+)/.exec(
    comment,
  );
  if (!typed && !/^(?:specscore:|https:\/\/specscore\.org\/)/.test(comment))
    return;
  const token = (typed?.[2] ?? comment.split(/\s/, 1)[0]).replace(
    /^specscore:/,
    '',
  );
  const absolute =
    /^https:\/\/specscore\.org\/github\.com\/([^/]+\/[^/]+)\/(.+)$/.exec(token);
  if (absolute && ![repository, upstream].includes(absolute[1].toLowerCase()))
    return;
  const target = /^(feature\/|spec\/features\/)([^#\s]+)(?:#([\w:.-]+))?$/.exec(
    absolute?.[2] ?? token,
  );
  if (!target) return;
  const fragment = target[3] ?? '';
  if (typed?.[1] === 'implements' && !/^req:[\w.-]+$/i.test(fragment)) return;
  if (typed?.[1] === 'verifies' && !/^(?:req|ac):[\w.-]+$/i.test(fragment))
    return;
  return featureReadme('spec/features/' + target[2]);
}

function markdownPath(
  target: string,
  sourcePath: string,
  repository: string,
  sha: string,
): string | undefined {
  // Resolve only in this repository. An external link with a similar suffix,
  // a mutable ref or an escaping traversal cannot identify an artifact here.
  const path = target.split('#', 1)[0];
  if (!path || /[\\%?\s]/.test(path)) return;
  const github =
    /^https:\/\/github\.com\/([^/]+\/[^/]+)\/(?:blob|tree)\/([a-f0-9]{40})\/(.+)$/i.exec(
      path,
    );
  if (github)
    return github[1].toLowerCase() === repository &&
      github[2].toLowerCase() === sha.toLowerCase()
      ? featureReadme(github[3])
      : undefined;
  if (path.includes(':') || path.startsWith('//')) return;
  const parts = path.startsWith('/') ? [] : sourcePath.split('/').slice(0, -1);
  for (const part of path.split('/')) {
    if (part === '' || part === '.') continue;
    if (part === '..') {
      if (!parts.length) return;
      parts.pop();
    } else {
      parts.push(part);
    }
  }
  return featureReadme(parts.join('/'));
}

// Keep fenced code examples out of Markdown evidence, including when a fence
// delimiter is unchanged context in a patch.
function markdownProse() {
  let fence = '';
  return (line: string) => {
    const marker = /^ {0,3}(`{3,}|~{3,})(.*)$/.exec(line);
    if (!fence) {
      if (!marker) return true;
      fence = marker[1];
    } else if (marker && marker[1].startsWith(fence) && !marker[2].trim()) {
      fence = '';
    }
    return false;
  };
}

/** Return changed lines for one revision, omitting headers and unchanged context. */
function patchLines(
  patch: string,
  side: RelevantSpec['side'],
  checkMarkdown: boolean,
): Map<number, string> {
  const lines = new Map<number, string>();
  const change = side === 'head' ? '+' : '-';
  const other = side === 'head' ? '-' : '+';
  let number: number | undefined;
  let isProse = markdownProse();
  for (const line of patch.split(/\r?\n/)) {
    const header = /^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@/.exec(line);
    if (header) {
      number = Number(header[side === 'head' ? 2 : 1]);
      isProse = markdownProse();
      continue;
    }
    if (number === undefined || line[0] === other || line[0] === '\\') continue;
    if (line[0] !== change && line[0] !== ' ') {
      number = undefined;
      continue;
    }
    const content = line.slice(1);
    const visible = !checkMarkdown || isProse(content);
    if (visible && line[0] === change) lines.set(number, content);
    number++;
  }
  return lines;
}

function references(
  file: RelevantChangedFile,
  side: RelevantSpec['side'],
  source: string,
  repository: string,
  upstream: string,
  sha: string,
): Map<string, boolean> {
  const found = new Map<string, boolean>();
  const patch = file.patch ?? '';
  const markdown = /\.md$/i.test(source);
  const body = side === 'head' ? file.headContent : file.baseContent;
  const complete = body !== undefined && body.length <= maxTextSize;
  const changed = patchLines(
    patch.length <= maxTextSize ? patch : '',
    side,
    markdown && !complete,
  );
  const directoryIndex =
    /^spec\/(features|ideas|plans|decisions)\/(?:archived\/)?README\.md$/.test(
      source,
    );
  const scanWhole =
    !directoryIndex &&
    (side === 'head' || file.status === 'removed' || file.status === 'renamed');

  function inspect(line: string, edited: boolean) {
    if (markdown) {
      // Inline code is example text. Require a real inline link destination.
      const text = line.replace(/(`+).*?\1/g, '');
      for (const link of text.matchAll(
        /(?<![!\\])\[[^[\]\n]+\]\(([^()\s]+)\)/g,
      )) {
        const path = markdownPath(link[1], source, repository, sha);
        if (path) found.set(path, !!found.get(path) || edited);
      }
    } else {
      const path = directivePath(line, repository, upstream);
      if (path) found.set(path, !!found.get(path) || edited);
    }
  }

  if (complete) {
    const isProse = markdownProse();
    for (const [i, line] of body.split(/\r?\n/).entries()) {
      if (markdown && !isProse(line)) continue;
      const edited = changed.get(i + 1) === line;
      if (edited || scanWhole) inspect(line, edited);
    }
  } else {
    for (const line of changed.values()) inspect(line, true);
  }
  return found;
}

export function resolveRelevantSpecs(input: Inputs): RelevantSpec[] {
  const rows = new Map<string, RelevantSpec>();
  if (!pin.test(input.headSha)) return [];
  const repositories = {
    head: (input.owner + '/' + input.repo).toLowerCase(),
    base: (
      (input.baseOwner ?? input.owner) +
      '/' +
      (input.baseRepo ?? input.repo)
    ).toLowerCase(),
  };
  for (const file of input.files) {
    if (
      ![
        'added',
        'removed',
        'modified',
        'changed',
        'renamed',
        'copied',
      ].includes(file.status)
    )
      continue;
    for (const side of ['head', 'base'] as const) {
      if (
        (side === 'base' && ['added', 'copied'].includes(file.status)) ||
        (side === 'head' && file.status === 'removed')
      )
        continue;
      const sha = side === 'head' ? input.headSha : input.baseSha;
      if (!sha || !pin.test(sha)) continue;
      const tree = side === 'head' ? input.headPaths : input.basePaths;
      const source =
        side === 'base' && file.status === 'renamed'
          ? file.previous_filename
          : file.filename;
      if (!source || !safeRepoPath(source)) continue;

      const add = (path: string, reason: string) => {
        const kind = artifactKind(path);
        if (!kind || !tree.has(path)) return;
        const key = side + ':' + path;
        const row: RelevantSpec = rows.get(key) ?? {
          path,
          kind,
          side,
          sha,
          sourcePaths: [],
          reasons: [],
        };
        if (!row.reasons.includes(reason)) row.reasons.push(reason);
        if (!row.sourcePaths.includes(source)) row.sourcePaths.push(source);
        rows.set(key, row);
      };
      const kind = artifactKind(source);
      if (
        kind &&
        (side === 'head' ||
          file.status === 'removed' ||
          file.status === 'renamed')
      ) {
        const label = kind[0].toUpperCase() + kind.slice(1);
        const change =
          file.status === 'renamed'
            ? side === 'base'
              ? 'moved from this path'
              : 'moved to this path'
            : file.status === 'removed'
              ? 'deleted'
              : ['added', 'copied'].includes(file.status)
                ? 'added'
                : 'changed';
        add(source, label + ' ' + change);
      }
      for (const [path, edited] of references(
        file,
        side,
        source,
        repositories[side],
        repositories.base,
        sha,
      )) {
        add(
          path,
          edited
            ? side === 'head'
              ? 'Reference on an added line'
              : 'Reference on a removed line'
            : 'Referenced by changed file',
        );
      }
    }
  }
  for (const row of rows.values()) {
    row.sourcePaths.sort();
    row.reasons.sort();
  }
  return [...rows.values()].sort(
    (a, b) =>
      a.path.localeCompare(b.path) ||
      (a.side === b.side ? 0 : a.side === 'head' ? -1 : 1),
  );
}
