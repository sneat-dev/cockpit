import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  afterRenderEffect,
  computed,
  input,
  output,
  signal,
  viewChild,
  viewChildren,
} from '@angular/core';

export interface MachineOption {
  id: string;
  name: string;
  count: number;
}

@Component({
  selector: 'cockpit-session-machine-filter',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div #strip class="strip" role="group" aria-label="Filter by machine">
      @for (option of options(); track option.id) {
        <button
          #badge
          type="button"
          class="badge"
          [class.measure]="!shown().has(option.id)"
          [title]="option.name"
          [attr.aria-pressed]="selected() === option.id"
          (click)="changed.emit(option.id)"
        >
          <span>{{ option.name }}</span><b>{{ option.count }}</b>
        </button>
      }
      <span class="dropdown more" [class.measure]="!overflow().length">
        <select
          #more
          aria-label="More machines"
          (change)="changed.emit(more.value); more.selectedIndex = 0"
        >
          <option value="" disabled selected>More…</option>
          @for (option of overflow(); track option.id) {
            <option [value]="option.id">
              {{ option.name }} ({{ option.count }})
            </option>
          }
        </select>
      </span>
    </div>
    <span class="dropdown picker">
      <select
        #picker
        aria-label="Filter by machine"
        (change)="changed.emit(picker.value)"
      >
        @for (option of options(); track option.id) {
          <option [value]="option.id" [selected]="option.id === selected()">
            {{ option.id ? option.name : 'All machines' }} ({{ option.count }})
          </option>
        }
      </select>
    </span>
  `,
  styleUrl: './session-machine-filter.component.scss',
})
export class SessionMachineFilterComponent {
  readonly options = input.required<MachineOption[]>();
  readonly selected = input.required<string>();
  readonly changed = output<string>();
  protected readonly shown = signal(new Set(['']));
  protected readonly overflow = computed(() =>
    this.options().filter((m) => !this.shown().has(m.id)),
  );
  private readonly strip = viewChild.required<ElementRef<HTMLElement>>('strip');
  private readonly more =
    viewChild.required<ElementRef<HTMLSelectElement>>('more');
  private readonly badges =
    viewChildren<ElementRef<HTMLButtonElement>>('badge');

  constructor() {
    // Measure real labels and counts, including the ones outside normal flow.
    // Recalculate on font load, resize, filtering and new machine reports.
    afterRenderEffect((cleanup) => {
      const strip = this.strip().nativeElement;
      const more = this.more().nativeElement;
      const buttons = this.badges().map((b) => b.nativeElement);
      const options = this.options();
      const selected = this.selected();
      const layout = () => {
        if (!strip.clientWidth) return;
        const gap = parseFloat(getComputedStyle(strip).columnGap);
        const sizes = buttons.map(
          (button) => button.getBoundingClientRect().width + gap,
        );
        let room = strip.clientWidth + gap;
        if (sizes.reduce((a, b) => a + b, 0) > room)
          room -= more.getBoundingClientRect().width + gap;
        const visible = new Set<string>();
        // Reserve room for All and the selection even when picked from More.
        for (const required of [true, false]) {
          for (const [index, { id }] of options.entries()) {
            if ((!id || id === selected) !== required) continue;
            if (!required && sizes[index] > room) break;
            visible.add(id);
            room -= sizes[index];
          }
        }
        const previous = this.shown();
        if (
          previous.size !== visible.size ||
          [...visible].some((id) => !previous.has(id))
        ) {
          this.shown.set(visible);
        }
      };
      const observer = new ResizeObserver(layout);
      for (const node of [strip, more, ...buttons]) observer.observe(node);
      cleanup(() => observer.disconnect());
    });
  }
}
