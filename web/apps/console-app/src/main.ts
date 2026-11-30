import { bootstrapApplication } from '@angular/platform-browser';
import { provideRouter } from '@angular/router';
import { provideAppInfo } from '@sneat/app';
import type { SneatApp } from '@sneat/core';
import { App } from './app/app';
import { appRoutes } from './app/app.routes';
import { provideConsoleAuth } from './app/auth/provide-console-auth';
import { registerIonicons } from './register-ionicons';

bootstrapApplication(App, {
  providers: [
    ...provideConsoleAuth(),
    provideAppInfo({
      appId: 'console' as SneatApp,
      appTitle: 'Sneat Dev Console',
    }),
    provideRouter(appRoutes),
  ],
}).catch((err) => console.error(err));

registerIonicons();
