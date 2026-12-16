import { Injectable, inject } from '@angular/core';
import { SneatApiService } from '@sneat/api-public';
import { map, of, switchMap } from 'rxjs';

type ViewerSpaces = { spaces: { id: string; personal: boolean }[] };
type FleetMachine = {
  wb_version?: string;
  last_heartbeat_at?: string;
  snapshot_at?: string;
  level_note?: string;
  summary?: {
    repositories: number;
    open_pull_requests: number;
    failing_checks: number;
    agents_by_state: Record<string, number>;
  };
  fleet?: {
    repositories?: {
      id: string;
      name: string;
      host?: string;
      default_branch?: string;
      local_branch_count?: number;
      remote_branch_count?: number;
      error?: string;
    }[];
    worktrees?: {
      id: string;
      repository: string;
      task?: string;
      branch?: string;
      lifecycle?: string;
    }[];
    agents?: {
      id: string;
      state: string;
      kind: string;
      task?: string;
      activity?: string;
      model?: string;
      runtime?: string;
      repository?: string;
      started_at?: string;
      finished_at?: string;
      exit_code?: number;
    }[];
    agents_truncated?: boolean;
  };
  machine_id: string;
  name: string;
  os: string;
  arch: string;
  cockpit_state: string;
  cockpit_error?: string;
  owner: { user_id: string };
};
type SpaceFleet = { space: { id: string }; machines: FleetMachine[] };

@Injectable()
export class PersonalMachinesService {
  private readonly api = inject(SneatApiService);

  list(uid: string) {
    return this.api.get<ViewerSpaces>('cockpit/spaces').pipe(
      switchMap(({ spaces }) => {
        if (
          !Array.isArray(spaces) ||
          spaces.some((space) => typeof space?.personal !== 'boolean')
        ) {
          throw new Error('Invalid viewer spaces.');
        }
        const personal = spaces.find((space) => space.personal);
        if (!personal) return of([]);
        if (
          typeof personal.id !== 'string' ||
          !personal.id ||
          personal.id === '.' ||
          personal.id === '..' ||
          /[\\/]/.test(personal.id)
        ) {
          throw new Error('Invalid personal space.');
        }
        return this.api
          .get<SpaceFleet>(
            `cockpit/spaces/${encodeURIComponent(personal.id)}/fleet`,
          )
          .pipe(
            map((doc) => {
              if (
                doc.space?.id !== personal.id ||
                !Array.isArray(doc.machines) ||
                doc.machines.some(
                  (machine) =>
                    !machine?.machine_id || machine.owner?.user_id !== uid,
                )
              ) {
                throw new Error('Invalid personal machine list.');
              }
              return doc.machines.map((machine) => ({
                id: machine.machine_id,
                name: machine.name || machine.machine_id,
                platform: [machine.os, machine.arch]
                  .filter(Boolean)
                  .join(' / '),
                state: machine.cockpit_state || 'unknown',
                error: machine.cockpit_error,
                version: machine.wb_version,
                heartbeat: timestamp(machine.last_heartbeat_at),
                snapshot: timestamp(machine.snapshot_at),
                ...snapshotDetails(machine),
              }));
            }),
          );
      }),
    );
  }
}

function timestamp(value?: string) {
  return value && Number.isFinite(Date.parse(value)) ? value : undefined;
}

function snapshotDetails(machine: FleetMachine) {
  const summary = machine.summary;
  if (
    !timestamp(machine.snapshot_at) ||
    machine.level_note === 'snapshot_unreadable' ||
    !summary ||
    ![
      summary.repositories,
      summary.open_pull_requests,
      summary.failing_checks,
    ].every((count) => Number.isSafeInteger(count) && count >= 0)
  ) {
    return { summary: undefined, agents: [], states: [] };
  }
  const agents = machine.fleet?.agents;
  const { repositories, worktrees } = machine.fleet ?? {};
  return {
    summary,
    truncated: machine.fleet?.agents_truncated === true,
    repositories: Array.isArray(repositories) ? repositories : undefined,
    worktrees: Array.isArray(worktrees) ? worktrees : undefined,
    agents: Array.isArray(agents)
      ? agents.filter((agent) => agent?.id && agent.state)
      : [],
    states: Object.entries(summary.agents_by_state ?? {})
      .filter(([, n]) => Number.isSafeInteger(n) && n >= 0)
      .map(([name, count]) => ({ name, count })),
  };
}
