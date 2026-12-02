import {
  Component,
  DestroyRef,
  effect,
  inject,
  input,
  signal,
} from '@angular/core';
import { PublicGitHubReader } from './github-audit.service';
import { reviewSpecs, type ReviewChoice } from './github-spec-review';

@Component({
  selector: 'desk-relevant-spec-review',
  templateUrl: './relevant-spec-review.component.html',
  styles: [
    `
      :host {
        display: block;
        margin-block: 1.75rem;
      }
      form,
      .links {
        display: flex;
        align-items: end;
        flex-wrap: wrap;
        gap: 0.75rem;
      }
      label {
        display: grid;
        gap: 0.25rem;
      }
      button,
      select,
      input {
        font: inherit;
        max-width: 100%;
        padding: 0.45rem;
        color: inherit;
        background: var(--ion-background-color, Canvas);
        border: 1px solid currentColor;
        border-radius: 0.35rem;
      }
      code,
      dd,
      li {
        overflow-wrap: anywhere;
      }
      li {
        margin-block: 0.65rem;
      }
      .evidence {
        display: grid;
        justify-items: start;
        gap: 0.1rem;
        margin-block: 0.45rem;
      }
      .links a,
      .evidence a {
        display: inline-flex;
        align-items: center;
        min-height: 2rem;
        color: #174e9c;
        text-decoration: underline;
      }
      @media (prefers-color-scheme: dark) {
        .links a,
        .evidence a {
          color: #9bc9ff;
        }
      }
      dt {
        font-weight: 600;
      }
      dd {
        margin: 0 0 0.45rem;
      }
    `,
  ],
})
export class RelevantSpecReviewComponent {
  readonly owner = input.required<string>();
  readonly repo = input.required<string>();
  readonly branch = input.required<string>();
  readonly defaultBranch = input.required<string>();
  readonly initialReview = input<ReviewChoice>();
  readonly mode = signal<ReviewChoice['kind']>('branch');
  readonly value = signal('');
  readonly busy = signal(false);
  readonly error = signal('');
  readonly result = signal<Awaited<ReturnType<typeof reviewSpecs>> | undefined>(
    undefined,
  );
  private readonly api = inject(PublicGitHubReader);
  private request?: AbortController;

  constructor() {
    inject(DestroyRef).onDestroy(() => this.request?.abort());
    effect(() => {
      this.owner();
      this.repo();
      this.branch();
      this.defaultBranch();
      const initial = this.initialReview();
      this.clear();
      if (initial) {
        this.mode.set(initial.kind);
        this.value.set(
          initial.kind === 'commit'
            ? initial.sha
            : initial.kind === 'pull'
              ? initial.number
              : '',
        );
      }
    });
  }
  clear() {
    this.request?.abort();
    this.result.set(undefined);
    this.error.set('');
    this.busy.set(false);
  }
  changeMode(value: string) {
    if (value !== 'commit' && value !== 'pull' && value !== 'branch') return;
    this.clear();
    this.mode.set(value);
    this.value.set('');
  }
  async review(event: Event) {
    event.preventDefault();
    this.clear();
    const mode = this.mode();
    const choice: ReviewChoice =
      mode === 'pull'
        ? { kind: mode, number: this.value().trim() }
        : mode === 'commit'
          ? { kind: mode, sha: this.value().trim() }
          : {
              kind: mode,
              branch: this.branch(),
              defaultBranch: this.defaultBranch(),
            };
    if (choice.kind === 'branch' && !choice.branch) return;
    const controller = new AbortController();
    this.request = controller;
    this.busy.set(true);
    try {
      const result = await reviewSpecs(
        this.api,
        this.owner(),
        this.repo(),
        choice,
        controller.signal,
      );
      if (!controller.signal.aborted) this.result.set(result);
    } catch (error) {
      if (!controller.signal.aborted)
        this.error.set(
          error instanceof Error
            ? error.message
            : 'GitHub could not read this review.',
        );
    } finally {
      if (!controller.signal.aborted) this.busy.set(false);
      controller.abort();
    }
  }
}
