import { DestroyRef, Injectable, inject, signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { AuthStatuses, SneatAuthStateService } from '@sneat/auth-core';
import { filter, firstValueFrom } from 'rxjs';
import { GithubAuthProvider, reauthenticateWithPopup } from 'firebase/auth';
import {
  CockpitAuthService,
  CockpitAuthStatus,
  CockpitAuthUser,
} from './cockpit-auth.service';

@Injectable()
export class FirebaseCockpitAuthService extends CockpitAuthService {
  private readonly authStateService = inject(SneatAuthStateService);
  private readonly destroyRef = inject(DestroyRef);

  private readonly _status = signal<CockpitAuthStatus>('authenticating');
  private readonly _user = signal<CockpitAuthUser | null>(null);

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
            githubId: state.user.providerData?.find(p => p.providerId === 'github.com')?.uid,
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

  override async waitForResolution(): Promise<CockpitAuthStatus> {
    const resolved = await firstValueFrom(
      this.authStateService.authStatus.pipe(
        filter((s) => s !== AuthStatuses.authenticating),
      ),
    );
    return resolved === AuthStatuses.authenticated
      ? 'authenticated'
      : 'notAuthenticated';
  }

  override async getAccountToken(uid: string): Promise<string> {
    const user = this.authStateService.fbAuth.currentUser;
    if (!user || user.uid !== uid) throw new Error('Your Cockpit account changed.');
    return user.getIdToken();
  }

  override async signInWithGitHub(): Promise<void> {
    const result = await this.authStateService.signInWith('github.com');
    if (!result?.user) {
      throw Object.assign(new Error('GitHub returned without a user.'), {
        code: 'auth/no-sign-in-result',
      });
    }
  }

  override async linkGitHub(): Promise<void> {
    const uid = this.user()?.uid;
    if (!uid || this.authStateService.fbAuth.currentUser?.uid !== uid) {
      throw new Error('Your signed-in account changed.');
    }
    const result = await this.authStateService.linkWith('github.com');
    const current = this.user();
    const githubId = result?.user.providerData.find(
      (provider) => provider.providerId === 'github.com',
    )?.uid;
    if (
      result?.user.uid !== uid ||
      this.authStateService.fbAuth.currentUser?.uid !== uid ||
      current?.uid !== uid ||
      !githubId
    ) {
      throw new Error('GitHub account linking could not be confirmed.');
    }
    this._user.set({ ...current, githubId });
  }

  override async authorizeGitHubOrganizations(): Promise<string> {
    const user = this.authStateService.fbAuth.currentUser;
    if (!user || !this.user()?.githubId) throw new Error('Sign in to Cockpit with GitHub first.');
    const provider = new GithubAuthProvider();
    provider.addScope('read:org');
    const result = await reauthenticateWithPopup(user, provider);
    const token = GithubAuthProvider.credentialFromResult(result)?.accessToken;
    if (!token || result.user.uid !== user.uid) throw new Error('GitHub authorization was not completed.');
    return token;
  }

  override async signOut(): Promise<void> {
    await this.authStateService.signOut();
  }
}
