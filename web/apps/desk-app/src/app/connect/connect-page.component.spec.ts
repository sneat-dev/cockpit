import { HttpErrorResponse, HttpHeaders } from '@angular/common/http';
import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import {
  ActivatedRoute,
  convertToParamMap,
  provideRouter,
} from '@angular/router';
import { BehaviorSubject, Observable, Subject, of, throwError } from 'rxjs';
import { registerIonicons } from '../../register-ionicons';
import {
  DeskAuthService,
  DeskAuthStatus,
  DeskAuthUser,
} from '../auth/desk-auth.service';
import {
  ConnectPageComponent,
  UNKNOWN_OR_EXPIRED_CODE_MESSAGE,
} from './connect-page.component';
import { DeskConnectApiService } from './desk-connect-api.service';
import {
  DecideGrantRequest,
  DecideGrantResult,
  GrantApprovalView,
} from './desk-connect.models';

class MockDeskAuthService extends DeskAuthService {
  readonly status = signal<DeskAuthStatus>('authenticated').asReadonly();
  readonly user = signal<DeskAuthUser | null>({
    uid: 'u1',
    email: 'dev@sneat.dev',
    displayName: 'Dev User',
  }).asReadonly();

  override async waitForResolution(): Promise<DeskAuthStatus> {
    return 'authenticated';
  }

  override async signOut(): Promise<void> {
    return;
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

describe('ConnectPageComponent', () => {
  let queryParams$: BehaviorSubject<ReturnType<typeof convertToParamMap>>;
  let apiMock: {
    getGrant: ReturnType<typeof vi.fn>;
    decideGrant: ReturnType<typeof vi.fn>;
  };

  beforeAll(() => {
    registerIonicons();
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
    configureApi?.(apiMock);

    await TestBed.configureTestingModule({
      imports: [ConnectPageComponent],
      providers: [
        provideRouter([]),
        {
          provide: ActivatedRoute,
          useValue: { queryParamMap: queryParams$.asObservable() },
        },
        { provide: DeskConnectApiService, useValue: apiMock },
        { provide: DeskAuthService, useClass: MockDeskAuthService },
      ],
    }).compileComponents();

    return TestBed.createComponent(ConnectPageComponent);
  }

  afterEach(() => {
    vi.restoreAllMocks();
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
      mock.getGrant.mockReturnValue(of(grant));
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
      mock.getGrant.mockReturnValue(of(grant));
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
      mock.getGrant.mockReturnValue(of(grant));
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

  it('shows network error state and recovers on Retry', async () => {
    const grant = makeGrant();
    const fixture = await setup({ code: 'BCDF-GHJK' }, (mock) => {
      mock.getGrant
        .mockReturnValueOnce(
          throwError(() => new HttpErrorResponse({ status: 0 })),
        )
        .mockReturnValueOnce(of(grant));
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
      mock.getGrant.mockReturnValue(of(grant));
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
});
