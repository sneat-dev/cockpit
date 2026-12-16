import { Injectable, inject, linkedSignal } from '@angular/core';
import { CockpitAuthService } from '../auth/cockpit-auth.service';

/** Keep private search terms out of URLs, history and persistent storage. */
@Injectable({ providedIn: 'root' })
export class RepositorySearch {
  private readonly auth = inject(CockpitAuthService);
  readonly query = linkedSignal({
    source: () => this.auth.user()?.uid,
    computation: () => '',
  });
}
