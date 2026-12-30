import { DOCUMENT, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import {
  ActivatedRoute,
  convertToParamMap,
  provideRouter,
} from '@angular/router';
import { SneatApiBaseUrl } from '@sneat/api-public';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { CockpitAuthService } from '../auth/cockpit-auth.service';
import { GitHubAppConfirmAccessComponent } from './github-app-confirm-access.component';
import { GitHubAppSetupPageComponent } from './github-app-setup-page.component';

const linkUrl = 'https://api.test/v0/cockpit/github/installations/link';
const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), { status });

describe('GitHub App setup page', () => {
  const assign = vi.fn<(url: string) => void>();
  const fetchMock = vi.fn<typeof fetch>();

  beforeEach(() => {
    sessionStorage.clear();
    assign.mockReset();
    fetchMock.mockReset();
    fetchMock.mockImplementation(async (url) =>
      String(url) === linkUrl
        ? json({ account_login: 'acme', account_type: 'Organization' })
        : json({
            configured: true,
            installations: [],
            oauth_client_id: 'Iv1.test',
          }),
    );
    vi.stubGlobal('fetch', fetchMock);
  });
  afterEach(() => vi.unstubAllGlobals());

  async function open(query: Record<string, string>) {
    TestBed.resetTestingModule();
    // The page only needs the address bar of the browser's document.
    const page = new Proxy(document, {
      get(target, key) {
        if (key === 'location')
          return { origin: 'https://cockpit.test', assign };
        const value = Reflect.get(target, key, target);
        return typeof value === 'function' ? value.bind(target) : value;
      },
    });
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        { provide: SneatApiBaseUrl, useValue: 'https://api.test/v0' },
        {
          provide: CockpitAuthService,
          useValue: {
            user: signal({ uid: 'user-1' }),
            status: signal('authenticated'),
            getAccountToken: async () => 'token',
          },
        },
        {
          provide: ActivatedRoute,
          useValue: { snapshot: { queryParamMap: convertToParamMap(query) } },
        },
        { provide: DOCUMENT, useValue: page },
      ],
    });
    const fixture = TestBed.createComponent(GitHubAppSetupPageComponent);
    const element: HTMLElement = fixture.nativeElement;
    const settle = async () => {
      for (let i = 0; i < 5; i++) {
        await fixture.whenStable();
        await new Promise((resolve) => setTimeout(resolve));
      }
      fixture.detectChanges();
    };
    fixture.detectChanges();
    await settle();
    return { element, settle };
  }

  const linkBodies = () =>
    fetchMock.mock.calls
      .filter(([url]) => String(url) === linkUrl)
      .map(([, init]) => JSON.parse(String(init?.body)));

  async function goToGitHub(): Promise<string> {
    await open({ installation_id: '777', setup_action: 'install' });
    const url = new URL(assign.mock.calls[0][0]);
    expect(url.origin + url.pathname).toBe(
      'https://github.com/login/oauth/authorize',
    );
    expect(url.searchParams.get('client_id')).toBe('Iv1.test');
    expect(url.searchParams.get('redirect_uri')).toBe(
      'https://cockpit.test/github-app/setup',
    );
    return url.searchParams.get('state') ?? '';
  }

  it('signs in to GitHub before linking', async () => {
    const state = await goToGitHub();
    expect(state).toHaveLength(36);
    expect(linkBodies()).toEqual([]);

    const { element } = await open({ code: 'code-1', state });
    expect(linkBodies()).toEqual([{ installation_id: 777, code: 'code-1' }]);
    expect(element.textContent).toContain('Connected acme');
    expect(assign).toHaveBeenCalledTimes(1);
  });

  it('does not use a code that this browser did not ask for', async () => {
    await goToGitHub();
    const { element } = await open({ code: 'attacker', state: 'other' });
    expect(linkBodies()).toEqual([]);
    expect(element.textContent).toContain('Missing or invalid installation');
  });

  it('ignores a code that came with the installation itself', async () => {
    await open({ code: 'unasked', installation_id: '777' });
    expect(linkBodies()).toEqual([]);
    expect(assign).toHaveBeenCalledTimes(1);
  });

  it('starts a new sign-in when the user retries', async () => {
    const state = await goToGitHub();
    const { element, settle } = await open({ error: 'access_denied', state });
    expect(linkBodies()).toEqual([]);
    expect(element.textContent).toContain('GitHub did not confirm your access');
    element.querySelector('button')?.click();
    await settle();
    expect(assign).toHaveBeenCalledTimes(2);
  });

  it('says that linking is off without an OAuth client', async () => {
    fetchMock.mockImplementation(async () =>
      json({ configured: true, installations: [] }),
    );
    const { element } = await open({ installation_id: '777' });
    expect(assign).not.toHaveBeenCalled();
    expect(element.textContent).toContain('not configured on this server yet');
  });

  it('says that the server cannot be reached', async () => {
    fetchMock.mockImplementation(async () => json({}, 500));
    const { element } = await open({ installation_id: '777' });
    expect(element.textContent).toContain('Please try again');
  });

  it('asks to confirm each installation that is not verified', async () => {
    TestBed.resetTestingModule();
    TestBed.configureTestingModule({ providers: [provideRouter([])] });
    const fixture = TestBed.createComponent(GitHubAppConfirmAccessComponent);
    fixture.componentRef.setInput('installationIds', [5, 6]);
    fixture.detectChanges();
    const element: HTMLElement = fixture.nativeElement;
    // The server has linking off, so there is nothing to confirm.
    expect(element.querySelectorAll('a')).toHaveLength(0);
    expect(element.textContent).toContain('are paused');

    fixture.componentRef.setInput('linkingOn', true);
    fixture.detectChanges();
    expect(element.textContent).not.toContain('are paused');
    expect(
      [...element.querySelectorAll('a')].map((a) => a.getAttribute('href')),
    ).toEqual([
      '/github-app/setup?installation_id=5',
      '/github-app/setup?installation_id=6',
    ]);
  });
});
