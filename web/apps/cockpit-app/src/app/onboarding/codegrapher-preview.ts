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
const MAX_HOTSPOT_FILES = 8;
const MAX_PREVIEW_SYMBOLS = 200;
export const MAX_EGO_GRAPH_HOTSPOTS = 8;
export const MAX_EGO_GRAPH_SYMBOLS = 6;

export type CodeGrapherEgoNodeKind = 'root' | 'hotspot' | 'symbol';

export interface CodeGrapherEgoNode {
  readonly id: string;
  readonly kind: CodeGrapherEgoNodeKind;
  readonly label: string;
  readonly sublabel: string;
  readonly fullPath?: string;
  readonly x: number;
  readonly y: number;
  readonly boxWidth: number;
  readonly boxHeight: number;
  readonly radius: number;
  readonly symbolCount: number;
  readonly language?: string;
  readonly exported?: boolean;
  readonly selected: boolean;
  readonly dimmed: boolean;
}

export interface CodeGrapherEgoEdge {
  readonly id: string;
  readonly fromId: string;
  readonly toId: string;
  readonly path: string;
  readonly x1: number;
  readonly y1: number;
  readonly x2: number;
  readonly y2: number;
  readonly kind: 'repo-hotspot' | 'hotspot-symbol';
  readonly highlighted: boolean;
}

export interface CodeGrapherEgoGraph {
  readonly available: boolean;
  readonly width: number;
  readonly height: number;
  readonly centerLabel: string;
  readonly selectedFile: string | null;
  readonly selectedHotspot: CodeGrapherHotspotFile | null;
  readonly nodes: readonly CodeGrapherEgoNode[];
  readonly edges: readonly CodeGrapherEgoEdge[];
  readonly connectedSymbols: readonly CodeGrapherSymbol[];
}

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

/** Filters CodeGrapher preview symbols deterministically by optional file path and query. */
export function filterCodeGrapherSymbols(
  symbols: readonly CodeGrapherSymbol[],
  query: string,
  limit = 25,
  filePath?: string | null,
): readonly CodeGrapherSymbol[] {
  const q = query.trim().toLowerCase();
  const scoped = filePath
    ? symbols.filter((sym) => sym.filePath === filePath)
    : symbols;
  if (!q) return scoped.slice(0, limit);
  const out: CodeGrapherSymbol[] = [];
  for (const sym of scoped) {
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

function truncateLabel(value: string, maxLen: number): string {
  return value.length <= maxLen ? value : `${value.slice(0, maxLen - 1)}…`;
}

function basenameOf(path: string): string {
  const idx = path.lastIndexOf('/');
  return idx >= 0 ? path.slice(idx + 1) : path;
}

function cubicEdgePath(x1: number, y1: number, x2: number, y2: number): string {
  const mx = Math.round((x1 + x2) / 2);
  return `M ${x1} ${y1} C ${mx} ${y1}, ${mx} ${y2}, ${x2} ${y2}`;
}

function selectOverviewSymbols(
  symbols: readonly CodeGrapherSymbol[],
  hotspotPaths: readonly string[],
  limit: number,
): readonly CodeGrapherSymbol[] {
  const byFile = new Map<string, CodeGrapherSymbol[]>();
  for (const path of hotspotPaths) {
    byFile.set(path, []);
  }
  for (const sym of symbols) {
    const bucket = byFile.get(sym.filePath);
    if (bucket) bucket.push(sym);
  }
  const picked: CodeGrapherSymbol[] = [];
  let depth = 0;
  while (picked.length < limit) {
    let addedInPass = false;
    for (const path of hotspotPaths) {
      const bucket = byFile.get(path);
      if (bucket && depth < bucket.length) {
        picked.push(bucket[depth]);
        addedInPass = true;
        if (picked.length >= limit) break;
      }
    }
    if (!addedInPass) break;
    depth++;
  }
  return picked;
}

/**
 * Computes a pure, deterministic layered-arc SVG ego-graph connecting the
 * repository root to its top hotspot files (capped at <=8) and connected symbols.
 * Degrades cleanly (`available: false`) when CodeGrapher preview data is empty (I3).
 */
export function buildCodeGrapherEgoGraph(
  preview: CodeGrapherPreview | null | undefined,
  selectedFile?: string | null,
): CodeGrapherEgoGraph {
  const width = 720;
  const height = 336;
  const centerLabel = truncateLabel(
    basenameOf(preview?.repository || 'repository'),
    18,
  );

  if (!preview?.available || preview.hotspotFiles.length === 0) {
    return {
      available: false,
      width,
      height,
      centerLabel,
      selectedFile: null,
      selectedHotspot: null,
      nodes: [],
      edges: [],
      connectedSymbols: [],
    };
  }

  const hotspots = preview.hotspotFiles.slice(0, MAX_EGO_GRAPH_HOTSPOTS);
  const matchedHotspot = selectedFile
    ? (hotspots.find((h) => h.path === selectedFile) ?? null)
    : null;
  const activeFile = matchedHotspot?.path ?? null;

  const centerY = Math.round(height / 2);
  const padY = 34;
  const rootId = 'root';
  const rootWidth = 128;
  const rootHeight = 50;
  const rootX = 14 + rootWidth / 2;
  const rootY = centerY;

  const nodes: CodeGrapherEgoNode[] = [
    {
      id: rootId,
      kind: 'root',
      label: centerLabel,
      sublabel: `${preview.totalFiles}f · ${preview.totalSymbols}s`,
      x: rootX,
      y: rootY,
      boxWidth: rootWidth,
      boxHeight: rootHeight,
      radius: 22,
      symbolCount: preview.totalSymbols,
      selected: activeFile === null,
      dimmed: false,
    },
  ];

  const edges: CodeGrapherEgoEdge[] = [];
  const maxSymbolCount = hotspots.reduce(
    (max, h) => Math.max(max, h.symbolCount),
    0,
  );
  const hotspotWidth = 188;
  const hotspotHeight = 28;
  const hotspotAnchors = new Map<
    string,
    { id: string; rightX: number; y: number }
  >();

  hotspots.forEach((file, index) => {
    const t = hotspots.length === 1 ? 0.5 : index / (hotspots.length - 1);
    const y =
      hotspots.length === 1
        ? centerY
        : Math.round(padY + t * (height - padY * 2));
    const arcBulge = Math.round(Math.sin(t * Math.PI) * 14);
    const leftX = 212 + arcBulge;
    const x = leftX + hotspotWidth / 2;
    const radius = Math.round(
      5 + (maxSymbolCount > 0 ? (file.symbolCount / maxSymbolCount) * 4 : 0),
    );
    const id = `hotspot:${file.path}`;
    const isSelected = activeFile === file.path;

    hotspotAnchors.set(file.path, { id, rightX: leftX + hotspotWidth, y });
    nodes.push({
      id,
      kind: 'hotspot',
      label: truncateLabel(basenameOf(file.path), 18),
      sublabel: `${file.symbolCount} · ${file.language}`,
      fullPath: file.path,
      x,
      y,
      boxWidth: hotspotWidth,
      boxHeight: hotspotHeight,
      radius,
      symbolCount: file.symbolCount,
      language: file.language,
      selected: isSelected,
      dimmed: activeFile !== null && !isSelected,
    });

    const x1 = rootX + rootWidth / 2;
    const x2 = leftX;
    edges.push({
      id: `edge:${rootId}->${id}`,
      fromId: rootId,
      toId: id,
      path: cubicEdgePath(x1, rootY, x2, y),
      x1,
      y1: rootY,
      x2,
      y2: y,
      kind: 'repo-hotspot',
      highlighted: activeFile === null || isSelected,
    });
  });

  const connectedSymbols = activeFile
    ? preview.symbols
        .filter((sym) => sym.filePath === activeFile)
        .slice(0, MAX_EGO_GRAPH_SYMBOLS)
    : selectOverviewSymbols(
        preview.symbols,
        hotspots.map((h) => h.path),
        MAX_EGO_GRAPH_SYMBOLS,
      );

  const symPadY = 44;
  const symWidth = 204;
  const symHeight = 28;
  connectedSymbols.forEach((sym, index) => {
    const t =
      connectedSymbols.length === 1
        ? 0.5
        : index / (connectedSymbols.length - 1);
    const y =
      connectedSymbols.length === 1
        ? centerY
        : Math.round(symPadY + t * (height - symPadY * 2));
    const leftX = 502 - Math.round(Math.sin(t * Math.PI) * 10);
    const x = leftX + symWidth / 2;
    const radius = sym.exported ? 5 : 3;
    const id = `symbol:${sym.filePath}:${sym.qualifiedName}:${sym.line}:${index}`;
    const source = hotspotAnchors.get(sym.filePath);

    nodes.push({
      id,
      kind: 'symbol',
      label: truncateLabel(sym.name, 19),
      sublabel: `${sym.kind}${sym.line > 0 ? `:${sym.line}` : ''}`,
      fullPath: sym.filePath,
      x,
      y,
      boxWidth: symWidth,
      boxHeight: symHeight,
      radius,
      symbolCount: 1,
      exported: sym.exported,
      selected: activeFile !== null && sym.filePath === activeFile,
      dimmed: false,
    });

    if (source) {
      edges.push({
        id: `edge:${source.id}->${id}`,
        fromId: source.id,
        toId: id,
        path: cubicEdgePath(source.rightX, source.y, leftX, y),
        x1: source.rightX,
        y1: source.y,
        x2: leftX,
        y2: y,
        kind: 'hotspot-symbol',
        highlighted: activeFile !== null && sym.filePath === activeFile,
      });
    }
  });

  return {
    available: true,
    width,
    height,
    centerLabel,
    selectedFile: activeFile,
    selectedHotspot: matchedHotspot,
    nodes,
    edges,
    connectedSymbols,
  };
}
