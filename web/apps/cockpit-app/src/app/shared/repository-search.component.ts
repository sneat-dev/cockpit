import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { Router } from '@angular/router';
import { CockpitAuthService } from '../auth/cockpit-auth.service';
import { RepositoryNavigationService } from '../explore/repository-navigation.service';
import { RepositorySearch } from './repository-search';

@Component({
  selector: 'cockpit-repository-search',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <form role="search" (submit)="search($event, searchInput)">
      <button
        type="submit"
        [attr.aria-label]="
          status() === 'authenticated'
            ? 'Find repositories'
            : 'Open public repository'
        "
      >
        <svg aria-hidden="true" viewBox="0 0 24 24">
          <circle cx="10" cy="10" r="6.5" />
          <path d="m15 15 6 6" />
        </svg>
      </button>
      <input
        #searchInput
        type="search"
        enterkeyhint="search"
        autocomplete="off"
        spellcheck="false"
        [attr.aria-label]="
          status() === 'authenticated'
            ? 'Search repositories'
            : 'Public GitHub owner/repo'
        "
        [placeholder]="
          status() === 'authenticated' ? 'Search repos' : 'owner/repo'
        "
        [value]="query()"
        (input)="query.set(searchInput.value)"
      />
    </form>
  `,
  styles: `
    :host {
      min-width: 0;
      container-type: inline-size;
    }
    button {
      border: none;
      background: transparent;
      cursor: pointer;
    }
    svg {
      flex: none;
      width: 1.125rem;
      height: 1.125rem;
      fill: none;
      stroke: var(--muted);
      stroke-width: 1.75;
      stroke-linecap: round;
      stroke-linejoin: round;
    }
    form {
      display: flex;
      align-items: center;
      background: var(--paper);
      border: 1px solid var(--line);
      border-radius: var(--cockpit-tab-radius);
      min-width: 0;
    }
    form:has(input:focus) {
      outline: 2px solid var(--cockpit-focus);
    }
    form button {
      display: grid;
      place-items: center;
      width: 2.25rem;
      height: 2.125rem;
      flex: none;
      padding: 0;
    }
    form input {
      flex: 1;
      min-width: 0;
      width: 100%;
      color: var(--ink);
      font: inherit;
      background: transparent;
      padding: 0.4rem 0.5rem 0.4rem 0;
      border: none;
    }
    form input:focus-visible {
      outline: none;
    }
    form input::placeholder {
      color: var(--muted);
      opacity: 1;
    }

    @container (max-width: 16rem) {
      input::placeholder {
        font-size: 0.8rem;
      }
      form input {
        font-size: 1rem;
      }
      form button {
        width: 2rem;
      }
    }
    @container (max-width: 9rem) {
      form input::placeholder {
        color: transparent;
      }
    }
  `,
})
export class RepositorySearchComponent {
  private readonly router = inject(Router);
  protected readonly status = inject(CockpitAuthService).status;
  protected readonly query = inject(RepositorySearch).query;
  private readonly publicRepository = inject(RepositoryNavigationService);
  protected async search(event: Event, field: HTMLInputElement): Promise<void> {
    event.preventDefault();
    const text = this.query().trim();
    if (this.status() !== 'authenticated') {
      if (text) {
        field.blur();
        await this.publicRepository.open(text);
      }
      return;
    }
    this.query.set(text);
    if (this.router.url.split(/[?#]/, 1)[0] !== '/repositories')
      await this.router.navigate(['/repositories']);
    field.blur();
  }
}
