import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { SneatApiBaseUrl } from '@sneat/api-public';
import { CockpitAuthService } from '../auth/cockpit-auth.service';
import { SpacePortfolio } from '../portfolio/space-portfolio';
import { GitHubAuditPageComponent } from './github-audit-page.component';
import { GitHubAuditService } from './github-audit.service';

const failed = () => new Response('{}', { status: 502 });
const installation = {
  installation_id: 7,
  account_login: 'acme',
  account_id: 7,
  account_type: 'Organization',
  repository_selection: 'all',
  suspended: false,
  updated_at: '2026-12-30T00:00:00Z',
};
const secret = {
  id: 1,
  name: 'secret',
  full_name: 'acme/secret',
  owner: 'acme',
  private: true,
  html_url: 'https://github.com/acme/secret',
  default_branch: 'main',
  archived: false,
  fork: false,
  stargazers_count: 0,
  open_issues_count: 0,
  installation_id: 7,
};

describe('GitHub App state on Repositories', () => {
  afterEach(() => vi.unstubAllGlobals());

  async function open(api: {
    installations: () => Response | Promise<Response>;
    repositories: () => Response;
  }) {
    vi.stubGlobal(
      'fetch',
      vi.fn<typeof fetch>(async (url) =>
        String(url).endsWith('/installations')
          ? api.installations()
          : api.repositories(),
      ),
    );
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        { provide: SneatApiBaseUrl, useValue: 'https://api.test/v0' },
        { provide: SpacePortfolio, useValue: { spaces: async () => [] } },
        {
          provide: CockpitAuthService,
          useValue: {
            status: signal('authenticated'),
            user: signal({ uid: 'alice', githubId: '42' }),
            getAccountToken: async () => 'token',
          },
        },
        {
          provide: GitHubAuditService,
          useValue: {
            account: async () => ({ login: 'alice', type: 'User' }),
            cachedAccount: () => undefined,
            organizations: async () => ({ rows: [], more: false }),
            cachedOrganizations: () => undefined,
            repos: async () => ({ rows: [], more: false }),
            cachedRepos: () => undefined,
            getCachedBranchCount: () => null,
          },
        },
      ],
    });
    const fixture = TestBed.createComponent(GitHubAuditPageComponent);
    const settle = async () => {
      for (let i = 0; i < 8; i++) {
        fixture.detectChanges();
        await new Promise((resolve) => setTimeout(resolve));
      }
      fixture.detectChanges();
    };
    await settle();
    const el = fixture.nativeElement as HTMLElement;
    const outage = () =>
      Array.from(el.querySelectorAll('[role=alert]')).find((p) =>
        p.textContent.includes('Could not check the Sneat.dev GitHub App'),
      );
    const retry = async () => {
      outage()?.querySelector('button')?.click();
      await settle();
    };
    return { el, outage, retry, settle };
  }

  it('shows an outage with a Retry instead of an App that is not installed', async () => {
    const api = {
      installations: failed,
      repositories: () =>
        Response.json({
          installations: [installation],
          repositories: [secret],
        }),
    };
    const { el, outage, retry } = await open(api);
    expect(outage()?.textContent).toContain('Retry');
    expect(el.textContent).not.toContain('Install the Sneat.dev GitHub App');

    api.installations = () =>
      Response.json({ configured: true, installations: [installation] });
    await retry();
    expect(outage()).toBeUndefined();
    expect(el.textContent).toContain('acme');
  });

  it('shows an outage with a Retry when only the repositories fail', async () => {
    const api = {
      installations: () =>
        Response.json({ configured: true, installations: [installation] }),
      repositories: failed,
    };
    const { el, outage, retry } = await open(api);
    expect(outage()?.textContent).toContain('Private repositories');

    api.repositories = () =>
      Response.json({ installations: [installation], repositories: [secret] });
    await retry();
    expect(outage()).toBeUndefined();
    expect(el.textContent).toContain('acme');
  });

  it('offers to install the App only after the answer', async () => {
    let answer: (response: Response) => void = () => undefined;
    const { el, settle } = await open({
      installations: () => new Promise((resolve) => (answer = resolve)),
      repositories: failed,
    });
    expect(el.textContent).toContain('Checking the Sneat.dev GitHub App');
    expect(el.textContent).not.toContain('Install the Sneat.dev GitHub App');

    answer(Response.json({ configured: true, installations: [] }));
    await settle();
    expect(el.textContent).not.toContain('Checking the Sneat.dev GitHub App');
    expect(el.textContent).toContain('Install the Sneat.dev GitHub App');
  });

  it('keeps an empty answer that succeeded as not installed', async () => {
    const { el, outage } = await open({
      installations: () =>
        Response.json({ configured: true, installations: [] }),
      repositories: failed,
    });
    expect(outage()).toBeUndefined();
    expect(el.textContent).toContain('Install the Sneat.dev GitHub App');
  });

  it('keeps the paused note for links that are not confirmed', async () => {
    const { el, outage } = await open({
      installations: () =>
        Response.json({
          configured: true,
          installations: [],
          unverified_installation_ids: [7],
        }),
      repositories: failed,
    });
    expect(outage()).toBeUndefined();
    expect(
      el.querySelector('[data-testid=github-app-links-paused]'),
    ).not.toBeNull();
  });
});
