import { Route } from '@angular/router';
import { consoleAuthGuard } from './auth/console-auth.guard';

export const appRoutes: Route[] = [
  {
    path: '',
    pathMatch: 'full',
    canActivate: [consoleAuthGuard],
    loadComponent: () =>
      import('./home/console-home-page.component').then(
        (m) => m.ConsoleHomePageComponent,
      ),
    data: { title: 'Sneat Dev Console' },
  },
  {
    path: 'connect',
    canActivate: [consoleAuthGuard],
    loadComponent: () =>
      import('./connect/connect-page.component').then(
        (m) => m.ConnectPageComponent,
      ),
    data: { title: 'Connect machine' },
  },
  {
    path: 'login',
    loadComponent: () =>
      import('./login/console-login-page.component').then(
        (m) => m.ConsoleLoginPageComponent,
      ),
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
