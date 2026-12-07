import { appEnvironmentConfig, SHARED_SNEAT_AUTH_DOMAIN } from '@sneat/app';
import { IEnvironmentConfig } from '@sneat/core';

// Reuses the shared Sneat Firebase project (`sneat-eur3-1`) and shared auth
// domain (`auth.sneat.co`) so OAuth completes on Cloudflare-hosted cockpit.sneat.dev.
// On localhost, appEnvironmentConfig selects the local Firebase emulator config.
export const cockpitAppEnvironmentConfig: IEnvironmentConfig =
  appEnvironmentConfig({
    production: true,
    agents: {},
    firebaseConfig: {
      projectId: 'sneat-eur3-1',
      appId: '1:588648831063:web:303af7e0c5f8a7b10d6b12',
      apiKey: 'AIzaSyCeQu1WC182yD0VHrRm4nHUxVf27fY-MLQ',
      authDomain: SHARED_SNEAT_AUTH_DOMAIN,
      messagingSenderId: '588648831063',
      measurementId: 'G-TYBDTV738R',
    },
    // The Firebase handler lives on auth.sneat.co, across sites from the SPA.
    signInMethod: 'popup',
  });
