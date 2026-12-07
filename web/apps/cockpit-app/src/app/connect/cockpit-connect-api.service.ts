import {
  HttpClient,
  HttpErrorResponse,
  HttpHeaders,
  HttpParams,
} from '@angular/common/http';
import { Injectable, InjectionToken, inject } from '@angular/core';
import {
  SneatApiAuthTokenBridge,
  SneatApiNotAuthenticatedError,
} from '@sneat/api-public';
import { Observable, catchError, map, switchMap, throwError } from 'rxjs';
import { cockpitApiBaseUrl } from '../../environments/environment';
import {
  DecideGrantRequest,
  DecideGrantResult,
  GrantApprovalView,
  parseHttpDateMs,
  parseRetryAfterSeconds,
} from './cockpit-connect.models';

/**
 * Dedicated base-URL token for Cockpit API requests (`/v0/`). Kept separate from
 * `@sneat/api`'s `SneatApiBaseUrl` so shared Sneat services (such as
 * `SneatUserService` and `users/init_user_record`) continue targeting the
 * default Sneat API (`https://api.sneat.cloud/v0/`).
 */
export const COCKPIT_API_BASE_URL = new InjectionToken<string>(
  'COCKPIT_API_BASE_URL',
  {
    providedIn: 'root',
    factory: () => cockpitApiBaseUrl(),
  },
);

export interface GrantLookupResponse {
  readonly grant: GrantApprovalView;
  readonly serverDateMs: number | null;
  readonly receivedAtMs: number;
}

export type CockpitApiError =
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
  private readonly baseUrl = inject(COCKPIT_API_BASE_URL);

  getGrant(userCode: string): Observable<GrantLookupResponse> {
    const params = new HttpParams().set('user_code', userCode);
    const url = this.buildUrl('cockpit/connect/grant');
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
    const url = this.buildUrl('cockpit/connect/decide');
    return this.withAuth(
      (headers) =>
        this.httpClient.post<DecideGrantResult>(url, request, { headers }),
      false,
    );
  }

  private buildUrl(endpoint: string): string {
    const base = this.baseUrl.endsWith('/')
      ? this.baseUrl
      : `${this.baseUrl}/`;
    const path = endpoint.startsWith('/') ? endpoint.slice(1) : endpoint;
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
