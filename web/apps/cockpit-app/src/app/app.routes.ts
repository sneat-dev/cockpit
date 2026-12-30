import { inject } from '@angular/core';
import { Route, Router } from '@angular/router';
import { authRoutes } from '@sneat/auth-ui';
import { CockpitAuthService } from './auth/cockpit-auth.service';
import { cockpitAuthGuard } from './auth/cockpit-auth.guard';
import type { PortfolioPage } from './portfolio/portfolio.page';

import {
  normalizeRepositoryPath,
  redirectNamedExplore,
} from './explore/repository-navigation.service';

export const cockpitTitle = 'Sneat.dev | Cockpit';

export const appRoutes: Route[] = [
  {
    path: '',
    pathMatch: 'full',
    canMatch: [
      () =>
        inject(CockpitAuthService)
          .waitForResolution()
          .then((status) => status === 'authenticated'),
    ],
    loadComponent: () =>
      import('./home/cockpit-home-page.component').then(
        (m) => m.CockpitHomePageComponent,
      ),
    title: cockpitTitle,
    data: { title: 'Home' },
  },
  {
    path: '',
    pathMatch: 'full',
    loadComponent: () =>
      import('./welcome/public-welcome.component').then(
        (m) => m.PublicWelcomeComponent,
      ),
    title: cockpitTitle,
  },
  {
    path: 'portfolio',
    canDeactivate: [(page: PortfolioPage) => page.canLeave()],
    loadComponent: () => import('./portfolio/portfolio.page').then((m) => m.PortfolioPage),
    title: `Portfolio · ${cockpitTitle}`,
  },
  {
    path: 'explore',
    canActivate: [redirectNamedExplore],
    runGuardsAndResolvers: 'paramsOrQueryParamsChange',
    loadComponent: () =>
      import('./explore/explore.page').then((m) => m.ExplorePage),
    title: `Explore a public repository · ${cockpitTitle}`,
  },
  {
    path: 'repo/:host/:org/:repo',
    canActivate: [normalizeRepositoryPath],
    loadComponent: () =>
      import('./explore/explore.page').then((m) => m.ExplorePage),
    title: `Repository · ${cockpitTitle}`,
  },
  {
    path: 'github',
    pathMatch: 'full',
    redirectTo: ({ queryParams, fragment }) =>
      inject(Router).createUrlTree(['/repositories'], {
        queryParams,
        fragment: fragment ?? undefined,
      }),
  },
  {
    path: 'repositories',
    loadComponent: () =>
      import('./github/github-audit-page.component').then(
        (m) => m.GitHubAuditPageComponent,
      ),
    title: `Repositories · ${cockpitTitle}`,
  },
  {
    path: 'github-app/setup',
    canActivate: [cockpitAuthGuard],
    loadComponent: () =>
      import('./github/github-app-setup-page.component').then(
        (m) => m.GitHubAppSetupPageComponent,
      ),
    title: `Connect Sneat.dev GitHub App · ${cockpitTitle}`,
  },
  {
    path: 'onboarding',
    loadComponent: () =>
      import('./onboarding/onboarding-page.component').then(
        (m) => m.OnboardingPageComponent,
      ),
    title: `Discovery onboarding · ${cockpitTitle}`,
  },
  {
    path: 'messageboard',
    canActivate: [cockpitAuthGuard],
    loadComponent: () =>
      import('./messageboard/messageboard-page.component').then(
        (m) => m.MessageBoardPageComponent,
      ),
    title: `MessageBoard · ${cockpitTitle}`,
  },
  {
    path: 'sessions',
    canActivate: [cockpitAuthGuard],
    loadComponent: () =>
      import('./home/sessions-page.component').then(
        (m) => m.SessionsPageComponent,
      ),
    title: `Sessions · ${cockpitTitle}`,
  },
  {
    path: 'machines',
    loadComponent: () =>
      import('./home/machines-page.component').then(
        (m) => m.MachinesPageComponent,
      ),
    title: `Machines · ${cockpitTitle}`,
  },
  {
    path: 'profile',
    canActivate: [cockpitAuthGuard],
    loadComponent: () =>
      import('./profile/profile-page.component').then(
        (m) => m.ProfilePageComponent,
      ),
    title: `Profile & settings · ${cockpitTitle}`,
  },
  {
    path: 'connect',
    canActivate: [cockpitAuthGuard],
    loadComponent: () =>
      import('./connect/connect-page.component').then(
        (m) => m.ConnectPageComponent,
      ),
    title: `Connect a machine · ${cockpitTitle}`,
    data: { title: 'Connect machine' },
  },
  {
    path: 'login',
    loadComponent: () =>
      import('./login/cockpit-login-page.component').then(
        (m) => m.CockpitLoginPageComponent,
      ),
    title: `Sign in · ${cockpitTitle}`,
    data: { title: 'Sign in' },
  },
  ...authRoutes
    .filter((route) => route.path === 'sign-in-from-email-link')
    .map((route) => ({ ...route, title: `Sign in · ${cockpitTitle}` })),
  {
    path: 'signed-out',
    pathMatch: 'full',
    redirectTo: 'login',
  },
  {
    path: '**',
    redirectTo: '',
  },
];
