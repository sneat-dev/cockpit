import { Injectable, inject } from '@angular/core';
import { SneatApiService } from '@sneat/api-public';
import type { IRenewalDbo } from '@sneat/extension-renewon-contract';
import {
  Firestore,
  collection,
  getDocsFromServer,
  limit,
  query,
} from 'firebase/firestore';
import { firstValueFrom, timeout } from 'rxjs';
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

@Injectable()
export class Renewals {
  private readonly auth = inject(CockpitAuthService);
  private readonly api = inject(SneatApiService);
  private readonly db = inject(Firestore, { optional: true });
  async read(signal: AbortSignal) {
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
    const response = await firstValueFrom(
      this.api.get<Spaces>('cockpit/spaces').pipe(timeout(10000)),
    );
    check();
    const id = personalSpace(response);
    const ref = collection(this.db, 'spaces', id, 'ext', 'renewon', 'renewals');
    const snapshot = await getDocsFromServer(query(ref, limit(101)));
    check();
    if (snapshot.metadata.fromCache || snapshot.metadata.hasPendingWrites)
      throw new Error('Unconfirmed snapshot');
    const items = snapshot.docs
      .slice(0, 100)
      .map((d) => renewalItem(d.id, d.data()))
      .filter((item): item is Item => item !== null);
    return { items, partial: snapshot.size > items.length };
  }
}
