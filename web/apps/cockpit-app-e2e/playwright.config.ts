import { defineConfig, devices } from '@playwright/test';
import { nxE2EPreset } from '@nx/playwright/preset';
import { workspaceRoot } from '@nx/devkit';

const fixturePort = Number(process.env['COCKPIT_FIXTURE_PORT'] || 4200);
const loginPort = Number(process.env['COCKPIT_LOGIN_TEST_PORT'] || 4215);
const fixtureURL = `http://127.0.0.1:${fixturePort}`;
const loginURL = `http://127.0.0.1:${loginPort}`;
const baseURL = process.env['BASE_URL'] || fixtureURL;

export default defineConfig({
  ...nxE2EPreset(__filename, { testDir: './src' }),
  use: {
    baseURL,
    trace: 'on-first-retry',
  },
  webServer: [
    {
      command: `pnpm exec nx run cockpit-app:serve-e2e --port=${fixturePort}`,
      url: fixtureURL,
      reuseExistingServer: !process.env['CI'],
      cwd: workspaceRoot,
      timeout: 180_000,
    },
    {
      // The fixture build replaces the shared Firebase sign-in panel.
      command: `pnpm exec nx run cockpit-app:serve-static --port=${loginPort}`,
      url: loginURL,
      reuseExistingServer: !process.env['CI'],
      cwd: workspaceRoot,
      timeout: 180_000,
    },
  ],
  projects: [
    {
      name: 'chromium',
      testIgnore: '**/login-theme.spec.ts',
      use: { ...devices['Desktop Chrome'] },
    },
    {
      name: 'login-desktop',
      testMatch: '**/login-theme.spec.ts',
      use: { ...devices['Desktop Chrome'], baseURL: loginURL },
    },
    {
      name: 'login-mobile',
      testMatch: '**/login-theme.spec.ts',
      use: {
        ...devices['iPhone 13'],
        browserName: 'chromium',
        baseURL: loginURL,
      },
    },
  ],
});
