import { expect, test, type Page } from '@playwright/test';

const guestOrigin =
  'http://127.0.0.1:' + (process.env['COCKPIT_LOGIN_TEST_PORT'] || 4215);
const canonical = '/repo/github.com/ingitdb/geo-ingitdb';
const upstream = 'https://github.com/ingitdb/geo-ingitdb';
const savedIdentity = {
  host: 'github.com',
  org: 'ingitdb',
  repo: 'geo-ingitdb',
};

async function stubPublicRepository(page: Page) {
  await page.route(
    'https://api.github.com/repos/ingitdb/geo-ingitdb**',
    async (route) => {
      expect(await route.request().headerValue('authorization')).toBeNull();
      const path = new URL(route.request().url()).pathname;
      return route.fulfill({
        json: path.endsWith('/branches')
          ? []
          : {
              id: 12654,
              name: 'geo-ingitdb',
              owner: { login: 'ingitdb' },
              private: false,
              visibility: 'public',
              default_branch: 'main',
            },
      });
    },
  );
}

test('repository URLs open a stable page and guests can save and remove it across reload', async ({
  page,
}) => {
  await stubPublicRepository(page);
  await page.goto(guestOrigin + '/repositories');
  await page.getByLabel('Explore a public GitHub repository').fill(upstream);
  await page.getByRole('button', { name: 'Explore repository' }).click();
  await expect(page).toHaveURL(guestOrigin + canonical);
  await expect(
    page.getByRole('heading', { name: 'ingitdb/geo-ingitdb' }),
  ).toBeVisible();
  await page.getByRole('button', { name: 'Add to repositories' }).click();
  await expect(
    page.getByRole('button', { name: 'Remove from repositories' }),
  ).toBeVisible();
  await page
    .getByRole('navigation', { name: 'Main navigation' })
    .getByRole('link', { name: 'Repositories' })
    .click();
  const saved = page.getByRole('region', { name: 'Saved repositories' });
  await expect(
    saved.getByRole('link', { name: 'ingitdb/geo-ingitdb' }),
  ).toHaveAttribute('href', canonical);
  await page.reload();
  await expect(
    saved.getByRole('link', { name: 'ingitdb/geo-ingitdb' }),
  ).toHaveCount(1);
  await saved.getByRole('button', { name: 'Remove from repositories' }).click();
  await expect(
    saved.getByRole('link', { name: 'ingitdb/geo-ingitdb' }),
  ).toHaveCount(0);
});

test('legacy paths retain a usable destination and unrelated query parameters', async ({
  page,
}) => {
  await stubPublicRepository(page);
  await page.goto(
    guestOrigin + '/github?source=bookmark#saved-repositories-heading',
  );
  await expect(page).toHaveURL(
    guestOrigin + '/repositories?source=bookmark#saved-repositories-heading',
  );
  await page.goto(
    guestOrigin +
      '/explore?' +
      new URLSearchParams({ url: upstream, source: 'old-share' }),
  );
  await expect(page).toHaveURL(guestOrigin + canonical + '?source=old-share');
  await page.goto(
    guestOrigin + '/repo/GITHUB.COM/InGitDB/Geo-inGitDB?source=uppercase',
  );
  await expect(page).toHaveURL(guestOrigin + canonical + '?source=uppercase');
});

test('signed-in users store the canonical repository identity through their account', async ({
  page,
}) => {
  await stubPublicRepository(page);
  let entries: Array<typeof savedIdentity> = [];
  let writes = 0;
  await page.route('**/v0/cockpit/preferences/repositories', async (route) => {
    expect(await route.request().headerValue('authorization')).toBeTruthy();
    if (route.request().method() === 'PUT') {
      expect(route.request().postDataJSON()).toEqual(savedIdentity);
      entries = [savedIdentity];
      writes++;
    }
    return route.fulfill({ json: { repositories: entries, version: writes } });
  });
  await page.goto(canonical);
  await page.getByRole('button', { name: 'Add to repositories' }).click();
  await expect.poll(() => writes).toBe(1);
  await page.goto('/repositories');
  await expect(
    page
      .getByRole('region', { name: 'Saved repositories' })
      .getByRole('link', { name: 'ingitdb/geo-ingitdb' }),
  ).toBeVisible();
});

test('unknown repository hosts never trigger an external request', async ({
  page,
}) => {
  const calls: string[] = [];
  await page.route(
    /https:\/\/(?:api\.github\.com|gitlab\.example\.invalid)\//,
    (route) => {
      calls.push(new URL(route.request().url()).hostname);
      return route.abort();
    },
  );
  await page.goto(
    guestOrigin + '/repo/gitlab.example.invalid/ingitdb/geo-ingitdb',
  );
  await expect(page.getByRole('alert')).toContainText('github.com only');
  expect(calls).toEqual([]);
});

test('signed-in saves remain available on this device while account sync is unavailable', async ({
  page,
}) => {
  await stubPublicRepository(page);
  await page.route('**/v0/cockpit/preferences/repositories', (route) =>
    route.fulfill({ status: 503, json: { error: 'unavailable' } }),
  );
  await page.goto(canonical);
  await page.getByRole('button', { name: 'Add to repositories' }).click();
  await expect(
    page.getByText('Changes saved on this device. Account sync pending.'),
  ).toBeVisible();
  await page.goto('/repositories');
  await expect(
    page
      .getByRole('region', { name: 'Saved repositories' })
      .getByRole('link', { name: 'ingitdb/geo-ingitdb' }),
  ).toBeVisible();
});
