import { EnvironmentProviders, Provider } from '@angular/core';
import { getStandardSneatProviders } from '@sneat/app';
import {
  cockpitApiBaseUrl,
  cockpitAppEnvironmentConfig,
} from '../../environments/environment';
import { COCKPIT_API_BASE_URL } from '../connect/cockpit-connect-api.service';
import { CockpitAuthService } from './cockpit-auth.service';
import { FirebaseCockpitAuthService } from './firebase-cockpit-auth.service';

export function provideCockpitAuth(): readonly (Provider | EnvironmentProviders)[] {
  return [
    ...getStandardSneatProviders(cockpitAppEnvironmentConfig),
    // Keep SneatApiBaseUrl at its default so shared Sneat services (e.g.
    // SneatUserService, users/init_user_record) continue calling
    // https://api.sneat.cloud/v0/. Cockpit API calls use COCKPIT_API_BASE_URL (/v0/).
    { provide: COCKPIT_API_BASE_URL, useValue: cockpitApiBaseUrl() },
    { provide: CockpitAuthService, useClass: FirebaseCockpitAuthService },
  ];
}
