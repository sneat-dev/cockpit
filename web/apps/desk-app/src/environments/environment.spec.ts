import { afterEach, expect, it, vi } from 'vitest';

afterEach(() => {
  vi.unstubAllGlobals();
  vi.resetModules();
});

it('uses a popup with the shared Firebase handler on the hosted Cockpit origin', async () => {
  vi.stubGlobal('location', new URL('https://cockpit.sneat.dev/github'));
  vi.resetModules();
  const { deskAppEnvironmentConfig } = await import('./environment');
  expect(deskAppEnvironmentConfig).toMatchObject({
    production: true,
    signInMethod: 'popup',
    firebaseConfig: { authDomain: 'auth.sneat.co', projectId: 'sneat-eur3-1' },
  });
  expect(deskAppEnvironmentConfig.firebaseConfig.emulator).toBeUndefined();
});
