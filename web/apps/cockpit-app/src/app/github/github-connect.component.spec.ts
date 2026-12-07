import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { CockpitAuthService } from '../auth/cockpit-auth.service';
import { GitHubConnectComponent } from './github-connect.component';

function setup() {
  const user = signal({ uid: 'original' });
  const linkGitHub = vi.fn<() => Promise<void>>();
  TestBed.configureTestingModule({
    providers: [{ provide: CockpitAuthService, useValue: { user, linkGitHub } }],
  });
  const fixture = TestBed.createComponent(GitHubConnectComponent);
  fixture.detectChanges();
  const element: HTMLElement = fixture.nativeElement;
  const button = element.querySelector('button');
  if (!button) throw new Error('Missing GitHub connection button');
  return {
    fixture,
    user,
    linkGitHub,
    element,
    button,
  };
}

describe('Connect GitHub', () => {
  it.each([
    ['auth/popup-closed-by-user', 'Connection cancelled'],
    [
      'auth/credential-already-in-use',
      'already in use by another Sneat account',
    ],
    ['auth/popup-blocked', 'Allow pop-ups'],
    ['auth/provider-already-linked', 'already connected'],
    ['auth/user-token-expired', 'session expired'],
    ['other', 'could not confirm'],
  ])(
    'reports %s and allows retry without exposing raw provider details',
    async (code, message) => {
      const { fixture, linkGitHub, button, element } = setup();
      linkGitHub.mockRejectedValue({
        code,
        message: 'private-provider-details',
      });
      button.click();
      await fixture.whenStable();
      expect(element.textContent).toContain(message);
      expect(element.querySelector('code')?.textContent).toBe(
        code.startsWith('auth/') ? code : undefined,
      );
      expect(element.textContent).not.toContain('private-provider-details');
      expect(button.disabled).toBe(false);
    },
  );

  it('shows popup instructions and reports success for the initiating account', async () => {
    const { fixture, linkGitHub, button, element } = setup();
    let complete!: () => void;
    linkGitHub.mockReturnValue(
      new Promise((resolve) => {
        complete = resolve;
      }),
    );
    const notify = vi.fn();
    fixture.componentInstance.connected.subscribe(notify);
    button.click();
    await fixture.whenStable();
    expect(element.querySelector('[role=status]')?.textContent).toContain(
      'Confirm the connection in the GitHub window',
    );
    complete();
    await fixture.whenStable();
    expect(notify).toHaveBeenCalledExactlyOnceWith('original');
  });

  it('separates pending and failure messages across account changes', async () => {
    const { fixture, linkGitHub, button, user, element } = setup();
    let reject!: (error: unknown) => void;
    linkGitHub.mockReturnValue(
      new Promise((_resolve, fail) => {
        reject = fail;
      }),
    );
    button.click();
    await fixture.whenStable();
    expect(button.disabled).toBe(true);
    user.set({ uid: 'other' });
    await fixture.whenStable();
    reject({ code: 'auth/credential-already-in-use' });
    await fixture.whenStable();
    expect(button.disabled).toBe(false);
    expect(element.textContent).not.toContain('already in use');
  });
});
