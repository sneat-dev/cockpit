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
    data: { title: 'Sneat Dev Desk' },
  },
  {
    path: 'connect',
    canActivate: [deskAuthGuard],
    loadComponent: () =>
      import('./connect/connect-page.component').then(
        (m) => m.ConnectPageComponent,
      ),
    data: { title: 'Connect machine' },
  },
  {
    path: 'login',
    loadComponent: () =>
      import('./login/desk-login-page.component').then(
        (m) => m.DeskLoginPageComponent,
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
