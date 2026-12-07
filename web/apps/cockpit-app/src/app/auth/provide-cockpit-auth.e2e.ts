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
import { COCKPIT_API_BASE_URL } from '../connect/cockpit-connect-api.service';
import {
  CockpitAuthService,
  CockpitAuthStatus,
  CockpitAuthUser,
} from './cockpit-auth.service';

const E2E_STUB_USER: CockpitAuthUser = {
  uid: 'e2e-user-1',
  githubId: '583231',
  email: 'alex@sneat.dev',
  displayName: 'Alex Dev',
};

const E2E_STUB_TOKEN = 'e2e-stub-firebase-token';

interface CockpitE2eAuthWindow {
  __cockpitE2eSignIn?: () => void;
}

/**
 * E2E-only auth provider swapped in via Angular fileReplacements ONLY for the
 * `cockpit-app:build:e2e` configuration. Keeps the production bundle untouched
 * while letting Playwright exercise authenticated journeys hermetically.
 */
@Injectable()
class E2eStubCockpitAuthService extends CockpitAuthService {
  private readonly tokenBridge = inject(SneatApiAuthTokenBridge);
  private readonly _status = signal<CockpitAuthStatus>('authenticated');
  private readonly _user = signal<CockpitAuthUser | null>(E2E_STUB_USER);

  override readonly status = this._status.asReadonly();
  override readonly user = this._user.asReadonly();

  constructor() {
    super();
    this.tokenBridge.setExplicitToken(E2E_STUB_TOKEN);
    if (typeof window !== 'undefined') {
      (window as unknown as CockpitE2eAuthWindow).__cockpitE2eSignIn = () => {
        this.signIn();
      };
    }
  }

  override async getAccountToken(uid: string): Promise<string> {
    if (this.user()?.uid !== uid) throw new Error('Your Cockpit account changed.');
    return 'e2e-theme-account-fixture';
  }

  override async signInWithGitHub(): Promise<void> {
    this.signIn();
  }

  override async authorizeGitHubOrganizations(): Promise<string> {
    return 'e2e-org-membership-fixture';
  }

  override async waitForResolution(): Promise<CockpitAuthStatus> {
    return this._status();
  }

  override async signOut(): Promise<void> {
    this._status.set('notAuthenticated');
    this._user.set(null);
    this.tokenBridge.setExplicitToken(undefined);
  }

  private signIn(): void {
    this.tokenBridge.setExplicitToken(E2E_STUB_TOKEN);
    this._user.set(E2E_STUB_USER);
    this._status.set('authenticated');
  }
}

export function provideCockpitAuth(): readonly (Provider | EnvironmentProviders)[] {
  return [
    provideZonelessChangeDetection(),
    provideSneatPublicBootstrap(),
    provideSneatIonicShell(),
    provideErrorLogger(),
    TopMenuService,
    { provide: COCKPIT_API_BASE_URL, useValue: '/v0/' },
    { provide: CockpitAuthService, useClass: E2eStubCockpitAuthService },
  ];
}
