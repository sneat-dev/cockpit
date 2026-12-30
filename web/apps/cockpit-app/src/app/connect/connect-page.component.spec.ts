import { HttpErrorResponse, HttpHeaders } from '@angular/common/http';
import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import {
  ActivatedRoute,
  Router,
  convertToParamMap,
  provideRouter,
} from '@angular/router';
import { BehaviorSubject, Observable, Subject, of, throwError } from 'rxjs';
import { registerIonicons } from '../../register-ionicons';
import {
  CockpitAuthService,
  CockpitAuthStatus,
  CockpitAuthUser,
  clearFreshSignIn,
  markFreshSignIn,
  readPendingReturnUrl,
} from '../auth/cockpit-auth.service';
import {
  AUTH_VERIFICATION_ERROR_MESSAGE,
  ConnectPageComponent,
  REJECTED_REQUEST_MESSAGE,
  UNKNOWN_OR_EXPIRED_CODE_MESSAGE,
} from './connect-page.component';
import {
  CockpitConnectApiService,
  GrantLookupResponse,
} from './cockpit-connect-api.service';
import {
  DecideGrantRequest,
  DecideGrantResult,
  GrantApprovalView,
} from './cockpit-connect.models';

class MockCockpitAuthService extends CockpitAuthService {
  readonly _status = signal<CockpitAuthStatus>('authenticated');
  readonly _user = signal<CockpitAuthUser | null>({
    uid: 'u1',
    email: 'dev@sneat.dev',
    displayName: 'Dev User',
  });

  override readonly status = this._status.asReadonly();
  override readonly user = this._user.asReadonly();

  readonly signOutSpy = vi.fn(async () => {
    this._status.set('notAuthenticated');
    this._user.set(null);
  });

  override signInWithGitHub = vi.fn(async () => undefined);

  override async waitForResolution(): Promise<CockpitAuthStatus> {
    return this._status();
  }

  override async signOut(): Promise<void> {
    await this.signOutSpy();
  }
}

function makeGrant(
  overrides: Partial<GrantApprovalView> = {},
): GrantApprovalView {
  const now = Date.now();
  return {
    machine: {
      id: '0123456789abcdef0123456789abcdef',
      name: 'macbook-pro',
    },
    wb_version: '0.211.0',
    os: 'darwin',
    arch: 'arm64',
    detail: 'repositories',
    detail_description:
      'Sends repository status and aggregate counts while withholding task names, worktree names, and non-default branch names.',
    started_at: new Date(now - 30_000).toISOString(),
    expires_at: new Date(now + 300_000).toISOString(),
    personal_space_id: 'personal-u1',
    eligible_spaces: [
      {
        space_id: 'team-alpha',
        space_type: 'team',
        title: 'Alpha Team',
        role: 'contributor',
        require_share_confirmation: false,
        requested_level: 'full',
        preselected_level: 'repositories',
        selected: true,
      },
      {
        space_id: 'co-acme',
        space_type: 'company',
        title: 'Acme Corp',
        role: 'admin',
        require_share_confirmation: true,
        requested_level: 'summary',
        preselected_level: 'summary',
        selected: false,
      },
    ],
    ...overrides,
  };
}

function makeLookup(
  grant: GrantApprovalView = makeGrant(),
  serverDateMs: number | null = Date.now(),
  receivedAtMs: number = Date.now(),
): GrantLookupResponse {
  return { grant, serverDateMs, receivedAtMs };
}

describe('ConnectPageComponent', () => {
  let queryParams$: BehaviorSubject<ReturnType<typeof convertToParamMap>>;
  let apiMock: {
    getGrant: ReturnType<typeof vi.fn>;
    decideGrant: ReturnType<typeof vi.fn>;
  };
  let authMock: MockCockpitAuthService;

  beforeAll(() => {
    registerIonicons();
  });

  beforeEach(() => {
    sessionStorage.clear();
    clearFreshSignIn();
  });

  async function setup(
    initialParams: Record<string, string> = {},
    configureApi?: (mock: typeof apiMock) => void,
  ) {
    queryParams$ = new BehaviorSubject(convertToParamMap(initialParams));
    apiMock = {
      getGrant: vi.fn(),
      decideGrant: vi.fn(),
    };
    authMock = new MockCockpitAuthService();
    configureApi?.(apiMock);

    await TestBed.configureTestingModule({
      imports: [ConnectPageComponent],
      providers: [
        provideRouter([]),
        {
          provide: ActivatedRoute,
          useValue: { queryParamMap: queryParams$.asObservable() },
        },
        { provide: CockpitConnectApiService, useValue: apiMock },
        { provide: CockpitAuthService, useValue: authMock },
      ],
    }).compileComponents();

    return TestBed.createComponent(ConnectPageComponent);
  }

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
    sessionStorage.clear();
  });

  it('shows the code input form when no code query param is present and auto-formats input', async () => {
    const fixture = await setup();
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    const input = host.querySelector('[data-testid="user-code-input"]');
    expect(input).toBeTruthy();

    const comp = fixture.componentInstance as unknown as {
      onCodeInput: (ev: Event) => void;
      onCodeBlur: () => void;
      codeInput: () => string;
      codeValidation: () => { valid: boolean };
    };

    comp.onCodeInput({ target: { value: 'bcdfghjk' } } as unknown as Event);
    fixture.detectChanges();
    expect(comp.codeInput()).toBe('BCDF-GHJK');
    expect(comp.codeValidation().valid).toBe(true);

    // Invalid character shows validation error after blur
    comp.onCodeInput({ target: { value: 'abcd1234' } } as unknown as Event);
    comp.onCodeBlur();
    fixture.detectChanges();
    expect(comp.codeValidation().valid).toBe(false);
    expect(
      host.querySelector('[data-testid="code-validation-error"]')?.textContent,
    ).toContain('Invalid characters');
  });

  it('loads the grant and displays all REQ:approval-page fields with level capping', async () => {
    const grant = makeGrant();
    const fixture = await setup({ code: 'BCDF-GHJK' }, (mock) => {
      mock.getGrant.mockReturnValue(of(makeLookup(grant)));
    });

    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(apiMock.getGrant).toHaveBeenCalledWith('BCDF-GHJK');

    const host = fixture.nativeElement as HTMLElement;
    expect(
      host.querySelector('[data-testid="grant-machine-name"]')?.textContent,
    ).toContain('macbook-pro');
    expect(
      host.querySelector('[data-testid="grant-machine-id"]')?.textContent,
    ).toContain('0123456789abcdef0123456789abcdef');
    expect(
      host.querySelector('[data-testid="grant-wb-version"]')?.textContent,
    ).toContain('0.211.0');
    expect(
      host.querySelector('[data-testid="grant-platform"]')?.textContent,
    ).toContain('darwin / arm64');
    expect(
      host.querySelector('[data-testid="grant-detail-level"]')?.textContent,
    ).toContain('repositories');
    expect(
      host.querySelector('[data-testid="grant-detail-description"]')
        ?.textContent,
    ).toContain('withholding task names');
    expect(
      host.querySelector('[data-testid="grant-countdown"]')?.textContent,
    ).toMatch(/\d+[ms]/);

    // Personal space checkbox is present (always included and disabled)
    const personalCheckbox = host.querySelector(
      '[data-testid="personal-space-checkbox"]',
    );
    expect(personalCheckbox).toBeTruthy();

    // Machine detail is 'repositories', so share-level options never include 'full'
    const comp = fixture.componentInstance as unknown as {
      shareLevelOptions: () => readonly string[];
      isSpaceSelected: (id: string) => boolean;
      spaceLevel: (id: string) => string;
    };
    expect(comp.shareLevelOptions()).toEqual(['summary', 'repositories']);
    expect(comp.isSpaceSelected('team-alpha')).toBe(true);
    expect(comp.spaceLevel('team-alpha')).toBe('repositories');
    expect(comp.isSpaceSelected('co-acme')).toBe(false);
    expect(comp.spaceLevel('co-acme')).toBe('summary');
  });

  it('approves a grant with selected spaces and displays the terminal-return message', async () => {
    const grant = makeGrant();
    const decideResult: DecideGrantResult = {
      status: 'approved',
      personal_space_id: 'personal-u1',
      shares: [
        { space_id: 'team-alpha', level: 'repositories', state: 'active' },
      ],
    };
    const fixture = await setup({ code: 'BCDF-GHJK' }, (mock) => {
      mock.getGrant.mockReturnValue(of(makeLookup(grant)));
      mock.decideGrant.mockReturnValue(of(decideResult));
    });

    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();

    const approveBtn = fixture.nativeElement.querySelector(
      '[data-testid="approve-button"]',
    ) as HTMLElement;
    approveBtn.click();
    await fixture.whenStable();
    fixture.detectChanges();

    const expectedReq: DecideGrantRequest = {
      user_code: 'BCDF-GHJK',
      approve: true,
      shares: [{ space_id: 'team-alpha', level: 'repositories' }],
    };
    expect(apiMock.decideGrant).toHaveBeenCalledWith(expectedReq);
    expect(
      fixture.nativeElement.querySelector('[data-testid="approved-message"]')
        ?.textContent,
    ).toContain('Machine connected; return to your terminal');
  });

  it('denies a grant and renders the denied state', async () => {
    const grant = makeGrant();
    const fixture = await setup({ user_code: 'BCDF-GHJK' }, (mock) => {
      mock.getGrant.mockReturnValue(of(makeLookup(grant)));
      mock.decideGrant.mockReturnValue(of({ status: 'denied' }));
    });

    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();

    const denyBtn = fixture.nativeElement.querySelector(
      '[data-testid="deny-button"]',
    ) as HTMLElement;
    denyBtn.click();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(apiMock.decideGrant).toHaveBeenCalledWith({
      user_code: 'BCDF-GHJK',
      approve: false,
    });
    expect(
      fixture.nativeElement.querySelector('[data-testid="denied-message"]')
        ?.textContent,
    ).toContain('Connection request denied');
  });

  it('shows one uniform message for unknown, expired, or used codes (404)', async () => {
    const fixture = await setup({ code: 'BCDF-GHJK' }, (mock) => {
      mock.getGrant.mockReturnValue(
        throwError(
          () =>
            new HttpErrorResponse({
              status: 404,
              error: { error: 'unknown_code' },
            }),
        ),
      );
    });

    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();

    const msg = fixture.nativeElement.querySelector(
      '[data-testid="unknown-code-message"]',
    )?.textContent;
    expect(msg).toContain(UNKNOWN_OR_EXPIRED_CODE_MESSAGE);
  });

  it('shows rate-limited (429) state with the Retry-After time', async () => {
    const fixture = await setup({ code: 'BCDF-GHJK' }, (mock) => {
      mock.getGrant.mockReturnValue(
        throwError(
          () =>
            new HttpErrorResponse({
              status: 429,
              headers: new HttpHeaders({ 'Retry-After': '45' }),
              error: { error: 'rate_limited' },
            }),
        ),
      );
    });

    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();

    const msg = fixture.nativeElement.querySelector(
      '[data-testid="rate-limited-message"]',
    )?.textContent;
    expect(msg).toContain('45 seconds');
  });

  it('shows rejected state for 422/413/400 and re-fetches the grant on Reload', async () => {
    const grant = makeGrant();
    const fixture = await setup({ code: 'BCDF-GHJK' }, (mock) => {
      mock.getGrant
        .mockReturnValueOnce(of(makeLookup(grant)))
        .mockReturnValueOnce(of(makeLookup(grant)));
      mock.decideGrant.mockReturnValueOnce(
        throwError(
          () =>
            new HttpErrorResponse({
              status: 422,
              error: { error: 'invalid_space' },
            }),
        ),
      );
    });

    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();

    const approveBtn = fixture.nativeElement.querySelector(
      '[data-testid="approve-button"]',
    ) as HTMLElement;
    approveBtn.click();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(
      fixture.nativeElement.querySelector('[data-testid="rejected-message"]')
        ?.textContent,
    ).toContain(REJECTED_REQUEST_MESSAGE);
    expect(
      fixture.nativeElement.querySelector(
        '[data-testid="network-error-message"]',
      ),
    ).toBeNull();

    const reloadBtn = fixture.nativeElement.querySelector(
      '[data-testid="rejected-reload-button"]',
    ) as HTMLElement;
    reloadBtn.click();
    await fixture.whenStable();
    fixture.detectChanges();

    // Reload re-fetches getGrant and does not re-submit decideGrant
    expect(apiMock.getGrant).toHaveBeenCalledTimes(2);
    expect(apiMock.decideGrant).toHaveBeenCalledTimes(1);
    expect(
      fixture.nativeElement.querySelector('[data-testid="grant-details-card"]'),
    ).toBeTruthy();
  });

  it('shows network error state for status 0 and 5xx and recovers on Retry', async () => {
    const grant = makeGrant();
    const fixture = await setup({ code: 'BCDF-GHJK' }, (mock) => {
      mock.getGrant
        .mockReturnValueOnce(
          throwError(() => new HttpErrorResponse({ status: 503 })),
        )
        .mockReturnValueOnce(of(makeLookup(grant)));
    });

    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(
      fixture.nativeElement.querySelector(
        '[data-testid="network-error-message"]',
      ),
    ).toBeTruthy();

    const retryBtn = fixture.nativeElement.querySelector(
      '[data-testid="network-retry-button"]',
    ) as HTMLElement;
    retryBtn.click();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(apiMock.getGrant).toHaveBeenCalledTimes(2);
    expect(
      fixture.nativeElement.querySelector('[data-testid="grant-details-card"]'),
    ).toBeTruthy();
  });

  it('prevents double-submit while a decision is in flight', async () => {
    const grant = makeGrant();
    const pendingDecide$ = new Subject<DecideGrantResult>();
    const fixture = await setup({ code: 'BCDF-GHJK' }, (mock) => {
      mock.getGrant.mockReturnValue(of(makeLookup(grant)));
      mock.decideGrant.mockReturnValue(
        pendingDecide$ as Observable<DecideGrantResult>,
      );
    });

    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();

    const comp = fixture.componentInstance as unknown as {
      decide: (approve: boolean) => Promise<void>;
    };
    const first = comp.decide(true);
    const second = comp.decide(true);
    const third = comp.decide(false);

    expect(apiMock.decideGrant).toHaveBeenCalledTimes(1);

    pendingDecide$.next({ status: 'approved' });
    pendingDecide$.complete();
    await Promise.all([first, second, third]);
    fixture.detectChanges();

    expect(apiMock.decideGrant).toHaveBeenCalledTimes(1);
    expect(
      fixture.nativeElement.querySelector('[data-testid="approved-message"]'),
    ).toBeTruthy();
  });

  it('ignores a stale decide result or error after navigating to a new grant', async () => {
    const grantA = makeGrant({
      machine: { id: 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa', name: 'machine-a' },
    });
    const grantB = makeGrant({
      machine: { id: 'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb', name: 'machine-b' },
    });
    const grantC = makeGrant({
      machine: { id: 'cccccccccccccccccccccccccccccccc', name: 'machine-c' },
    });
    const pendingDecideA$ = new Subject<DecideGrantResult>();
    const pendingDecideB$ = new Subject<DecideGrantResult>();

    const fixture = await setup({ code: 'BCDF-GHJK' }, (mock) => {
      mock.getGrant
        .mockReturnValueOnce(of(makeLookup(grantA)))
        .mockReturnValueOnce(of(makeLookup(grantB)))
        .mockReturnValueOnce(of(makeLookup(grantC)));
      mock.decideGrant
        .mockReturnValueOnce(pendingDecideA$.asObservable())
        .mockReturnValueOnce(pendingDecideB$.asObservable());
    });

    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();

    const comp = fixture.componentInstance as unknown as {
      decide: (approve: boolean) => Promise<void>;
    };

    // Start deciding Grant A, then switch to Grant B before Grant A resolves
    const decideAPromise = comp.decide(true);
    queryParams$.next(convertToParamMap({ code: 'LMNP-QRST' }));
    await fixture.whenStable();
    fixture.detectChanges();

    // Now Grant A resolves with approved — must be ignored!
    pendingDecideA$.next({ status: 'approved' });
    pendingDecideA$.complete();
    await decideAPromise;
    fixture.detectChanges();

    expect(
      fixture.nativeElement.querySelector('[data-testid="grant-machine-name"]')
        ?.textContent,
    ).toContain('machine-b');
    expect(
      fixture.nativeElement.querySelector('[data-testid="approved-message"]'),
    ).toBeNull();

    // Start deciding Grant B, switch to Grant C, then fail Grant B with 500 — must be ignored!
    const decideBPromise = comp.decide(false);
    queryParams$.next(convertToParamMap({ code: 'VWXZ-BCDF' }));
    await fixture.whenStable();
    fixture.detectChanges();

    pendingDecideB$.error(new HttpErrorResponse({ status: 500 }));
    await decideBPromise;
    fixture.detectChanges();

    expect(
      fixture.nativeElement.querySelector('[data-testid="grant-machine-name"]')
        ?.textContent,
    ).toContain('machine-c');
    expect(
      fixture.nativeElement.querySelector(
        '[data-testid="network-error-message"]',
      ),
    ).toBeNull();
  });

  it('signs out BEFORE navigating to /login on a 401 and preserves returnUrl', async () => {
    const events: string[] = [];
    let resolveSignOut!: () => void;
    const signOutDone = new Promise<void>((resolve) => {
      resolveSignOut = resolve;
    });
    const fixture = await setup({}, (mock) => {
      mock.getGrant.mockReturnValue(
        throwError(() => new HttpErrorResponse({ status: 401 })),
      );
    });

    authMock.signOutSpy.mockImplementation(async () => {
      events.push('signOut:start');
      await signOutDone;
      authMock._status.set('notAuthenticated');
      authMock._user.set(null);
      events.push('signOut:end');
    });

    const router = TestBed.inject(Router);
    const navSpy = vi
      .spyOn(router, 'navigate')
      .mockImplementation(async () => {
        events.push('navigate');
        return true;
      });

    queryParams$.next(convertToParamMap({ code: 'BCDF-GHJK' }));
    fixture.detectChanges();

    await vi.waitFor(() => {
      expect(events).toEqual(['signOut:start']);
    });
    // Must not navigate to /login before signOut() resolves
    await Promise.resolve();
    expect(navSpy).not.toHaveBeenCalled();

    resolveSignOut();
    await vi.waitFor(() => {
      expect(events).toEqual(['signOut:start', 'signOut:end', 'navigate']);
    });
    expect(readPendingReturnUrl()).toBe('/connect?code=BCDF-GHJK');
    expect(navSpy).toHaveBeenCalledWith(['/login'], {
      queryParams: { returnUrl: '/connect?code=BCDF-GHJK' },
      replaceUrl: true,
    });
  });

  it('shows the verification error state instead of looping when 401 happens right after a fresh sign-in', async () => {
    markFreshSignIn();
    const fixture = await setup({}, (mock) => {
      mock.getGrant.mockReturnValue(
        throwError(() => new HttpErrorResponse({ status: 401 })),
      );
    });

    const router = TestBed.inject(Router);
    const navSpy = vi.spyOn(router, 'navigate').mockResolvedValue(true);

    queryParams$.next(convertToParamMap({ code: 'BCDF-GHJK' }));
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(authMock.signOutSpy).not.toHaveBeenCalled();
    expect(navSpy).not.toHaveBeenCalled();
    expect(
      fixture.nativeElement.querySelector('[data-testid="auth-error-message"]')
        ?.textContent,
    ).toContain(AUTH_VERIFICATION_ERROR_MESSAGE);

    // Clicking "Sign in again" signs out first and navigates to /login with returnUrl
    const signInAgainBtn = fixture.nativeElement.querySelector(
      '[data-testid="auth-error-sign-in-button"]',
    ) as HTMLElement;
    signInAgainBtn.click();
    await fixture.whenStable();

    expect(authMock.signOutSpy).toHaveBeenCalledTimes(1);
    expect(navSpy).toHaveBeenCalledWith(['/login'], {
      queryParams: { returnUrl: '/connect?code=BCDF-GHJK' },
      replaceUrl: true,
    });
  });

  it('computes countdown from server Date header and fallback duration without comparing expires_at to browser Date.now()', async () => {
    vi.useFakeTimers();
    // Browser clock is 2 hours ahead of server timestamps!
    const skewedNow = Date.parse('2026-11-28T00:00:00Z');
    vi.setSystemTime(skewedNow);

    const grant = makeGrant({
      started_at: '2026-11-27T22:00:00Z',
      expires_at: '2026-11-27T22:05:00Z',
    });

    // 1. With response Date header (22:01:00Z -> 4m 00s left despite browser being at 00:00:00Z)
    const fixture = await setup({ code: 'BCDF-GHJK' }, (mock) => {
      mock.getGrant
        .mockReturnValueOnce(
          of(
            makeLookup(
              grant,
              Date.parse('2026-11-27T22:01:00Z'),
              skewedNow,
            ),
          ),
        )
        .mockReturnValueOnce(of(makeLookup(grant, null, skewedNow + 10_000)));
    });

    fixture.detectChanges();
    await Promise.resolve();
    fixture.detectChanges();

    expect(
      fixture.nativeElement.querySelector('[data-testid="grant-countdown"]')
        ?.textContent,
    ).toContain('4m 00s');

    vi.advanceTimersByTime(10_000);
    fixture.detectChanges();
    expect(
      fixture.nativeElement.querySelector('[data-testid="grant-countdown"]')
        ?.textContent,
    ).toContain('3m 50s');

    // 2. Without response Date header -> falls back to expires_at - started_at (5m 00s)
    queryParams$.next(convertToParamMap({ code: 'LMNP-QRST' }));
    await Promise.resolve();
    fixture.detectChanges();

    expect(
      fixture.nativeElement.querySelector('[data-testid="grant-countdown"]')
        ?.textContent,
    ).toContain('5m 00s');

    vi.advanceTimersByTime(5_000);
    fixture.detectChanges();
    expect(
      fixture.nativeElement.querySelector('[data-testid="grant-countdown"]')
        ?.textContent,
    ).toContain('4m 55s');
  });

  async function openGrant(configureApi?: (mock: typeof apiMock) => void) {
    const fixture = await setup({ code: 'BCDF-GHJK' }, (mock) => {
      mock.getGrant.mockReturnValue(of(makeLookup()));
      configureApi?.(mock);
    });
    document.body.append(fixture.nativeElement);
    await settle(fixture);
    return { fixture, host: fixture.nativeElement as HTMLElement };
  }

  async function settle(fixture: Awaited<ReturnType<typeof setup>>) {
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
  }

  function byTestId(host: HTMLElement, id: string): HTMLElement {
    const element = host.querySelector<HTMLElement>(`[data-testid="${id}"]`);
    if (!element) throw new Error(`Missing ${id}.`);
    return element;
  }

  it('says what wb is, links to the setup guide, and copies the command', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    vi.stubGlobal('navigator', { clipboard: { writeText } });
    try {
      const fixture = await setup();
      await settle(fixture);
      const host = fixture.nativeElement as HTMLElement;

      expect(host.textContent).toContain('Sneat Workbench');
      expect(byTestId(host, 'setup-guide-link').getAttribute('href')).toBe(
        'https://sneat.dev/cockpit/docs/',
      );

      const copy = byTestId(host, 'copy-command-button');
      expect(copy.textContent).toContain('Copy command');
      copy.click();
      await settle(fixture);
      expect(writeText).toHaveBeenCalledWith('wb cockpit connect');
      const status = byTestId(host, 'copy-command-status');
      expect(status.getAttribute('role')).toBe('status');
      expect(status.textContent).toContain('Command copied');

      writeText.mockRejectedValue(new Error('denied'));
      copy.click();
      await settle(fixture);
      expect(status.textContent).toContain('Select the command and copy it');
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it.each([
    ['approve-button', 'approved', 'approved-message'],
    ['deny-button', 'denied', 'denied-message'],
  ] as const)(
    'moves the focus from %s to the heading of the %s result',
    async (button, status, heading) => {
      const { fixture, host } = await openGrant((mock) =>
        mock.decideGrant.mockReturnValue(of({ status })),
      );
      byTestId(host, button).click();
      await settle(fixture);
      await vi.waitFor(() =>
        expect(document.activeElement?.getAttribute('data-testid')).toBe(
          heading,
        ),
      );
    },
  );

  it('names the space in each share level menu and keeps the confirmation note readable', async () => {
    const { host } = await openGrant();
    const label = (id: string) =>
      (byTestId(host, id) as HTMLElement & { label?: string }).label;
    expect(label('space-level-team-alpha')).toBe('Share level for Alpha Team');
    expect(label('space-level-co-acme')).toBe('Share level for Acme Corp');

    const note = byTestId(host, 'space-confirmation-note');
    expect(note.textContent).toContain('Requires admin confirmation');
    expect(note.classList).not.toContain('ion-color-warning');
    expect(note.classList).toContain('cockpit-confirmation-note');
  });

  it.each([
    ['account_unavailable', 'no active Sneat account record'],
    ['personal_space_required', 'Create your personal space in Sneat'],
    ['personal_space_unavailable', 'cannot use your personal space'],
  ])(
    'explains %s after Approve, moves the focus to it, and approves on Try again',
    async (code, text) => {
      const { fixture, host } = await openGrant((mock) =>
        mock.decideGrant
          .mockReturnValueOnce(
            throwError(
              () =>
                new HttpErrorResponse({ status: 409, error: { error: code } }),
            ),
          )
          .mockReturnValueOnce(of({ status: 'approved' })),
      );
      byTestId(host, 'approve-button').click();
      await settle(fixture);

      await vi.waitFor(() =>
        expect(document.activeElement?.getAttribute('data-testid')).toBe(
          'account-problem-heading',
        ),
      );
      const card = byTestId(host, 'connect-account-problem-card');
      expect(card.textContent).toContain(text);
      expect(card.textContent).not.toContain('network');
      expect(card.textContent).not.toContain(code);
      expect(byTestId(host, 'open-sneat-link').getAttribute('href')).toBe(
        'https://sneat.app/',
      );

      byTestId(host, 'account-problem-retry-button').click();
      await settle(fixture);
      expect(apiMock.decideGrant).toHaveBeenCalledTimes(2);
      expect(byTestId(host, 'approved-message')).toBeTruthy();
    },
  );

  it('explains an account problem found while the request loads', async () => {
    const { fixture, host } = await openGrant((mock) =>
      mock.getGrant
        .mockReset()
        .mockReturnValueOnce(
          throwError(
            () =>
              new HttpErrorResponse({
                status: 409,
                error: { error: 'personal_space_unavailable' },
              }),
          ),
        )
        .mockReturnValueOnce(of(makeLookup())),
    );
    byTestId(host, 'account-problem-retry-button').click();
    await settle(fixture);
    expect(byTestId(host, 'grant-details-card')).toBeTruthy();
  });

  it('lets the user enter another code when an account problem blocks the lookup', async () => {
    const { fixture, host } = await openGrant((mock) =>
      mock.getGrant.mockReset().mockReturnValue(
        throwError(
          () =>
            new HttpErrorResponse({
              status: 409,
              error: { error: 'personal_space_unavailable' },
            }),
        ),
      ),
    );
    const navigate = vi
      .spyOn(TestBed.inject(Router), 'navigate')
      .mockResolvedValue(true);
    byTestId(host, 'account-problem-another-code-button').click();
    await settle(fixture);
    expect(navigate).toHaveBeenCalledWith(['/connect'], { replaceUrl: true });
    expect(byTestId(host, 'user-code-input')).toBeTruthy();
    expect(
      host.querySelector('[data-testid="connect-account-problem-card"]'),
    ).toBeNull();
  });
});
