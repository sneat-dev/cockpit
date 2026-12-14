import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  mkdtempSync,
  mkdirSync,
  writeFileSync,
  readFileSync,
  rmSync,
  realpathSync,
  symlinkSync,
} from 'node:fs';
import { join } from 'node:path';
import { tmpdir } from 'node:os';
import { parse, stringify } from 'yaml';
import { shell, review, checkEnvironment } from './portfolio-review.mjs';
import { sha, stageDecision } from './lifecycle.mjs';
import {
  target,
  checkProposal,
} from '../apps/cockpit-app/src/app/portfolio/decision.ts';

test('accepts inherited authentication policy and refuses destination overrides', () => {
  const env = {
    GIT_CONFIG_COUNT: '2',
    GIT_CONFIG_KEY_0: 'credential.https://github.com.helper',
    GIT_CONFIG_KEY_1: 'http.followRedirects',
    GIT_CONFIG_VALUE_0: '',
    GIT_CONFIG_VALUE_1: 'false',
  };
  checkEnvironment(env);
  for (const blocked of [
    { GIT_CONFIG_KEY_0: 'remote.origin.pushurl' },
    { GIT_WORK_TREE: 'elsewhere' },
    { GH_REPO: 'other/repo' },
    { GIT_DIR: 'elsewhere' },
  ])
    assert.throws(() => checkEnvironment({ ...env, ...blocked }), /override/);
});
const site = {
  githubId: '42',
  repository: 'acme/demo',
  kind: 'Website',
  key: 'example.test',
  host: 'example.test',
  expected: null,
  action: 'Keep for SEO',
  reason: 'Useful tutorial',
  renewalIntent: 'Let expire',
};
function fixture(t) {
  const root = realpathSync(mkdtempSync(join(tmpdir(), 'portfolio-test-')));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  const run = shell(root);
  const git = (...args) => run('git', ...args);
  git('init', '-q', '-b', 'main');
  git('remote', 'add', 'origin', 'https://github.com/acme/demo.git');
  git('config', 'user.name', 'Local test');
  git('config', 'user.email', 'fixture@example.test');
  git('commit', '--allow-empty', '-qm', 'Initial');
  return {
    root,
    run,
    git,
    read: (p) => readFileSync(join(root, target(p)), 'utf8'),
  };
}
test('uses native SpecsCore transitions, preserves history and updates indexes', (t) => {
  const { root, run, git, read } = fixture(t);
  run('specscore', 'init', '--no-telemetry');
  run(
    'specscore',
    'idea',
    'new',
    'demo',
    '--title',
    'Demo',
    '--owner',
    'example',
    '--no-telemetry',
  );
  git('add', '.');
  git('commit', '-qm', 'Idea');
  const p = {
    githubId: '42',
    repository: 'acme/demo',
    kind: 'Idea',
    key: 'demo',
    reason: 'Useful feedback',
  };
  for (const action of ['Park', 'Revisit', 'End']) {
    const request = { ...p, action, expected: sha(read(p)) };
    stageDecision(root, request, run);
    assert.match(
      read(p),
      action === 'Park'
        ? /Parked Reason:\*\* Useful feedback/
        : new RegExp(action + ' — Useful feedback'),
    );
    assert.throws(() => stageDecision(root, request, run), /Source changed/);
    git('commit', '-qm', action);
  }
  assert.match(read(p), /Revisit — Useful feedback/);
  assert.match(read(p), /Status:\*\* Rejected/);
  assert.match(
    readFileSync(join(root, 'spec/ideas/README.md'), 'utf8'),
    /Rejected/,
  );
  assert.throws(
    () =>
      stageDecision(
        root,
        { ...p, action: 'Revisit', expected: sha(read(p)) },
        run,
      ),
    /transition/,
  );
});
test('keeps state, purpose and renewal independent, preserves existing records', (t) => {
  const { root, run, git, read } = fixture(t);
  stageDecision(root, site, run);
  assert.deepEqual(parse(read(site)), {
    host: site.host,
    decision: {
      action: site.action,
      reason: site.reason,
      renewalIntent: site.renewalIntent,
    },
  });
  git('commit', '-qm', 'Site');
  writeFileSync(
    join(root, target(site)),
    read(site) + 'state: live\naliases: [www.example.test]\n',
  );
  git('commit', '-qam', 'Live');
  stageDecision(
    root,
    {
      ...site,
      expected: sha(read(site)),
      action: undefined,
      reason: undefined,
      renewalIntent: 'Keep renewing',
    },
    run,
  );
  const updated = parse(read(site));
  assert.equal(updated.state, 'live');
  assert.equal(updated.decision.action, site.action);
  assert.equal(updated.decision.renewalIntent, 'Keep renewing');
  assert.deepEqual(updated.aliases, ['www.example.test']);
  assert.throws(() => stageDecision(root, site, run), /Source changed/);
});
test('extends existing definitions without replacing them and compares normalized source text', (t) => {
  const { root, run, read, git } = fixture(t);
  stageDecision(root, site, run);
  const file = join(root, 'portfolio/websites/.collection/definition.yaml');
  const definition = parse(readFileSync(file, 'utf8'));
  delete definition.columns.decision;
  definition.columns.extra = { type: 'string' };
  writeFileSync(file, stringify(definition));
  const normalized = read(site);
  writeFileSync(
    join(root, target(site)),
    '\uFEFF' + normalized.replaceAll('\n', '\r\n'),
  );
  git('commit', '-qam', 'Existing setup');
  stageDecision(
    root,
    { ...site, expected: sha(normalized), renewalIntent: 'Keep renewing' },
    run,
  );
  assert.deepEqual(parse(readFileSync(file, 'utf8')).columns, {
    ...definition.columns,
    decision: { type: 'any' },
  });
  definition.columns.decision = { type: 'int' };
  writeFileSync(file, stringify(definition));
  assert.throws(
    () =>
      stageDecision(
        root,
        { ...site, expected: sha(read(site).replace(/^\uFEFF/, '')) },
        run,
      ),
    /Incompatible/,
  );
});
test('rejects injected data, unsafe paths and symlink targets', (t) => {
  const { root, run } = fixture(t);
  for (const bad of [
    { repository: '../repo' },
    { githubId: null },
    { key: '../../dir' },
    { kind: 'Renewal' },
    { reason: 'note\n# heading' },
    { action: 'Publish' },
    { expiry: 'provider data' },
  ])
    assert.throws(() => checkProposal({ ...site, ...bad }));
  symlinkSync(root, join(root, 'portfolio'));
  assert.throws(() => stageDecision(root, site, run), /ordinary/);
});
function mock(t) {
  const { root, run, git } = fixture(t);
  const s = {
    id: 42,
    head: git('rev-parse', 'HEAD'),
    visibility: 'private',
    write: true,
    prs: [],
    pushes: 0,
    log: [],
  };
  const api = (path) => {
    if (path === 'repos/acme/core')
      return { id: 34, full_name: 'acme/core', visibility: 'private' };
    if (path === 'repos/acme/core/contents/specscore.yaml')
      return { type: 'file' };
    if (path === 'user') return { id: s.id, login: 'alice' };
    if (path.includes('/pulls?')) return s.prs;
    if (path.includes('/git/matching-refs/')) return s.branchExists ? [{}] : [];
    if (path.includes('/branches/')) return { commit: { sha: s.head } };
    return {
      full_name: site.repository,
      id: 9,
      permissions: { push: s.write },
      visibility: s.visibility,
      default_branch: 'main',
    };
  };
  const execute =
    () =>
    (cmd, ...args) => {
      if (cmd === 'gh') return JSON.stringify(api(args.at(-1)));
      if (cmd === 'git' && args[1] === '--git-common-dir')
        return 'fixture-main';
      if (cmd !== 'wb') return run(cmd, ...args);
      if (args[0] === 'worktree') {
        s.branch = args[args.indexOf('--branch') + 1];
        git('switch', '-qc', s.branch);
        // Match WB's anchored exclusion in the common Git directory.
        writeFileSync(join(root, '.git/info/exclude'), '/.worktree.md\n', {
          flag: 'a',
        });
        writeFileSync(
          join(root, '.worktree.md'),
          '---\n' +
            stringify({
              kind: 'worktree',
              writable: true,
              repository: site.repository,
              checkout_path: root,
            }) +
            '---\n',
        );
        return JSON.stringify([{ worktree_dir: root }]);
      }
      if (args[0] === 'git') return git(...args.slice(1));
      assert.equal(args[0], 'pr');
      assert.ok(args.includes('--draft'));
      assert.ok(!args.includes('--land'));
      s.pushes++;
      s.prs.push({
        head: { ref: s.branch, repo: { id: 9 }, sha: git('rev-parse', 'HEAD') },
        base: { ref: 'main' },
        number: 8,
        state: 'open',
      });
      throw Error('lost response');
    };
  return Object.assign(s, {
    go: (confirm, proposal = site) =>
      review(proposal, confirm, execute, (line) => s.log.push(line)),
    root,
  });
}
test('requires a matching GitHub login and permission, stops on drift and cancellation', async (t) => {
  for (const change of [
    { id: 9 },
    { write: false },
    { head: 'a'.repeat(40) },
    { visibility: 'public' },
  ]) {
    const s = mock(t);
    await assert.rejects(
      s.go(async (_, word) => {
        if (word !== 'prepare') Object.assign(s, change);
        return true;
      }),
    );
    assert.equal(s.pushes, 0);
  }
  const s = mock(t);
  await s.go(async (_, word) => word === 'prepare');
  assert.equal(s.pushes, 0);
  assert.match(s.log.join('\n'), /\+.*Let expire/);
});
test('saves only the ordered focus file, checks references and rejects stale or malformed requests', (t) => {
  const { root, run, read, git } = fixture(t);
  for (const [kind, id] of [
    ['products', 'alpha'],
    ['projects', 'beta'],
  ]) {
    const dir = join(root, 'portfolio', kind, '$records');
    mkdirSync(dir, { recursive: true });
    writeFileSync(
      join(dir, id + '.yaml'),
      kind === 'products'
        ? 'name: Alpha'
        : 'repository: acme/demo\npath: specscore.yaml',
    );
  }
  git('add', 'portfolio');
  git('commit', '-qm', 'Portfolio');
  const p = {
    kind: 'Focus',
    githubId: '42',
    repository: 'acme/demo',
    key: 'focus',
    expected: null,
    items: ['product/alpha', 'project/beta'],
  };
  for (const items of [
    ['product/alpha', 'product/alpha'],
    ['product/../foo'],
    ['product/missing'],
  ])
    assert.throws(() => stageDecision(root, { ...p, items }, run));
  stageDecision(root, p, run);
  assert.equal(git('diff', '--cached', '--name-only'), 'portfolio/focus.yaml');
  git('commit', '-qm', 'Order');
  assert.throws(() => stageDecision(root, p, run), /Source changed/);
  const items = [...p.items].reverse();
  stageDecision(root, { ...p, items, expected: sha(read(p)) }, run);
  assert.deepEqual(parse(read(p)), { items });
  assert.equal(git('diff', '--cached', '--name-only'), 'portfolio/focus.yaml');
});
test('blocks a branch without a PR before local preparation', async (t) => {
  const s = mock(t);
  s.branchExists = true;
  await assert.rejects(
    s.go(async () => assert.fail('unexpected prepare')),
    /branch already exists/,
  );
  assert.equal(s.pushes, 0);
});
test('refuses empty decisions and unexpected untracked files before review', (t) => {
  const { root, run, git, read } = fixture(t);
  stageDecision(root, site, run);
  git('commit', '-qm', 'Reviewed site');
  const existing = { ...site, expected: sha(read(site)) };
  assert.throws(() => stageDecision(root, existing, run), /No matching change/);
  writeFileSync(join(root, 'unexpected'), 'unrelated');
  assert.throws(
    () =>
      stageDecision(root, { ...existing, renewalIntent: 'Keep renewing' }, run),
    /Untracked/,
  );
});
test('fails closed if the reviewed tree changes', async (t) => {
  const s = mock(t);
  await assert.rejects(
    s.go(async (_, word) => {
      if (word !== 'prepare')
        writeFileSync(join(s.root, target(site)), 'changed');
      return true;
    }),
    /reviewed files/,
  );
  assert.equal(s.pushes, 0);
});
test('recovers the exact pending request without resubmitting after a lost response', async (t) => {
  const s = mock(t);
  await s.go(async () => true);
  await s.go(async () => assert.fail('duplicate confirmation'));
  assert.equal(s.pushes, 1);
  assert.match(s.log.at(-1), /open.*acme\/demo\/pull\/8/);
});

const project = {
  kind: 'Project',
  repository: 'acme/demo',
  repositoryId: '9',
  linkedRepository: 'acme/core',
  key: 'acme--core',
  expected: null,
  githubId: '42',
};
test('links one project while preserving its root, other links and unrelated fields', (t) => {
  const { root, run, read, git } = fixture(t);
  stageDecision(root, project, run);
  assert.deepEqual(parse(read(project)), {
    repository: 'acme/core',
    path: 'specscore.yaml',
  });
  git('commit', '-qm', 'Project');
  const link = {
    ...project,
    linkedRepository: 'acme/cli',
    expected: sha(read(project)),
  };
  stageDecision(root, link, run);
  assert.equal(git('diff', '--cached', '--name-only'), target(link));
  git('commit', '-qm', 'Link');
  assert.throws(() => stageDecision(root, link, run), /Source changed/);
  const next = { ...link, expected: sha(read(link)) };
  assert.throws(() => stageDecision(root, next, run), /Already assigned/);
  assert.throws(
    () => stageDecision(root, { ...next, linkedRepository: 'acme/core' }, run),
    /Already assigned/,
  );
  for (const linkedRepository of [
    '../foo',
    'acme/a/b',
    'acme/.',
    'acme/name.git',
    'acme/..',
    'ACME/CLI',
    null,
  ])
    assert.throws(() => checkProposal({ ...next, linkedRepository }));
  writeFileSync(join(root, target(link)), read(link) + 'note: keep\n');
  git('commit', '-qam', 'Additional metadata');
  stageDecision(
    root,
    { ...link, linkedRepository: 'acme/api', expected: sha(read(link)) },
    run,
  );
  assert.deepEqual(parse(read(link)), {
    repository: 'acme/core',
    path: 'specscore.yaml',
    repositories: ['acme/cli', 'acme/api'],
    note: 'keep',
  });
});
test('checks portfolio identity and prevents a private name in a public portfolio', async (t) => {
  const s = mock(t);
  await assert.rejects(
    s.go(async () => true, { ...project, repositoryId: '10' }),
    /repository changed/,
  );
  s.visibility = 'public';
  await assert.rejects(
    s.go(async () => true, project),
    /private portfolio/,
  );
  assert.equal(s.pushes, 0);
  s.visibility = 'private';
  await s.go(async () => true, project);
  assert.equal(s.pushes, 1);
});

test('caps extra links at 100 and rejects duplicate or malformed memberships', (t) => {
  const { root, run, git, read } = fixture(t);
  stageDecision(root, project, run);
  git('commit', '-qm', 'Project');
  const data = parse(read(project));
  const links = Array.from({ length: 100 }, (_, i) => 'acme/project-' + i);
  for (const repositories of [
    links,
    ['Acme/Core'],
    ['acme/api', 'ACME/API'],
    null,
    'acme/repo',
  ]) {
    writeFileSync(
      join(root, target(project)),
      stringify({ ...data, repositories }),
    );
    const before = read(project);
    assert.throws(
      () =>
        stageDecision(
          root,
          { ...project, linkedRepository: 'acme/new', expected: sha(before) },
          run,
        ),
      /100|Duplicate|Invalid project/,
    );
    assert.equal(read(project), before);
  }
});

test('requires a compatible project schema in inGitDB and keeps it unchanged', (t) => {
  const { root, run, git } = fixture(t);
  mkdirSync(join(root, 'portfolio/.ingitdb'), { recursive: true });
  assert.throws(() => stageDecision(root, project, run), /Set up the inGitDB/);
  const dir = join(root, 'portfolio/projects/.collection');
  mkdirSync(dir, { recursive: true });
  const def = join(dir, 'definition.yaml');
  const old =
    'columns:\n  repository: {type: string}\n  path: {type: string}\n';
  writeFileSync(def, old);
  assert.throws(() => stageDecision(root, project, run), /Declare repository/);
  const current = old + "  repositories: {type: '[]string', required: false}\n";
  writeFileSync(def, current);
  git('add', 'portfolio');
  git('commit', '-qm', 'Project schema');
  stageDecision(root, project, run);
  assert.equal(readFileSync(def, 'utf8'), current);
  assert.equal(git('diff', '--cached', '--name-only'), target(project));
});
