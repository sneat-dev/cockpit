// @vitest-environment jsdom
// @vitest-environment-options {"url":"https://cockpit.sneat.dev/"}
import { expect, it } from 'vitest';
import { cockpitAppEnvironmentConfig } from './environment';

it('uses a popup with the shared Firebase handler on the hosted Cockpit origin', () => {
  expect(cockpitAppEnvironmentConfig).toMatchObject({
    production: true,
    signInMethod: 'popup',
    firebaseConfig: { authDomain: 'auth.sneat.co', projectId: 'sneat-eur3-1' },
  });
  expect(cockpitAppEnvironmentConfig.firebaseConfig.emulator).toBeUndefined();
});
