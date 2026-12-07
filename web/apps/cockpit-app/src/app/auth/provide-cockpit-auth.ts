import { EnvironmentProviders, Provider } from '@angular/core';
import { getStandardSneatProviders } from '@sneat/app';
import { cockpitAppEnvironmentConfig } from '../../environments/environment';
import { CockpitAuthService } from './cockpit-auth.service';
import { FirebaseCockpitAuthService } from './firebase-cockpit-auth.service';

export function provideCockpitAuth(): readonly (Provider | EnvironmentProviders)[] {
  return [
    // Uses getStandardSneatProviders' SneatApiBaseUrl (https://api.sneat.cloud/v0/
    // in production, local API host on localhost).
    ...getStandardSneatProviders(cockpitAppEnvironmentConfig),
    { provide: CockpitAuthService, useClass: FirebaseCockpitAuthService },
  ];
}
