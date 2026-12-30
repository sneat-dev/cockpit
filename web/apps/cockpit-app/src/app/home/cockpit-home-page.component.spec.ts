import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { SneatApiBaseUrl } from '@sneat/api-public';
import { of } from 'rxjs';
import { CockpitAuthService } from '../auth/cockpit-auth.service';
import { GitHubAuditService } from '../github/github-audit.service';
import { CockpitHomePageComponent } from './cockpit-home-page.component';
import { PersonalMachinesService } from './personal-machines.service';

describe('GitHub App state on Home', () => {
  afterEach(() => vi.unstubAllGlobals());

  async function open(respond: () => Promise<Response>) {
    const fetchMock = vi.fn<typeof fetch>(respond);
    vi.stubGlobal('fetch', fetchMock);
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        { provide: SneatApiBaseUrl, useValue: 'https://api.test/v0' },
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
            organizations: async () => ({ rows: [], more: false }),
            publicTotals: async () => [1, 0, 0],
          },
        },
      ],
    }).overrideComponent(CockpitHomePageComponent, {
      set: {
        providers: [
          {
            provide: PersonalMachinesService,
            useValue: { list: () => of([]) },
          },
        ],
      },
    });
    const fixture = TestBed.createComponent(CockpitHomePageComponent);
    const settle = async () => {
      for (let i = 0; i < 5; i++) {
        fixture.detectChanges();
        await new Promise((resolve) => setTimeout(resolve));
      }
      fixture.detectChanges();
    };
    await settle();
    return { el: fixture.nativeElement as HTMLElement, fetchMock, settle };
  }
  const empty = async () =>
    Response.json({ configured: true, installations: [] });

  it('shows an outage with a Retry that recovers', async () => {
    const { el, fetchMock, settle } = await open(
      async () => new Response('{}', { status: 502 }),
    );
    const alert = Array.from(el.querySelectorAll('[role=alert]')).find((p) =>
      p.textContent.includes('GitHub App status unavailable'),
    );
    expect(alert).toBeDefined();
    expect(el.textContent).not.toContain('Install the Sneat.dev GitHub App');

    fetchMock.mockImplementation(empty);
    alert?.querySelector('button')?.click();
    await settle();
    expect(el.textContent).not.toContain('GitHub App status unavailable');
    expect(el.textContent).toContain('Install the Sneat.dev GitHub App');
  });

  it('offers to install the App after an empty answer that succeeded', async () => {
    const { el } = await open(empty);
    expect(el.textContent).not.toContain('GitHub App status unavailable');
    expect(el.textContent).toContain('Install the Sneat.dev GitHub App');
  });
});
