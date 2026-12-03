import { expect, test } from '@playwright/test';

const productionURL = 'http://127.0.0.1:' + (process.env['COCKPIT_LOGIN_TEST_PORT'] || 4215);
const sha = '93e8b5a827d14ef4ac10cd20709af7c708c82c54';
const commit = 'https://github.com/code-grapher/codegrapher/commit/' + sha;

test('a signed-out developer can explore real pinned evidence from the welcome page', async ({ page }) => {
  await page.goto(productionURL);
  await expect(page.getByRole('heading', { name: 'Pick up where you left off.' })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Continue with GitHub' })).toBeVisible();
  await page.getByRole('link', { name: 'Try a public example' }).click();
  const example = page.getByRole('region', { name: 'From a commit to its spec' });
  await expect(example.getByRole('listitem')).toHaveCount(5);
  for (const link of await example.getByRole('listitem').getByRole('link').all()) {
    await expect(link).toHaveAttribute('href', 'https://github.com/code-grapher/codegrapher/blob/' + sha + '/' + await link.innerText());
  }
  await expect(example.getByRole('link', { name: 'Read the spec in Studio' })).toHaveAttribute('href', 'https://specscore.studio/app/github.com/code-grapher/codegrapher/spec/features/specscore-source-traceability?op=explore&ref=' + sha);
  await example.getByRole('link', { name: 'Explore this commit' }).click();
  await expect(page.getByRole('heading', { name: 'Explore a public repository' })).toBeVisible();
  expect(new URL(page.url()).searchParams.get('url')).toBe(commit);
});

test('public entry accepts a numeric GitHub ID without sign-in', async ({ page }) => {
  await page.goto(productionURL);
  await page.getByLabel('Explore a public GitHub repository').fill('  1296269  ');
  await page.getByRole('button', { name: 'Explore repository' }).click();
  await expect(page).toHaveURL(/\/explore\?url=1296269$/);
  await expect(page.getByRole('heading', { name: 'Explore a public repository' })).toBeVisible();
});

test('a returning user sees their existing signed-in home', async ({ page }) => {
  await page.goto('/');
  await expect(page.getByRole('heading', { name: 'My machines' })).toBeVisible();
  await expect(page.getByRole('heading', { name: 'Pick up where you left off.' })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Continue with GitHub' })).toHaveCount(0);
});
