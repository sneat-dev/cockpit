import { expect, test } from '@playwright/test';

const productionURL =
  'http://127.0.0.1:' + (process.env['COCKPIT_LOGIN_TEST_PORT'] || 4215);

test('the signed-in shell keeps the same account trigger and supports returning home', async ({
  page,
}) => {
  await page.goto('/');
  const header = page.getByRole('banner');
  await expect(header).toHaveCount(1);
  const account = header.getByTestId('account-menu-button');
  await expect(account).toBeVisible();
  await expect(account).toHaveAccessibleName('Alex Dev');
  await expect(header.getByRole('button', { name: 'Back' })).toHaveCount(0);
  await expect(header.getByTestId('sign-out-button')).toBeHidden();

  await header.getByRole('link', { name: 'Explore', exact: true }).click();
  await expect(page).toHaveURL(/\/explore/);
  await expect(account).toBeVisible();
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
    name: 'Public demo repositories',
  });
  await expect(demos.getByRole('link', { name: 'inGitDB' })).toHaveAttribute(
    'href',
    /\/explore\?url=ingitdb%2Fingitdb$/,
  );
  await page.goto(productionURL + '/explore');
  await expect(header.getByRole('link', { name: /log in/i })).toBeVisible();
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
  await page.route('**/v0/desk/spaces', (route) =>
    route.fulfill({
      json: { spaces: [{ id: 'personal-test', personal: true }] },
    }),
  );
  await page.route('**/v0/desk/spaces/personal-test/fleet', (route) =>
    route.fulfill({ json: { space: { id: 'personal-test' }, machines } }),
  );
  await page.goto('/');
  const connect = page.getByTestId('home-connect-link');
  await expect(connect).toBeVisible();
  await expect(page.getByText('No machines connected yet.')).toBeVisible();
  await expect(
    page.getByRole('link', { name: 'Connect machine', exact: true }),
  ).toHaveCount(2);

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
  await expect(connect).toBeVisible();
  await expect(page.getByText('QA workstation')).toBeVisible();
  await expect(page.getByText('No machines connected yet.')).toHaveCount(0);
  await expect(
    page.getByRole('link', { name: 'Connect machine', exact: true }),
  ).toHaveCount(1);

  const demos = page.getByRole('navigation', {
    name: 'Public demo repositories',
  });
  await expect(demos.getByRole('link', { name: 'DALgo' })).toHaveAttribute(
    'href',
    /\/explore\?url=dal-go%2Fdalgo$/,
  );
});

test('signed-out theme follows an explicit local choice and can return to system', async ({
  page,
}) => {
  await page.emulateMedia({ colorScheme: 'dark' });
  await page.goto(productionURL);
  const theme = page.getByLabel('Color theme');
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');
  await theme.selectOption('light');
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'light');
  await page.reload();
  await expect(theme).toHaveValue('light');
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'light');
  await theme.selectOption('system');
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');
});

test('signed-in theme reads and writes the authenticated preference across browser contexts', async ({
  browser,
  page,
}) => {
  let saved: 'light' | 'dark' | 'system' = 'dark';
  const themePath = '**/v0/desk/preferences/theme';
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
  await page.getByLabel('Color theme').selectOption('light');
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
    await expect(second.getByLabel('Color theme')).toHaveValue('light');
  } finally {
    await context.close();
  }
});
