import { EnvironmentProviders, Provider } from '@angular/core';
import { SneatApiBaseUrl } from '@sneat/api';
import { getStandardSneatProviders } from '@sneat/app';
import {
  deskApiBaseUrl,
  deskAppEnvironmentConfig,
} from '../../environments/environment';
import { DeskAuthService } from './desk-auth.service';
import { FirebaseDeskAuthService } from './firebase-desk-auth.service';

export function provideDeskAuth(): readonly (Provider | EnvironmentProviders)[] {
  return [
    ...getStandardSneatProviders(deskAppEnvironmentConfig),
    // Override @sneat/api's base URL after getStandardSneatProviders (last provider wins)
    // so all Desk API requests target https://desk.sneat.dev/v0/ (or /v0/ on localhost).
    { provide: SneatApiBaseUrl, useValue: deskApiBaseUrl() },
    { provide: DeskAuthService, useClass: FirebaseDeskAuthService },
  ];
}
