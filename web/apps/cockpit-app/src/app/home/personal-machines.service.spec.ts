import {
  HttpTestingController,
  provideHttpClientTesting,
} from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { SneatApiAuthTokenBridge } from '@sneat/api-public';
import { provideSneatPublicBootstrap } from '@sneat/app-public';
import { firstValueFrom } from 'rxjs';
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
