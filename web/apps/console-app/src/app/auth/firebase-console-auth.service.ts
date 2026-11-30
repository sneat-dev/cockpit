import { DestroyRef, Injectable, inject, signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { AuthStatuses, SneatAuthStateService } from '@sneat/auth-core';
import { filter, firstValueFrom } from 'rxjs';
import {
  ConsoleAuthService,
  ConsoleAuthStatus,
  ConsoleAuthUser,
} from './console-auth.service';

@Injectable()
export class FirebaseConsoleAuthService extends ConsoleAuthService {
  private readonly authStateService = inject(SneatAuthStateService);
  private readonly destroyRef = inject(DestroyRef);

  private readonly _status = signal<ConsoleAuthStatus>('authenticating');
  private readonly _user = signal<ConsoleAuthUser | null>(null);

  override readonly status = this._status.asReadonly();
  override readonly user = this._user.asReadonly();

  constructor() {
    super();
    this.authStateService.authState
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe((state) => {
        if (state.status === AuthStatuses.authenticated && state.user) {
          this._status.set('authenticated');
          this._user.set({
            uid: state.user.uid,
            email: state.user.email,
            displayName: state.user.displayName,
          });
        } else if (state.status === AuthStatuses.notAuthenticated) {
          this._status.set('notAuthenticated');
          this._user.set(null);
        } else {
          this._status.set('authenticating');
        }
      });
  }

  override async waitForResolution(): Promise<ConsoleAuthStatus> {
    const resolved = await firstValueFrom(
      this.authStateService.authStatus.pipe(
        filter((s) => s !== AuthStatuses.authenticating),
      ),
    );
    return resolved === AuthStatuses.authenticated
      ? 'authenticated'
      : 'notAuthenticated';
  }

  override async signOut(): Promise<void> {
    await this.authStateService.signOut();
  }
}
