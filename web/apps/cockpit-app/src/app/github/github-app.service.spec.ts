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

  it('falls back cleanly when installations endpoint returns 503', async () => {
    const svc = setup();
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(JSON.stringify({ error: 'github_app_not_configured' }), {
        status: 503,
      }),
    );
    const result = await svc.listInstallations('user-1');
    expect(result).toEqual({
      configured: false,
      available: false,
      installations: [],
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
