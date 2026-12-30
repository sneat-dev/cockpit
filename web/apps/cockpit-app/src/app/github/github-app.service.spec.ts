import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { SneatApiBaseUrl } from '@sneat/api-public';
import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  CockpitAuthService,
  CockpitAuthStatus,
  CockpitAuthUser,
} from '../auth/cockpit-auth.service';
import { GitHubAppService } from './github-app.service';

class StubAuthService extends CockpitAuthService {
  readonly status = signal<CockpitAuthStatus>('authenticated');
  readonly user = signal<CockpitAuthUser | null>({
    uid: 'user-1',
    githubId: '42',
  });
  waitForResolution = () => Promise.resolve<CockpitAuthStatus>('authenticated');
  signInWithGitHub = () => Promise.resolve();
  signOut = () => Promise.resolve();
  override getAccountToken = vi.fn().mockResolvedValue('fb-token-123');
}

describe('GitHubAppService', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  function setup(): GitHubAppService {
    TestBed.configureTestingModule({
      providers: [
        { provide: CockpitAuthService, useClass: StubAuthService },
        { provide: SneatApiBaseUrl, useValue: 'https://api.sneat.cloud/v0' },
      ],
    });
    return TestBed.inject(GitHubAppService);
  }

  const failures: [string, () => Promise<Response>][] = [
    ['an error response', async () => new Response('{}', { status: 503 })],
    ['no connection', () => Promise.reject(new TypeError('Failed to fetch'))],
    ['a response that is not JSON', async () => new Response('<html>')],
  ];

  it.each(failures)(
    'reports a failed read instead of an empty list after %s',
    async (_, respond) => {
      const svc = setup();
      vi.spyOn(globalThis, 'fetch').mockImplementation(respond);
      await expect(svc.listInstallations('user-1')).rejects.toThrow(
        'Could not check the Sneat.dev GitHub App',
      );
      await expect(svc.listRepositories('user-1')).rejects.toThrow(
        'Could not check the Sneat.dev GitHub App',
      );
    },
  );

  it('keeps an empty answer that succeeded empty', async () => {
    const svc = setup();
    vi.spyOn(globalThis, 'fetch').mockImplementation(async () =>
      Response.json({ configured: true, installations: [], repositories: [] }),
    );
    expect(await svc.listInstallations('user-1')).toEqual({
      configured: true,
      installations: [],
      oauthClientId: undefined,
      unverifiedInstallationIds: [],
    });
    expect(await svc.listRepositories('user-1')).toEqual({
      installations: [],
      repositories: [],
    });
  });

  it('links an installation with bearer auth', async () => {
    const svc = setup();
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(
        JSON.stringify({
          installation_id: 777,
          account_login: 'sneat-dev',
          account_id: 101,
          account_type: 'Organization',
          repository_selection: 'all',
          suspended: false,
          updated_at: '2026-12-07T00:00:00Z',
        }),
        { status: 200 },
      ),
    );
    const linked = await svc.linkInstallation('user-1', 777, 'code-1');
    expect(linked.account_login).toBe('sneat-dev');
    expect(fetchSpy).toHaveBeenCalledWith(
      'https://api.sneat.cloud/v0/cockpit/github/installations/link',
      expect.objectContaining({
        method: 'POST',
        body: JSON.stringify({ installation_id: 777, code: 'code-1' }),
      }),
    );
  });

  it.each([
    [403, 'cannot access that installation'],
    [422, 'sign-in has expired'],
    [503, 'not configured'],
  ])('explains a refused link with status %i', async (status, message) => {
    const svc = setup();
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response('{}', { status }),
    );
    await expect(svc.linkInstallation('user-1', 777, 'code')).rejects.toThrow(
      message,
    );
  });
});
