import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import {
  convertToParamMap,
  provideRouter,
  Router,
  type Route,
} from '@angular/router';
import { appRoutes } from '../app.routes';
import {
  canonicalTarget,
  RepositoryNavigationService,
} from './repository-navigation.service';
import type { PublicRepository } from './public-inspection';

@Component({ template: '' })
class Destination {}

describe('repository navigation', () => {
  function setup() {
    // Execute the production redirects and constraints without mounting network-backed views.
    const routes: Route[] = appRoutes
      .filter((route) =>
        ['explore', 'github', 'repo/:host/:org/:repo', 'repositories'].includes(
          route.path ?? '',
        ),
      )
      .map(({ loadComponent, ...route }) =>
        loadComponent ? { ...route, component: Destination } : route,
      );
    TestBed.configureTestingModule({ providers: [provideRouter(routes)] });
    return {
      router: TestBed.inject(Router),
      navigation: TestBed.inject(RepositoryNavigationService),
    };
  }

  it('migrates a mixed-case GitHub branch URL, retaining the query and fragment', async () => {
    const { router } = setup();
    await router.navigate(['/explore'], {
      queryParams: {
        url: 'https://github.com/Team/Project/tree/topic/one',
        from: 'example',
      },
      fragment: 'activity',
    });
    const target = router.parseUrl(router.url);
    expect(target.root.children['primary'].segments.map((s) => s.path)).toEqual(
      ['repo', 'github.com', 'team', 'project'],
    );
    expect(target.queryParams).toEqual({
      from: 'example',
      branch: 'topic/one',
    });
    expect(target.fragment).toBe('activity');
    await router.navigateByUrl('/repo/GitHub.com/Team/Project?pull=7#activity');
    expect(router.url).toBe('/repo/github.com/team/project?pull=7#activity');
  });

  it('preserves old audit query parameters and fragments and supports fresh public input', async () => {
    const { router, navigation } = setup();
    await router.navigateByUrl('/github?selected=repo#worktrees');
    expect(router.url).toBe('/repositories?selected=repo#worktrees');
    await navigation.open('github.com/Team/Project/commit/' + 'a'.repeat(40));
    expect(router.url).toBe(
      '/repo/github.com/team/project?commit=' + 'a'.repeat(40),
    );
    await navigation.open('bad input');
    expect(router.parseUrl(router.url).queryParams).toEqual({
      url: 'bad input',
    });
  });

  it('carries numeric results only into the requested repository, once', async () => {
    const { router, navigation } = setup();
    await navigation.open('42');
    const alias = router.routerState.snapshot.root.firstChild;
    if (!alias) throw new Error('Missing numeric alias');
    const metadata: PublicRepository = {
      id: 42,
      owner: { login: 'Team' },
      name: 'Project',
      private: false,
      archived: false,
      fork: false,
      default_branch: 'main',
      pushed_at: null,
      language: null,
      description: null,
    };
    await navigation.replaceId(metadata, alias);
    expect(router.url).toBe('/repo/github.com/team/project');
    expect(navigation.takeResolvedId('other', 'project')).toBeUndefined();
    expect(navigation.takeResolvedId('team', 'project')).toBe(metadata);
    expect(navigation.takeResolvedId('team', 'project')).toBeUndefined();
  });

  it('rejects unsupported hosts and invalid or ambiguous revisions before a provider read', () => {
    const repo = { host: 'github.com', org: 'team', repo: 'project' };
    expect(() =>
      canonicalTarget({ ...repo, host: 'gitlab.com' }, convertToParamMap({})),
    ).toThrow('github.com only');
    for (const fields of [
      { pull: '0' },
      { branch: 'a..b' },
      { commit: 'abc' },
      { branch: ['a', 'b'] },
      { branch: 'one', pull: '2' },
    ])
      expect(() => canonicalTarget(repo, convertToParamMap(fields))).toThrow();
    expect(
      canonicalTarget(repo, convertToParamMap({ branch: 'topic/one' }))
        .revision,
    ).toEqual({ kind: 'branch', branch: 'topic/one' });
  });
});
