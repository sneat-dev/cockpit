import { inject, provideAppInitializer } from '@angular/core';
import { CockpitThemeService } from './app/shared/cockpit-theme.service';
import { bootstrapApplication } from '@angular/platform-browser';
import { DefaultTitleStrategy, provideRouter, TitleStrategy } from '@angular/router';
import { provideAppInfo } from '@sneat/app';
import type { SneatApp } from '@sneat/core';
import { App } from './app/app';
import { appRoutes, cockpitTitle } from './app/app.routes';
import { provideCockpitAuth } from './app/auth/provide-cockpit-auth';
import { registerIonicons } from './register-ionicons';

bootstrapApplication(App, {
  providers: [
    ...provideCockpitAuth(),
    provideAppInitializer(() => { inject(CockpitThemeService); }),
    provideAppInfo({
      appId: 'cockpit' as SneatApp,
      appTitle: cockpitTitle,
    }),
    provideRouter(appRoutes),
    // Use the full route title instead of the shared "page @ app" format.
    { provide: TitleStrategy, useClass: DefaultTitleStrategy },
  ],
}).catch((err) => console.error(err));

registerIonicons();
