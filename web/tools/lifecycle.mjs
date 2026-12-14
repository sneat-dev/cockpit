import { createHash } from 'node:crypto';
import {
  existsSync,
  lstatSync,
  readFileSync,
  writeFileSync,
  mkdirSync,
} from 'node:fs';
import { join, dirname } from 'node:path';
import { parseDocument, isMap } from 'yaml';
import {
  checkProposal,
  decisionFields,
  hostName,
  target,
  fingerprintText,
  focusItems,
  projectRepositories,
} from '../apps/cockpit-app/src/app/portfolio/decision.ts';

export const sha = (text) => createHash('sha256').update(text).digest('hex');
export const definition = 'portfolio/websites/.collection/definition.yaml';
const schema = `titles:
  en: Websites
record_file:
  name: "{key}.yaml"
  type: "map[string]any"
  format: yaml
columns:
  host: {type: string}
  domain: {type: string}
  aliases: {type: any}
  state: {type: string}
  decision: {type: any}
`;

function checked(root, path) {
  let here = root;
  for (const piece of path.split('/')) {
    here = join(here, piece);
    const info = lstatSync(here, { throwIfNoEntry: false });
    if (info && !info.isDirectory() && (!info.isFile() || info.nlink > 1))
      throw Error('Expected ordinary files and directories.');
  }
  return here;
}
function definitionChange(file) {
  if (!existsSync(file)) return schema;
  const doc = parseDocument(readFileSync(file, 'utf8'));
  if (doc.errors.length || doc.warnings.length || !isMap(doc.get('columns')))
    throw Error('Check the websites collection definition.');
  const { record_file, columns } = doc.toJS({ maxAliasCount: 0 });
  if (
    record_file?.name !== '{key}.yaml' ||
    record_file.format !== 'yaml' ||
    record_file.type !== 'map[string]any' ||
    (columns.decision !== undefined && columns.decision?.type !== 'any')
  )
    throw Error('Incompatible websites collection definition.');
  if (columns.decision === undefined) {
    doc.setIn(['columns', 'decision'], { type: 'any' });
    return doc.toString({ lineWidth: 0 });
  }
}
function site(text, p) {
  const doc = parseDocument(text ?? '', { schema: 'core' });
  if (text !== null) {
    if (doc.errors.length || doc.warnings.length || !isMap(doc.contents))
      throw Error('Invalid website YAML.');
    const data = doc.toJS({ maxAliasCount: 0 });
    const hosts = [data.host, data.domain].filter((x) => x !== undefined);
    if (
      !hosts.length ||
      hosts.some((x) => typeof x !== 'string' || hostName(x) !== p.host)
    )
      throw Error('Website identity changed.');
    if (data.decision !== undefined) decisionFields(data.decision);
  } else doc.set('host', p.host);
  if (p.action) {
    doc.setIn(['decision', 'action'], p.action);
    doc.setIn(['decision', 'reason'], p.reason);
    if (p.action === 'Park' || p.action === 'End')
      doc.set('state', p.action === 'Park' ? 'parked' : 'retired');
  }
  if (p.renewalIntent)
    doc.setIn(['decision', 'renewalIntent'], p.renewalIntent);
  return doc.toString({ lineWidth: 0 });
}

function idea(path, before, p, run) {
  const field = (key) =>
    new RegExp('^\\*\\*' + key + ':\\*\\*[ \\t]*(.+)$', 'm')
      .exec(before.split(/^## /m, 1)[0])?.[1]
      .trim();
  const status = field('Status');
  const parked = field('Parked') === 'true';
  if (
    !status ||
    field('Archived') === 'true' ||
    ['Rejected', 'Stale'].includes(status) ||
    (status === 'Implemented' && p.action !== 'Keep') ||
    (p.action === 'Revisit' && !parked)
  )
    throw Error('Use SpecsCore to resolve this Idea transition.');
  const command = (...args) =>
    run('specscore', 'idea', ...args, '--no-telemetry');
  if (p.action === 'Park') {
    command('park', p.key, '--reason=' + p.reason);
    return;
  }
  if (parked) command('unpark', p.key);
  if (p.action === 'End') command('change-status', p.key, '--to=Rejected');
  // SpecsCore 0.65.6 does not yet expose --note on change-status.
  // Use the native Resolution section, preserving previous evidence and footer.
  const current = readFileSync(path, 'utf8');
  const lines = current.split(/\r?\n/);
  const start = lines.indexOf('## Resolution');
  const end = lines.findIndex(
    (line, i) =>
      i > start &&
      ((start >= 0 && line.startsWith('## ')) ||
        (line === '---' && lines[i + 1]?.startsWith('*This document follows'))),
  );
  const at = end === -1 ? lines.length : end;
  const note = p.action + ' — ' + p.reason;
  lines.splice(
    at,
    0,
    '',
    ...(start < 0 ? ['## Resolution', ''] : []),
    note,
    '',
  );
  writeFileSync(path, lines.join(current.includes('\r\n') ? '\r\n' : '\n'));
}
// A plain Git portfolio does not require inGitDB. Never silently change a
// database schema while reviewing a one-record membership proposal.
function checkProjectSchema(root) {
  const file = checked(root, 'portfolio/projects/.collection/definition.yaml');
  if (!existsSync(file)) {
    if (existsSync(checked(root, 'portfolio/.ingitdb')))
      throw Error(
        'Set up the inGitDB projects definition before assigning repositories.',
      );
    return;
  }
  const doc = parseDocument(readFileSync(file, 'utf8'), { schema: 'core' });
  if (doc.errors.length || doc.warnings.length || !isMap(doc.get('columns')))
    throw Error('Check the projects collection definition.');
  const { columns } = doc.toJS({ maxAliasCount: 0 });
  if (
    columns.repository?.type !== 'string' ||
    columns.path?.type !== 'string' ||
    columns.repositories?.type !== '[]string' ||
    (columns.repositories.required ?? false) !== false
  )
    throw Error(
      'Declare repository and path as strings and repositories as an optional []string in the projects definition before assigning.',
    );
}

export function stageDecision(root, p, run) {
  checkProposal(p);
  const file = target(p),
    path = checked(root, file);
  const before = existsSync(path) ? readFileSync(path, 'utf8') : null;
  if ((before === null ? null : sha(fingerprintText(before))) !== p.expected)
    throw Error(
      'Source changed or already exists. Keep the request, compare with the current checkout and scan again.',
    );
  const allowed = [file];
  if (p.kind === 'Project') {
    checkProjectSchema(root);
    const doc = parseDocument(
      before ??
        'repository: ' + p.linkedRepository + '\npath: specscore.yaml\n',
      { schema: 'core' },
    );
    if (doc.errors.length || doc.warnings.length || !isMap(doc.contents))
      throw Error('Invalid project file.');
    const repos = projectRepositories(doc.toJS({ maxAliasCount: 0 }));
    if (before !== null) {
      if (repos.includes(p.linkedRepository))
        throw Error('Already assigned to this project.');
      if (repos.length > 100)
        throw Error('Project already has 100 additional repositories.');
      if (doc.has('repositories'))
        doc.addIn(['repositories'], p.linkedRepository);
      else doc.set('repositories', [p.linkedRepository]);
    }
    mkdirSync(dirname(path), { recursive: true });
    writeFileSync(path, doc.toString({ lineWidth: 0 }), {
      flag: before === null ? 'wx' : 'w',
    });
  } else if (p.kind === 'Focus') {
    const doc = parseDocument(before ?? 'items: []\n', { schema: 'core' });
    if (doc.errors.length || doc.warnings.length || !isMap(doc.contents))
      throw Error('Invalid focus file.');
    const current = focusItems(doc.toJS({ maxAliasCount: 0 }));
    if (JSON.stringify(current) === JSON.stringify(p.items))
      throw Error('This order is already saved.');
    const paths = p.items.map((ref) => {
      const [kind, key] = ref.split('/');
      const name = 'portfolio/' + kind + 's/$records/' + key + '.yaml';
      if (!existsSync(checked(root, name)))
        throw Error('Missing focus target. Refresh the portfolio.');
      return name;
    });
    if (paths.length) run('git', 'ls-files', '--error-unmatch', '--', ...paths);
    doc.set('items', p.items);
    mkdirSync(dirname(path), { recursive: true });
    writeFileSync(path, doc.toString({ lineWidth: 0 }), {
      flag: before === null ? 'wx' : 'w',
    });
  } else if (p.kind === 'Website') {
    const def = checked(root, definition);
    const next = site(before, p);
    const update = definitionChange(def);
    if (update) {
      mkdirSync(dirname(def), { recursive: true });
      writeFileSync(def, update, { flag: existsSync(def) ? 'w' : 'wx' });
      allowed.push(definition);
    }
    mkdirSync(dirname(path), { recursive: true });
    writeFileSync(path, next, { flag: before === null ? 'wx' : 'w' });
  } else {
    checked(root, 'specscore.yaml');
    checked(root, 'spec/ideas/README.md');
    allowed.push('spec/ideas/README.md');
    idea(path, before, p, run);
    run('specscore', 'spec', 'lint', '--no-telemetry');
  }
  const changes = run('git', 'diff', '--name-only', 'HEAD', '--')
    .split('\n')
    .filter(Boolean);
  if (changes.some((name) => !allowed.includes(name)))
    throw Error('Unexpected edits. Inspect the worktree before proceeding.');
  run(
    'git',
    'add',
    '--',
    ...allowed.filter((name) => existsSync(join(root, name))),
  );
  if (run('git', 'ls-files', '--others', '--exclude-standard', '-z'))
    throw Error(
      'Untracked files in review checkout. Inspect before continuing.',
    );
  const staged = run('git', 'diff', '--cached', '--name-only').split('\n');
  if (!staged.includes(file) || staged.some((name) => !allowed.includes(name)))
    throw Error('No matching change to review.');
}
