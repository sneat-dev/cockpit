import { expect, test } from '@playwright/test';

const productionURL =
  'http://127.0.0.1:' + (process.env['COCKPIT_LOGIN_TEST_PORT'] || 4215);
const sha = '93e8b5a827d14ef4ac10cd20709af7c708c82c54';

test('a signed-out developer can explore real pinned evidence from the welcome page', async ({
  page,
}) => {
  await page.goto(productionURL);
  await expect(
    page.getByRole('heading', { name: 'Pick up where you left off.' }),
  ).toBeVisible();
  await expect(
    page.getByRole('button', { name: 'Continue with GitHub' }),
  ).toBeVisible();
  await page.getByRole('link', { name: 'Try a public example' }).click();
  const example = page.getByRole('region', {
    name: 'From a commit to its spec',
  });
  await expect(example.getByRole('listitem')).toHaveCount(5);
  for (const link of await example
    .getByRole('listitem')
    .getByRole('link')
    .all()) {
    await expect(link).toHaveAttribute(
      'href',
      'https://github.com/code-grapher/codegrapher/blob/' +
        sha +
        '/' +
        (await link.innerText()),
    );
  }
  await expect(
    example.getByRole('link', { name: 'Read the spec in Studio' }),
  ).toHaveAttribute(
    'href',
    'https://specscore.studio/app/github.com/code-grapher/codegrapher/spec/features/specscore-source-traceability?op=explore&ref=' +
      sha,
  );
  await example.getByRole('link', { name: 'Explore this commit' }).click();
  await expect(page).toHaveURL(
    (url) =>
      url.pathname === '/repo/github.com/code-grapher/codegrapher' &&
      url.searchParams.get('commit') === sha,
  );
});

test('public entry accepts a numeric GitHub ID without sign-in', async ({
  page,
}) => {
  await page.route('https://api.github.com/repositories/1296269', (route) =>
    route.fulfill({
      json: {
        id: 1296269,
        owner: { login: 'example' },
        name: 'numeric-demo',
        private: false,
        visibility: 'public',
        default_branch: 'main',
      },
    }),
  );
  await page.route(
    'https://api.github.com/repos/example/numeric-demo**',
    (route) =>
      route.fulfill({
        json: {
          id: 1296269,
          owner: { login: 'example' },
          name: 'numeric-demo',
          private: false,
          visibility: 'public',
          default_branch: 'main',
        },
      }),
  );
  await page.goto(productionURL);
  await page
    .getByLabel('Explore a public GitHub repository')
    .fill('  1296269  ');
  await page.getByRole('button', { name: 'Explore repository' }).click();
  await expect(page).toHaveURL(/\/repo\/github\.com\/example\/numeric-demo$/);
});

test('a returning user sees their signed-in Cockpit Overview dashboard', async ({
  page,
}) => {
  await page.goto('/');
  await expect(
    page.getByRole('heading', { name: 'Overview', exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole('heading', { name: 'Needs attention', exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole('heading', { name: 'Efforts', exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole('heading', { name: 'My machines' }),
  ).toBeVisible();
  await expect(
    page.getByRole('heading', { name: 'Repositories', exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole('button', { name: 'Continue with GitHub' }),
  ).toHaveCount(0);
});
