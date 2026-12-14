import { prepare } from './proposal';
import { Inventory, actions, describeDecision } from './inventory';
import { scan, Folder } from './local-scan';
import { personalSpace, renewalItem } from './renewals';

describe('personal portfolio', () => {
  it('reads a merged decision, retains it across sources and blocks ambiguous overwrites', () => {
    const db = new Inventory();
    const path =
      'workspace/org/portfolio/portfolio/websites/$records/alpha.yaml';
    const saved =
      'host: alpha.test\nstate: live\ndecision: {action: Keep for SEO, reason: Retain docs, renewalIntent: Let expire}';
    db.read(path, saved, 'a'.repeat(64));
    db.site('alpha.test', 'data/domains.json');
    const [site] = db.items();
    expect(site).toMatchObject({
      reason: 'Retain docs',
      status: 'live',
      record: {
        decision: { action: 'Keep for SEO', renewalIntent: 'Let expire' },
      },
    });
    const update = { role: 'Owned', intent: 'Keep renewing' } as const;
    expect(prepare(site, update, '42', 'org/portfolio')).toMatchObject({
      key: 'alpha',
      expected: 'a'.repeat(64),
      renewalIntent: 'Keep renewing',
    });
    expect(() => prepare(site, update, '42', 'other/portfolio')).toThrow();
    db.read('other/' + path, saved, 'a'.repeat(64));
    expect(() =>
      prepare(db.items()[0], update, '42', 'org/portfolio'),
    ).toThrow();
  });
  it('reads native resolution evidence and preserves terminal status', () => {
    const db = new Inventory();
    db.read(
      'demo/spec/ideas/test.md',
      '# Idea: Test\n**Status:** Rejected\n\n## Resolution\n\nEnd — No demand\n\n---\n*Footer*',
      'b'.repeat(64),
    );
    const [idea] = db.items();
    expect(idea.reason).toBe('End — No demand');
    expect(() =>
      prepare(
        idea,
        {
          role: 'Owned',
          decision: { action: 'Revisit', reason: 'New signals' },
        },
        '42',
        'org/demo',
      ),
    ).toThrow();
  });

  it('keeps malformed decisions visible but read-only and allows confirmed renamed checkouts', () => {
    const db = new Inventory();
    db.read(
      'folder/portfolio/websites/$records/alpha.yaml',
      'host: alpha.test\nstate: retired\ndecision: {}',
      'a'.repeat(64),
    );
    const [item] = db.items();
    expect(item.phase).toBe('Ended');
    const review = { role: 'Managed', intent: 'Let expire' } as const;
    expect(() => prepare(item, review, '42', 'acme/demo', true)).toThrow(
      /invalid/,
    );
    const fresh = new Inventory();
    fresh.read(
      'folder/portfolio/websites/$records/alpha.yaml',
      'host: alpha.test',
      'b'.repeat(64),
    );
    expect(prepare(fresh.items()[0], review, '42', 'acme/demo', true).key).toBe(
      'alpha',
    );
  });
  it('distinguishes an ended direction, its website and rejected or stale Ideas', () => {
    const db = new Inventory();
    db.read(
      'a/docs/graveyard/README.md',
      '| [One](one.md) | Parked; current direction is dead | 2024-01-02 | No demand |',
    );
    db.read(
      'a/data/domains.json',
      JSON.stringify({
        domains: {
          'ONE.test': {
            expiration_date: '2027-01-23T12:00:00Z',
            emails: ['secret'],
          },
        },
      }),
    );
    db.read(
      'b/data/ecosystem-map.yaml',
      'products: [{id: one, domains: [one.test]}]',
    );
    db.read('a/spec/ideas/test.md', '# Idea: One\n**Status:** Rejected');
    db.read('b/spec/ideas/test.md', '# Idea: One\n**Status:** Stale');
    const items = db.items();
    expect(
      items
        .filter((i) => i.kind === 'Idea')
        .map((i) => i.phase)
        .sort(),
    ).toEqual(['Dormant', 'Ended']);
    expect(items.find((i) => i.kind === 'Direction')).toMatchObject({
      reason: 'No demand',
      dateLabel: 'Parked',
      phase: 'Ended',
    });
    const sites = items.filter((i) => i.kind === 'Website');
    expect(sites).toHaveLength(1);
    expect(sites[0]).toMatchObject({ expiry: '2027-01-23', phase: 'Other' });
    expect(JSON.stringify(items)).not.toContain('secret');
    expect(actions(sites[0])).toContain('Keep for SEO');
    expect(
      describeDecision(sites[0], {
        role: 'Managed',
        decision: { action: 'Keep for SEO', reason: 'Useful docs' },
        intent: 'Let expire',
      }),
    ).toContain('Let expire');

    expect(sites[0].phase).toBe('Other');
  });
  it('keeps archive, maturity and parking independent', () => {
    const db = new Inventory();
    db.read(
      'p/spec/ideas/archived/a.md',
      '# Idea: A\n**Status:** Implemented\n**Archive Note:** Renamed',
    );
    db.read(
      'p/spec/ideas/b.md',
      '# Idea: B\n**Status:** Approved\n**Parked:** true\n**Parked Reason:** Later',
    );
    db.read('p/spec/ideas/seeds/c.md', '---\nstatus: queued\n---\n# C');
    expect(db.items()).toMatchObject([
      { archived: true, reason: 'Renamed', phase: 'Other' },
      { status: 'Parked · Approved', reason: 'Later', phase: 'Dormant' },
      { kind: 'Seed' },
    ]);
  });
  it('only treats explicit lifecycle data as a decision', () => {
    const db = new Inventory();
    db.read(
      'a/data/domains.json',
      '{"domains":{"name.test":{"status":"parked"}}}',
    );
    expect(db.items()[0].phase).toBe('Other');
    db.read(
      'a/portfolio/websites/$records/name.yaml',
      'host: name.test\nstate: parked',
    );
    expect(db.items()[0].phase).toBe('Dormant');
  });
  it('preserves contradictory sources without treating them as proof', () => {
    const db = new Inventory();
    db.read(
      'a/portfolio/websites/$records/x.yaml',
      'domain: x.test\nstate: retired',
    );
    expect(db.items()[0].phase).toBe('Ended');
    db.read(
      'b/portfolio/websites/$records/x.yaml',
      'domain: X.test\nstate: live',
    );
    db.read(
      'a/domains/README.md',
      '| x.test | Live |\n| bad.invalid/path | Dead |',
    );
    db.read('a/specscore.yaml', 'project: [');
    expect(db.items()).toMatchObject([
      { status: 'Conflicting states', phase: 'Other' },
    ]);
    expect(db.skipped).toBe(1);
  });
  it('reads only selected sources, skips oversized files and stops on abort', async () => {
    const read = vi.fn().mockResolvedValue('project: {title: Test}');
    const getFile = vi.fn(async () => ({ size: 22, text: read }));
    const root: Folder = {
      kind: 'directory',
      name: 'test',
      async *values() {
        yield { kind: 'file', name: 'specscore.yaml', getFile };
        yield { kind: 'file', name: 'private.md', getFile };
        yield { kind: 'file', name: '.git', getFile };
        yield {
          kind: 'directory',
          name: 'data',
          async *values() {
            yield {
              kind: 'file',
              name: 'sites.json',
              getFile: async () => ({ size: 1e7, text: read }),
            };
          },
        };
      },
    };
    const c = new AbortController();
    const db = await scan(root, c.signal);
    expect(db.items()).toHaveLength(2);
    expect(db.skipped).toBe(1);
    expect(read).toHaveBeenCalledTimes(1);
    expect(getFile).toHaveBeenCalledTimes(1);
    c.abort();
    await expect(scan(root, c.signal)).rejects.toThrow();
  });
  it('rejects ambiguous personal access and invalid dates, retaining only renewal fields needed for review', () => {
    const mine = { id: 'mine', personal: true };
    expect(
      personalSpace({ spaces: [{ id: 'team', personal: false }, mine] }),
    ).toBe('mine');
    expect(() => personalSpace({ spaces: [mine, mine] })).toThrow();
    expect(() => personalSpace({ spaces: [{ ...mine, id: 'a/b' }] })).toThrow();
    expect(
      renewalItem('a', {
        title: 'Service',
        status: 'active',
        renewalDate: '2027-02-29',
      }),
    ).toBeNull();
    const item = renewalItem('b', {
      title: 'Hosting',
      status: 'active',
      renewalDate: '2028-02-29',
      expiryDate: '2028-03-01',
      autoRenew: false,
      documentID: 'hidden',
    });
    expect(item).toMatchObject({
      date: '2028-02-29',
      expiry: '2028-03-01',
      autoRenew: false,
    });
    expect(JSON.stringify(item)).not.toContain('hidden');
  });
});
