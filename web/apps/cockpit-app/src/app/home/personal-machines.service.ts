import { Injectable, inject } from '@angular/core';
import { SneatApiService } from '@sneat/api-public';
import { map, of, switchMap } from 'rxjs';

type ViewerSpaces = { spaces: { id: string; personal: boolean }[] };
type FleetMachine = {
  machine_id: string;
  name: string;
  os: string;
  arch: string;
  cockpit_state: string;
  owner: { user_id: string };
};
type SpaceFleet = { space: { id: string }; machines: FleetMachine[] };

@Injectable()
export class PersonalMachinesService {
  private readonly api = inject(SneatApiService);

  list(uid: string) {
    return this.api.get<ViewerSpaces>('cockpit/spaces').pipe(
      switchMap(({ spaces }) => {
        if (
          !Array.isArray(spaces) ||
          spaces.some((space) => typeof space?.personal !== 'boolean')
        ) {
          throw new Error('Invalid viewer spaces.');
        }
        const personal = spaces.find((space) => space.personal);
        if (!personal) return of([]);
        if (
          typeof personal.id !== 'string' ||
          !personal.id ||
          personal.id === '.' ||
          personal.id === '..' ||
          /[\\/]/.test(personal.id)
        ) {
          throw new Error('Invalid personal space.');
        }
        return this.api
          .get<SpaceFleet>(
            `cockpit/spaces/${encodeURIComponent(personal.id)}/fleet`,
          )
          .pipe(
            map((doc) => {
              if (
                doc.space?.id !== personal.id ||
                !Array.isArray(doc.machines) ||
                doc.machines.some(
                  (machine) =>
                    !machine?.machine_id || machine.owner?.user_id !== uid,
                )
              ) {
                throw new Error('Invalid personal machine list.');
              }
              return doc.machines.map((machine) => ({
                id: machine.machine_id,
                name: machine.name || machine.machine_id,
                platform: [machine.os, machine.arch]
                  .filter(Boolean)
                  .join(' / '),
                state: machine.cockpit_state,
              }));
            }),
          );
      }),
    );
  }
}
