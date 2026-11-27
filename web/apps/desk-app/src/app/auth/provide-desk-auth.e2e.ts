import {
  EnvironmentProviders,
  Injectable,
  Provider,
  inject,
  provideZonelessChangeDetection,
  signal,
} from '@angular/core';
import { SneatApiAuthTokenBridge } from '@sneat/api-public';
import { provideSneatIonicShell } from '@sneat/app-ionic';
import { provideSneatPublicBootstrap } from '@sneat/app-public';
import { TopMenuService } from '@sneat/core';
import { provideErrorLogger } from '@sneat/logging';
import {
  DeskAuthService,
  DeskAuthStatus,
  DeskAuthUser,
} from './desk-auth.service';

const E2E_STUB_USER: DeskAuthUser = {
  uid: 'e2e-user-1',
  email: 'alex@sneat.dev',
  displayName: 'Alex Dev',
};

const E2E_STUB_TOKEN = 'e2e-stub-firebase-token';

/**
 * E2E-only auth provider swapped in via Angular fileReplacements ONLY for the
 * `desk-app:build:e2e` configuration. Keeps the production bundle untouched
 * while letting Playwright exercise authenticated journeys hermetically.
 */
@Injectable()
class E2eStubDeskAuthService extends DeskAuthService {
  private readonly tokenBridge = inject(SneatApiAuthTokenBridge);
  private readonly _status = signal<DeskAuthStatus>('authenticated');
  private readonly _user = signal<DeskAuthUser | null>(E2E_STUB_USER);

  override readonly status = this._status.asReadonly();
  override readonly user = this._user.asReadonly();

  constructor() {
    super();
    this.tokenBridge.setExplicitToken(E2E_STUB_TOKEN);
  }

  override async waitForResolution(): Promise<DeskAuthStatus> {
    return this._status();
  }

  override async signOut(): Promise<void> {
    this._status.set('notAuthenticated');
    this._user.set(null);
    this.tokenBridge.setExplicitToken(undefined);
  }
}

export function provideDeskAuth(): readonly (Provider | EnvironmentProviders)[] {
  return [
    provideZonelessChangeDetection(),
    provideSneatPublicBootstrap({ apiBaseUrl: '/v0/' }),
    provideSneatIonicShell(),
    provideErrorLogger(),
    TopMenuService,
    { provide: DeskAuthService, useClass: E2eStubDeskAuthService },
  ];
}
