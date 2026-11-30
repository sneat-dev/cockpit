import { EnvironmentProviders, Provider } from '@angular/core';
import { getStandardSneatProviders } from '@sneat/app';
import {
  consoleApiBaseUrl,
  consoleAppEnvironmentConfig,
} from '../../environments/environment';
import { CONSOLE_API_BASE_URL } from '../connect/console-connect-api.service';
import { ConsoleAuthService } from './console-auth.service';
import { FirebaseConsoleAuthService } from './firebase-console-auth.service';

export function provideConsoleAuth(): readonly (Provider | EnvironmentProviders)[] {
  return [
    ...getStandardSneatProviders(consoleAppEnvironmentConfig),
    // Keep SneatApiBaseUrl at its default so shared Sneat services (e.g.
    // SneatUserService, users/init_user_record) continue calling
    // https://api.sneat.cloud/v0/. Console API calls use CONSOLE_API_BASE_URL (/v0/).
    { provide: CONSOLE_API_BASE_URL, useValue: consoleApiBaseUrl() },
    { provide: ConsoleAuthService, useClass: FirebaseConsoleAuthService },
  ];
}
