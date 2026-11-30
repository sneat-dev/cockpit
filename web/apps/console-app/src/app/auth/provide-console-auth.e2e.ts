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
import { CONSOLE_API_BASE_URL } from '../connect/console-connect-api.service';
import {
  ConsoleAuthService,
  ConsoleAuthStatus,
  ConsoleAuthUser,
} from './console-auth.service';

const E2E_STUB_USER: ConsoleAuthUser = {
  uid: 'e2e-user-1',
  email: 'alex@sneat.dev',
  displayName: 'Alex Dev',
};

const E2E_STUB_TOKEN = 'e2e-stub-firebase-token';

interface ConsoleE2eAuthWindow {
  __consoleE2eSignIn?: () => void;
}

/**
 * E2E-only auth provider swapped in via Angular fileReplacements ONLY for the
 * `console-app:build:e2e` configuration. Keeps the production bundle untouched
 * while letting Playwright exercise authenticated journeys hermetically.
 */
@Injectable()
class E2eStubConsoleAuthService extends ConsoleAuthService {
  private readonly tokenBridge = inject(SneatApiAuthTokenBridge);
  private readonly _status = signal<ConsoleAuthStatus>('authenticated');
  private readonly _user = signal<ConsoleAuthUser | null>(E2E_STUB_USER);

  override readonly status = this._status.asReadonly();
  override readonly user = this._user.asReadonly();

  constructor() {
    super();
    this.tokenBridge.setExplicitToken(E2E_STUB_TOKEN);
    if (typeof window !== 'undefined') {
      (window as unknown as ConsoleE2eAuthWindow).__consoleE2eSignIn = () => {
        this.signIn();
      };
    }
  }

  override async waitForResolution(): Promise<ConsoleAuthStatus> {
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

export function provideConsoleAuth(): readonly (Provider | EnvironmentProviders)[] {
  return [
    provideZonelessChangeDetection(),
    provideSneatPublicBootstrap(),
    provideSneatIonicShell(),
    provideErrorLogger(),
    TopMenuService,
    { provide: CONSOLE_API_BASE_URL, useValue: '/v0/' },
    { provide: ConsoleAuthService, useClass: E2eStubConsoleAuthService },
  ];
}
