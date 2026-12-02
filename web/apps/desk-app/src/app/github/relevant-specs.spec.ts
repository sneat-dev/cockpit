import { describe, expect, it } from 'vitest';
import {
  resolveRelevantSpecs,
  type RelevantChangedFile,
} from './relevant-specs';

const base = 'b'.repeat(40);
const head = 'a'.repeat(40);
const feature = (name: string) => 'spec/features/' + name + '/README.md';
const checkout = feature('orders/checkout');
const receipt = feature('orders/receipt');
const trace = feature('specscore-source-traceability');

function resolve(
  files: RelevantChangedFile[],
  overrides: Partial<Parameters<typeof resolveRelevantSpecs>[0]> = {},
) {
  return resolveRelevantSpecs({
    owner: 'code-grapher',
    repo: 'codegrapher',
    baseSha: base,
    headSha: head,
    basePaths: new Set([checkout, trace]),
    headPaths: new Set([checkout, receipt, trace]),
    files,
    ...overrides,
  });
}
const modified = (
  filename: string,
  patch: string,
  headContent?: string,
): RelevantChangedFile => ({
  filename,
  status: 'modified',
  patch,
  headContent,
});

describe('Resolve relevant feature specifications at the two selected revisions', () => {
  it('pins changed, added, deleted, and moved artifacts, even without text patches', () => {
    const rows = resolve(
      [
        { filename: checkout, status: 'modified' },
        { filename: receipt, previous_filename: trace, status: 'renamed' },
        { filename: feature('extra'), status: 'added' },
        { filename: feature('gone'), status: 'removed' },
        { filename: feature('absent'), status: 'added' },
      ],
      {
        headPaths: new Set([checkout, receipt, feature('extra')]),
        basePaths: new Set([checkout, trace, feature('gone')]),
      },
    );
    expect(rows.map((r) => [r.path, r.sha, r.reasons[0]])).toEqual([
      [feature('extra'), head, 'Feature added'],
      [feature('gone'), base, 'Feature deleted'],
      [checkout, head, 'Feature changed'],
      [receipt, head, 'Feature moved to this path'],
      [trace, base, 'Feature moved from this path'],
    ]);
    expect(
      resolve([{ filename: checkout, status: 'modified' }], {
        headSha: 'main',
      }),
    ).toEqual([]);
    expect(
      resolve([{ filename: checkout, status: 'removed' }], {
        baseSha: undefined,
      }),
    ).toEqual([]);
  });

  it('matches two real same-repository CodeGrapher directives in one changed file once', () => {
    // code-grapher/codegrapher commit 93e8b5a827d14ef4ac10cd20709af7c708c82c54.
    const canonical =
      'https://specscore.org/github.com/code-grapher/codegrapher/spec/features/specscore-source-traceability';
    const patch = [
      '@@ -9,2 +9,4 @@ import (',
      ' )',
      '+// specscore:verifies ' +
        canonical +
        '#ac:canonical-directive-target-resolves',
      '+// specscore:verifies ' +
        canonical +
        '#ac:non-test-verification-is-not-accepted',
      ' func TestBuild() {',
    ].join('\n');
    expect(resolve([modified('trace/trace_test.go', patch)])).toEqual([
      {
        path: trace,
        kind: 'feature',
        side: 'head',
        sha: head,
        sourcePaths: ['trace/trace_test.go'],
        reasons: ['Reference on an added line'],
      },
    ]);
  });

  it('treats a whole-file reference outside the hunk as file-level evidence and skips patch context without the body', () => {
    const directive =
      '// specscore:implements feature/orders/checkout#REQ:totals';
    const body = [directive, '', 'func Changed() {', '  update()', '}'].join(
      '\n',
    );
    const patch =
      '@@ -3,3 +3,3 @@\n func Changed() {\n-  previous()\n+  update()\n }';
    const file = modified('src/price.go', patch, body);
    expect(
      resolve([
        file,
        modified('src/order.go', '@@ -0,0 +1 @@\n+' + directive),
      ])[0],
    ).toMatchObject({
      path: checkout,
      side: 'head',
      reasons: ['Reference on an added line', 'Referenced by changed file'],
      sourcePaths: ['src/order.go', 'src/price.go'],
    });
    expect(
      resolve([
        modified(
          'src/price.go',
          '@@ -1,2 +1,2 @@\n ' + directive + '\n-old()\n+changed()',
        ),
      ]),
    ).toEqual([]);
  });

  it('selects only the affected rows in a changed feature directory index', () => {
    const index = 'spec/features/README.md';
    const retained = '[Checkout](orders/checkout/README.md)';
    const added = '[Receipt](orders/receipt/README.md)';
    const rows = resolve([
      modified(
        index,
        ['@@ -1 +1,2 @@', ' ' + retained, '+' + added].join('\n'),
        [retained, added].join('\n'),
      ),
    ]);
    expect(rows.map((row) => [row.path, row.reasons])).toEqual([
      [receipt, ['Reference on an added line']],
    ]);
  });

  it('anchors removed Markdown links to the old filename/tree and added links to the new tree', () => {
    const file = {
      filename: 'README.md',
      previous_filename: 'docs/old.md',
      status: 'renamed',
      patch:
        '@@ -1 +1 @@\n-[Old](../spec/features/orders/checkout/README.md#overview)\n+[New](spec/features/orders/receipt/)',
    };
    expect(
      resolve([file]).map((r) => [r.path, r.side, r.sourcePaths, r.reasons]),
    ).toEqual([
      [checkout, 'base', ['docs/old.md'], ['Reference on a removed line']],
      [receipt, 'head', ['README.md'], ['Reference on an added line']],
    ]);
  });

  it('recognizes only resolved same-repository, same-pin links and valid source annotations', () => {
    expect(
      resolve([
        modified(
          'README.md',
          [
            '@@ -1,2 +1,3 @@',
            ' ~~~md',
            '+[example](/' + checkout + ')',
            ' ~~~',
          ].join('\n'),
        ),
      ]),
    ).toEqual([]);
    const lines = [
      '// specscore:implements feature/orders/checkout#ac:wrong-kind',
      'const sample = "// specscore:feature/orders/checkout";',
      '// specscore:feature/orders/missing',
      '// specscore:references https://specscore.org/github.com/other/codegrapher/spec/features/orders/checkout',
      '// specscore:references https://specscore.org.evil/github.com/code-grapher/codegrapher/spec/features/orders/checkout',
      '// specscore:feature/../orders/checkout',
    ];
    const md = [
      '[escape](../../spec/features/orders/checkout/README.md)',
      '[other](https://github.com/other/codegrapher/blob/' +
        head +
        '/' +
        receipt +
        ')',
      '[mutable](https://github.com/code-grapher/codegrapher/blob/main/' +
        receipt +
        ')',
      '[wrong SHA](https://github.com/code-grapher/codegrapher/blob/' +
        base +
        '/' +
        receipt +
        ')',
      '[spoof](//other.com/spec/features/orders/checkout/README.md)',
      '`[inline example](/' + checkout + ')`',
      '```md',
      '[sample](/' + checkout + ')',
      '```',
    ];
    expect(
      resolve([
        modified('x.go', '', lines.join('\n')),
        modified('README.md', '', md.join('\n')),
      ]),
    ).toEqual([]);
    md.push(
      '[pinned](https://github.com/code-grapher/codegrapher/blob/' +
        head +
        '/' +
        receipt +
        ')',
    );
    expect(
      resolve([modified('README.md', '', md.join('\n'))]).map((r) => r.path),
    ).toEqual([receipt]);
  });

  it('resolves upstream source identifiers in a validated fork PR only when the target exists at the matching pin', () => {
    const old =
      '// specscore:references https://specscore.org/github.com/upstream/codegrapher/spec/features/orders/checkout';
    expect(
      resolve([modified('x.go', '@@ -1 +1 @@\n-' + old + '\n+' + old)], {
        baseOwner: 'upstream',
        baseRepo: 'codegrapher',
      }).map((r) => [r.path, r.side]),
    ).toEqual([
      [checkout, 'head'],
      [checkout, 'base'],
    ]);
  });
  it('classifies conventional SpecScore idea, plan and decision paths while excluding indexes and review attachments', () => {
    const idea = 'spec/ideas/blast-radius.md',
      archived = 'spec/ideas/archived/blast-radius.md';
    const flat = 'spec/plans/adoption.md',
      nested = 'spec/plans/pricing/adoption/README.md',
      decision = 'spec/decisions/keep-receipts.md';
    const indexes = [
      'spec/ideas/README.md',
      'spec/ideas/archived/README.md',
      'spec/features/README.md',
      'spec/plans/README.md',
      'spec/plans/archived/README.md',
      'spec/decisions/archived/README.md',
      'spec/plans/adoption/_implementation_reviews/README.md',
    ];
    const rows = resolve(
      [
        { filename: archived, previous_filename: idea, status: 'renamed' },
        { filename: flat, status: 'removed' },
        ...[nested, decision, ...indexes].map((filename) => ({
          filename,
          status: 'added',
        })),
      ],
      {
        headPaths: new Set([archived, nested, decision, ...indexes]),
        basePaths: new Set([idea, flat]),
      },
    );
    expect(rows.map((r) => [r.path, r.kind, r.side])).toEqual([
      [decision, 'decision', 'head'],
      [archived, 'idea', 'head'],
      [idea, 'idea', 'base'],
      [flat, 'plan', 'base'],
      [nested, 'plan', 'head'],
    ]);
  });
});
