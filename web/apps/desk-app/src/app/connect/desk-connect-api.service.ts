import { HttpErrorResponse, HttpParams } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { Observable } from 'rxjs';
import {
  DecideGrantRequest,
  DecideGrantResult,
  GrantApprovalView,
  parseRetryAfterSeconds,
} from './desk-connect.models';

export type DeskApiError =
  | { readonly kind: 'unknown_code' }
  | { readonly kind: 'rate_limited'; readonly retryAfterSeconds: number | null }
  | { readonly kind: 'unauthorized' }
  | { readonly kind: 'network'; readonly status?: number };

export function classifyDeskApiError(err: unknown): DeskApiError {
  if (err instanceof HttpErrorResponse) {
    if (err.status === 404) {
      return { kind: 'unknown_code' };
    }
    if (err.status === 429) {
      const retryAfterHeader = err.headers?.get('Retry-After');
      return {
        kind: 'rate_limited',
        retryAfterSeconds: parseRetryAfterSeconds(retryAfterHeader),
      };
    }
    if (err.status === 401) {
      return { kind: 'unauthorized' };
    }
    return { kind: 'network', status: err.status };
  }
  return { kind: 'network' };
}

@Injectable({ providedIn: 'root' })
export class DeskConnectApiService {
  private readonly sneatApi = inject(SneatApiService);

  getGrant(userCode: string): Observable<GrantApprovalView> {
    const params = new HttpParams().set('user_code', userCode);
    return this.sneatApi.get<GrantApprovalView>('desk/connect/grant', params);
  }

  decideGrant(request: DecideGrantRequest): Observable<DecideGrantResult> {
    return this.sneatApi.post<DecideGrantResult>(
      'desk/connect/decide',
      request,
    );
  }
}
