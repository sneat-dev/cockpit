import {
  HttpTestingController,
  provideHttpClientTesting,
} from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { SneatApiAuthTokenBridge } from '@sneat/api-public';
import { provideSneatPublicBootstrap } from '@sneat/app-public';
import { firstValueFrom } from 'rxjs';
import { workspaceMetrics } from './workspace-metrics';
import { PersonalMachinesService } from './personal-machines.service';

describe('My machines', () => {
  let api: PersonalMachinesService;
  let http: HttpTestingController;
  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        provideSneatPublicBootstrap(),
        provideHttpClientTesting(),
        PersonalMachinesService,
      ],
    });
    TestBed.inject(SneatApiAuthTokenBridge).setExplicitToken('fixture-token');
    http = TestBed.inject(HttpTestingController);
    api = TestBed.inject(PersonalMachinesService);
  });
  afterEach(() => http.verify());

  function spaces(body: object) {
    const req = http.expectOne('https://api.sneat.cloud/v0/cockpit/spaces');
    expect(req.request.headers.get('Authorization')).toBe(
      'Bearer fixture-token',
    );
    req.flush(body);
  }

  it('only reads the authenticated owner’s personal space and projects the machine list', async () => {
    const list = firstValueFrom(api.list('user'));
    spaces({
      spaces: [
        { id: 'team', personal: false },
        { id: 'me', personal: true },
      ],
    });
    const fleet = http.expectOne(
      'https://api.sneat.cloud/v0/cockpit/spaces/me/fleet',
    );
    expect(fleet.request.headers.get('Authorization')).toBe(
      'Bearer fixture-token',
    );
    fleet.flush({
      space: { id: 'me' },
      machines: [
        {
          machine_id: 'm1',
          name: 'Development laptop',
          os: 'linux',
          arch: 'amd64',
          cockpit_state: 'online',
          owner: { user_id: 'user' },
        },
      ],
    });
    await expect(list).resolves.toEqual([
      {
        id: 'm1',
        name: 'Development laptop',
        platform: 'linux / amd64',
        state: 'online',
        agents: [],
        states: [],
      },
    ]);
  });

  it('counts remote branches once, worktrees per machine and named tasks across repositories', async () => {
    const list = firstValueFrom(api.list('user'));
    spaces({ spaces: [{ id: 'me', personal: true }] });
    const report = (
      machine_id: string,
      snapshot_at: string,
      count: number,
    ) => ({
      machine_id,
      snapshot_at,
      owner: { user_id: 'user' },
      summary: { repositories: 2, open_pull_requests: 0, failing_checks: 0 },
      fleet: {
        repositories: [
          {
            id: 'one',
            name: 'example/app',
            host: 'github.com',
            default_branch: 'trunk',
            local_branch_count: 3,
            remote_branch_count: count,
          },
          {
            id: 'two',
            name: 'example/site',
            host: 'github.com',
            default_branch: 'main',
            local_branch_count: 0,
            remote_branch_count: 1,
          },
        ],
        worktrees: [
          { id: 'a', task: 'update', repository: 'one' },
          { id: 'b', task: 'update', repository: 'two' },
          { id: 'c', repository: 'two' },
        ],
      },
    });
    http.expectOne('https://api.sneat.cloud/v0/cockpit/spaces/me/fleet').flush({
      space: { id: 'me' },
      machines: [
        report('laptop', '2026-12-01T04:00:00Z', 4),
        report('studio', '2026-12-01T01:00:00Z', 9),
        {
          ...report('hidden', '2026-12-01T05:00:00Z', 20),
          level_note: 'snapshot_unreadable',
        },
      ],
    });
    const data = workspaceMetrics(await list);
    expect(data).toMatchObject({
      worktrees: 6,
      localBranches: '≈4',
      remoteBranches: '≈3',
      incomplete: true,
    });
    expect(
      data.tasks.map((task) => task.entries.map((entry) => entry.repo)),
    ).toEqual([
      ['example/app', 'example/site'],
      ['example/app', 'example/site'],
    ]);
    expect(workspaceMetrics([])).toMatchObject({
      worktrees: null,
      localBranches: null,
      remoteBranches: null,
      tasks: [],
    });
  });

  it('handles a viewer who has no personal space without requesting team machines', async () => {
    const list = firstValueFrom(api.list('user'));
    spaces({ spaces: [{ id: 'team', personal: false }] });
    await expect(list).resolves.toEqual([]);
  });

  it.each([
    {},
    { spaces: [{ id: 'untyped' }] },
    { spaces: [{ id: '../team', personal: true }] },
  ])(
    'refuses an invalid viewer-space response before requesting a fleet',
    async (body) => {
      const list = firstValueFrom(api.list('user'));
      spaces(body);
      await expect(list).rejects.toThrow();
    },
  );

  it('preserves a service error without displaying an empty fleet', async () => {
    const list = firstValueFrom(api.list('user'));
    http
      .expectOne('https://api.sneat.cloud/v0/cockpit/spaces')
      .flush(null, { status: 503, statusText: 'Unavailable' });
    await expect(list).rejects.toMatchObject({ status: 503 });
  });

  it.each([
    { space: { id: 'other' }, machines: [] },
    { space: { id: 'me' } },
    {
      space: { id: 'me' },
      machines: [{ machine_id: 'x', owner: { user_id: 'someone-else' } }],
    },
  ])('refuses a malformed fleet or unexpected owner', async (body) => {
    const list = firstValueFrom(api.list('user'));
    spaces({ spaces: [{ id: 'me', personal: true }] });
    http
      .expectOne('https://api.sneat.cloud/v0/cockpit/spaces/me/fleet')
      .flush(body);
    await expect(list).rejects.toThrow();
  });
});
