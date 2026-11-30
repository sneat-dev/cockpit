import { HttpErrorResponse, HttpHeaders } from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
} from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import {
  DefaultSneatAppApiBaseUrl,
  SneatApiAuthTokenBridge,
  SneatApiBaseUrl,
  SneatApiNotAuthenticatedError,
  SneatApiService,
} from '@sneat/api-public';
import { provideSneatPublicBootstrap } from '@sneat/app-public';
import { firstValueFrom } from 'rxjs';
import { provideConsoleAuth } from '../auth/provide-console-auth';
import {
  CONSOLE_API_BASE_URL,
  ConsoleConnectApiService,
  classifyConsoleApiError,
} from './console-connect-api.service';
import { GrantApprovalView } from './console-connect.models';

const SAMPLE_GRANT: GrantApprovalView = {
  machine: {
    id: '0123456789abcdef0123456789abcdef',
    name: 'workstation-01',
  },
  wb_version: '0.211.0',
  os: 'linux',
  arch: 'amd64',
  detail: 'repositories',
  detail_description: 'Sends repository status and aggregate counts.',
  started_at: '2026-11-27T22:00:00Z',
  expires_at: '2026-11-27T22:05:00Z',
  personal_space_id: 'personal-u1',
  eligible_spaces: [],
};

describe('ConsoleConnectApiService and base URL isolation', () => {
  afterEach(() => {
    TestBed.resetTestingModule();
  });

  it('does not override global SneatApiBaseUrl in provideConsoleAuth() and provides CONSOLE_API_BASE_URL', () => {
    const providers = provideConsoleAuth();
    const hasGlobalBaseUrlOverride = providers.some(
      (p) =>
        typeof p === 'object' &&
        p !== null &&
        'provide' in p &&
        p.provide === SneatApiBaseUrl,
    );
    const consoleBaseUrlProvider = providers.find(
      (p) =>
        typeof p === 'object' &&
        p !== null &&
        'provide' in p &&
        p.provide === CONSOLE_API_BASE_URL,
    ) as { useValue?: unknown } | undefined;

    expect(hasGlobalBaseUrlOverride).toBe(false);
    expect(consoleBaseUrlProvider?.useValue).toBe('/v0/');
  });

  it('keeps shared SneatApiService calls on https://api.sneat.cloud/v0/ while routing Console API calls through CONSOLE_API_BASE_URL', async () => {
    TestBed.configureTestingModule({
      providers: [
        provideSneatPublicBootstrap(),
        provideHttpClientTesting(),
        { provide: CONSOLE_API_BASE_URL, useValue: '/v0/' },
      ],
    });

    const httpMock = TestBed.inject(HttpTestingController);
    const tokenBridge = TestBed.inject(SneatApiAuthTokenBridge);
    const sneatApi = TestBed.inject(SneatApiService);
    const consoleApi = TestBed.inject(ConsoleConnectApiService);

    tokenBridge.setExplicitToken('shared-firebase-id-token');

    // Shared Sneat API call (e.g., SneatUserService / users/init_user_record)
    const userInitPromise = firstValueFrom(
      sneatApi.post<{ ok: boolean }>('users/init_user_record', {}),
    );
    const sneatReq = httpMock.expectOne(
      `${DefaultSneatAppApiBaseUrl}users/init_user_record`,
    );
    expect(sneatReq.request.url).toBe(
      'https://api.sneat.cloud/v0/users/init_user_record',
    );
    expect(sneatReq.request.headers.get('Authorization')).toBe(
      'Bearer shared-firebase-id-token',
    );
    sneatReq.flush({ ok: true });
    await expect(userInitPromise).resolves.toEqual({ ok: true });

    // Console API call uses CONSOLE_API_BASE_URL (/v0/) with the same token bridge
    const grantPromise = firstValueFrom(consoleApi.getGrant('BCDF-GHJK'));
    const consoleReq = httpMock.expectOne(
      (req) =>
        req.url === '/v0/console/connect/grant' &&
        req.params.get('user_code') === 'BCDF-GHJK',
    );
    expect(consoleReq.request.headers.get('Authorization')).toBe(
      'Bearer shared-firebase-id-token',
    );
    consoleReq.flush(SAMPLE_GRANT, {
      headers: new HttpHeaders({
        Date: 'Fri, 27 Nov 2026 22:01:00 GMT',
      }),
    });

    const lookup = await grantPromise;
    expect(lookup.grant).toEqual(SAMPLE_GRANT);
    expect(lookup.serverDateMs).toBe(Date.parse('2026-11-27T22:01:00Z'));

    httpMock.verify();
  });

  it('retries GET grant once with a force-refreshed token on 401 and does not retry POST decide', async () => {
    TestBed.configureTestingModule({
      providers: [
        provideSneatPublicBootstrap(),
        provideHttpClientTesting(),
        { provide: CONSOLE_API_BASE_URL, useValue: '/v0/' },
      ],
    });

    const httpMock = TestBed.inject(HttpTestingController);
    const tokenBridge = TestBed.inject(SneatApiAuthTokenBridge);
    const consoleApi = TestBed.inject(ConsoleConnectApiService);

    const resolveToken = vi
      .fn<(forceRefresh: boolean) => Promise<string | undefined>>()
      .mockImplementation(async (forceRefresh) =>
        forceRefresh ? 'refreshed-token' : 'stale-token',
      );
    tokenBridge.beginAuthentication().resolveWithTokenResolver(resolveToken);

    const grantPromise = firstValueFrom(consoleApi.getGrant('BCDF-GHJK'));
    // Wait a microtask for async token resolution
    await Promise.resolve();

    const firstReq = httpMock.expectOne('/v0/console/connect/grant?user_code=BCDF-GHJK');
    expect(firstReq.request.headers.get('Authorization')).toBe(
      'Bearer stale-token',
    );
    firstReq.flush(
      { error: 'unauthorized' },
      { status: 401, statusText: 'Unauthorized' },
    );

    await Promise.resolve();

    const retryReq = httpMock.expectOne('/v0/console/connect/grant?user_code=BCDF-GHJK');
    expect(retryReq.request.headers.get('Authorization')).toBe(
      'Bearer refreshed-token',
    );
    retryReq.flush(SAMPLE_GRANT);

    const result = await grantPromise;
    expect(result.grant).toEqual(SAMPLE_GRANT);
    expect(resolveToken).toHaveBeenNthCalledWith(1, false);
    expect(resolveToken).toHaveBeenNthCalledWith(2, true);

    // POST decide must not retry on 401
    const decidePromise = firstValueFrom(
      consoleApi.decideGrant({ user_code: 'BCDF-GHJK', approve: false }),
    );
    await Promise.resolve();
    const decideReq = httpMock.expectOne('/v0/console/connect/decide');
    decideReq.flush(
      { error: 'unauthorized' },
      { status: 401, statusText: 'Unauthorized' },
    );
    await expect(decidePromise).rejects.toMatchObject({ status: 401 });

    httpMock.verify();
  });

  it('classifies 400, 413, and 422 as rejected and keeps network strictly for status 0 and 5xx', () => {
    expect(
      classifyConsoleApiError(new HttpErrorResponse({ status: 400 })),
    ).toEqual({ kind: 'rejected', status: 400 });
    expect(
      classifyConsoleApiError(new HttpErrorResponse({ status: 413 })),
    ).toEqual({ kind: 'rejected', status: 413 });
    expect(
      classifyConsoleApiError(new HttpErrorResponse({ status: 422 })),
    ).toEqual({ kind: 'rejected', status: 422 });

    expect(
      classifyConsoleApiError(new HttpErrorResponse({ status: 0 })),
    ).toEqual({ kind: 'network', status: 0 });
    expect(
      classifyConsoleApiError(new HttpErrorResponse({ status: 500 })),
    ).toEqual({ kind: 'network', status: 500 });
    expect(
      classifyConsoleApiError(new HttpErrorResponse({ status: 502 })),
    ).toEqual({ kind: 'network', status: 502 });
    expect(
      classifyConsoleApiError(new HttpErrorResponse({ status: 503 })),
    ).toEqual({ kind: 'network', status: 503 });

    expect(
      classifyConsoleApiError(new HttpErrorResponse({ status: 404 })),
    ).toEqual({ kind: 'unknown_code' });
    expect(
      classifyConsoleApiError(new HttpErrorResponse({ status: 401 })),
    ).toEqual({ kind: 'unauthorized' });
    expect(classifyConsoleApiError(SneatApiNotAuthenticatedError)).toEqual({
      kind: 'unauthorized',
    });
    expect(
      classifyConsoleApiError(
        new HttpErrorResponse({
          status: 429,
          headers: new HttpHeaders({ 'Retry-After': '30' }),
        }),
      ),
    ).toEqual({ kind: 'rate_limited', retryAfterSeconds: 30 });
  });
});
