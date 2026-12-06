import {
  buildCodeGrapherPreview,
  filterCodeGrapherSymbols,
  findCodeGrapherFiles,
  parseIngrRecords,
} from './codegrapher-preview';

const SAMPLE_FILES_INGR = [
  '# INGR.io | files: $ID, content_hash, language, size:int, node_count:int, errors',
  '"cmd/main.go"',
  '"hash1"',
  '"go"',
  '1080',
  '5',
  'null',
  '"internal/engine/graph.go"',
  '"hash2"',
  '"go"',
  '8420',
  '24',
  'null',
  '"web/app.ts"',
  '"hash3"',
  '"typescript"',
  '2200',
  '12',
  'null',
].join('\n');

const SAMPLE_NODES_INGR = [
  '# INGR.io | nodes: $ID, kind, name, qualified_name, file_path, language, start_line:int, is_exported:bool',
  '"fn:1"',
  '"function"',
  '"BuildGraph"',
  '"engine.BuildGraph"',
  '"internal/engine/graph.go"',
  '"go"',
  '42',
  'true',
  '"fn:2"',
  '"function"',
  '"parseHelper"',
  '"engine.parseHelper"',
  '"internal/engine/graph.go"',
  '"go"',
  '90',
  'false',
  '"cls:3"',
  '"class"',
  '"GraphStore"',
  '"GraphStore"',
  '"web/app.ts"',
  '"typescript"',
  '10',
  'true',
].join('\n');

describe('CodeGrapher onboarding preview (Effort 006)', () => {
  it('locates preferred and fallback INGR artifact paths deterministically', () => {
    expect(
      findCodeGrapherFiles([
        'README.md',
        'codegraph/files/files.ingr',
        'codegraph/nodes/nodes.ingr',
      ]),
    ).toEqual({
      filesPath: 'codegraph/files/files.ingr',
      nodesPath: 'codegraph/nodes/nodes.ingr',
    });

    expect(
      findCodeGrapherFiles(['.codegraph/nodes.ingr', 'src/index.ts']),
    ).toEqual({
      filesPath: undefined,
      nodesPath: '.codegraph/nodes.ingr',
    });

    expect(findCodeGrapherFiles(['README.md', 'package.json'])).toEqual({
      filesPath: undefined,
      nodesPath: undefined,
    });
  });

  it('parses INGR records cleanly and respects record bounds', () => {
    const parsed = parseIngrRecords(SAMPLE_FILES_INGR, 2);
    expect(parsed).not.toBeNull();
    expect(parsed?.table).toBe('files');
    expect(parsed?.rows).toHaveLength(2);
    expect(parsed?.truncated).toBe(true);
    expect(parsed?.rows[1]?.['id']).toBe('internal/engine/graph.go');
    expect(parsed?.rows[1]?.['node_count']).toBe(24);

    expect(parseIngrRecords('')).toBeNull();
    expect(parseIngrRecords('not an ingr file')).toBeNull();
  });

  it('computes file hotspots, language stats, kind breakdowns, and exported-first symbols', () => {
    const preview = buildCodeGrapherPreview(
      'code-grapher/codegrapher',
      SAMPLE_FILES_INGR,
      SAMPLE_NODES_INGR,
    );

    expect(preview.available).toBe(true);
    expect(preview.totalFiles).toBe(3);
    expect(preview.totalSymbols).toBe(3);
    expect(preview.languages[0]).toEqual({ language: 'go', files: 2 });
    expect(preview.kindCounts[0]).toEqual({ kind: 'function', count: 2 });
    expect(preview.hotspotFiles[0]).toMatchObject({
      path: 'internal/engine/graph.go',
      symbolCount: 24,
    });
    // Exported symbols appear before unexported symbols.
    expect(preview.symbols.map((s) => s.name)).toEqual([
      'BuildGraph',
      'GraphStore',
      'parseHelper',
    ]);
  });

  it('degrades gracefully when CodeGrapher artifacts are absent (I3)', () => {
    const empty = buildCodeGrapherPreview('acme/plain-repo');
    expect(empty.available).toBe(false);
    expect(empty.totalFiles).toBe(0);
    expect(empty.totalSymbols).toBe(0);
    expect(empty.hotspotFiles).toEqual([]);
    expect(empty.symbols).toEqual([]);
  });

  it('filters symbols case-insensitively by name, file path, or kind', () => {
    const preview = buildCodeGrapherPreview(
      'code-grapher/codegrapher',
      SAMPLE_FILES_INGR,
      SAMPLE_NODES_INGR,
    );
    expect(
      filterCodeGrapherSymbols(preview.symbols, 'graphstore').map((s) => s.name),
    ).toEqual(['GraphStore']);
    expect(
      filterCodeGrapherSymbols(preview.symbols, 'internal/engine').map(
        (s) => s.name,
      ),
    ).toEqual(['BuildGraph', 'parseHelper']);
    expect(
      filterCodeGrapherSymbols(preview.symbols, 'class').map((s) => s.name),
    ).toEqual(['GraphStore']);
  });
});
