import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  inject,
  input,
  signal,
  viewChild,
} from '@angular/core';
import { CockpitThemeService, ThemeChoice } from './cockpit-theme.service';

@Component({
  selector: 'cockpit-theme-switcher',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: {
    '[class.full-width]': 'showLabel()',
    '(document:click)': 'closeOutside($event)',
    '(keydown.escape)': 'onEscape($event)',
  },
  template: `
    <details #menu (toggle)="expanded.set(menu.open)">
      <summary
        #trigger
        role="button"
        aria-label="Appearance"
        [attr.aria-expanded]="expanded()"
        [class.with-label]="showLabel()"
        title="Appearance"
      >
        <span class="icon" aria-hidden="true">{{ icons[theme.choice()] }}</span>
        @if (showLabel()) {
          <span class="selected-label">{{ labels[theme.choice()] }}</span>
        }
      </summary>
      <div class="choices" role="group" aria-label="Color theme">
        @for (option of options; track option.value) {
          <button
            type="button"
            [attr.aria-pressed]="theme.choice() === option.value"
            (click)="select(option.value)"
          >
            <span class="option-icon" aria-hidden="true">{{
              icons[option.value]
            }}</span>
            <span>{{ option.label }}</span>
          </button>
        }
      </div>
    </details>
    <span role="status">
      @if (interacted() && theme.state() === 'saving') {
        Saving…
      }
      @if (interacted() && theme.state() === 'write-error') {
        Saved locally (account sync unavailable).
      }
      @if (interacted() && theme.state() === 'storage-error') {
        Browser storage is unavailable.
      }
    </span>
    @if (interacted() && theme.state() === 'write-error') {
      <button type="button" class="retry" (click)="theme.retry()">
        Retry sync
      </button>
    }
  `,
  styles: `
    :host {
      display: inline-flex;
      flex-wrap: wrap;
      align-items: center;
      gap: 0.3rem;
      max-width: 100%;
      color: var(--cockpit-text);
    }
    :host.full-width,
    :host.full-width details {
      width: 100%;
    }
    details {
      position: relative;
    }
    summary {
      display: grid;
      place-items: center;
      min-width: 2.75rem;
      min-height: 2.75rem;
      list-style: none;
      border: 1px solid var(--cockpit-border);
      border-radius: 50%;
      background: var(--cockpit-surface);
      font-size: 1.25rem;
      line-height: 1;
      cursor: pointer;
    }
    summary.with-label {
      display: inline-flex;
      align-items: center;
      gap: 0.55rem;
      width: 100%;
      padding: 0.45rem 0.65rem;
      border: 0;
      border-radius: 0.4rem;
      background: transparent;
      font-size: 0.9rem;
    }
    summary.with-label:hover {
      background: color-mix(in srgb, currentColor 8%, transparent);
    }
    summary.with-label .icon {
      font-size: 1.15rem;
      line-height: 1;
    }
    .selected-label {
      font-weight: 560;
    }
    summary::-webkit-details-marker {
      display: none;
    }
    .choices {
      position: absolute;
      inset-block-start: calc(100% + 0.4rem);
      inset-inline-end: 0;
      z-index: 1;
      min-width: 8rem;
      padding: 0.3rem;
      border: 1px solid var(--cockpit-border);
      border-radius: 0.5rem;
      background: var(--cockpit-surface-raised);
      box-shadow: 0 0.5rem 1.5rem #0003;
    }
    button {
      font: inherit;
      color: inherit;
      cursor: pointer;
    }
    .choices button {
      display: flex;
      align-items: center;
      gap: 0.55rem;
      width: 100%;
      min-height: 2.5rem;
      padding: 0.4rem 0.65rem;
      text-align: start;
      border: 0;
      border-radius: 0.3rem;
      background: transparent;
    }
    .option-icon {
      font-size: 1rem;
      line-height: 1;
      width: 1.25rem;
      text-align: center;
    }
    .choices button:is(:hover, [aria-pressed='true']) {
      background: var(--cockpit-surface);
      color: var(--cockpit-link);
    }
    .choices button[aria-pressed='true'] {
      font-weight: 700;
    }
    .retry {
      border: 1px solid var(--cockpit-border);
      border-radius: 0.4rem;
      background: var(--cockpit-surface-raised);
      padding: 0.4rem;
    }
    summary:focus-visible,
    button:focus-visible {
      outline: 2px solid var(--cockpit-focus);
      outline-offset: 2px;
    }
    span[role='status'] {
      font-size: 0.8rem;
    }
    span[role='status']:empty {
      display: none;
    }
  `,
})
export class CockpitThemeSwitcherComponent {
  protected readonly theme = inject(CockpitThemeService);
  readonly showLabel = input(false);
  protected readonly expanded = signal(false);
  protected readonly interacted = signal(false);
  private readonly menu =
    viewChild.required<ElementRef<HTMLDetailsElement>>('menu');
  private readonly trigger =
    viewChild.required<ElementRef<HTMLElement>>('trigger');
  protected readonly icons = {
    system: '💻',
    light: '☀️',
    dark: '🌙',
  } satisfies Record<ThemeChoice, string>;
  protected readonly labels = {
    system: 'System',
    light: 'Light',
    dark: 'Dark',
  } satisfies Record<ThemeChoice, string>;
  protected readonly options = [
    { value: 'system', label: 'System' },
    { value: 'light', label: 'Light' },
    { value: 'dark', label: 'Dark' },
  ] as const;

  protected select(choice: ThemeChoice): void {
    this.interacted.set(true);
    this.theme.set(choice);
    this.closeAndFocus();
  }

  protected onEscape(event: Event): void {
    if (!this.menu().nativeElement.open) return;
    event.preventDefault();
    event.stopPropagation();
    this.closeAndFocus();
  }

  protected closeOutside(event: Event): void {
    const menu = this.menu().nativeElement;
    if (menu.open && !event.composedPath().includes(menu)) menu.open = false;
  }

  private closeAndFocus(): void {
    this.menu().nativeElement.open = false;
    this.trigger().nativeElement.focus({ preventScroll: true });
  }
}
