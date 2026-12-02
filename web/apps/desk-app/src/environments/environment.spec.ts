import { afterAll, expect, it, vi } from 'vitest';
import { deskAppEnvironmentConfig } from './environment';

// The shared environment chooses its Firebase project when the module loads.
vi.hoisted(() => {
  vi.stubGlobal('location', new URL('https://cockpit.sneat.dev/github'));
});

afterAll(() => vi.unstubAllGlobals());

it('uses a popup with the shared Firebase handler on the hosted Cockpit origin', () => {
  expect(deskAppEnvironmentConfig).toMatchObject({
    production: true,
    signInMethod: 'popup',
    firebaseConfig: { authDomain: 'auth.sneat.co', projectId: 'sneat-eur3-1' },
  });
  expect(deskAppEnvironmentConfig.firebaseConfig.emulator).toBeUndefined();
});
