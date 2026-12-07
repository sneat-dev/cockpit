import { Signal } from '@angular/core';

export type CockpitAuthStatus =
  | 'authenticating'
  | 'authenticated'
  | 'notAuthenticated';

export interface CockpitAuthUser {
  readonly uid: string;
  readonly githubId?: string;
  readonly email?: string | null;
  readonly displayName?: string | null;
}

export abstract class CockpitAuthService {
  abstract readonly status: Signal<CockpitAuthStatus>;
  abstract readonly user: Signal<CockpitAuthUser | null>;
  abstract waitForResolution(): Promise<CockpitAuthStatus>;
  abstract signInWithGitHub(): Promise<void>;
  abstract signOut(): Promise<void>;

  getAccountToken(uid: string): Promise<string> {
    return Promise.reject(new Error(this.user()?.uid === uid
      ? 'Account settings are unavailable.'
      : 'Your Cockpit account changed.'));
  }

  linkGitHub(): Promise<void> {
    return Promise.reject(new Error('GitHub account linking is unavailable.'));
  }

  authorizeGitHubOrganizations(): Promise<string> {
    return Promise.reject(new Error('GitHub organization authorization is unavailable.'));
  }
}

const PENDING_RETURN_URL_KEY = 'cockpit:auth:returnUrl';
const FRESH_SIGN_IN_KEY = 'cockpit:auth:freshSignIn';

/**
 * Validates that a post-sign-in return URL is a same-origin relative path.
 * Unlike @sneat/auth-ui's safeAuthReturnPath, this preserves `/connect?code=...`
 * and `/connect?user_code=...` so device-code enrollment survives sign-in.
 */
export function sanitizeReturnUrl(
  raw: string | null | undefined,
): string {
  if (
    !raw ||
    !raw.startsWith('/') ||
    raw.startsWith('//') ||
    raw.includes('\\') ||
    // eslint-disable-next-line no-control-regex
    /[\u0000-\u001f\u007f]/.test(raw)
  ) {
    return '/';
  }
  try {
    const parsed = new URL(raw, 'https://cockpit.sneat.invalid');
    if (parsed.origin !== 'https://cockpit.sneat.invalid') {
      return '/';
    }
    if (
      !parsed.pathname.startsWith('/') ||
      parsed.pathname.startsWith('//')
    ) {
      return '/';
    }
    // Never bounce back to the login page itself.
    if (parsed.pathname === '/login' || parsed.pathname === '/signed-out') {
      return '/';
    }
    return `${parsed.pathname}${parsed.search}`;
  } catch {
    return '/';
  }
}

export function savePendingReturnUrl(url: string): void {
  if (typeof sessionStorage === 'undefined') return;
  const safe = sanitizeReturnUrl(url);
  if (safe !== '/') {
    try {
      sessionStorage.setItem(PENDING_RETURN_URL_KEY, safe);
    } catch {
      // Ignore storage quota or private-mode errors.
    }
  }
}

export function readPendingReturnUrl(): string | undefined {
  if (typeof sessionStorage === 'undefined') return undefined;
  try {
    const raw = sessionStorage.getItem(PENDING_RETURN_URL_KEY);
    return raw ? sanitizeReturnUrl(raw) : undefined;
  } catch {
    return undefined;
  }
}

export function consumePendingReturnUrl(): string | undefined {
  const value = readPendingReturnUrl();
  if (typeof sessionStorage !== 'undefined') {
    try {
      sessionStorage.removeItem(PENDING_RETURN_URL_KEY);
    } catch {
      // Ignore storage errors.
    }
  }
  return value;
}

export function markFreshSignIn(): void {
  if (typeof sessionStorage === 'undefined') return;
  try {
    sessionStorage.setItem(FRESH_SIGN_IN_KEY, '1');
  } catch {
    // Ignore storage errors.
  }
}

export function hasFreshSignIn(): boolean {
  if (typeof sessionStorage === 'undefined') return false;
  try {
    return sessionStorage.getItem(FRESH_SIGN_IN_KEY) === '1';
  } catch {
    return false;
  }
}

export function clearFreshSignIn(): void {
  if (typeof sessionStorage === 'undefined') return;
  try {
    sessionStorage.removeItem(FRESH_SIGN_IN_KEY);
  } catch {
    // Ignore storage errors.
  }
}

export function consumeFreshSignIn(): boolean {
  const fresh = hasFreshSignIn();
  clearFreshSignIn();
  return fresh;
}
