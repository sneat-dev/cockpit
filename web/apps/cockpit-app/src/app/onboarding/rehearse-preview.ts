export interface RehearseTarget {
  readonly fullName: string;
  readonly sha: string;
  readonly scenarioPaths: readonly string[];
}

export interface RehearseScenarioSummary {
  readonly path: string;
  readonly title: string;
  readonly verifies: readonly string[];
  readonly expect: 'pass' | 'fail';
  readonly stepCount: number;
  readonly stepKinds: readonly string[];
}

export interface RehearsePreview {
  readonly repository: string;
  readonly available: boolean;
  readonly scenarioCount: number;
  readonly verifiedCriteria: readonly string[];
  readonly scenarios: readonly RehearseScenarioSummary[];
}

const MAX_REHEARSE_FILES = 6;
const EXECUTABLE_BLOCK_LANGS = new Set([
  'bash',
  'sh',
  'shell',
  'sql',
  'tugql',
  'http',
  'hurl',
  'graphql',
  'file',
]);

/**
 * Deterministically selects bounded Rehearse executable scenario files
 * (`*_tests/*.md`) from a repository Git tree.
 */
export function findRehearseScenarioFiles(
  treePaths: readonly string[],
  limit = MAX_REHEARSE_FILES,
): readonly string[] {
  return treePaths
    .map((p) => p.replace(/^\/+/, ''))
    .filter((p) => p.includes('/_tests/') && p.endsWith('.md'))
    .sort((a, b) => a.localeCompare(b))
    .slice(0, Math.max(0, limit));
}

/**
 * Parses one Rehearse Markdown scenario file read-only to extract its title,
 * verified `#ac:` criteria, expected outcome, and executable step blocks.
 */
export function parseRehearseScenario(
  path: string,
  markdown: string,
): RehearseScenarioSummary {
  const lines = markdown.replace(/\r\n/g, '\n').split('\n');
  let title = '';
  const verifies = new Set<string>();
  let expectOutcome: 'pass' | 'fail' = 'pass';
  let inFence = false;
  let stepCount = 0;
  const stepKinds = new Set<string>();

  for (const rawLine of lines) {
    const trimmed = rawLine.trim();
    if (trimmed.startsWith('```')) {
      if (!inFence) {
        inFence = true;
        const lang = trimmed
          .slice(3)
          .trim()
          .split(/\s+/)[0]
          ?.toLowerCase();
        if (lang && EXECUTABLE_BLOCK_LANGS.has(lang)) {
          stepCount++;
          stepKinds.add(lang);
        }
      } else {
        inFence = false;
      }
      continue;
    }
    if (inFence) continue;

    if (!title && trimmed.startsWith('# ')) {
      title = trimmed.slice(2).trim();
      continue;
    }
    const verifiesMatch = /^\*\*Verifies:\*\*\s*(.+)$/i.exec(trimmed);
    if (verifiesMatch) {
      for (const token of verifiesMatch[1].split(/[,\s]+/)) {
        const clean = token.replace(/^`|`$/g, '').trim();
        if (clean && clean !== '—' && clean !== '-') {
          verifies.add(clean);
        }
      }
      continue;
    }
    const expectMatch = /^\*\*Expect:\*\*\s*(.+)$/i.exec(trimmed);
    if (expectMatch && expectMatch[1].trim().toLowerCase() === 'fail') {
      expectOutcome = 'fail';
    }
  }

  return {
    path,
    title: title || path.split('/').pop() || path,
    verifies: [...verifies].sort((a, b) => a.localeCompare(b)),
    expect: expectOutcome,
    stepCount,
    stepKinds: [...stepKinds].sort((a, b) => a.localeCompare(b)),
  };
}

/**
 * Aggregates read-only Rehearse acceptance scenarios for a repository,
 * degrading quietly (`available: false`) when no readable scenarios exist (I3).
 */
export function buildRehearsePreview(
  repository: string,
  files: readonly { path: string; markdown: string }[],
): RehearsePreview {
  const scenarios = files
    .filter((f) => f.markdown.trim().length > 0)
    .map((f) => parseRehearseScenario(f.path, f.markdown))
    .sort((a, b) => a.path.localeCompare(b.path));

  const criteria = new Set<string>();
  for (const s of scenarios) {
    for (const c of s.verifies) criteria.add(c);
  }

  return {
    repository,
    available: scenarios.length > 0,
    scenarioCount: scenarios.length,
    verifiedCriteria: [...criteria].sort((a, b) => a.localeCompare(b)),
    scenarios,
  };
}
