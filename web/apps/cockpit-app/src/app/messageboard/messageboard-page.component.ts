import { DatePipe } from '@angular/common';
import { HttpErrorResponse } from '@angular/common/http';
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  inject,
  linkedSignal,
  signal,
  untracked,
} from '@angular/core';
import { rxResource, toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { firstValueFrom, timeout } from 'rxjs';
import { CockpitAuthService } from '../auth/cockpit-auth.service';
import {
  BoardAction,
  BoardList,
  BoardResult,
  MessageBoardService,
  boardError,
} from './messageboard.service';

type View = 'pending' | 'blockers' | 'history' | 'inbox';
type Submission = {
  readonly uid: string;
  readonly space: string;
  readonly thread: string;
  readonly action: BoardAction;
  readonly key: string;
  readonly body?: string;
  readonly entry?: string;
};

type PendingRequest = Pick<Submission, 'key' | 'action' | 'entry'> & {
  readonly bodyDigest?: string;
};

async function digestBody(body: string | undefined) {
  if (body === undefined) return undefined;
  const digest = await crypto.subtle.digest(
    'SHA-256',
    new TextEncoder().encode(body),
  );
  return Array.from(new Uint8Array(digest), (byte) =>
    byte.toString(16).padStart(2, '0'),
  ).join('');
}

const views: readonly { readonly id: View; readonly label: string }[] = [
  { id: 'pending', label: 'Needs attention' },
  { id: 'blockers', label: 'Blockers' },
  { id: 'history', label: 'History' },
  { id: 'inbox', label: 'Notifications' },
];

@Component({
  selector: 'cockpit-messageboard-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [DatePipe, RouterLink],
  templateUrl: './messageboard-page.component.html',
  styleUrl: './messageboard-page.component.scss',
  host: { '(window:online)': 'refresh()' },
})
export class MessageBoardPageComponent {
  private readonly board = inject(MessageBoardService);
  private readonly auth = inject(CockpitAuthService);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly params = toSignal(this.route.queryParamMap);
  private readonly uid = computed(() => this.auth.user()?.uid);
  protected readonly spaces = rxResource({
    params: () => this.uid(),
    stream: () => this.board.spaces(),
  });
  protected readonly views = views;
  constructor() {
    effect(() => {
      const space = this.space();
      const uid = this.uid();
      if (space && uid) this.board.selected.set({ uid, space });
    });
    effect(() => {
      const error = this.resourceAccessError();
      if (error) untracked(() => this.redactAccessFailure(error));
    });
  }
  protected readonly space = computed(() => {
    const requested = this.params()?.get('board');
    return this.uid() &&
      this.spaces.hasValue() &&
      this.spaces.value().spaces.some(({ id }) => id === requested)
      ? requested || undefined
      : undefined;
  });
  protected readonly session = computed(
    () => this.params()?.get('session') ?? undefined,
  );
  protected readonly selected = computed(
    () => this.params()?.get('thread') ?? undefined,
  );
  protected readonly view = computed<View>(() => {
    const requested = this.params()?.get('view');
    return views.find(({ id }) => id === requested)?.id ?? 'pending';
  });
  private readonly query = computed(() => {
    const space = this.space();
    const uid = this.uid();
    if (!space || !uid) return undefined;
    const mode: BoardList =
      this.view() === 'blockers' ? 'pending' : (this.view() as BoardList);
    return {
      uid,
      space,
      mode,
      session: mode === 'history' ? this.session() : undefined,
      revision: this.board.revision(),
    };
  });
  protected readonly list = rxResource({
    params: () => this.query(),
    stream: ({ params }) =>
      this.board.list(params.space, params.mode, params.session),
  });
  private readonly threadScope = computed(() => {
    const query = this.query();
    const id = this.selected();
    return query && id ? { uid: query.uid, space: query.space, id } : undefined;
  });
  protected readonly thread = rxResource({
    params: () => this.threadScope(),
    stream: ({ params }) => this.board.thread(params.space, params.id),
  });
  private readonly listPages = linkedSignal({
    source: () => (this.list.hasValue() ? this.list.value() : undefined),
    computation: () => [] as readonly BoardResult[],
  });
  private readonly threadPages = linkedSignal({
    source: () => (this.thread.hasValue() ? this.thread.value() : undefined),
    computation: () => [] as readonly BoardResult[],
  });
  protected readonly questions = computed(() => {
    if (!this.list.hasValue()) return [];
    const items = [this.list.value(), ...this.listPages()].flatMap(
      (page) => page.questions ?? [],
    );
    return [...new Map(items.map((q) => [q.id, q])).values()].filter(
      (q) => this.view() !== 'blockers' || q.blocking,
    );
  });
  private readonly authoritative = linkedSignal({
    source: () =>
      this.thread.hasValue() ? this.thread.value().question : undefined,
    computation: (q) => q,
  });
  protected readonly question = computed(() =>
    this.thread.hasValue() ? this.authoritative() : undefined,
  );
  protected readonly entries = computed(() => {
    if (!this.thread.hasValue()) return [];
    const items = [this.thread.value(), ...this.threadPages()].flatMap(
      (page) => page.entries ?? [],
    );
    return [
      ...new Map(items.map((entry) => [entry.id, entry])).values(),
    ].reverse();
  });
  protected readonly notifications = computed(() => {
    if (!this.list.hasValue() || this.view() !== 'inbox') return [];
    return [this.list.value(), ...this.listPages()]
      .flatMap((page) => page.entries ?? [])
      .filter((entry) => entry.unread);
  });
  protected readonly listNext = computed(
    () =>
      this.listPages().at(-1)?.nextPage ??
      (this.listPages().length === 0 && this.list.hasValue()
        ? this.list.value().nextPage
        : undefined),
  );
  protected readonly threadNext = computed(
    () =>
      this.threadPages().at(-1)?.nextPage ??
      (this.threadPages().length === 0 && this.thread.hasValue()
        ? this.thread.value().nextPage
        : undefined),
  );
  private readonly scopeKey = computed(() => {
    const scope = this.threadScope();
    return scope
      ? `cockpit.messageboard.request.${JSON.stringify([scope.uid, scope.space, scope.id])}`
      : undefined;
  });
  protected readonly prior = linkedSignal({
    source: this.scopeKey,
    computation: (key) => (key ? this.readRequest(key) : undefined),
  });
  protected readonly draft = linkedSignal({
    source: this.scopeKey,
    computation: () => '',
  });
  protected readonly choice = linkedSignal({
    source: this.scopeKey,
    computation: () => '',
  });
  protected readonly issue = linkedSignal({
    source: this.scopeKey,
    computation: () => '',
  });
  protected readonly status = linkedSignal({
    source: this.scopeKey,
    computation: () => '',
  });
  protected readonly busy = signal(false);
  protected readonly pageBusy = signal(false);
  protected readonly reconciled = linkedSignal({
    source: this.scopeKey,
    computation: () => false,
  });
  private readonly outstanding = new Map<string, Submission>();
  protected readonly errorLabel = boardError;

  protected chooseSpace(space: string) {
    const uid = this.uid();
    if (uid) this.board.selected.set(space ? { uid, space } : undefined);
    void this.router.navigate([], {
      relativeTo: this.route,
      queryParamsHandling: 'merge',
      queryParams: { board: space || null, thread: null },
    });
  }

  protected readonly accessIssue = linkedSignal({
    source: () => JSON.stringify([this.uid(), this.space()]),
    computation: () => '',
  });
  private isAccessFailure(error: unknown) {
    return (
      error instanceof HttpErrorResponse &&
      (error.status === 401 ||
        error.status === 403 ||
        (error.status === 409 && error.error?.error === 'stale'))
    );
  }

  private readonly resourceAccessError = computed(() =>
    [this.list.error(), this.thread.error()].find((error) =>
      this.isAccessFailure(error),
    ),
  );
  protected readonly boardAccessIssue = computed(() => {
    const error = this.resourceAccessError();
    return error ? boardError(error) : this.accessIssue();
  });

  private redactAccessFailure(error: unknown) {
    if (!this.isAccessFailure(error)) return false;
    this.listPages.set([]);
    this.threadPages.set([]);
    this.authoritative.set(undefined);
    this.draft.set('');
    this.choice.set('');
    this.reconciled.set(false);
    const key = this.scopeKey();
    if (key) this.outstanding.delete(key);
    this.accessIssue.set(boardError(error));
    return true;
  }

  protected refresh() {
    this.listPages.set([]);
    this.threadPages.set([]);
    this.accessIssue.set('');
    this.board.revision.update((n) => n + 1);
    this.thread.reload();
  }

  protected async loadMore(thread: boolean) {
    const query = this.query();
    const id = this.selected();
    const next = thread ? this.threadNext() : this.listNext();
    if (!query || !next || this.pageBusy() || (thread && !id)) return;
    this.pageBusy.set(true);
    this.issue.set('');
    try {
      const result = await firstValueFrom(
        (thread && id
          ? this.board.thread(query.space, id, next)
          : this.board.list(query.space, query.mode, query.session, next)
        ).pipe(timeout(15000)),
      );
      if (
        this.query() === query &&
        this.selected() === id &&
        !this.boardAccessIssue()
      ) {
        const pages = thread ? this.threadPages : this.listPages;
        pages.update((current) => [...current, result]);
      }
    } catch (error) {
      if (
        this.query() === query &&
        this.selected() === id &&
        !this.redactAccessFailure(error)
      )
        this.issue.set(boardError(error));
    } finally {
      this.pageBusy.set(false);
    }
  }

  protected async submit(action: BoardAction, body?: string, entry?: string) {
    const scope = this.threadScope();
    const key = this.scopeKey();
    if (!scope || !key || this.busy()) return;
    const prior = this.prior();
    const original = this.outstanding.get(key);
    if (prior && (prior.action !== action || !this.reconciled())) return;
    this.issue.set('');
    this.status.set('');
    this.busy.set(true);
    try {
      const submission = original ?? {
        uid: scope.uid,
        space: scope.space,
        thread: scope.id,
        action,
        key: prior?.key ?? crypto.randomUUID(),
        body,
        entry: prior?.entry ?? entry,
      };
      if (
        submission.body !== undefined &&
        new TextEncoder().encode(submission.body).byteLength > 64 * 1024
      ) {
        this.issue.set('Enter a message of at most 64 KiB in UTF-8.');
        return;
      }
      const bodyDigest = await digestBody(submission.body);
      if (this.scopeKey() !== key) return;
      if (prior && prior.bodyDigest !== bodyDigest) {
        this.issue.set(
          'Enter the original submission exactly to use its request key.',
        );
        return;
      }
      const evidence = {
        key: submission.key,
        action,
        entry: submission.entry,
        bodyDigest,
      };
      if (!this.storeRequest(key, evidence)) {
        this.issue.set(
          'This browser could not preserve the request key. The action was not sent.',
        );
        return;
      }
      this.prior.set(evidence);
      this.outstanding.set(key, submission);
      this.reconciled.set(false);
      const result = await firstValueFrom(
        this.board
          .mutate(scope.space, scope.id, action, {
            key: submission.key,
            body: submission.body,
            entry: submission.entry,
          })
          .pipe(timeout(15000)),
      );
      if (!result.receipt) throw new Error('Missing receipt');
      this.clearRequest(key);
      if (this.scopeKey() !== key) return;
      this.authoritative.set(result.question);
      this.draft.set('');
      this.status.set(action === 'read' ? 'Notification dismissed.' : 'Saved.');
      this.refresh();
    } catch (error) {
      if (this.scopeKey() !== key) return;
      if (
        error instanceof HttpErrorResponse &&
        error.status === 400 &&
        error.error?.error === 'invalid_request'
      ) {
        this.clearRequest(key);
        this.issue.set(
          'The board rejected the message. Edit it and submit again.',
        );
      } else if (
        error instanceof HttpErrorResponse &&
        error.status === 409 &&
        error.error?.question &&
        error.error.question.state !== 'pending' &&
        (action === 'answer' || action === 'cancel' || action === 'reply')
      ) {
        this.clearRequest(key);
        this.authoritative.set(error.error.question);
        this.issue.set('The board already recorded a decision.');
        this.refresh();
      } else if (!this.redactAccessFailure(error)) {
        this.issue.set(
          'The result is uncertain. Check the board before retrying.',
        );
      }
    } finally {
      this.busy.set(false);
    }
  }

  protected async reconcile() {
    const scope = this.threadScope();
    const key = this.scopeKey();
    if (!scope || !key || this.busy()) return;
    this.busy.set(true);
    this.issue.set('');
    try {
      const result = await firstValueFrom(
        this.board.thread(scope.space, scope.id).pipe(timeout(15000)),
      );
      if (this.scopeKey() !== key || !result.question) return;
      this.authoritative.set(result.question);
      const action = this.prior()?.action;
      if (
        (action === 'answer' || action === 'cancel' || action === 'reply') &&
        result.question.state !== 'pending'
      ) {
        this.clearRequest(key);
        this.status.set('The board has a terminal decision.');
      } else {
        this.reconciled.set(true);
        this.status.set(
          'Board checked. A retry will use the original request key.',
        );
      }
      this.refresh();
    } catch (error) {
      if (this.scopeKey() === key && !this.redactAccessFailure(error))
        this.issue.set(boardError(error));
    } finally {
      this.busy.set(false);
    }
  }

  protected retry() {
    const key = this.scopeKey();
    const evidence = this.prior();
    if (!key || !evidence) return;
    const original = this.outstanding.get(key);
    const body = evidence.bodyDigest
      ? (original?.body ?? this.draft())
      : undefined;
    void this.submit(evidence.action, body, evidence.entry);
  }

  protected requiresOriginalText() {
    const key = this.scopeKey();
    return !!this.prior()?.bodyDigest && !!key && !this.outstanding.has(key);
  }

  private readRequest(key: string): PendingRequest | undefined {
    try {
      const raw = sessionStorage.getItem(key);
      return raw ? (JSON.parse(raw) as PendingRequest) : undefined;
    } catch {
      return undefined;
    }
  }

  private storeRequest(key: string, value: PendingRequest): boolean {
    try {
      sessionStorage.setItem(key, JSON.stringify(value));
      return true;
    } catch {
      return false;
    }
  }

  private clearRequest(key: string) {
    this.outstanding.delete(key);
    try {
      sessionStorage.removeItem(key);
    } catch {
      /* The in-memory receipt still reconciles this view. */
    }
    if (this.scopeKey() === key) this.prior.set(undefined);
  }
}
