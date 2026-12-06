export interface CodeGrapherTarget {
  readonly fullName: string;
  readonly sha: string;
  readonly filesPath?: string;
  readonly nodesPath?: string;
}

export interface CodeGrapherLanguageStat {
  readonly language: string;
  readonly files: number;
}

export interface CodeGrapherKindStat {
  readonly kind: string;
  readonly count: number;
}

export interface CodeGrapherHotspotFile {
  readonly path: string;
  readonly language: string;
  readonly symbolCount: number;
  readonly sizeBytes: number;
}

export interface CodeGrapherSymbol {
  readonly name: string;
  readonly qualifiedName: string;
  readonly kind: string;
  readonly filePath: string;
  readonly line: number;
  readonly exported: boolean;
}

export interface CodeGrapherPreview {
  readonly repository: string;
  readonly available: boolean;
  readonly totalFiles: number;
  readonly totalSymbols: number;
  readonly languages: readonly CodeGrapherLanguageStat[];
  readonly kindCounts: readonly CodeGrapherKindStat[];
  readonly hotspotFiles: readonly CodeGrapherHotspotFile[];
  readonly symbols: readonly CodeGrapherSymbol[];
  readonly truncated: boolean;
}

export interface IngrTable {
  readonly table: string;
  readonly columns: readonly string[];
  readonly rows: readonly Record<string, unknown>[];
  readonly truncated: boolean;
}

const MAX_DEFAULT_RECORDS = 1500;
const MAX_HOTSPOT_FILES = 6;
const MAX_PREVIEW_SYMBOLS = 200;

/**
 * Locates deterministic CodeGrapher INGR index artifacts (`files.ingr` and `nodes.ingr`)
 * from a repository's Git tree paths without guessing arbitrary files.
 */
export function findCodeGrapherFiles(treePaths: readonly string[]): {
  filesPath?: string;
  nodesPath?: string;
} {
  const normalized = treePaths
    .map((p) => p.replace(/^\/+/, ''))
    .sort((a, b) => a.localeCompare(b));

  const preferredFiles = [
    'codegraph/files/files.ingr',
    'codegrapher/files/files.ingr',
    '.codegraph/files/files.ingr',
    '.codegraph/files.ingr',
  ];
  const preferredNodes = [
    'codegraph/nodes/nodes.ingr',
    'codegrapher/nodes/nodes.ingr',
    '.codegraph/nodes/nodes.ingr',
    '.codegraph/nodes.ingr',
  ];

  const filesPath =
    preferredFiles.find((p) => normalized.includes(p)) ??
    normalized.find((p) => p.endsWith('/files.ingr') || p === 'files.ingr');
  const nodesPath =
    preferredNodes.find((p) => normalized.includes(p)) ??
    normalized.find((p) => p.endsWith('/nodes.ingr') || p === 'nodes.ingr');

  return { filesPath, nodesPath };
}

/**
 * Parses a bounded slice of an `INGR.io` columnar JSON-lines file:
 *   # INGR.io | <table>: $ID, col1, col2:int, ...
 *   <json value for col0>
 *   <json value for col1>
 *   ...
 */
export function parseIngrRecords(
  text?: string,
  maxRecords = MAX_DEFAULT_RECORDS,
): IngrTable | null {
  if (!text?.trim()) return null;
  const lines = text.replace(/\r\n/g, '\n').split('\n');
  let headerIdx = -1;
  let table = '';
  let columns: string[] = [];

  for (let i = 0; i < lines.length; i++) {
    const trimmed = lines[i].trim();
    if (!trimmed) continue;
    const match = /^#\s*INGR\.io\s*\|\s*([^:]+):\s*(.+)$/i.exec(trimmed);
    if (!match) return null;
    table = match[1].trim();
    columns = match[2]
      .split(',')
      .map((col) => col.trim().replace(/^\$/, '').split(':')[0].trim().toLowerCase())
      .filter(Boolean);
    headerIdx = i;
    break;
  }

  if (headerIdx < 0 || columns.length === 0) return null;

  const dataLines: string[] = [];
  for (let i = headerIdx + 1; i < lines.length; i++) {
    const trimmed = lines[i].trim();
    if (!trimmed || trimmed.startsWith('#')) continue;
    dataLines.push(trimmed);
  }

  const colCount = columns.length;
  const completeCount = Math.floor(dataLines.length / colCount);
  const limit = Math.max(0, maxRecords);
  const truncated = completeCount > limit;
  const rowCount = Math.min(completeCount, limit);
  const rows: Record<string, unknown>[] = [];

  for (let r = 0; r < rowCount; r++) {
    const row: Record<string, unknown> = {};
    let valid = true;
    for (let c = 0; c < colCount; c++) {
      const raw = dataLines[r * colCount + c];
      try {
        row[columns[c]] = JSON.parse(raw);
      } catch {
        valid = false;
        break;
      }
    }
    if (valid) rows.push(row);
  }

  return { table, columns, rows, truncated };
}

function asString(val: unknown): string {
  return typeof val === 'string' ? val : '';
}

function asNumber(val: unknown): number {
  return typeof val === 'number' && Number.isFinite(val) ? val : 0;
}

/**
 * Builds a bounded, read-only CodeGrapher symbol hotspot and search preview
 * from `files.ingr` and/or `nodes.ingr`. Degrades cleanly when artifacts are
 * missing or unreadable (`available: false`).
 */
export function buildCodeGrapherPreview(
  repository: string,
  filesIngr?: string,
  nodesIngr?: string,
): CodeGrapherPreview {
  const filesTable = parseIngrRecords(filesIngr);
  const nodesTable = parseIngrRecords(nodesIngr);

  const langCounts = new Map<string, number>();
  const hotspotCandidates: CodeGrapherHotspotFile[] = [];

  if (filesTable) {
    for (const row of filesTable.rows) {
      const path = asString(row['id'] ?? row['file_path']);
      const language = asString(row['language']) || 'unknown';
      const symbolCount = asNumber(row['node_count']);
      const sizeBytes = asNumber(row['size']);
      if (!path) continue;
      langCounts.set(language, (langCounts.get(language) ?? 0) + 1);
      if (symbolCount > 0) {
        hotspotCandidates.push({ path, language, symbolCount, sizeBytes });
      }
    }
  }

  const kindCountsMap = new Map<string, number>();
  const parsedSymbols: CodeGrapherSymbol[] = [];
  const symbolsByFile = new Map<string, number>();

  if (nodesTable) {
    for (const row of nodesTable.rows) {
      const kind = asString(row['kind']) || 'symbol';
      const name = asString(row['name']);
      const qualifiedName = asString(row['qualified_name']) || name;
      const filePath = asString(row['file_path']);
      const line = asNumber(row['start_line']);
      const exported = row['is_exported'] === true;
      kindCountsMap.set(kind, (kindCountsMap.get(kind) ?? 0) + 1);
      if (filePath) {
        symbolsByFile.set(filePath, (symbolsByFile.get(filePath) ?? 0) + 1);
      }
      if (name) {
        parsedSymbols.push({
          name,
          qualifiedName,
          kind,
          filePath,
          line,
          exported,
        });
      }
    }
  }

  if (hotspotCandidates.length === 0 && symbolsByFile.size > 0) {
    for (const [path, symbolCount] of symbolsByFile.entries()) {
      hotspotCandidates.push({ path, language: 'unknown', symbolCount, sizeBytes: 0 });
    }
  }

  hotspotCandidates.sort(
    (a, b) => b.symbolCount - a.symbolCount || a.path.localeCompare(b.path),
  );

  parsedSymbols.sort(
    (a, b) =>
      Number(b.exported) - Number(a.exported) ||
      a.name.localeCompare(b.name) ||
      a.filePath.localeCompare(b.filePath),
  );

  const languages: CodeGrapherLanguageStat[] = [...langCounts.entries()]
    .map(([language, files]) => ({ language, files }))
    .sort((a, b) => b.files - a.files || a.language.localeCompare(b.language));

  const kindCounts: CodeGrapherKindStat[] = [...kindCountsMap.entries()]
    .map(([kind, count]) => ({ kind, count }))
    .sort((a, b) => b.count - a.count || a.kind.localeCompare(b.kind));

  const totalFiles = filesTable ? filesTable.rows.length : symbolsByFile.size;
  const totalSymbols = nodesTable
    ? nodesTable.rows.length
    : hotspotCandidates.reduce((sum, f) => sum + f.symbolCount, 0);

  return {
    repository,
    available: totalFiles > 0 || totalSymbols > 0,
    totalFiles,
    totalSymbols,
    languages,
    kindCounts,
    hotspotFiles: hotspotCandidates.slice(0, MAX_HOTSPOT_FILES),
    symbols: parsedSymbols.slice(0, MAX_PREVIEW_SYMBOLS),
    truncated:
      Boolean(filesTable?.truncated) ||
      Boolean(nodesTable?.truncated) ||
      parsedSymbols.length > MAX_PREVIEW_SYMBOLS,
  };
}

/** Filters CodeGrapher preview symbols deterministically by name, path, or kind. */
export function filterCodeGrapherSymbols(
  symbols: readonly CodeGrapherSymbol[],
  query: string,
  limit = 25,
): readonly CodeGrapherSymbol[] {
  const q = query.trim().toLowerCase();
  if (!q) return symbols.slice(0, limit);
  const out: CodeGrapherSymbol[] = [];
  for (const sym of symbols) {
    if (
      sym.name.toLowerCase().includes(q) ||
      sym.qualifiedName.toLowerCase().includes(q) ||
      sym.filePath.toLowerCase().includes(q) ||
      sym.kind.toLowerCase().includes(q)
    ) {
      out.push(sym);
      if (out.length >= limit) break;
    }
  }
  return out;
}
