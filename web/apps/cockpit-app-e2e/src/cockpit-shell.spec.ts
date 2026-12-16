import { ok } from 'node:assert/strict';
import { expect, test } from '@playwright/test';

const productionURL =
  'http://127.0.0.1:' + (process.env['COCKPIT_LOGIN_TEST_PORT'] || 4215);

test('the signed-in shell keeps the same account trigger and supports returning home', async ({
  page,
}) => {
  await page.goto('/');
  const header = page.getByRole('banner');
  await expect(header).toHaveCount(1);
  await expect(page).toHaveTitle('Sneat.dev | Cockpit');
  const brand = header.getByRole('link', { name: 'Sneat.dev | Cockpit home' });
  await expect(brand).toHaveText('Sneat.dev | Cockpit', { useInnerText: true });
  const original = page.viewportSize();
  ok(original);
  await page.setViewportSize({ width: 320, height: 720 });
  await expect(brand).toBeVisible();
  expect(await brand.innerText()).toContain('Cockpit');
  expect(await header.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(
    true,
  );
  await page.setViewportSize(original);
  const account = header.getByTestId('account-menu-button');
  await expect(account).toBeVisible();
  await expect(account).toHaveAccessibleName('Alex Dev');
  const navigation = header.getByRole('navigation', {
    name: 'Main navigation',
  });
  await expect(navigation.getByRole('link')).toHaveText([
    'Overview',
    'Portfolio',
    'Repositories',
    'Machines',
  ]);
  await expect(header.getByRole('button', { name: 'Back' })).toHaveCount(0);
  await expect(header.getByTestId('sign-out-button')).toBeHidden();

  const assertNotClipped = async () => {
    const headerBox = await header.boundingBox();
    const headingBox = await page
      .getByRole('heading', { level: 1 })
      .first()
      .boundingBox();
    ok(headerBox && headingBox, 'Missing header or heading');
    expect(headingBox.y).toBeGreaterThanOrEqual(
      headerBox.y + headerBox.height - 1,
    );
  };
  await assertNotClipped();

  await header.getByRole('link', { name: 'Repositories', exact: true }).click();
  await expect(page).toHaveURL(/\/repositories/);
  await expect(page).toHaveTitle('Repositories · Sneat.dev | Cockpit');
  await expect(account).toBeVisible();
  await expect(header.getByRole('button', { name: 'Back' })).toHaveCount(0);
  await assertNotClipped();

  await header.getByRole('link', { name: 'Machines', exact: true }).click();
  await expect(page).toHaveURL(/\/machines/);
  await expect(header.getByRole('button', { name: 'Back' })).toHaveCount(0);
  await assertNotClipped();

  await page.goto('/connect');
  await expect(header.getByRole('button', { name: 'Back' })).toBeVisible();
  await header.getByRole('button', { name: 'Back' }).click();
  await expect(page).toHaveURL(/\/$/);
  await expect(account).toBeVisible();
});

test('the signed-out shell offers login on the welcome page and on a public deep link', async ({
  page,
}) => {
  await page.goto(productionURL);
  const header = page.getByRole('banner');
  await expect(header.getByRole('link', { name: /log in/i })).toBeVisible();
  const demos = page.getByRole('navigation', {
    name: 'Public Repos Of The Week',
  });
  await expect(demos.getByRole('link', { name: 'inGitDB' })).toHaveAttribute(
    'href',
    /\/repo\/github\.com\/ingitdb\/ingitdb$/,
  );
  await page.goto(productionURL + '/repositories');
  await expect(header.getByRole('link', { name: /log in/i })).toBeVisible();
  await expect(header.getByRole('button', { name: 'Back' })).toHaveCount(0);
  await page.goto(productionURL + '/repo/github.com/ingitdb/ingitdb');
  await expect(header.getByRole('button', { name: 'Back' })).toBeVisible();
  await header.getByRole('button', { name: 'Back' }).click();
  await expect(page).toHaveURL(productionURL + '/');
});

test('My machines has a permanent connect action and a distinct empty state', async ({
  page,
}) => {
  let machines: Array<{
    machine_id: string;
    name: string;
    os: string;
    arch: string;
    owner: { user_id: string };
  }> = [];
  await page.route('**/v0/cockpit/spaces', (route) =>
    route.fulfill({
      json: { spaces: [{ id: 'personal-test', personal: true }] },
    }),
  );
  await page.route('**/v0/cockpit/spaces/personal-test/fleet', (route) =>
    route.fulfill({ json: { space: { id: 'personal-test' }, machines } }),
  );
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
    page.getByRole('heading', { name: 'Repositories', exact: true }),
  ).toBeVisible();
  await expect(page.getByText('No workstation connected')).toBeVisible();
  const machinesCard = page.getByRole('region', { name: 'My machines' });
  await machinesCard.getByRole('button', { name: 'My machines' }).click();
  const connect = page.getByTestId('home-connect-link');
  await expect(connect).toBeVisible();
  await expect(
    machinesCard.getByText('No machines connected yet.'),
  ).toBeVisible();
  await expect(
    page.getByRole('link', { name: 'Connect machine', exact: true }),
  ).toHaveCount(1);

  machines = [
    {
      machine_id: 'test-machine',
      name: 'QA workstation',
      os: 'linux',
      arch: 'amd64',
      owner: { user_id: 'e2e-user-1' },
    },
  ];
  await page.reload();
  await expect(page.getByText('unknown · Snapshot unavailable')).toBeVisible();
  await machinesCard.getByRole('button', { name: 'My machines' }).click();
  await expect(connect).toBeVisible();
  await expect(machinesCard.getByText('QA workstation')).toBeVisible();
  await expect(
    machinesCard.getByText('No machines connected yet.'),
  ).toHaveCount(0);
  await expect(
    page.getByRole('link', { name: 'Connect machine', exact: true }),
  ).toHaveCount(1);
  await page.getByRole('button', { name: 'Repositories', exact: true }).click();
  await page.getByText('Open a public repository', { exact: true }).click();
  const demos = page.getByRole('navigation', {
    name: 'Public Repos Of The Week',
  });
  await expect(demos.getByRole('link', { name: 'DALgo' })).toHaveAttribute(
    'href',
    /\/repo\/github\.com\/dal-go\/dalgo$/,
  );
  await page
    .getByRole('navigation', { name: 'Main navigation' })
    .getByRole('link', { name: 'Machines' })
    .click();
  await expect(page).toHaveURL(/\/machines$/);
  await expect(
    page.getByRole('heading', { name: 'Machines', exact: true }),
  ).toBeVisible();
  await expect(
    page.locator('cockpit-machines-page').getByText('QA workstation'),
  ).toBeVisible();
});

test('signed-out theme defaults to light, follows an explicit local choice, and can switch to system', async ({
  page,
}) => {
  await page.emulateMedia({ colorScheme: 'dark' });
  await page.goto(productionURL);
  const appearance = page.getByRole('button', { name: 'Appearance' });
  const themes = page.getByRole('group', { name: 'Color theme' });
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'light');
  await appearance.press('Enter');
  await expect(themes.getByRole('button', { name: 'Light' })).toHaveAttribute(
    'aria-pressed',
    'true',
  );
  await page.keyboard.press('Escape');
  await expect(themes).toBeHidden();
  await expect(appearance).toBeFocused();
  await appearance.click();
  await themes.getByRole('button', { name: 'Dark' }).click();
  await expect(themes).toBeHidden();
  await expect(appearance).toBeFocused();
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');
  await page.reload();
  await appearance.click();
  await expect(themes.getByRole('button', { name: 'Dark' })).toHaveAttribute(
    'aria-pressed',
    'true',
  );
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');
  await page
    .getByRole('heading', { name: 'Pick up where you left off.' })
    .click();
  await expect(themes).toBeHidden();
  await appearance.click();
  await themes.getByRole('button', { name: 'System' }).click();
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');
});

test('signed-in theme reads and writes the authenticated preference across browser contexts', async ({
  browser,
  page,
}) => {
  let saved: 'light' | 'dark' | 'system' = 'dark';
  const themePath = '**/v0/cockpit/preferences/theme';
  const updates: Array<{ theme: string }> = [];
  await page.route(themePath, (route) => {
    expect(route.request().headers()['authorization']).toBe(
      'Bearer e2e-theme-account-fixture',
    );
    if (route.request().method() === 'PUT') {
      const preference = route.request().postDataJSON() as {
        theme: typeof saved;
      };
      saved = preference.theme;
      updates.push(preference);
    }
    return route.fulfill({ json: { theme: saved } });
  });
  await page.goto('/');
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');
  await page.getByTestId('account-menu-button').click();
  await page.getByRole('button', { name: 'Appearance' }).click();
  const themes = page.getByRole('group', { name: 'Color theme' });
  await themes.getByRole('button', { name: 'Dark' }).press('Escape');
  await expect(themes).toBeHidden();
  await expect(page.getByTestId('sign-out-button')).toBeVisible();
  await page.getByRole('button', { name: 'Appearance' }).click();
  await themes.getByRole('button', { name: 'Light' }).click();
  await expect.poll(() => updates).toEqual([{ theme: 'light' }]);

  const context = await browser.newContext();
  try {
    await context.route(themePath, (route) =>
      route.fulfill({ json: { theme: saved } }),
    );
    const second = await context.newPage();
    await second.emulateMedia({ colorScheme: 'dark' });
    await second.goto(new URL('/', page.url()).href);
    await expect(second.locator('html')).toHaveAttribute('data-theme', 'light');
    await second.getByTestId('account-menu-button').click();
    await second.getByRole('button', { name: 'Appearance' }).click();
    await expect(second.getByRole('button', { name: 'Light' })).toHaveAttribute(
      'aria-pressed',
      'true',
    );
  } finally {
    await context.close();
  }
});
