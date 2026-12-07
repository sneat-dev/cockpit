import { TestBed } from '@angular/core/testing';
import { AuthStatuses, SneatAuthStateService } from '@sneat/auth-core';
import { BehaviorSubject } from 'rxjs';
import { FirebaseCockpitAuthService } from './firebase-cockpit-auth.service';

const googleUser = (uid: string) => ({
  uid,
  providerData: [{ providerId: 'google.com', uid: 'google-' + uid }],
});
const githubUser = (uid: string) => ({
  ...googleUser(uid),
  providerData: [
    ...googleUser(uid).providerData,
    { providerId: 'github.com', uid: '42' },
  ],
});

function setup() {
  const user = googleUser('existing');
  const authState = new BehaviorSubject({
    status: AuthStatuses.authenticated,
    user,
  });
  const fbAuth = { currentUser: user };
  const signInWith = vi.fn();
  const linkWith =
    vi.fn<(provider: string) => Promise<{ user: typeof user } | undefined>>();
  TestBed.configureTestingModule({
    providers: [
      FirebaseCockpitAuthService,
      {
        provide: SneatAuthStateService,
        useValue: { authState, fbAuth, linkWith, signInWith },
      },
    ],
  });
  return {
    service: TestBed.inject(FirebaseCockpitAuthService),
    authState,
    fbAuth,
    signInWith,
    linkWith,
  };
}

it('reports a popup that returned without a Firebase user', async () => {
  const { service, signInWith } = setup();
  signInWith.mockResolvedValue(undefined);
  await expect(service.signInWithGitHub()).rejects.toMatchObject({
    code: 'auth/no-sign-in-result',
  });
});

describe('linking GitHub to the current Firebase account', () => {
  it('updates the same Cockpit identity with the provider UID', async () => {
    const { service, linkWith } = setup();
    linkWith.mockResolvedValue({ user: githubUser('existing') });
    await service.linkGitHub();
    expect(linkWith).toHaveBeenCalledExactlyOnceWith('github.com');
    expect(service.user()).toMatchObject({ uid: 'existing', githubId: '42' });
  });

  it.each(['auth/popup-closed-by-user', 'auth/credential-already-in-use'])(
    'preserves the current account when Firebase rejects with %s',
    async (code) => {
      const { service, linkWith } = setup();
      linkWith.mockRejectedValue({ code });
      await expect(service.linkGitHub()).rejects.toEqual({ code });
      expect(service.user()?.uid).toBe('existing');
      expect(service.user()?.githubId).toBeUndefined();
    },
  );

  it('ignores a valid popup result after the signed-in account switches', async () => {
    const { service, linkWith, authState, fbAuth } = setup();
    let complete!: (result: { user: ReturnType<typeof googleUser> }) => void;
    linkWith.mockReturnValue(
      new Promise((resolve) => {
        complete = resolve;
      }),
    );
    const linking = service.linkGitHub();
    fbAuth.currentUser = googleUser('new');
    authState.next({
      status: AuthStatuses.authenticated,
      user: fbAuth.currentUser,
    });
    complete({ user: githubUser('existing') });
    await expect(linking).rejects.toThrow();
    expect(service.user()?.uid).toBe('new');
    expect(service.user()?.githubId).toBeUndefined();
  });

  it('rejects a mismatched Firebase session before opening a popup', async () => {
    const { service, linkWith, fbAuth } = setup();
    fbAuth.currentUser = googleUser('other');
    await expect(service.linkGitHub()).rejects.toThrow();
    expect(linkWith).not.toHaveBeenCalled();
  });

  it.each([undefined, googleUser('existing'), githubUser('other')])(
    'requires a matching credential result with an actual GitHub provider',
    async (user) => {
      const { service, linkWith } = setup();
      linkWith.mockResolvedValue(user && { user });
      await expect(service.linkGitHub()).rejects.toThrow();
      expect(service.user()?.githubId).toBeUndefined();
    },
  );
});
