import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { DeskThemeService } from './desk-theme.service';

@Component({
  selector: 'desk-theme-switcher',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <label>
      <span class="theme-label">Theme</span>
      <select
        #menu
        aria-label="Color theme"
        [value]="theme.choice()"
        (change)="theme.set(menu.value)"
      >
        <option value="system">System</option>
        <option value="light">Light</option>
        <option value="dark">Dark</option>
      </select>
    </label>
    <span role="status">
      @if (theme.state() === 'saving') {
        Saving…
      }
      @if (theme.state() === 'read-error') {
        Account theme unavailable.
      }
      @if (theme.state() === 'write-error') {
        Couldn’t save to your account.
      }
      @if (theme.state() === 'storage-error') {
        Browser storage is unavailable.
      }
    </span>
    @if (theme.state() === 'read-error' || theme.state() === 'write-error') {
      <button type="button" (click)="theme.retry()">Retry sync</button>
    }
  `,
  styles: `
    :host {
      display: inline-flex;
      flex-wrap: wrap;
      align-items: center;
      gap: 0.3rem;
      max-width: 100%;
      color: var(--desk-text);
    }
    .theme-label {
      display: var(--desk-theme-label-display, inline);
    }
    label {
      display: inline-flex;
      align-items: center;
      gap: 0.35rem;
      font-size: 0.875rem;
    }
    select,
    button {
      font: inherit;
      color: inherit;
      background: var(--desk-surface-raised);
      border: 1px solid var(--desk-border);
      border-radius: 0.4rem;
      padding: 0.4rem;
    }
    select:focus-visible,
    button:focus-visible {
      outline: 2px solid var(--desk-focus);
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
export class DeskThemeSwitcherComponent {
  protected readonly theme = inject(DeskThemeService);
}
