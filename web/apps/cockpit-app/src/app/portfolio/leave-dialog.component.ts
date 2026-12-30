import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  inject,
  viewChild,
} from '@angular/core';

/**
 * Asks before unsaved changes are lost. It is not a detail pane: on a phone a
 * pane adds a history entry, which breaks a navigation that is still waiting.
 */
@Component({
  selector: 'cockpit-leave-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <dialog #dialog aria-labelledby="leave-title" (close)="closed()">
      <h2 id="leave-title">Leave Portfolio?</h2>
      <p>Unsaved portfolio changes will be discarded.</p>
      <button type="button" class="discard" (click)="answer(true)">
        Discard changes
      </button>
      <button type="button" autofocus (click)="answer(false)">Cancel</button>
    </dialog>
  `,
  styles: `
    dialog {
      box-sizing: border-box;
      width: min(26rem, calc(100vw - 2rem));
      padding: 1.5rem;
      background: var(--surface);
      color: var(--ink);
      border: none;
      border-radius: 1rem;
    }
    dialog::backdrop {
      background: rgb(0 0 0 / 50%);
    }
    h2 {
      margin: 0;
      font-size: 1.28rem;
      font-weight: 650;
    }
    p {
      color: var(--muted);
      line-height: 1.5;
    }
    button {
      min-height: 2.55rem;
      margin-right: 0.6rem;
      padding: 0.56rem 0.8rem;
      background: var(--paper);
      color: var(--ink);
      border: none;
      border-radius: 0.55rem;
      font: inherit;
      font-size: 0.9rem;
      font-weight: 620;
      cursor: pointer;
    }
    .discard {
      background: var(--ink);
      color: var(--surface);
    }
    button:focus-visible {
      outline: 2px solid var(--cockpit-focus);
      outline-offset: 2px;
    }
  `,
})
export class LeaveDialogComponent {
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly dialog =
    viewChild.required<ElementRef<HTMLDialogElement>>('dialog');
  private pending?: (leave: boolean) => void;

  /** Resolves to true when the user agrees. A newer question replaces it. */
  ask(): Promise<boolean> {
    this.pending?.(false);
    // An open detail pane makes everything around it inert, also this.
    this.host.nativeElement.inert = false;
    const dialog = this.dialog().nativeElement;
    if (!dialog.open) dialog.showModal();
    return new Promise((resolve) => {
      this.pending = resolve;
    });
  }

  /** The event comes late: a newer question can be open again by then. */
  protected closed() {
    if (!this.dialog().nativeElement.open) this.answer(false);
  }

  answer(leave: boolean) {
    const answer = this.pending;
    if (!answer) return;
    this.pending = undefined;
    this.dialog().nativeElement.close();
    answer(leave);
  }
}
