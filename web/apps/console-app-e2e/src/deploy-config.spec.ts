import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { expect, test } from '@playwright/test';

const REPO_ROOT = resolve(__dirname, '../../../..');

test('wrangler.jsonc disables workers.dev subdomain', () => {
  const raw = readFileSync(resolve(REPO_ROOT, 'web/wrangler.jsonc'), 'utf8');
  expect(raw).toMatch(/"workers_dev"\s*:\s*false\b/);
  expect(raw).not.toMatch(/"workers_dev"\s*:\s*true\b/);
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
