import {
  HttpClient,
  HttpErrorResponse,
  HttpHeaders,
  HttpParams,
} from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import {
  DefaultSneatAppApiBaseUrl,
  SneatApiAuthTokenBridge,
  SneatApiBaseUrl,
  SneatApiNotAuthenticatedError,
} from '@sneat/api-public';
import { Observable, catchError, map, switchMap, throwError } from 'rxjs';
import {
  DecideGrantRequest,
  DecideGrantResult,
  GrantApprovalView,
  parseHttpDateMs,
  parseRetryAfterSeconds,
} from './cockpit-connect.models';

export interface GrantLookupResponse {
  readonly grant: GrantApprovalView;
  readonly serverDateMs: number | null;
  readonly receivedAtMs: number;
}

const ACCOUNT_PROBLEMS = [
  'account_unavailable',
  'personal_space_required',
  'personal_space_unavailable',
] as const;

/** A state of the user's Sneat account that no retry repairs by itself. */
export type AccountProblem = (typeof ACCOUNT_PROBLEMS)[number];

export type CockpitApiError =
  | { readonly kind: 'account'; readonly problem: AccountProblem }
  | { readonly kind: 'unknown_code' }
  | { readonly kind: 'rate_limited'; readonly retryAfterSeconds: number | null }
  | { readonly kind: 'unauthorized' }
  | { readonly kind: 'rejected'; readonly status: number }
  | { readonly kind: 'network'; readonly status?: number };

export function classifyCockpitApiError(err: unknown): CockpitApiError {
  if (err === SneatApiNotAuthenticatedError) {
    return { kind: 'unauthorized' };
  }
  if (err instanceof HttpErrorResponse) {
    if (err.status === 404) {
      return { kind: 'unknown_code' };
    }
    if (err.status === 429) {
      const retryAfterHeader = err.headers?.get('Retry-After');
      const serverNowMs =
        parseHttpDateMs(err.headers?.get('Date')) ?? Date.now();
      return {
        kind: 'rate_limited',
        retryAfterSeconds: parseRetryAfterSeconds(
          retryAfterHeader,
          serverNowMs,
        ),
      };
    }
    if (err.status === 401) {
      return { kind: 'unauthorized' };
    }
    if (err.status === 409) {
      const code: unknown = err.error?.error;
      const problem = ACCOUNT_PROBLEMS.find((known) => known === code);
      if (problem) return { kind: 'account', problem };
    }
    if (err.status === 0 || err.status >= 500) {
      return { kind: 'network', status: err.status };
    }
    if (err.status >= 400 && err.status < 500) {
      return { kind: 'rejected', status: err.status };
    }
    return { kind: 'network', status: err.status };
  }
  return { kind: 'network' };
}

@Injectable({ providedIn: 'root' })
export class CockpitConnectApiService {
  private readonly httpClient = inject(HttpClient);
  private readonly authTokenBridge = inject(SneatApiAuthTokenBridge);
  private readonly apiBaseUrl =
    inject(SneatApiBaseUrl, { optional: true }) ?? DefaultSneatAppApiBaseUrl;

  getGrant(userCode: string): Observable<GrantLookupResponse> {
    const params = new HttpParams().set('user_code', userCode);
    const url = this.buildUrl('/cockpit/connect/grant');
    return this.withAuth(
      (headers) =>
        this.httpClient.get<GrantApprovalView>(url, {
          headers,
          params,
          observe: 'response',
        }),
      true,
    ).pipe(
      map((response) => {
        const grant = response.body;
        if (!grant) {
          throw new Error('Empty grant response');
        }
        return {
          grant,
          serverDateMs: parseHttpDateMs(response.headers.get('Date')),
          receivedAtMs: Date.now(),
        };
      }),
    );
  }

  decideGrant(request: DecideGrantRequest): Observable<DecideGrantResult> {
    const url = this.buildUrl('/cockpit/connect/decide');
    return this.withAuth(
      (headers) =>
        this.httpClient.post<DecideGrantResult>(url, request, { headers }),
      false,
    );
  }

  private buildUrl(endpoint: string): string {
    const base = this.apiBaseUrl.replace(/\/+$/, '');
    const path = endpoint.startsWith('/') ? endpoint : `/${endpoint}`;
    return `${base}${path}`;
  }

  private withAuth<T>(
    request: (headers: HttpHeaders) => Observable<T>,
    retryUnauthorized = false,
  ): Observable<T> {
    return this.authTokenBridge.resolvedToken(false).pipe(
      switchMap((token) =>
        request(new HttpHeaders({ Authorization: `Bearer ${token}` })).pipe(
          catchError((error: unknown) => {
            if (
              !retryUnauthorized ||
              !(error instanceof HttpErrorResponse) ||
              error.status !== 401
            ) {
              return throwError(() => error);
            }
            return this.authTokenBridge.resolvedToken(true).pipe(
              switchMap((refreshedToken) =>
                request(
                  new HttpHeaders({
                    Authorization: `Bearer ${refreshedToken}`,
                  }),
                ),
              ),
            );
          }),
        ),
      ),
    );
  }
}
