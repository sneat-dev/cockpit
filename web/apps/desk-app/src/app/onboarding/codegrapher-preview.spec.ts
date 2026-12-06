import {
  MAX_EGO_GRAPH_HOTSPOTS,
  MAX_EGO_GRAPH_SYMBOLS,
  buildCodeGrapherEgoGraph,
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
    expect(
      filterCodeGrapherSymbols(
        preview.symbols,
        '',
        25,
        'internal/engine/graph.go',
      ).map((s) => s.name),
    ).toEqual(['BuildGraph', 'parseHelper']);
  });

  it('builds a deterministic layered-arc SVG ego-graph capped at <=8 hotspot nodes', () => {
    const preview = buildCodeGrapherPreview(
      'code-grapher/codegrapher',
      SAMPLE_FILES_INGR,
      SAMPLE_NODES_INGR,
    );

    const overview = buildCodeGrapherEgoGraph(preview);
    expect(overview.available).toBe(true);
    expect(overview.selectedFile).toBeNull();
    expect(overview.centerLabel).toBe('codegrapher');

    const rootNodes = overview.nodes.filter((n) => n.kind === 'root');
    const hotspotNodes = overview.nodes.filter((n) => n.kind === 'hotspot');
    const symbolNodes = overview.nodes.filter((n) => n.kind === 'symbol');
    expect(rootNodes).toHaveLength(1);
    expect(hotspotNodes).toHaveLength(3);
    expect(symbolNodes.length).toBeGreaterThan(0);
    expect(symbolNodes.length).toBeLessThanOrEqual(MAX_EGO_GRAPH_SYMBOLS);

    // Coordinates are deterministic and stay within the SVG viewBox bounds.
    const secondRun = buildCodeGrapherEgoGraph(preview);
    expect(secondRun).toEqual(overview);
    for (const node of overview.nodes) {
      expect(node.x - node.boxWidth / 2).toBeGreaterThanOrEqual(0);
      expect(node.x + node.boxWidth / 2).toBeLessThanOrEqual(overview.width);
      expect(node.y - node.boxHeight / 2).toBeGreaterThanOrEqual(0);
      expect(node.y + node.boxHeight / 2).toBeLessThanOrEqual(overview.height);
    }

    // Even with >8 hotspot files supplied, the ego-graph caps cleanly at <=8.
    const manyHotspots = Array.from({ length: 12 }, (_, idx) => ({
      path: `pkg/mod_${idx}/file.go`,
      language: 'go',
      symbolCount: 20 - idx,
      sizeBytes: 1000,
    }));
    const capped = buildCodeGrapherEgoGraph({
      ...preview,
      hotspotFiles: manyHotspots,
    });
    expect(capped.nodes.filter((n) => n.kind === 'hotspot')).toHaveLength(
      MAX_EGO_GRAPH_HOTSPOTS,
    );
  });

  it('highlights selected hotspot, dims siblings, and scopes connected symbols', () => {
    const preview = buildCodeGrapherPreview(
      'code-grapher/codegrapher',
      SAMPLE_FILES_INGR,
      SAMPLE_NODES_INGR,
    );

    const focused = buildCodeGrapherEgoGraph(
      preview,
      'internal/engine/graph.go',
    );
    expect(focused.selectedFile).toBe('internal/engine/graph.go');
    expect(focused.selectedHotspot?.path).toBe('internal/engine/graph.go');
    expect(focused.connectedSymbols.map((s) => s.name)).toEqual([
      'BuildGraph',
      'parseHelper',
    ]);

    const hotspots = focused.nodes.filter((n) => n.kind === 'hotspot');
    const selected = hotspots.find(
      (n) => n.fullPath === 'internal/engine/graph.go',
    );
    const sibling = hotspots.find((n) => n.fullPath === 'web/app.ts');
    expect(selected?.selected).toBe(true);
    expect(selected?.dimmed).toBe(false);
    expect(sibling?.selected).toBe(false);
    expect(sibling?.dimmed).toBe(true);

    const symbolEdges = focused.edges.filter(
      (e) => e.kind === 'hotspot-symbol',
    );
    expect(symbolEdges).toHaveLength(2);
    expect(symbolEdges.every((e) => e.highlighted)).toBe(true);

    // Unknown selectedFile degrades cleanly to overview mode.
    const unknown = buildCodeGrapherEgoGraph(preview, 'does/not/exist.ts');
    expect(unknown.selectedFile).toBeNull();
    expect(unknown.selectedHotspot).toBeNull();
  });

  it('degrades ego-graph cleanly for empty or unavailable previews (I3)', () => {
    const emptyPreview = buildCodeGrapherPreview('acme/plain-repo');
    const emptyGraph = buildCodeGrapherEgoGraph(emptyPreview);
    expect(emptyGraph.available).toBe(false);
    expect(emptyGraph.nodes).toEqual([]);
    expect(emptyGraph.edges).toEqual([]);
    expect(emptyGraph.connectedSymbols).toEqual([]);

    expect(buildCodeGrapherEgoGraph(null).available).toBe(false);
    expect(buildCodeGrapherEgoGraph(undefined).available).toBe(false);
  });
});
