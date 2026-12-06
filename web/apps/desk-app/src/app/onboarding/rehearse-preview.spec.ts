import {
  buildRehearsePreview,
  findRehearseScenarioFiles,
  parseRehearseScenario,
} from './rehearse-preview';

const SAMPLE_SCENARIO = `# Verify SpecsCore Effort Lint

**Verifies:** \`effort#ac:acyclic\`, \`effort#ac:explicit-completion\`
**Expect:** pass

\`\`\`bash
specscore spec lint
\`\`\`

\`\`\`sql
SELECT 1;
\`\`\`
`;

const NEGATIVE_SCENARIO = `# Reject Cyclic Parent

**Verifies:** effort#ac:acyclic
**Expect:** fail

\`\`\`bash
specscore spec lint
\`\`\`
`;

describe('Rehearse read-only acceptance preview (Effort 007 / IG-4)', () => {
  it('selects bounded _tests/*.md scenario paths deterministically', () => {
    expect(
      findRehearseScenarioFiles([
        'spec/features/b/_tests/two.md',
        'spec/features/a/_tests/one.md',
        'spec/features/a/README.md',
      ]),
    ).toEqual([
      'spec/features/a/_tests/one.md',
      'spec/features/b/_tests/two.md',
    ]);
    expect(findRehearseScenarioFiles(['README.md'])).toEqual([]);
  });

  it('extracts title, verified AC IDs, expected outcome, and executable step blocks', () => {
    const parsed = parseRehearseScenario(
      'spec/features/effort/_tests/lint.md',
      SAMPLE_SCENARIO,
    );
    expect(parsed).toEqual({
      path: 'spec/features/effort/_tests/lint.md',
      title: 'Verify SpecsCore Effort Lint',
      verifies: ['effort#ac:acyclic', 'effort#ac:explicit-completion'],
      expect: 'pass',
      stepCount: 2,
      stepKinds: ['bash', 'sql'],
    });

    const neg = parseRehearseScenario(
      'spec/features/effort/_tests/cycle.md',
      NEGATIVE_SCENARIO,
    );
    expect(neg.expect).toBe('fail');
    expect(neg.stepCount).toBe(1);
  });

  it('aggregates unique verified criteria and degrades cleanly when absent (I3)', () => {
    const preview = buildRehearsePreview('specscore/specscore-cli', [
      { path: 'spec/features/effort/_tests/lint.md', markdown: SAMPLE_SCENARIO },
      { path: 'spec/features/effort/_tests/cycle.md', markdown: NEGATIVE_SCENARIO },
    ]);
    expect(preview.available).toBe(true);
    expect(preview.scenarioCount).toBe(2);
    expect(preview.verifiedCriteria).toEqual([
      'effort#ac:acyclic',
      'effort#ac:explicit-completion',
    ]);

    expect(buildRehearsePreview('acme/plain', []).available).toBe(false);
  });
});
