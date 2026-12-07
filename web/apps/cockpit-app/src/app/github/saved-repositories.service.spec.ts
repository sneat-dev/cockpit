import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  CockpitAuthService,
  type CockpitAuthStatus,
  type CockpitAuthUser,
} from '../auth/cockpit-auth.service';
import {
  SavedRepositoriesService,
  type SavedRepository,
} from './saved-repositories.service';

const user = signal<CockpitAuthUser | null>(null);
const status = signal<CockpitAuthStatus>('notAuthenticated');
const token = vi.fn<(uid: string) => Promise<string>>();
const transport = vi.fn<typeof fetch>();
const ref = (repo: string): SavedRepository => ({
  host: 'github.com',
  org: 'sneat-co',
  repo,
});
const json = (repos: SavedRepository[], version = 0) =>
  new Response(JSON.stringify({ version, repositories: repos }));
let service: SavedRepositoriesService;
function create() {
  TestBed.configureTestingModule({
    providers: [
      {
        provide: CockpitAuthService,
        useValue: { user, status, getAccountToken: token },
      },
    ],
  });
  service = TestBed.inject(SavedRepositoriesService);
  TestBed.tick();
}
function login(uid: string) {
  user.set({ uid });
  status.set('authenticated');
  TestBed.tick();
}
const idle = () => vi.waitFor(() => expect(service.busy()).toBe(false));

describe('Saved repositories', () => {
  beforeEach(() => {
    localStorage.clear();
    status.set('notAuthenticated');
    user.set(null);
    token.mockReset().mockImplementation(async (uid) => 'token-' + uid);
    transport.mockReset();
    vi.stubGlobal('fetch', transport);
  });
  afterEach(() => {
    TestBed.resetTestingModule();
    vi.unstubAllGlobals();
  });
  it('deduplicates guest saves, rejects unsupported coordinates, and restores them after restart', async () => {
    create();
    expect(
      await service.add({
        host: ' GitHub.com ',
        org: 'Sneat-Co',
        repo: 'Cockpit ',
      }),
    ).toBe(true);
    expect(await service.add(ref('cockpit'))).toBe(true);
    expect(await service.add({ ...ref('cockpit'), host: 'example.org' })).toBe(
      false,
    );
    expect(await service.add(ref('..'))).toBe(false);
    expect(service.repositories()).toEqual([ref('cockpit')]);
    TestBed.resetTestingModule();
    create();
    expect(service.repositories()).toEqual([ref('cockpit')]);
    expect(await service.remove(ref('Cockpit'))).toBe(true);
    expect(service.repositories()).toEqual([]);
    expect(transport).not.toHaveBeenCalled();
    expect(token).not.toHaveBeenCalled();
  });

  it('replays per-account offline edits on retry and preserves other devices’ saved repositories', async () => {
    create();
    await service.add(ref('guest'));
    transport.mockResolvedValue(new Response(null, { status: 404 }));
    login('alice');
    await idle();
    expect(service.repositories()).toEqual([]);
    expect(await service.add(ref('offline'))).toBe(true);
    expect(service.pending()).toBe(1);
    expect(service.error()).toContain('sync is unavailable');
    TestBed.resetTestingModule();
    create();
    await idle();
    expect(service.repositories()).toEqual([ref('offline')]);
    expect(service.pending()).toBe(1);
    transport
      .mockReset()
      .mockResolvedValueOnce(json([ref('other')], 5))
      .mockResolvedValueOnce(json([ref('other'), ref('offline')], 6));
    service.reload();
    service.reload();
    await idle();
    expect(transport).toHaveBeenCalledTimes(2);
    const [url, opts] = transport.mock.calls[1];
    expect(url).toBe('https://api.sneat.cloud/v0/cockpit/preferences/repositories');
    expect(opts).toMatchObject({
      method: 'PUT',
      credentials: 'omit',
      redirect: 'error',
      headers: { Authorization: 'Bearer token-alice' },
      body: JSON.stringify(ref('offline')),
    });
    expect(service.repositories()).toEqual([ref('offline'), ref('other')]);
    expect(service.pending()).toBe(0);
    expect(service.error()).toBe('');
    transport
      .mockResolvedValueOnce(json([ref('other'), ref('offline')], 6))
      .mockResolvedValueOnce(json([ref('other')], 7));
    expect(await service.remove(ref('offline'))).toBe(true);
    expect(transport.mock.calls.at(-1)?.[0]).toBe(
      'https://api.sneat.cloud/v0/cockpit/preferences/repositories?host=github.com&org=sneat-co&repo=offline',
    );
    expect(service.repositories()).toEqual([ref('other')]);
    status.set('notAuthenticated');
    user.set(null);
    TestBed.tick();
    expect(service.repositories()).toEqual([ref('guest')]);
  });

  it('hides an old account synchronously and ignores late responses after the identity changes', async () => {
    create();
    transport.mockResolvedValueOnce(json([ref('private-a')], 1));
    login('alice');
    await idle();
    let release!: (response: Response) => void;
    transport.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          release = resolve;
        }),
    );
    service.reload();
    await vi.waitFor(() => expect(transport).toHaveBeenCalledTimes(2));
    status.set('authenticating');
    expect(service.repositories()).toEqual([]);
    expect(service.loading()).toBe(true);
    TestBed.tick();
    transport.mockResolvedValueOnce(json([ref('bob')], 1));
    login('bob');
    release(json([ref('later-private-a')], 2));
    await idle();
    expect(service.repositories()).toEqual([ref('bob')]);
    expect(token.mock.calls.at(-1)).toEqual(['bob']);
    expect(service.error()).toBe('');
  });

  it('does not send a token acquired for a previous account', async () => {
    let release!: (token: string) => void;
    token.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          release = resolve;
        }),
    );
    create();
    login('alice');
    user.set(null);
    status.set('notAuthenticated');
    TestBed.tick();
    release('sensitive');
    await Promise.resolve();
    expect(transport).not.toHaveBeenCalled();
  });

  it('retains the pending change when the host returns an invalid success response', async () => {
    transport.mockImplementation(async () => json([]));
    create();
    login('alice');
    await idle();
    expect(await service.add(ref('cockpit'))).toBe(true);
    expect(service.pending()).toBe(1);
    expect(service.error()).toContain('sync is unavailable');
    transport
      .mockResolvedValueOnce(json([]))
      .mockResolvedValueOnce(new Response(null, { status: 409 }));
    service.reload();
    await idle();
    expect(service.isSaved(ref('cockpit'))).toBe(false);
    expect(service.pending()).toBe(0);
    expect(service.error()).toContain('100 repositories');
  });

  it('retains a newer removal while its earlier add is in flight', async () => {
    let finish!: (response: Response) => void;
    transport
      .mockResolvedValueOnce(json([]))
      .mockResolvedValueOnce(json([]))
      .mockImplementationOnce(
        () =>
          new Promise((resolve) => {
            finish = resolve;
          }),
      )
      .mockResolvedValueOnce(json([], 2));
    create();
    login('alice');
    await idle();
    const adding = service.add(ref('cockpit'));
    await vi.waitFor(() => expect(transport).toHaveBeenCalledTimes(3));
    const removing = service.remove(ref('cockpit'));
    finish(json([ref('cockpit')], 1));
    expect(await adding).toBe(false);
    expect(await removing).toBe(true);
    expect(service.repositories()).toEqual([]);
    expect(service.pending()).toBe(0);
    expect(transport.mock.calls.at(-1)?.[1]?.method).toBe('DELETE');
  });
});
