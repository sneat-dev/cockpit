import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { expect, test } from '@playwright/test';

const REPO_ROOT = resolve(__dirname, '../../../..');

test('wrangler.jsonc configures cockpit-web for cockpit.sneat.dev and disables workers.dev', () => {
  const raw = readFileSync(resolve(REPO_ROOT, 'web/wrangler.jsonc'), 'utf8');
  expect(raw).toMatch(/"name"\s*:\s*"cockpit-web"/);
  expect(raw).toMatch(/"directory"\s*:\s*"\.\/dist\/apps\/cockpit-app\/browser"/);
  expect(raw).toMatch(/"workers_dev"\s*:\s*false\b/);
  expect(raw).not.toMatch(/"workers_dev"\s*:\s*true\b/);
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

test('worker serves SPA assets for canonical Cockpit routes', async () => {
  const workerPath = resolve(REPO_ROOT, 'web/worker.mjs');
  const worker = (await import(workerPath)).default;
  const assets = { fetch: async () => new Response('app') };
  for (const suffix of [
    '/',
    '/connect?user_code=ABCD-EFGH',
    '/login?returnUrl=%2Fconnect%3Fcode%3DABCD-EFGH',
  ]) {
    const canonical = await worker.fetch(
      new Request(`https://cockpit.sneat.dev${suffix}`),
      { ASSETS: assets },
    );
    expect(canonical.status).toBe(200);
    expect(await canonical.text()).toBe('app');
  }
});
