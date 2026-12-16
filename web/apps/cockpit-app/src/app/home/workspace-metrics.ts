import type { ObservedValueOf } from 'rxjs';
import type { PersonalMachinesService } from './personal-machines.service';

type Machines = ObservedValueOf<ReturnType<PersonalMachinesService['list']>>;
type Repository = NonNullable<Machines[number]['repositories']>[number];

export function workspaceMetrics(machines: Machines) {
  // A checkout belongs to one machine. Remote branches belong to the
  // repository, so use only its newest report across machines.
  const repos = new Map<string, { at: number; repo: Repository }>();
  let localBranches: number | null = null;
  let remoteBranches: number | null = null;
  let worktrees = 0;
  let hasWorktrees = false;
  let incomplete = false;
  const tasks = new Map<
    string,
    {
      name: string;
      machine: Machines[number];
      entries: { repo: string; branch?: string; lifecycle?: string }[];
    }
  >();
  for (const machine of machines) {
    const at = Date.parse(machine.snapshot ?? '');
    if (!Number.isFinite(at)) {
      incomplete = true;
      continue;
    }
    const names = new Map<string, string>();
    if (!machine.worktrees || !machine.repositories) incomplete = true;
    for (const repo of machine.repositories ?? []) {
      if (!repo?.name || !repo.id) {
        incomplete = true;
        continue;
      }
      names.set(repo.id, repo.name);
      const local = nonDefaultCount(repo, repo.local_branch_count);
      if (local === null) incomplete = true;
      else localBranches = (localBranches ?? 0) + local;
      const key = JSON.stringify([repo.host || machine.id, repo.name]);
      if ((repos.get(key)?.at ?? -Infinity) < at) repos.set(key, { at, repo });
    }
    if (!machine.worktrees) continue;
    hasWorktrees = true;
    worktrees += machine.worktrees.length;
    for (const tree of machine.worktrees) {
      if (!tree?.task) continue;
      const key = JSON.stringify([machine.id, tree.task]);
      const task = tasks.get(key) ?? { name: tree.task, machine, entries: [] };
      task.entries.push({
        repo: names.get(tree.repository) ?? 'Repository unavailable',
        branch: tree.branch,
        lifecycle: tree.lifecycle,
      });
      tasks.set(key, task);
    }
  }
  for (const { repo } of repos.values()) {
    const remote = nonDefaultCount(repo, repo.remote_branch_count);
    if (remote === null) incomplete = true;
    else remoteBranches = (remoteBranches ?? 0) + remote;
  }
  return {
    tasks: Array.from(tasks, ([key, task]) => ({
      key: 'task-' + key,
      ...task,
    })),
    worktrees: hasWorktrees ? worktrees : null,
    localBranches: localBranches === null ? null : '≈' + localBranches,
    remoteBranches: remoteBranches === null ? null : '≈' + remoteBranches,
    incomplete,
  };
}

function nonDefaultCount(repo: Repository, count: number | undefined) {
  if (
    repo.error ||
    !repo.default_branch ||
    count == null ||
    !Number.isSafeInteger(count) ||
    count < 0
  )
    return null;
  return Math.max(0, count - 1);
}
