import { DatePipe, NgTemplateOutlet } from '@angular/common';
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  linkedSignal,
  signal,
} from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { RouterLink } from '@angular/router';
import { CockpitAuthService } from '../auth/cockpit-auth.service';
import { DetailPaneDirective } from '../shared/detail-pane.directive';
import { PersonalMachinesService } from './personal-machines.service';

const filters = ['Active', 'Questions', 'Died'] as const;
type Filter = (typeof filters)[number];

export function sessionGroup(
  state: string,
  activity: string | undefined,
  online: boolean,
): Filter | 'Other' {
  if (['failed', 'timeout', 'abandoned'].includes(state)) return 'Died';
  if (!online || !['live', 'running'].includes(state) || activity === 'done')
    return 'Other';
  return activity === 'blocked' ? 'Questions' : 'Active';
}

@Component({
  selector: 'cockpit-sessions-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [DatePipe, NgTemplateOutlet, RouterLink, DetailPaneDirective],
  providers: [PersonalMachinesService],
  templateUrl: './sessions-page.component.html',
  styleUrl: './sessions-page.component.scss',
})
export class SessionsPageComponent {
  private readonly auth = inject(CockpitAuthService);
  private readonly fleet = inject(PersonalMachinesService);
  protected readonly filters = filters;
  protected readonly filter = signal<Filter>('Active');
  protected readonly selected = signal('');
  protected readonly machines = rxResource({
    params: () => this.auth.user()?.uid,
    stream: ({ params }) => this.fleet.list(params),
  });
  protected readonly rows = computed(() =>
    this.machines.hasValue() ? this.machines.value() : [],
  );
  protected readonly machineId = linkedSignal({
    source: this.rows,
    computation: (rows, previous): string =>
      rows.some((m) => m.id === previous?.value) ? String(previous?.value) : '',
  });
  protected readonly scope = computed(() =>
    this.rows().filter((m) => !this.machineId() || this.machineId() === m.id),
  );
  protected readonly partial = computed(() =>
    this.scope().some(
      (m) =>
        !m.summary ||
        m.truncated ||
        m.agents.length < m.states.reduce((n, state) => n + state.count, 0),
    ),
  );
  protected readonly reports = computed(() =>
    this.scope().flatMap((machine) => {
      const names = new Map(
        machine.repositories?.map((repo) => [repo?.id, repo?.name]),
      );
      return machine.agents.map((agent) => {
        const repo =
          agent.repository && (names.get(agent.repository) || agent.repository);
        const group = sessionGroup(
          agent.state,
          agent.activity,
          machine.state === 'online' && !machine.error,
        );
        return {
          key: JSON.stringify([machine.id, agent.id]),
          machine,
          agent,
          repo,
          group,
          title: agent.task || repo || agent.runtime || agent.kind || agent.id,
          status:
            !['live', 'running'].includes(agent.state) ||
            !agent.activity ||
            agent.activity === 'unknown'
              ? agent.state
              : agent.activity,
        };
      });
    }),
  );
  protected readonly groups = computed(() => ({
    Active: this.reports().filter((r) => r.group === 'Active'),
    Questions: this.reports().filter((r) => r.group === 'Questions'),
    Died: this.reports().filter((r) => r.group === 'Died'),
    Other: this.reports().filter((r) => r.group === 'Other'),
  }));
  protected readonly detail = computed(() =>
    this.reports().find((r) => r.key === this.selected()),
  );
  private returning = false;
  ionViewWillEnter() {
    if (this.returning) this.machines.reload();
    this.returning = false;
  }
  ionViewWillLeave() {
    this.returning = true;
    this.selected.set('');
  }
  protected changeFilter(name: Filter) {
    if (name === this.filter()) return;
    this.filter.set(name);
    this.selected.set('');
  }
  protected refresh() {
    this.selected.set('');
    this.machines.reload();
  }
  protected selectMachine(event: Event) {
    this.selected.set('');
    this.machineId.set((event.target as HTMLSelectElement).value);
  }
  protected time(raw?: string) {
    return raw && Number.isFinite(Date.parse(raw)) ? raw : null;
  }
}
