import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { CockpitAuthService } from './cockpit-auth.service';
import { GitHubSignInComponent } from './github-sign-in.component';

describe('GitHub sign-in feedback', () => {
  function render(signInWithGitHub: () => Promise<void>) {
    TestBed.configureTestingModule({
      imports: [GitHubSignInComponent],
      providers: [
        provideRouter([]),
        { provide: CockpitAuthService, useValue: { signInWithGitHub } },
      ],
    });
    const fixture = TestBed.createComponent(GitHubSignInComponent);
    fixture.detectChanges();
    const host = fixture.nativeElement as HTMLElement;
    const button = host.querySelector('button');
    if (!button) throw new Error('Missing GitHub sign-in button.');
    const router = TestBed.inject(Router);
    return { fixture, host, button, router };
  }

  it('lands on the Overview root after GitHub sign-in by default', async () => {
    const signIn = vi.fn().mockResolvedValue(undefined);
    const { fixture, button, router } = render(signIn);
    const nav = vi.spyOn(router, 'navigateByUrl').mockResolvedValue(true);
    button.click();
    await fixture.whenStable();
    expect(signIn).toHaveBeenCalledOnce();
    expect(nav).toHaveBeenCalledWith('/');
  });

  it('explains a closed popup in the original tab and allows a retry', async () => {
    const signIn = vi.fn().mockRejectedValue({
      code: 'auth/popup-closed-by-user',
      message: 'private error details',
    });
    const { host, fixture, button } = render(signIn);
    button.click();
    await fixture.whenStable();
    const status = host.querySelector('[role=status]');
    if (!status) throw new Error('Missing sign-in status.');
    expect(status.textContent).toContain('window closed');
    expect(status.textContent).toContain('auth/popup-closed-by-user');
    expect(status.textContent).not.toContain('private error details');
    expect(host.querySelector('a')?.getAttribute('href')).toContain(
      'method=other',
    );
    expect(button.disabled).toBe(false);
  });

  it.each([undefined, 'developer@example.invalid'])(
    'reveals existing sign-in methods on an account collision with email %s',
    async (email) => {
      const signIn = vi.fn().mockRejectedValue({
        code: 'auth/account-exists-with-different-credential',
        customData: { email },
      });
      const { fixture, host, button } = render(signIn);
      const reveal = vi.fn();
      fixture.componentInstance.showOtherMethods.subscribe(reveal);
      button.click();
      await fixture.whenStable();
      expect(reveal).toHaveBeenCalledOnce();
      expect(host.querySelector('section h2')?.textContent).toContain(
        'Sign in to your existing Sneat account',
      );
      expect(fixture.nativeElement.ownerDocument.activeElement).toBe(
        host.querySelector('section h2'),
      );
      expect(host.contains(button)).toBe(false);
      expect(host.querySelector('section button')?.textContent).toContain(
        'Retry after switching GitHub accounts',
      );
      expect(signIn).toHaveBeenCalledOnce();
      expect(host.querySelector('a')?.getAttribute('href')).toContain(
        'githubRecovery=1',
      );
      expect(host.querySelector('code')?.textContent).toBe(
        'auth/account-exists-with-different-credential',
      );
      expect(host.querySelector('.recovery-email b')?.textContent).toBe(email);
      expect(host.querySelector('a')?.getAttribute('href')).not.toContain(
        'example.invalid',
      );
    },
  );

  it('keeps a slow popup pending and never submits it twice', async () => {
    vi.useFakeTimers();
    try {
      let reject!: (error: Error) => void;
      const signIn = vi.fn(
        () =>
          new Promise<void>((_, fail) => {
            reject = fail;
          }),
      );
      const { fixture, host, button } = render(signIn);
      button.click();
      fixture.detectChanges();
      expect(host.querySelector('[role=status]')?.textContent).toContain(
        'Finish signing in in the GitHub window',
      );
      button.click();
      vi.advanceTimersByTime(15_000);
      fixture.detectChanges();
      expect(host.querySelector('[role=status]')?.textContent).toContain(
        'Still waiting',
      );
      expect(button.disabled).toBe(true);
      expect(signIn).toHaveBeenCalledOnce();
      reject(new Error('private response body'));
      await Promise.resolve();
      fixture.detectChanges();
      expect(button.disabled).toBe(false);
      expect(host.textContent).not.toContain('private response body');
    } finally {
      vi.useRealTimers();
    }
  });
});
