import { inject } from '@angular/core';
import { Route } from '@angular/router';
import { DeskAuthService } from './auth/desk-auth.service';
import { deskAuthGuard } from './auth/desk-auth.guard';

export const appRoutes: Route[] = [
  {
    path: '',
    pathMatch: 'full',
    canMatch: [() => inject(DeskAuthService).waitForResolution().then((status) => status === 'authenticated')],
    loadComponent: () =>
      import('./home/desk-home-page.component').then(
        (m) => m.DeskHomePageComponent,
      ),
    title: 'Sneat Cockpit',
    data: { title: 'Home' },
  },
  {
    path: '',
    pathMatch: 'full',
    loadComponent: () => import('./welcome/public-welcome.component').then((m) => m.PublicWelcomeComponent),
    title: 'Sneat Cockpit',
  },
  {
    path: 'explore',
    loadComponent: () => import('./explore/explore.page').then((m) => m.ExplorePage),
    title: 'Explore a public repository · Sneat Cockpit',
  },
  {
    path: 'github',
    canActivate: [deskAuthGuard],
    loadComponent: () => import('./github/github-audit-page.component').then(m => m.GitHubAuditPageComponent),
    title: 'GitHub repository audit · Sneat Cockpit',
  },
  {
    path: 'connect',
    canActivate: [deskAuthGuard],
    loadComponent: () =>
      import('./connect/connect-page.component').then(
        (m) => m.ConnectPageComponent,
      ),
    title: 'Connect a machine | Sneat Cockpit',
    data: { title: 'Connect machine' },
  },
  {
    path: 'login',
    loadComponent: () =>
      import('./login/desk-login-page.component').then(
        (m) => m.DeskLoginPageComponent,
      ),
    title: 'Sign in | Sneat Cockpit',
    data: { title: 'Sign in' },
  },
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
