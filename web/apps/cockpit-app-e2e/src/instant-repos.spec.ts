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
    await expect(page.locator('.org-group')).toHaveCount(2, { timeout: 3500 });
    await expect(rows).toHaveCount(1);
    await expect(rows.first()).toContainText('saved-self');
    await expect(
      page.getByRole('button', { name: /^open-tools\b/ }),
    ).toHaveAttribute('aria-expanded', 'false');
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
  await page.getByRole('button', { name: /^open-tools\b/ }).click();
  await expect(page.locator('.repo-row')).toHaveCount(1);
  await expect(page.locator('.repo-row')).toContainText('later');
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
  await page.getByText('GitHub access & settings').click();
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

test('keeps an App-only owner and audit across refresh and a branch error', async ({
  page,
}) => {
  const slow = gate();
  let hold = false;
  await github(page, () => Promise.resolve());
  const installations = [
    {
      installation_id: 5,
      account_login: 'tools',
      account_type: 'Organization',
      suspended: false,
    },
  ];
  const repositories = [
    {
      ...repository('internal'),
      owner: 'tools',
      full_name: 'tools/internal',
      private: true,
      installation_id: 5,
    },
  ];
  await page.route('**/v0/cockpit/github/installations', (route) =>
    route.fulfill({ json: { configured: true, installations } }),
  );
  await page.route('**/v0/cockpit/github/repositories', async (route) => {
    if (hold) await slow.wait;
    await route.fulfill({ json: { repositories, installations } });
  });
  await page.route(
    '**/v0/cockpit/github/repos/tools/internal/branches*',
    (route) => route.fulfill({ status: 404, json: {} }),
  );
  await page.goto('/repositories?org=Tools');
  const owner = page.getByRole('button', { name: /^tools\b/ });
  await expect(owner).toHaveAttribute('aria-expanded', 'true');
  await page.getByText('GitHub access & settings').click();
  const box = page.getByRole('checkbox', { name: /Remember private/ });
  await box.check();
  await page
    .getByRole('button', { name: /Inspect branches for internal/ })
    .click();
  await expect(
    page.getByText('Could not load private branches through the GitHub App.'),
  ).toBeVisible();
  await expect(box).toBeChecked();
  const audit = page.getByRole('heading', { name: 'Branches in internal' });
  hold = true;
  await page.getByRole('button', { name: 'Refresh', exact: true }).click();
  try {
    await expect(
      page.getByRole('region', { name: 'Recent private repositories' }),
    ).toBeVisible();
    await expect(page.getByLabel('Filter by account')).toHaveValue('tools');
    await expect(audit).toBeVisible();
  } finally {
    slow.release();
  }
  await expect(owner).toHaveAttribute('aria-expanded', 'true');
  await expect(audit).toBeVisible();
  await expect(box).toBeChecked();
});

test('retry only requests the failed owner', async ({ page }) => {
  let orgRequests = 0;
  let personalRequests = 0;
  await github(page, async (path) => {
    if (path === '/users/alex/repos') personalRequests++;
  });
  await page.route('https://api.github.com/orgs/open-tools/repos*', (r) => {
    orgRequests++;
    return orgRequests === 1
      ? r.fulfill({ status: 500, json: {} })
      : r.fulfill({ json: [repository('recovered', 'open-tools')] });
  });
  await page.goto('/repositories');
  await page.getByRole('button', { name: /open-tools.*Unavailable/ }).click();
  await page.getByRole('button', { name: 'Retry repositories' }).click();
  await expect(page.getByRole('link', { name: 'recovered' })).toBeVisible();
  await page.getByRole('button', { name: /^alex\b/ }).click();
  await expect(
    page.getByRole('link', { name: 'fresh', exact: true }),
  ).toBeVisible();
  expect(personalRequests).toBe(1);
  expect(orgRequests).toBe(2);
});

for (const width of [320, 1440]) {
  test(
    'header search opens the matching accordion at ' + width,
    async ({ page }) => {
      await page.setViewportSize({ width, height: 820 });
      await github(page, async () => Promise.resolve());
      await page.goto('/sessions');
      const field = page.getByRole('searchbox', {
        name: 'Search repositories',
      });
      await field.fill('open-tools/later');
      await field.press('Enter');
      await expect(page).toHaveURL(/\/repositories$/);
      await expect(page.getByRole('link', { name: 'later' })).toBeVisible();
      await expect(page.getByRole('link', { name: 'fresh' })).toBeHidden();
      const nav = page.getByRole('navigation', { name: 'Main navigation' });
      const form = await field.boundingBox();
      expect((await nav.boundingBox())?.y).toBeGreaterThan(
        (form?.y ?? 0) + (form?.height ?? 0),
      );
      await field.fill('no-matches-here');
      await expect(
        page.getByText('No repositories match your current filters.'),
      ).toBeVisible();
      await field.clear();
      const expanded = page.locator('.org-group-header[aria-expanded=true]');
      await expect(expanded).toHaveCount(1);
      await expect(expanded).toBeEnabled();
      await expanded.click();
      await expect(expanded).toHaveCount(0);
      await expect(page.locator('.repo-row')).toHaveCount(0);
      await page.getByRole('button', { name: 'Refresh', exact: true }).click();
      await expect(
        page.getByRole('button', { name: /^alex Personal 1 repo/ }),
      ).toHaveAttribute('aria-expanded', 'false');
      await expect(expanded).toHaveCount(0);
      await expect(page.locator('.org-group-header')).toHaveCount(2);
      await page.getByRole('button', { name: /^open-tools\b/ }).click();
      await expect(expanded).toHaveCount(1);
      await expect(expanded).toContainText('open-tools');
      await expect(page.getByRole('link', { name: 'later' })).toBeVisible();
      await expanded.press('Enter');
      await expect(expanded).toHaveCount(0);
      await field.fill('later');
      await expect(page.getByRole('link', { name: 'later' })).toBeVisible();
      expect(
        await page
          .locator('main.audit')
          .evaluate((el) => el.scrollWidth <= el.clientWidth),
      ).toBe(true);
      await page.goBack();
      await expect(page).toHaveURL(/\/sessions$/);
      await expect(field).toHaveValue('');
    },
  );
}

test('a late owner and clearing the search preserve the chosen detail', async ({
  page,
}) => {
  const slow = gate();
  await github(page, async (path) => {
    if (path === '/users/alex/repos') await slow.wait;
  });
  await page.goto('/repositories');
  const search = page.getByRole('searchbox', { name: 'Search repositories' });
  await search.fill('later');
  try {
    await page
      .getByRole('button', { name: 'Inspect branches for later' })
      .click();
  } finally {
    slow.release();
  }
  await search.clear();
  await expect(
    page.getByRole('button', { name: /^alex Personal 1 repo/ }),
  ).toHaveAttribute('aria-expanded', 'false');
  await expect(
    page.getByRole('heading', { name: 'Branches in later' }),
  ).toBeVisible();
  await page
    .getByRole('button', { name: 'Repository actions for open-tools/later' })
    .click();
  const pane = page.getByRole('complementary', { name: 'Repository actions' });
  await expect(pane).toBeVisible();
  await search.fill('fresh');
  await expect(pane).toBeHidden();
  await expect(page.getByRole('link', { name: 'fresh' })).toBeVisible();
});

test('long account lists keep the selected heading and search results in view', async ({
  page,
}) => {
  await page.setViewportSize({ width: 320, height: 760 });
  await github(page, async () => Promise.resolve());
  await page.route('https://api.github.com/**/repos*', (r) => {
    const owner = new URL(r.request().url()).pathname.split('/')[2];
    return r.fulfill({
      json: Array.from({ length: 60 }, (_, i) =>
        repository('repo-' + i, owner),
      ),
    });
  });
  await page.goto('/repositories');
  const second = page.getByRole('button', { name: /^open-tools 60 repos/ });
  await expect(page.getByRole('link', { name: 'repo-59' })).toBeVisible();
  await second.click();
  await expect(second).toBeInViewport();
  await page.getByRole('link', { name: 'repo-59' }).scrollIntoViewIfNeeded();
  await page
    .getByRole('searchbox', { name: 'Search repositories' })
    .fill('open-tools/repo-1');
  await expect(
    page.getByRole('link', { name: 'repo-1', exact: true }),
  ).toBeInViewport();
});
