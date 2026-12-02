import { EnvironmentProviders, Provider } from '@angular/core';
import { getStandardSneatProviders } from '@sneat/app';
import {
  deskApiBaseUrl,
  deskAppEnvironmentConfig,
} from '../../environments/environment';
import { DESK_API_BASE_URL } from '../connect/desk-connect-api.service';
import { DeskAuthService } from './desk-auth.service';
import { FirebaseDeskAuthService } from './firebase-desk-auth.service';

export function provideDeskAuth(): readonly (Provider | EnvironmentProviders)[] {
  return [
    ...getStandardSneatProviders(deskAppEnvironmentConfig),
    // Keep SneatApiBaseUrl at its default so shared Sneat services (e.g.
    // SneatUserService, users/init_user_record) continue calling
    // https://api.sneat.cloud/v0/. Cockpit API calls use DESK_API_BASE_URL (/v0/).
    { provide: DESK_API_BASE_URL, useValue: deskApiBaseUrl() },
    { provide: DeskAuthService, useClass: FirebaseDeskAuthService },
  ];
}
