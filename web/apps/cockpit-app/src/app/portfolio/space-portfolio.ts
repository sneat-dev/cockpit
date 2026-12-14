import { CockpitAuthService } from '../auth/cockpit-auth.service';
import { Injectable, inject, linkedSignal } from '@angular/core';
import { SneatApiService } from '@sneat/api-public';
import { firstValueFrom, fromEvent, takeUntil, timeout } from 'rxjs';
import {
  parseGitHubTarget,
  validOwner,
  validRepo,
} from '../explore/github-target';
import { Inventory } from './inventory';
import { fingerprintText } from './decision';

export type PortfolioSpace = {
  id: string;
  title: string;
  personal: boolean;
  role: string;
};
export type Source = { org: string; repo: string; repositoryId: string };
type Snapshot = {
  spaceId: string;
  source?: Source;
  revision?: string;
  files?: Record<string, string>;
  problem?: string;
};
export type Operation = 'open' | 'select' | 'forget';
const validId = (id: unknown) =>
  typeof id === 'string' &&
  !!id &&
  !id.includes('/') &&
  id !== '.' &&
  id !== '..';

export function repoInput(input: string) {
  try {
    const { key, revision } = parseGitHubTarget(input);
    if ('owner' in key && revision.kind === 'repository')
      return { org: key.owner.toLowerCase(), repo: key.repo.toLowerCase() };
  } catch {
    /* Wait for a complete repository name. */
  }
  return undefined;
}

export async function readSnapshot(result: Snapshot, signal: AbortSignal) {
  const db = new Inventory();
  const src = result.source;
  if (
    !src ||
    result.problem ||
    !result.files ||
    !Object.keys(result.files).length ||
    !/^[0-9a-f]{40}$/.test(result.revision ?? '')
  )
    throw Error('Invalid snapshot');
  const root = 'github.com/' + src.org + '/' + src.repo;
  for (const [path, text] of Object.entries(result.files)) {
    signal.throwIfAborted();
    if (
      !/^(?:portfolio\/(?:focus\.yaml|(?:websites|products|projects)\/\$records\/[a-zA-Z0-9][\w.-]*\.yaml)|spec\/ideas\/(?:(?:archived|seeds)\/)?[a-zA-Z0-9][\w.-]*\.md)$/.test(
        path,
      ) ||
      typeof text !== 'string'
    )
      throw Error('Invalid file');
    const hash = await crypto.subtle.digest(
      'SHA-256',
      new TextEncoder().encode(fingerprintText(text)),
    );
    db.read(
      root + '/' + path,
      text,
      Array.from(new Uint8Array(hash), (b) =>
        b.toString(16).padStart(2, '0'),
      ).join(''),
    );
  }
  signal.throwIfAborted();
  return db;
}

@Injectable({ providedIn: 'root' })
export class SpacePortfolio {
  private readonly api = inject(SneatApiService);
  async spaces(signal: AbortSignal) {
    signal.throwIfAborted();
    const { spaces } = await firstValueFrom(
      this.api
        .get<{ spaces: PortfolioSpace[] }>('cockpit/spaces')
        .pipe(timeout(12000), takeUntil(fromEvent(signal, 'abort'))),
    );
    if (
      !Array.isArray(spaces) ||
      spaces.some((s) => !validId(s?.id) || typeof s.personal !== 'boolean') ||
      new Set(spaces.map((s) => s.id)).size !== spaces.length ||
      spaces.filter((s) => s.personal).length > 1
    )
      throw Error('Invalid Spaces');
    if (!spaces.some((s) => s.personal))
      spaces.unshift({
        id: '',
        title: 'Personal',
        personal: true,
        role: 'owner',
      });
    return spaces;
  }
  async request(
    space: PortfolioSpace,
    action: Operation,
    current: Source | undefined,
    input: string,
    signal: AbortSignal,
  ) {
    signal.throwIfAborted();
    const body = {
      action,
      spaceId: space.id,
      ...(action === 'open'
        ? {}
        : { expectedRepositoryId: current?.repositoryId ?? '' }),
      ...(action === 'select' ? repoInput(input) : {}),
    };
    const result = await firstValueFrom(
      this.api
        .post<Snapshot>('cockpit/portfolio', body)
        .pipe(timeout(35000), takeUntil(fromEvent(signal, 'abort'))),
    );
    signal.throwIfAborted();
    const src = result.source;
    if (
      !validId(result.spaceId) ||
      (space.id && result.spaceId !== space.id) ||
      (src &&
        (!validOwner(src.org) ||
          !validRepo(src.repo) ||
          !/^[1-9]\d*$/.test(src.repositoryId))) ||
      (action === 'select' &&
        (!src || src.org !== body.org || src.repo !== body.repo)) ||
      (!src && (result.files || result.revision || result.problem))
    )
      throw Error('Invalid selection');
    return result;
  }
}

// Only the current navigation session shares the Space choice. Each page
// obtains fresh membership and repository access before rendering any links.
@Injectable({ providedIn: 'root' })
export class PortfolioContext {
  private readonly auth = inject(CockpitAuthService);
  readonly current = linkedSignal(() => {
    const user = this.auth.user();
    return {
      uid: user?.uid,
      githubId: user?.githubId,
      status: this.auth.status(),
      id: '',
    };
  });
  choose(id: string) {
    this.current.update((v) => ({ ...v, id }));
  }
  initial(choices: PortfolioSpace[]) {
    const id = this.current().id;
    return (
      (id && choices.find((s) => s.id === id)) ||
      choices.find((s) => s.personal)
    );
  }
}
