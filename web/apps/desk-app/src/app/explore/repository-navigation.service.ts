import { Injectable, inject } from '@angular/core';
import {
  ActivatedRouteSnapshot,
  CanActivateFn,
  ParamMap,
  Params,
  RedirectCommand,
  Router,
} from '@angular/router';
import {
  GitHubTarget,
  parseGitHubTarget,
  parseRevision,
  PublicRevision,
  repositoryFormat,
  repositoryHref,
  validOwner,
  validRepo,
} from './github-target';
import type { PublicRepository } from './public-inspection';

export interface RepositoryIdentity {
  host: string;
  org: string;
  repo: string;
}

export function repositoryCommands({
  host,
  org,
  repo,
}: RepositoryIdentity): string[] {
  const domain = host.toLowerCase();
  return domain === 'github.com'
    ? ['/repo', domain, org.toLowerCase(), repo.toLowerCase()]
    : ['/repo', domain, org, repo];
}

function publicIdentity(owner: string, repo: string): RepositoryIdentity {
  return { host: 'github.com', org: owner, repo };
}

function revisionParams(revision: PublicRevision): Params {
  switch (revision.kind) {
    case 'branch':
      return { branch: revision.branch };
    case 'commit':
      return { commit: revision.sha };
    case 'pull':
      return { pull: revision.number };
    case 'repository':
      return {};
  }
}

export function canonicalTarget(
  identity: RepositoryIdentity,
  query: ParamMap,
): GitHubTarget {
  if (identity.host.toLowerCase() !== 'github.com') {
    throw new Error(
      'Cockpit currently supports github.com only. Enter a public GitHub repository to continue.',
    );
  }
  if (!validOwner(identity.org) || !validRepo(identity.repo))
    throw new Error(repositoryFormat);
  const fields = ['branch', 'commit', 'pull'].filter((key) => query.has(key));
  const field = fields[0];
  if (fields.length > 1 || (field && query.getAll(field).length !== 1)) {
    throw new Error(
      'Choose a single branch, commit or pull request in the repository URL.',
    );
  }
  const revision = field
    ? parseRevision(field === 'branch' ? 'tree' : field, [
        query.get(field) ?? '',
      ])
    : ({ kind: 'repository' } as const);
  return { key: { owner: identity.org, repo: identity.repo }, revision };
}

export function displayTarget(
  identity: RepositoryIdentity,
  revision: PublicRevision,
): string {
  const base = repositoryHref(identity.org, identity.repo);
  switch (revision.kind) {
    case 'branch':
      return (
        base +
        '/tree/' +
        revision.branch.split('/').map(encodeURIComponent).join('/')
      );
    case 'pull':
      return base + '/pull/' + revision.number;
    case 'commit':
      return base + '/commit/' + revision.sha;
    case 'repository':
      return identity.org + '/' + identity.repo;
  }
}

// Only validated metadata from an anonymous numeric-ID lookup takes this path.
// Navigation extras.info is transient: it is neither serialized in URLs nor written to history.
class IdLookup {
  constructor(public repository?: PublicRepository) {}
}

@Injectable({ providedIn: 'root' })
export class RepositoryNavigationService {
  private readonly router = inject(Router);

  destination(input: string) {
    const url = input.trim();
    let target: GitHubTarget | undefined;
    try {
      target = parseGitHubTarget(url);
    } catch {
      // The public entry page displays the validation error and keeps the input editable.
    }
    return target && 'owner' in target.key
      ? this.router.createUrlTree(
          repositoryCommands(publicIdentity(target.key.owner, target.key.repo)),
          {
            queryParams: revisionParams(target.revision),
          },
        )
      : this.router.createUrlTree(['/explore'], { queryParams: { url } });
  }

  async open(input: string): Promise<void> {
    await this.router.navigateByUrl(this.destination(input));
  }

  canonicalUrl(
    identity: RepositoryIdentity,
    revision: PublicRevision,
    source: ActivatedRouteSnapshot,
  ) {
    const queryParams = { ...source.queryParams };
    delete queryParams['url'];
    if (revision.kind !== 'repository') {
      for (const field of ['branch', 'commit', 'pull'])
        delete queryParams[field];
      Object.assign(queryParams, revisionParams(revision));
    }
    return this.router.createUrlTree(repositoryCommands(identity), {
      queryParams,
      fragment: source.fragment ?? undefined,
    });
  }

  async replaceId(
    repo: PublicRepository,
    source: ActivatedRouteSnapshot,
  ): Promise<void> {
    const url = this.canonicalUrl(
      publicIdentity(repo.owner.login, repo.name),
      { kind: 'repository' },
      source,
    );
    await this.router.navigateByUrl(url, {
      replaceUrl: true,
      info: new IdLookup(repo),
    });
  }

  takeResolvedId(owner: string, repo: string): PublicRepository | undefined {
    const navigation =
      this.router.currentNavigation() ?? this.router.lastSuccessfulNavigation();
    const info = navigation?.extras.info;
    if (!(info instanceof IdLookup)) return undefined;
    const metadata = info.repository;
    if (
      metadata?.owner.login.toLowerCase() !== owner.toLowerCase() ||
      metadata.name.toLowerCase() !== repo.toLowerCase()
    )
      return undefined;
    info.repository = undefined;
    return metadata;
  }
}

export const redirectNamedExplore: CanActivateFn = (route) => {
  const navigation = inject(RepositoryNavigationService);
  const input = route.queryParamMap.get('url');
  if (!input) return true;
  try {
    const target = parseGitHubTarget(input);
    if ('owner' in target.key) {
      return new RedirectCommand(
        navigation.canonicalUrl(
          publicIdentity(target.key.owner, target.key.repo),
          target.revision,
          route,
        ),
      );
    }
  } catch {
    // Invalid aliases remain editable. ID aliases are resolved by Explore with cancellation.
  }
  return true;
};

export const normalizeRepositoryPath: CanActivateFn = (route) => {
  const identity = {
    host: route.paramMap.get('host') ?? '',
    org: route.paramMap.get('org') ?? '',
    repo: route.paramMap.get('repo') ?? '',
  };
  if (
    identity.host.toLowerCase() !== 'github.com' ||
    !validOwner(identity.org) ||
    !validRepo(identity.repo)
  )
    return true;
  if (Object.values(identity).every((value) => value === value.toLowerCase()))
    return true;
  return new RedirectCommand(
    inject(Router).createUrlTree(repositoryCommands(identity), {
      queryParams: route.queryParams,
      fragment: route.fragment ?? undefined,
    }),
  );
};
