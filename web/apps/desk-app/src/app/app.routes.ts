import { Route } from '@angular/router';
import { deskAuthGuard } from './auth/desk-auth.guard';

export const appRoutes: Route[] = [
  {
    path: '',
    pathMatch: 'full',
    canActivate: [deskAuthGuard],
    loadComponent: () =>
      import('./home/desk-home-page.component').then(
        (m) => m.DeskHomePageComponent,
      ),
    title: 'Sneat Cockpit',
    data: { title: 'Home' },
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
