import { Injectable, Injector, inject } from '@angular/core';
import { SneatApiService } from '@sneat/api-public';
import { ModuleSpaceItemService } from '@sneat/space-services';
import type {
  IRenewalDbo,
  IRenewalBrief,
} from '@sneat/extension-renewon-contract';
import {
  Firestore,
  orderBy,
  startAt,
  getDocsFromServer,
  limit,
  query,
} from 'firebase/firestore';
import { firstValueFrom, timeout, from, fromEvent, takeUntil } from 'rxjs';
import { CockpitAuthService } from '../auth/cockpit-auth.service';
import { Item, validDate } from './inventory';

type Spaces = { spaces: { id: string; personal: boolean }[] };

export function personalSpace({ spaces }: Spaces) {
  const personal = spaces.filter((s) => s.personal === true);
  const id = personal[0]?.id;
  if (
    personal.length !== 1 ||
    typeof id !== 'string' ||
    !id ||
    id === '.' ||
    id === '..' ||
    id.includes('/')
  )
    throw new Error('No unique personal space');
  return id;
}

export function renewalItem(
  id: string,
  row: Partial<IRenewalDbo>,
): Item | null {
  const { title, renewalDate, expiryDate, status, autoRenew } = row;
  if (
    typeof title !== 'string' ||
    !title.trim() ||
    !validDate(renewalDate) ||
    typeof status !== 'string' ||
    !['active', 'overdue', 'cancelled', 'done'].includes(status)
  )
    return null;
  return {
    kind: 'Renewal',
    id: 'Renewal|' + id,
    name: title.trim(),
    source: 'RenewOn · Personal space',
    date: renewalDate,
    expiry: validDate(expiryDate) ? expiryDate : undefined,
    autoRenew: typeof autoRenew === 'boolean' ? autoRenew : undefined,
    status,
    phase: 'Other',
  };
}

// Use the same Space collection resolver as RenewOn. A one-shot server
// read avoids a background subscription and never presents cached records.
class RenewalCollection extends ModuleSpaceItemService<
  IRenewalBrief,
  IRenewalDbo
> {
  snapshot(id: string, fromDate: string) {
    return getDocsFromServer(
      query(
        this.collectionRef<IRenewalDbo>(id),
        orderBy('renewalDate'),
        ...(fromDate ? [startAt(fromDate)] : []),
        limit(101),
      ),
    );
  }
}

@Injectable()
export class Renewals {
  private readonly injector = inject(Injector);
  private readonly auth = inject(CockpitAuthService);
  private readonly api = inject(SneatApiService);
  private readonly db = inject(Firestore, { optional: true });
  async read(signal: AbortSignal, fromDate = '') {
    if (fromDate && !validDate(fromDate)) throw new Error('Invalid date');
    const uid = this.auth.user()?.uid;
    if (!this.db || !uid || this.auth.status() !== 'authenticated')
      throw new Error('Unavailable');
    const check = () => {
      signal.throwIfAborted();
      if (
        this.auth.user()?.uid !== uid ||
        this.auth.status() !== 'authenticated'
      )
        throw new Error('Account changed');
    };
    check();
    const cancel = fromEvent(signal, 'abort');
    const response = await firstValueFrom(
      this.api
        .get<Spaces>('cockpit/spaces')
        .pipe(timeout(10000), takeUntil(cancel)),
    );
    check();
    const id = personalSpace(response);
    const source = new RenewalCollection(
      this.injector,
      'renewon',
      'renewals',
      this.db,
      this.api,
    );
    const snapshot = await firstValueFrom(
      from(source.snapshot(id, fromDate)).pipe(
        timeout(15000),
        takeUntil(cancel),
      ),
    );
    check();
    if (snapshot.metadata.fromCache || snapshot.metadata.hasPendingWrites)
      throw new Error('Unconfirmed snapshot');
    const items = snapshot.docs
      .slice(0, 100)
      .map((d) => renewalItem(d.id, d.data()))
      .filter((item): item is Item => item !== null);
    return {
      items,
      partial: snapshot.size > 100,
      skipped: Math.min(snapshot.size, 100) - items.length,
    };
  }
}
