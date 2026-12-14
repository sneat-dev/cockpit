import { execFileSync } from 'node:child_process';
import { readFileSync, realpathSync, statSync } from 'node:fs';
import { join } from 'node:path';
import { createInterface } from 'node:readline/promises';
import { parse } from 'yaml';
import {
  checkProposal,
  target,
} from '../apps/cockpit-app/src/app/portfolio/decision.ts';
import { stageDecision, sha } from './lifecycle.mjs';

export function shell(cwd, input) {
  return (cmd, ...args) => {
    try {
      return execFileSync(cmd, args, {
        cwd,
        input,
        encoding: 'utf8',
        timeout: 120000,
        maxBuffer: 4 * 1024 * 1024,
        stdio: 'pipe',
      }).trimEnd();
    } catch {
      throw Error(
        cmd +
          ' ' +
          args[0] +
          ' failed. Verify sign-in, permissions and the local checkout. Check the existing branch before retrying.',
      );
    }
  };
}
const safe = (string) =>
  string.replace(/[\p{Cf}\p{Cc}]/gu, (c) =>
    c === '\n' ? c : '\\u' + c.charCodeAt(0).toString(16).padStart(4, '0'),
  );
function requireMatch(ok, message) {
  if (!ok) throw Error(message);
}
function access(p, api) {
  const user = api('user');
  requireMatch(
    String(user.id) === p.githubId,
    'Sign in to GitHub CLI with the GitHub account used in Cockpit.',
  );
  const repo = api('repos/' + p.repository);
  const branch = repo.default_branch;
  requireMatch(
    repo.full_name?.toLowerCase() === p.repository &&
      repo.permissions?.push === true &&
      !repo.archived &&
      !repo.disabled &&
      ['public', 'private', 'internal'].includes(repo.visibility) &&
      /^[a-zA-Z0-9][a-zA-Z0-9_./-]*$/.test(branch) &&
      !branch.includes('..'),
    'Verify the repository name, default branch and GitHub write access.',
  );
  let linked;
  if (p.kind === 'Project') {
    requireMatch(
      String(repo.id) === p.repositoryId,
      'The portfolio repository changed. Refresh the Space.',
    );
    const source = api('repos/' + p.linkedRepository);
    requireMatch(
      source.full_name?.toLowerCase() === p.linkedRepository &&
        Number.isSafeInteger(source.id) &&
        (source.visibility === 'public' ||
          (['internal', 'private'].includes(source.visibility) &&
            repo.visibility === 'private')),
      'Verify the linked repository. Restricted repository names require a private portfolio.',
    );
    if (!p.expected)
      requireMatch(
        api('repos/' + p.linkedRepository + '/contents/specscore.yaml').type ===
          'file',
        'A new project needs a root specscore.yaml.',
      );
    linked = { id: source.id, visibility: source.visibility };
  }
  const head = api(
    'repos/' + p.repository + '/branches/' + encodeURIComponent(branch),
  ).commit.sha;
  requireMatch(
    /^[a-f0-9]{40}$/.test(head),
    'Unable to confirm the default branch.',
  );
  return {
    id: repo.id,
    linked,
    login: user.login,
    visibility: repo.visibility,
    branch,
    head,
  };
}
function verifyTree(root, p, branch, base, run) {
  const marker = parse(
    readFileSync(join(root, '.worktree.md'), 'utf8').split(/^---\s*$/m)[1],
  );
  const git = (...args) => run('git', ...args);
  requireMatch(
    marker.kind === 'worktree' &&
      marker.writable === true &&
      marker.repository.toLowerCase() === p.repository &&
      realpathSync(marker.checkout_path) === root &&
      realpathSync(git('rev-parse', '--show-toplevel')) === root &&
      git('rev-parse', '--git-dir') !== git('rev-parse', '--git-common-dir') &&
      git('branch', '--show-current') === branch &&
      git('rev-parse', 'HEAD') === base.head,
    'Use an isolated WB checkout at the reviewed base.',
  );
  for (const flags of [[], ['--push']]) {
    const origin = git('remote', 'get-url', ...flags, '--all', 'origin')
      .toLowerCase()
      .replace(/\.git$/, '');
    requireMatch(
      [
        'git@github.com:' + p.repository,
        'https://github.com/' + p.repository,
        'ssh://git@github.com/' + p.repository,
      ].includes(origin),
      'Origin must point only to the chosen GitHub repository.',
    );
  }
}
export async function review(p, confirm, execute = shell, log = console.log) {
  checkProposal(p);
  const cmd = execute(process.cwd());
  const api = (path) =>
    JSON.parse(cmd('gh', 'api', '--hostname', 'github.com', path));
  const base = access(p, api);
  const task = 'portfolio-' + sha(JSON.stringify(p)).slice(0, 20);
  const branch = 'integration/' + task;
  const destination = p.repository + ' ' + base.visibility;
  const title =
    p.kind === 'Project'
      ? 'Review portfolio project assignment'
      : p.kind === 'Focus'
        ? 'Review portfolio priority order'
        : 'Review ' + p.kind.toLowerCase() + ' lifecycle decision';
  const owner = p.repository.split('/')[0];
  const previous = (expectedHead) => {
    const rows = api(
      'repos/' +
        p.repository +
        '/pulls?state=all&head=' +
        encodeURIComponent(owner + ':' + branch),
    );
    const pr = rows.find(
      (row) => row.head.ref === branch && row.head.repo?.id === base.id,
    );
    if (!pr) return false;
    requireMatch(
      pr.base?.ref === base.branch &&
        (!expectedHead || pr.head.sha === expectedHead),
      'Existing request has a different base or head. Inspect ' +
        branch +
        ' before retrying.',
    );
    log(
      'Existing request · ' +
        (pr.merged_at ? 'merged' : pr.state) +
        ' · https://github.com/' +
        p.repository +
        '/pull/' +
        pr.number,
    );
    return true;
  };
  if (previous()) return;
  requireMatch(
    !api('repos/' + p.repository + '/git/matching-refs/heads/' + branch).length,
    'Remote branch already exists. Inspect it before retrying.',
  );
  const audience =
    base.visibility === 'public'
      ? 'Everyone on the internet'
      : 'All repository readers and connected applications';
  log(
    safe(
      [
        base.login + ' · ' + destination,
        branch + ' → ' + base.branch + ' @ ' + base.head,
        audience,
        target(p),
        p.linkedRepository,
        p.items?.join(' → '),
        p.action,
        p.reason,
        p.renewalIntent,
      ]
        .filter(Boolean)
        .join('\n'),
    ),
  );
  if (
    !(await confirm(
      'Prepare a local WB change in this trusted repository?',
      'prepare',
    ))
  )
    return;
  let result;
  try {
    result = JSON.parse(
      execute(process.cwd(), title)(
        'wb',
        'worktree',
        'create',
        task,
        p.repository,
        '--mode',
        'manual',
        '--initiator',
        base.login,
        '--branch',
        branch,
        '--base',
        base.branch,
        '--original-prompt-file',
        '-',
        '--format',
        'json',
      ),
    );
  } catch {
    throw Error(
      'WB could not create ' +
        task +
        '. Check wb worktree list for an existing local review. Inspect and preserve its changes before retiring the task or submitting its reviewed commit. No remote PR was found.',
    );
  }
  const root = realpathSync((result.worktrees ?? result)[0].worktree_dir);
  log('Local review · ' + safe(root));
  const run = execute(root);
  const git = (...args) => run('git', ...args);
  verifyTree(root, p, branch, base, run);
  requireMatch(
    !git('status', '--porcelain'),
    'The review checkout must start clean.',
  );
  stageDecision(root, p, run);
  const tree = git('write-tree');
  const diff = git(
    'diff',
    '--cached',
    '--no-ext-diff',
    '--no-textconv',
    '--no-color',
    '--full-index',
    '--binary',
  );
  requireMatch(diff, 'No matching change to review.');
  requireMatch(tree === git('write-tree'), 'Review tree changed.');
  log(safe(diff));
  if (p.kind === 'Website' && !p.expected)
    log('Confirm there is no existing website under an alias or another key.');
  log(
    'GitHub CLI account verified. Check that the Git push account is also ' +
      base.login +
      ' before confirming.',
  );
  if (
    !(await confirm(
      'Allow this exact diff and all references for ' +
        audience +
        '? Push branch and open a draft PR in ' +
        destination +
        '?',
      destination,
    ))
  ) {
    log('Local changes only. Inspect the WB worktree before retiring it.');
    return;
  }
  const current = () =>
    requireMatch(
      JSON.stringify(access(p, api)) === JSON.stringify(base),
      'Account, audience or base changed. Compare and review again.',
    );
  current();
  verifyTree(root, p, branch, base, run);
  requireMatch(
    git('write-tree') === tree &&
      !git('diff', '--name-only') &&
      !git('ls-files', '--others', '--exclude-standard', '-z'),
    'The reviewed files changed.',
  );
  run('wb', 'git', 'commit', '-m', title, '--quiet');
  requireMatch(
    git('rev-parse', 'HEAD^{tree}') === tree &&
      git('rev-list', '--parents', '-1', 'HEAD')
        .split(' ')
        .slice(1)
        .join(' ') === base.head &&
      !git('status', '--porcelain'),
    'Commit differs from the reviewed change.',
  );
  const head = git('rev-parse', 'HEAD');
  if (previous(head)) return;
  current();
  requireMatch(
    !api('repos/' + p.repository + '/git/matching-refs/heads/' + branch).length,
    'Branch appeared during review. Inspect it before retrying.',
  );
  verifyTree(root, p, branch, { ...base, head }, run);
  try {
    run(
      'wb',
      'pr',
      'create',
      '--draft',
      '--base',
      base.branch,
      '--title',
      title,
      '--body',
      p.kind === 'Project'
        ? 'Review this repository link before sharing it with all portfolio readers.'
        : p.kind === 'Focus'
          ? 'Review this shared priority order.'
          : 'Review this lifecycle decision. No provider settings are changed.',
    );
  } catch {
    if (previous(head)) return;
    throw Error(
      'Submission uncertain. Check ' +
        branch +
        ' and run the same request to look up its PR.',
    );
  }
  requireMatch(
    previous(head),
    'Unable to confirm the PR. Check ' + branch + ' before retrying.',
  );
}
// Desktop environments can supply Git authentication and HTTP policy
// through numbered settings. Keep those intact and reject repository overrides.
export function checkEnvironment(env) {
  for (const key of Object.keys(env)) {
    if (['GH_HOST', 'GH_REPO'].includes(key))
      throw Error('Remove the GitHub destination override ' + key + '.');
    if (
      !key.startsWith('GIT_') ||
      [
        'GIT_PAGER',
        'GIT_EDITOR',
        'GIT_TERMINAL_PROMPT',
        'GIT_CONFIG_COUNT',
      ].includes(key)
    )
      continue;
    const entry = /^GIT_CONFIG_(?:KEY|VALUE)_(\d+)$/.exec(key);
    if (
      entry &&
      /^(?:credential\.(?:.*\.)?(?:helper|useHttpPath)|http\.(?:.*\.)?(?:proactiveAuth|followRedirects))$/i.test(
        env['GIT_CONFIG_KEY_' + entry[1]] ?? '',
      )
    )
      continue;
    throw Error(
      'Unexpected Git environment override ' +
        key +
        '. Check the Git configuration before review.',
    );
  }
}
if (import.meta.main) {
  const terminal = createInterface({
    input: process.stdin,
    output: process.stdout,
  });
  try {
    const file = process.argv[2];
    requireMatch(
      process.stdin.isTTY &&
        file &&
        statSync(file).isFile() &&
        statSync(file).size <= 32768,
      'Run portfolio-review interactively with one small Cockpit JSON request.',
    );
    checkEnvironment(process.env);
    await review(
      JSON.parse(readFileSync(file, 'utf8')),
      async (message, word) =>
        (await terminal.question(
          message + ' Type "' + word + '" to confirm. ',
        )) === word,
    );
  } catch (e) {
    console.error(safe(e.message));
    process.exitCode = 1;
  } finally {
    terminal.close();
  }
}
