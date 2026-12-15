import { Inventory } from './inventory';
import { PortfolioFocus } from './focus';
import { focusItems } from './decision';
import { signal } from '@angular/core';

describe('In focus', () => {
  it('isolates portfolios with identical keys and orders related work by explicit links only', () => {
    const db = new Inventory();
    for (const name of ['a', 'b']) {
      const base = 'work/org/' + name + '/portfolio/';
      db.read(
        base + 'focus.yaml',
        'items: [product/site, project/other]',
        'a'.repeat(64),
      );
      db.read(
        base + 'products/$records/site.yaml',
        'name: Example\nwebsites: [{id: web}]\nprojects: [docs]',
      );
      db.read(
        base + 'projects/$records/docs.yaml',
        'repository: org/docs\npath: specscore.yaml',
      );
      db.read(
        base + 'projects/$records/other.yaml',
        'repository: org/other\npath: specscore.yaml',
      );
    }
    db.read(
      'work/org/a/portfolio/websites/$records/web.yaml',
      'host: alpha.test',
    );
    const items = db.items();
    const id = signal<string | undefined>(undefined);
    const f = new PortfolioFocus(() => items, id);
    f.load(db);
    expect(f.root()).toBe('');
    f.select('work/org/a');
    const website = items.find((i) => i.kind === 'Website');
    const docs = f.options().get('project/docs');
    if (!website || !docs) throw new Error('Missing focus fixture');
    expect(website.unlinked).toBeFalsy();
    expect(f.options().get('project/other')?.unlinked).toBe(true);
    expect(f.linkedPriority(website)).toBe(1);
    expect(f.linkedPriority(docs)).toBe(1);
    f.move(1, 0);
    expect(f.linkedPriority(website)).toBe(2);
    expect(f.dirty()).toBe(true);
    f.destination.set('org/a');
    f.reviewing.set(true);
    expect(f.proposal().change).toBeUndefined();
    id.set('12');
    expect(f.proposal().change?.items).toEqual([
      'project/other',
      'product/site',
    ]);
    f.select('work/org/b');
    expect(f.linkedPriority(website)).toBeUndefined();
    expect(f.dirty()).toBe(false);
    f.select('work/org/a');
    expect(f.dirty()).toBe(true);
    f.load();
    expect(f.order()).toEqual([]);
    expect(f.proposal().change).toBeUndefined();
  });
  it('keeps a config with conflicting folder coordinates separate', () => {
    const db = new Inventory();
    db.read(
      'pilot/portfolio/projects/$records/docs.yaml',
      'repository: org/docs\npath: specscore.yaml',
    );
    for (const folder of ['work/wrong/docs', 'work/org/other']) {
      db.read(
        folder + '/specscore.yaml',
        'project: {title: Docs, host: github.com, org: org, repo: docs}',
      );
      expect(db.items().find((i) => i.catalog)?.context).toBe('project/docs');
    }
    expect(db.items()).toHaveLength(3);
  });
  it('joins only unambiguous GitHub config identities to curated projects', () => {
    const db = new Inventory();
    db.read(
      'pilot/portfolio/projects/$records/docs.yaml',
      'repository: org/docs\npath: specscore.yaml',
    );
    db.read(
      'other/docs/specscore.yaml',
      'project: {title: Docs, host: github.com, org: other, repo: docs}',
    );
    db.read(
      'org/docs/specscore.yaml',
      'project: {title: Docs, host: github.com, org: org, repo: docs}',
    );
    expect(db.items()).toHaveLength(2);
    expect(db.items().find((i) => i.catalog)?.context).toContain(
      'org/docs/specscore.yaml',
    );
    db.read(
      'second/portfolio/projects/$records/docs.yaml',
      'repository: org/docs\npath: specscore.yaml',
    );
    expect(db.items()).toHaveLength(4);
  });
  it('keeps invalid orders read-only, protects incomplete references and caps the list', () => {
    const db = new Inventory();
    db.read('repo/portfolio/focus.yaml', 'items: [product/a, product/a]');
    db.read('repo/portfolio/products/$records/a.yaml', 'name: Alpha');
    const f = new PortfolioFocus(
      () => db.items(),
      () => '12',
    );
    f.load(db);
    expect(f.selected()?.invalid).toBe(true);
    f.adding.set('product/a');
    f.add();
    expect(f.dirty()).toBe(false);
    db.read(
      'repo/portfolio/focus.yaml',
      'items: [product/missing, product/a]',
      'b'.repeat(64),
    );
    f.load(db);
    f.move(0, 1);
    f.reviewing.set(true);
    f.destination.set('owner/repo');
    expect(f.proposal().error).toMatch(/missing/);
    expect(() =>
      focusItems({
        items: Array.from({ length: 101 }, (_, i) => 'product/p' + i),
      }),
    ).toThrow();
  });
});
