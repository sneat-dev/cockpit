import { parseDocument } from 'yaml';

export interface Artifact {
  kind: 'spec' | 'graph' | 'table';
  path: string;
}
export function discover(paths: string[]): Artifact[] {
  const roots = paths
    .filter((p) => /(^|\/)\.ingitdb\/root-collections\.yaml$/.test(p))
    .map((p) => p.slice(0, -'.ingitdb/root-collections.yaml'.length));
  const result: Artifact[] = [];
  for (const path of paths.sort()) {
    if (/^spec\/features\/.+\/README\.md$/.test(path))
      result.push({ kind: 'spec', path });
    if (/^(codegraph|codegrapher)\/files\/files\.ingr$/.test(path))
      result.push({ kind: 'graph', path });
    if (
      roots.some((root) => path.startsWith(root)) &&
      /(^|\/)\.collection\/definition\.yaml$/.test(path)
    )
      result.push({ kind: 'table', path });
  }
  return result;
}

function object(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

export function recordsPath(definition: string, schemaPath: string): string {
  const doc = parseDocument(definition, { schema: 'core' });
  if (doc.errors.length) throw new Error('Invalid collection definition.');
  const schema: unknown = doc.toJS({ maxAliasCount: 0 });
  const file = object(schema) ? schema['record_file'] : undefined;
  if (
    !object(file) ||
    file['type'] !== 'map[$record_id]map[$field_name]any' ||
    file['format'] !== 'json' ||
    typeof file['name'] !== 'string' ||
    !/^[\w-][\w.-]*\.json$/.test(file['name'])
  ) {
    throw new Error(
      'This preview supports one keyed JSON file per collection. Open the schema to inspect other layouts.',
    );
  }
  return schemaPath.replace(/\.collection\/definition\.yaml$/, file['name']);
}

type Rows = Record<string, Record<string, unknown>>;
export function parseRows(source: string): Rows {
  const data: unknown = JSON.parse(source);
  if (
    !object(data) ||
    Object.keys(data).length > 1000 ||
    !Object.values(data).every(object)
  )
    throw new Error('Expected a keyed JSON collection of up to 1,000 records.');
  return data as Rows;
}

export function displayValue(value: unknown, depth = 0): string {
  if (depth > 40)
    throw new Error('This record exceeds the preview nesting limit.');
  if (Array.isArray(value))
    return '[' + value.map((v) => displayValue(v, depth + 1)).join(', ') + ']';
  if (object(value))
    return (
      '{' +
      Object.keys(value)
        .sort()
        .map(
          (k) => JSON.stringify(k) + ': ' + displayValue(value[k], depth + 1),
        )
        .join(', ') +
      '}'
    );
  return JSON.stringify(value);
}

export function recordCells(rows: Rows) {
  return Object.entries(rows)
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([id, fields]) => ({ id, value: displayValue(fields) }));
}

export function compareRows(before: Rows, after: Rows) {
  const changes: {
    id: string;
    field: string;
    kind: string;
    before: string;
    after: string;
  }[] = [];
  for (const id of [
    ...new Set([...Object.keys(before), ...Object.keys(after)]),
  ].sort()) {
    const left = Object.hasOwn(before, id) ? before[id] : undefined;
    const right = Object.hasOwn(after, id) ? after[id] : undefined;
    if (!left || !right) {
      changes.push({
        id,
        field: 'Entire record',
        kind: left ? 'Removed' : 'Added',
        before: left ? displayValue(left) : '—',
        after: right ? displayValue(right) : '—',
      });
      continue;
    }
    for (const field of [
      ...new Set([...Object.keys(left), ...Object.keys(right)]),
    ].sort()) {
      const oldValue = Object.hasOwn(left, field)
        ? displayValue(left[field])
        : '—';
      const newValue = Object.hasOwn(right, field)
        ? displayValue(right[field])
        : '—';
      if (oldValue !== newValue)
        changes.push({
          id,
          field,
          kind: 'Changed',
          before: oldValue,
          after: newValue,
        });
    }
  }
  return changes;
}

export function specSummary(source: string) {
  const lines = source
    .replace(/^(\s*)(`{3,}|~{3,})[^\n]*\n[\s\S]*?^\1\2\s*$/gm, '')
    .split(/\r?\n/);
  const title =
    lines.find((line) => line.startsWith('# '))?.slice(2) ??
    'Feature specification';
  const criteria = lines
    .filter((line) => /^#{2,5}\s+AC:\s*\S/.test(line))
    .map((line) => line.replace(/^#+\s+AC:\s*/, ''));
  return { title, criteria };
}

export function graphFiles(source: string) {
  const lines = source.trim().split(/\r?\n/);
  const header = /^# INGR\.io \| files:\s*(.+)$/.exec(lines.shift() ?? '');
  if (!header) throw new Error('Unsupported CodeGrapher file index.');
  const columns = header[1].split(',').map((col) => col.trim().split(':')[0]);
  const id = columns.indexOf('$ID'),
    language = columns.indexOf('language'),
    nodes = columns.indexOf('node_count');
  const footer = /^# (\d+) records?\b/.exec(lines.at(-1) ?? '');
  if (footer) lines.pop();
  if (
    [id, language, nodes].includes(-1) ||
    lines.length % columns.length ||
    (footer && Number(footer[1]) !== lines.length / columns.length)
  )
    throw new Error('Incomplete file index.');
  const rows: { path: string; language: string; nodes: number }[] = [];
  for (let i = 0; i < lines.length; i += columns.length) {
    const path: unknown = JSON.parse(lines[i + id]),
      lang: unknown = JSON.parse(lines[i + language]),
      count: unknown = JSON.parse(lines[i + nodes]);
    if (
      typeof path !== 'string' ||
      typeof lang !== 'string' ||
      typeof count !== 'number' ||
      !Number.isSafeInteger(count) ||
      count < 0
    )
      throw new Error('Unexpected file index values.');
    rows.push({ path, language: lang, nodes: count });
  }
  return rows;
}
