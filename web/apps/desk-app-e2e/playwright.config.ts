import { defineConfig, devices } from '@playwright/test';
import { nxE2EPreset } from '@nx/playwright/preset';
import { workspaceRoot } from '@nx/devkit';

const baseURL = process.env['BASE_URL'] || 'http://127.0.0.1:4200';

export default defineConfig({
  ...nxE2EPreset(__filename, { testDir: './src' }),
  use: {
    baseURL,
    trace: 'on-first-retry',
  },
  webServer: [
    {
      command: 'pnpm exec nx run desk-app:serve-e2e',
      url: 'http://127.0.0.1:4200',
      reuseExistingServer: !process.env['CI'],
      cwd: workspaceRoot,
      timeout: 180_000,
    },
    {
      // The fixture build replaces the shared Firebase sign-in panel.
      command: 'pnpm exec nx run desk-app:serve-static:login-test',
      url: 'http://127.0.0.1:4215',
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
      use: { ...devices['Desktop Chrome'], baseURL: 'http://127.0.0.1:4215' },
    },
    {
      name: 'login-mobile',
      testMatch: '**/login-theme.spec.ts',
      use: {
        ...devices['iPhone 13'],
        browserName: 'chromium',
        baseURL: 'http://127.0.0.1:4215',
      },
    },
  ],
});
