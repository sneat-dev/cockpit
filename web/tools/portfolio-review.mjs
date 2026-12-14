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
  const head = api(
    'repos/' + p.repository + '/branches/' + encodeURIComponent(branch),
  ).commit.sha;
  requireMatch(
    /^[a-f0-9]{40}$/.test(head),
    'Unable to confirm the default branch.',
  );
  return {
    id: repo.id,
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
  const title = 'Review ' + p.kind.toLowerCase() + ' lifecycle decision';
  const owner = p.repository.split('/')[0];
  const previous = () => {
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
  const result = JSON.parse(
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
  requireMatch(tree === git('write-tree') && diff, 'Review tree changed.');
  log(safe(diff));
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
    git('write-tree') === tree && !git('diff', '--name-only'),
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
  if (previous()) return;
  current();
  requireMatch(
    !api('repos/' + p.repository + '/git/matching-refs/heads/' + branch).length,
    'Branch appeared during review. Inspect it before retrying.',
  );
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
      'Review this lifecycle decision. No provider settings are changed.',
    );
  } catch {
    if (previous()) return;
    throw Error(
      'Submission uncertain. Check ' +
        branch +
        ' and run the same request to look up its PR.',
    );
  }
  requireMatch(
    previous(),
    'Unable to confirm the PR. Check ' + branch + ' before retrying.',
  );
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
    requireMatch(
      !Object.keys(process.env).some(
        (k) =>
          (k.startsWith('GIT_') &&
            !['GIT_PAGER', 'GIT_EDITOR', 'GIT_TERMINAL_PROMPT'].includes(k)) ||
          ['GH_REPO', 'GH_HOST'].includes(k),
      ),
      'Remove Git and GitHub repository overrides before running.',
    );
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
