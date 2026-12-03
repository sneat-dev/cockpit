import { inject, provideAppInitializer } from '@angular/core';
import { DeskThemeService } from './app/shared/desk-theme.service';
import { bootstrapApplication } from '@angular/platform-browser';
import { provideRouter } from '@angular/router';
import { provideAppInfo } from '@sneat/app';
import type { SneatApp } from '@sneat/core';
import { App } from './app/app';
import { appRoutes } from './app/app.routes';
import { provideDeskAuth } from './app/auth/provide-desk-auth';
import { registerIonicons } from './register-ionicons';

bootstrapApplication(App, {
  providers: [
    ...provideDeskAuth(),
    provideAppInitializer(() => { inject(DeskThemeService); }),
    provideAppInfo({
      appId: 'desk' as SneatApp,
      appTitle: 'Sneat Cockpit',
    }),
    provideRouter(appRoutes),
  ],
}).catch((err) => console.error(err));

registerIonicons();
