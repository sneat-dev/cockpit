import { existsSync, readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { expect, test } from '@playwright/test';

const REPO_ROOT = resolve(__dirname, '../../../..');

test('wrangler.jsonc configures cockpit-web as pure static assets on cockpit.sneat.dev', () => {
  const raw = readFileSync(resolve(REPO_ROOT, 'web/wrangler.jsonc'), 'utf8');
  expect(raw).toMatch(/"name"\s*:\s*"cockpit-web"/);
  expect(raw).toMatch(/"directory"\s*:\s*"\.\/dist\/apps\/cockpit-app\/browser"/);
  expect(raw).toMatch(
    /"not_found_handling"\s*:\s*"single-page-application"/,
  );
  expect(raw).toMatch(/"workers_dev"\s*:\s*false\b/);
  expect(raw).not.toMatch(/"workers_dev"\s*:\s*true\b/);
  expect(raw).not.toMatch(/"main"\s*:/);
  expect(raw).not.toMatch(/"binding"\s*:/);
  expect(raw).not.toMatch(/"run_worker_first"\s*:/);
  expect(raw).toContain('cockpit.sneat.dev/*');
});

test('web-deploy workflow triggers on workflow edits and pins cf-deploy.yml by commit SHA', () => {
  const workflow = readFileSync(
    resolve(REPO_ROOT, '.github/workflows/web-deploy.yml'),
    'utf8',
  );
  expect(workflow).toContain('- web/**');
  expect(workflow).toContain('- .github/workflows/web-deploy.yml');
  expect(workflow).toMatch(
    /uses:\s*sneat-co\/cicd\/\.github\/workflows\/cf-deploy\.yml@[0-9a-f]{40}\b/,
  );
  expect(workflow).not.toContain('cf-deploy.yml@main');
  expect(workflow).toMatch(/#\s*.*\b20\d{2}-\d{2}-\d{2}\b/);
});

test('web/worker.mjs does not exist (pure static assets deployment)', () => {
  expect(existsSync(resolve(REPO_ROOT, 'web/worker.mjs'))).toBe(false);
});
