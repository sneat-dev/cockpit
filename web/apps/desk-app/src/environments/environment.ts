import {
  appEnvironmentConfig,
  isLocalhost,
  SHARED_SNEAT_AUTH_DOMAIN,
} from '@sneat/app';
import { IEnvironmentConfig } from '@sneat/core';

export const PROD_DESK_API_BASE_URL = 'https://desk.sneat.dev/v0/';

/**
 * Resolves the Desk API base URL.
 *
 * Production uses the same-origin Desk API (`https://desk.sneat.dev/v0/`).
 * Localhost uses `/v0/` so Angular's dev proxy (`proxy.conf.cjs`) can forward
 * `/v0/desk/*` to `http://localhost:4300` (or `DESK_API_PROXY_TARGET`).
 */
export function deskApiBaseUrl(): string {
  return isLocalhost() ? '/v0/' : PROD_DESK_API_BASE_URL;
}

// Reuses the shared Sneat Firebase project (`sneat-eur3-1`) and shared auth
// domain (`auth.sneat.co`) so OAuth completes on Cloudflare-hosted desk.sneat.dev.
// On localhost, appEnvironmentConfig selects the local Firebase emulator config.
export const deskAppEnvironmentConfig: IEnvironmentConfig =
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
    signInMethod: 'redirect',
  });
