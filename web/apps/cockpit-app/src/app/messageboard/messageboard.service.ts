import { HttpErrorResponse, HttpParams } from '@angular/common/http';
import { Injectable, inject, signal } from '@angular/core';
import { SneatApiService } from '@sneat/api-public';

export interface BoardSpace {
  readonly id: string;
  readonly title?: string;
}

export interface Question {
  readonly id: string;
  readonly author: string;
  readonly assignee: string;
  readonly session?: string;
  readonly task?: string;
  readonly body: string;
  readonly at: string;
  readonly blocking: boolean;
  readonly choices?: readonly string[];
  readonly recommended?: string;
  readonly state: 'pending' | 'answered' | 'cancelled';
  readonly decidedBy?: string;
  readonly decidedAt?: string;
  readonly answer?: string;
  readonly canAnswer: boolean;
  readonly canReply: boolean;
  readonly canCancel: boolean;
}

export interface BoardEntry {
  readonly id: string;
  readonly thread: string;
  readonly kind: string;
  readonly author: string;
  readonly at: string;
  readonly body: string;
  readonly unread: boolean;
  readonly pendingAck: boolean;
}

export interface BoardResult {
  readonly question?: Question;
  readonly questions?: readonly Question[];
  readonly entries?: readonly BoardEntry[];
  readonly nextPage?: string;
  readonly counts?: { readonly open: number; readonly blocking: number };
  readonly receipt?: { readonly id: string; readonly replay: boolean };
  readonly error?: string;
}

export type BoardAction = 'reply' | 'answer' | 'cancel' | 'read';
export type BoardList = 'pending' | 'history' | 'inbox';

export function boardError(error: unknown): string {
  if (error instanceof HttpErrorResponse) {
    if (error.status === 401 || error.status === 403) return 'Access denied.';
    if (error.status === 409 && error.error?.error === 'stale')
      return 'This view is stale. Refresh to see the current board.';
    if (error.status === 429)
      return 'The board is at capacity or busy. Check again before retrying.';
  }
  return 'The board is unavailable. Try refreshing when you reconnect.';
}

@Injectable({ providedIn: 'root' })
export class MessageBoardService {
  private readonly api = inject(SneatApiService);
  readonly selected = signal<
    { readonly uid: string; readonly space: string } | undefined
  >(undefined);
  readonly revision = signal(0);

  spaces() {
    return this.api.get<{ readonly spaces: readonly BoardSpace[] }>(
      'cockpit/spaces',
    );
  }

  list(space: string, list: BoardList, session?: string, page?: string) {
    const params = this.params(session, page);
    return this.api.get<BoardResult>(this.path(space, list), params);
  }

  thread(space: string, id: string, page?: string) {
    return this.api.get<BoardResult>(
      this.path(space, `threads/${encodeURIComponent(id)}`),
      this.params(undefined, page),
    );
  }

  mutate(
    space: string,
    id: string,
    action: BoardAction,
    payload: {
      readonly key: string;
      readonly body?: string;
      readonly entry?: string;
    },
  ) {
    return this.api.post<BoardResult>(
      this.path(space, `threads/${encodeURIComponent(id)}/${action}`),
      payload,
    );
  }

  private path(space: string, tail: string) {
    return `cockpit/messageboard/${encodeURIComponent(space)}/${tail}`;
  }

  private params(session?: string, page?: string) {
    let params = new HttpParams();
    if (session) params = params.set('session', session);
    if (page) params = params.set('page', page);
    return params;
  }
}
