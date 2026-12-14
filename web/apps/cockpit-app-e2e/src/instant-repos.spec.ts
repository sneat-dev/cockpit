import { expect, test, type Page } from '@playwright/test';

const repository = (name: string, login = 'alex') => ({
  owner: { login },
  name,
  private: false,
  default_branch: 'main',
  archived: false,
  fork: false,
  pushed_at: null,
});
function gate() {
  let release!: () => void;
  const wait = new Promise<void>((resolve) => {
    release = resolve;
  });
  return { wait, release };
}
async function github(page: Page, before: (path: string) => Promise<void>) {
  await page.route('https://api.github.com/**', async (route) => {
    const path = new URL(route.request().url()).pathname;
    await before(path);
    const responses: Record<string, unknown> = {
      '/user/583231': { login: 'alex', type: 'User' },
      '/users/alex/orgs': [{ login: 'open-tools' }],
      '/users/alex/repos': [repository('fresh')],
      '/orgs/open-tools/repos': [repository('later', 'open-tools')],
    };
    await route.fulfill({ json: responses[path] ?? [] });
  });
}

test('shows saved public rows while even the account request is blocked', async ({
  page,
}) => {
  const slow = gate();
  await github(page, () => slow.wait);
  await page.addInitScript((row) => {
    const save = (key: string, data: unknown) =>
      localStorage.setItem(
        'sneat.cockpit.gh.v1:' + key,
        JSON.stringify({ data, savedAt: Date.now() - 11 * 60_000 }),
      );
    save('user:583231', { login: 'alex', type: 'User' });
    save('orgs:pub:alex:1', { rows: [{ login: 'open-tools' }], more: false });
    save('repos:users:alex:1', {
      rows: [row, { ...row, private: true, name: 'secret' }],
      more: false,
    });
    save('repos:orgs:open-tools:1', {
      rows: [{ ...row, owner: { login: 'open-tools' }, name: 'saved-org' }],
      more: false,
    });
  }, repository('saved-self'));
  await page.goto('/repositories');
  const rows = page.locator('.repo-row');
  try {
    await expect(rows).toHaveCount(2, { timeout: 3500 });
    await expect(rows.first()).toContainText('saved-self');
    await expect(rows.last()).toContainText('saved-org');
    await page.getByRole('button', { name: /^open-tools\b/ }).click();
    await expect(rows).toHaveCount(1);
    await expect(rows.first()).toContainText('saved-org');
  } finally {
    slow.release();
  }
  await expect(rows.first()).toContainText('later');
  await expect(rows).toHaveCount(1);
});

test('one slow organization cannot block the personal list', async ({
  page,
}) => {
  const slow = gate();
  let requests = 0;
  await github(page, async (path) => {
    if (path === '/users/alex/repos') requests++;
    if (path === '/orgs/open-tools/repos') await slow.wait;
  });
  await page.goto('/repositories');
  try {
    await expect(page.locator('.repo-row').first()).toContainText('fresh', {
      timeout: 3500,
    });
  } finally {
    slow.release();
  }
  await expect(page.locator('.repo-row')).toHaveCount(2);
  expect(requests).toBe(1);
});

test('trusted device opt-in stores only names, previews without actions and clears on denial', async ({
  page,
}) => {
  const key = 'sneat.cockpit.repoPreview.v1:e2e-user-1:583231';
  const inspect = () => page.evaluate((k) => localStorage.getItem(k), key);
  const installations = [
    {
      installation_id: 3,
      account_login: 'alex',
      account_type: 'User',
      suspended: false,
    },
  ];
  const repositories = [
    {
      ...repository('hidden'),
      owner: 'alex',
      private: true,
      full_name: 'alex/hidden',
      description: 'not cached',
      installation_id: 3,
    },
    { ...repository('public'), owner: 'alex', installation_id: 3 },
  ];
  const slow = gate();
  let denied = false;
  await github(page, () => Promise.resolve());
  await page.route('**/v0/cockpit/github/installations', (route) =>
    route.fulfill({ json: { configured: true, installations } }),
  );
  await page.route('**/v0/cockpit/github/repositories', async (route) => {
    if (denied) {
      await slow.wait;
      return route.fulfill({ status: 403, json: {} });
    }
    await route.fulfill({ json: { repositories, installations } });
  });
  await page.goto('/repositories');
  const box = page.getByRole('checkbox', { name: /Remember private/ });
  await expect(box).toBeVisible();
  expect(await inspect()).toBeNull();
  await box.check();
  expect(JSON.parse((await inspect()) ?? 'null')).toEqual({
    savedAt: expect.any(Number),
    rows: [{ owner: 'alex', name: 'hidden' }],
  });
  await box.uncheck();
  expect(await inspect()).toBeNull();
  await box.check();
  denied = true;
  await page.reload();
  const recent = page.getByRole('region', {
    name: 'Recent private repositories',
  });
  try {
    await expect(recent).toContainText('alex/hidden');
    await expect(recent.locator('a,button,input')).toHaveCount(0);
    await expect(page.locator('.repo-row')).not.toContainText(['hidden']);
  } finally {
    slow.release();
  }
  await expect(recent).toHaveCount(0);
  await expect.poll(inspect).toBeNull();
});
