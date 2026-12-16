import { ok } from 'node:assert/strict';
import { expect, test } from '@playwright/test';

test.beforeEach(async ({ page }) => {
  await page.route('**/v0/cockpit/spaces', (route) =>
    route.fulfill({ json: { spaces: [{ id: 'me', personal: true }] } }),
  );
  await page.route('**/v0/cockpit/spaces/me/fleet', (route) =>
    route.fulfill({
      json: {
        space: { id: 'me' },
        machines: ['online', 'stale', 'offline'].map((state, i) => ({
          machine_id: 'station' + i,
          name: ['Studio', 'Build server', 'Laptop'][i],
          os: 'linux',
          arch: 'arm64',
          cockpit_state: state,
          owner: { user_id: 'e2e-user-1' },
          snapshot_at: '2026-12-15T12:15:00Z',
          last_heartbeat_at: '2026-12-15T12:19:00Z',
          level_note: i === 2 ? 'snapshot_unreadable' : undefined,
          summary: {
            repositories: 14,
            open_pull_requests: 4,
            failing_checks: i === 1 ? 2 : 0,
            agents_by_state: { live: 1 },
          },
          fleet: {
            repositories: [
              {
                name: 'example/demo',
                id: 'r',
                host: 'github.com',
                default_branch: 'trunk',
                local_branch_count: 4,
                remote_branch_count: 5,
              },
            ],
            worktrees: [
              {
                id: 'one',
                task: 'Ship new menu',
                repository: 'r',
                branch: 'ui',
              },
            ],
            agents: [
              {
                id: 'agent1',
                kind: 'session',
                state: 'live',
                task: 'Review changes ' + i,
              },
            ],
          },
        })),
      },
    }),
  );
});

test('summaries and details reflect the available fleet snapshot', async ({
  page,
}) => {
  await page.goto('/');
  await page.getByRole('button', { name: 'My machines', exact: true }).click();
  const list = page.getByRole('region', { name: 'My machines' });
  const pane = page.getByRole('complementary', { name: 'Details' });
  await expect(
    page.getByRole('heading', { name: 'Machine health' }),
  ).toBeVisible();
  await expect(page.getByText('Review changes 2')).toHaveCount(0);
  await list.getByRole('button', { name: /Build server/ }).click();
  await expect(list).toBeVisible();
  await expect(pane.getByText(/Current activity is unknown/)).toBeVisible();
  await expect(pane.getByText('Failing checks')).toContainText('2');
  await pane.getByRole('button', { name: /Review changes 1/ }).click();
  await expect(pane.getByText(/Current activity is unknown/)).toBeVisible();
  await list.getByRole('button', { name: /Laptop/ }).click();
  await expect(pane.getByText(/Snapshot unavailable/)).toBeVisible();
  await expect(pane.getByText('Failing checks')).toHaveCount(0);
  await page.keyboard.press('Escape');
  await expect(pane).toHaveCount(0);
  await expect(page.getByRole('group', { name: 'List display' })).toHaveCount(
    0,
  );
  await page.getByRole('button', { name: 'Sessions', exact: true }).click();
  await expect(list.getByText('Studio')).toHaveCount(0);
  await page.getByText('Review changes 0').click();
  await expect(pane.getByText(/Steer, move and abort/)).toBeVisible();
  await page.getByRole('button', { name: 'My machines', exact: true }).click();
  await expect(list.getByText('Studio')).toBeVisible();
});

test('phone Back closes a detail and retains the list, position and focus', async ({
  page,
}) => {
  await page.setViewportSize({ width: 375, height: 720 });
  await page.goto('/');
  await page.getByRole('button', { name: 'My machines', exact: true }).click();
  const row = page
    .getByRole('region', { name: 'My machines' })
    .getByRole('button', { name: /Studio/ });
  await row.scrollIntoViewIfNeeded();
  const before = await row.boundingBox();
  ok(before, 'Missing machine row');
  await row.click();
  const pane = page.getByRole('complementary', { name: 'Details' });
  await expect(pane.getByRole('heading', { name: 'Studio' })).toBeInViewport();
  expect((await pane.boundingBox())?.width).toBe(375);
  await page.goBack();
  await expect(pane).toHaveCount(0);
  await expect(row).toBeFocused();
  expect(
    Math.abs(((await row.boundingBox())?.y ?? Infinity) - before.y),
  ).toBeLessThan(3);
  await page.getByRole('button', { name: 'Efforts', exact: true }).click();
  await page.getByRole('button', { name: 'New effort' }).click();
  await page
    .locator('.effort-field input')
    .first()
    .fill('Update documentation');
  await page.locator('.effort-form button[type=submit]').click();
  await expect(
    page
      .getByRole('region', { name: 'Efforts' })
      .getByText('Update documentation'),
  ).toBeVisible();
  await page.reload();
  await page.getByRole('button', { name: 'History', exact: true }).click();
  await expect(
    page
      .getByRole('region', { name: 'History' })
      .getByText('Update documentation'),
  ).toBeVisible();
});

test('a late fleet update keeps Overview collapsed', async ({ page }) => {
  let release!: () => void;
  const wait = new Promise<void>((resolve) => (release = resolve));
  await page.route('**/v0/cockpit/spaces/me/fleet', async (route) => {
    await wait;
    await route.fallback();
  });
  await page.goto('/');
  const attention = page.getByRole('button', {
    name: 'Needs attention',
    exact: true,
  });
  try {
    await attention.click();
    await expect(attention).toHaveAttribute('aria-expanded', 'false');
  } finally {
    release();
  }
  await expect(
    page.getByRole('button', { name: /New session note/ }),
  ).toBeVisible();
  await expect(page.locator('.headings [aria-expanded=true]')).toHaveCount(0);
});

test('Machines refreshes after returning from Connect', async ({ page }) => {
  await page.goto('/machines');
  await expect(page.getByRole('button', { name: /^Studio/ })).toBeVisible();
  await page.getByTestId('home-connect-link').click();
  await expect(page).toHaveURL(/\/connect$/);
  await page.route('**/v0/cockpit/spaces/me/fleet', (route) =>
    route.fulfill({ json: { space: { id: 'me' }, machines: [] } }),
  );
  await page.goBack();
  await expect(page.getByText('No machines connected yet.')).toBeVisible();
});

test('following a phone detail link leaves one history entry for the list', async ({
  page,
}) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/machines');
  await page.getByRole('link', { name: 'Sneat.dev | Cockpit home' }).click();
  await expect(
    page.getByRole('heading', { name: 'Overview', exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole('heading', { name: 'Machines', exact: true }),
  ).toBeHidden();
  await page.getByRole('button', { name: 'My machines', exact: true }).click();
  await page
    .getByRole('region', { name: 'My machines' })
    .getByRole('button', { name: /^Studio/ })
    .click();
  await page
    .getByRole('complementary', { name: 'Details' })
    .getByRole('link', { name: /Browse repositories/ })
    .click();
  await expect(
    page.getByRole('heading', { name: 'Repositories', exact: true, level: 1 }),
  ).toBeVisible();
  await expect(page).toHaveURL(/\/repositories$/);
  // Ionic keeps the outgoing page visible until its transition ends.
  await expect(
    page.getByRole('heading', { name: 'Overview', exact: true }),
  ).toBeHidden();
  await page.goBack();
  await expect(
    page.getByRole('heading', { name: 'Repositories', exact: true, level: 1 }),
  ).toBeHidden();
  await expect(
    page.getByRole('heading', { name: 'Overview', exact: true }),
  ).toBeVisible();
  await expect(page.locator('[cockpitDetail]')).toHaveCount(0);
  await page.goBack();
  await expect(page).toHaveURL(/\/machines$/);
});

test('at most one open section, shared work tabs and distinct counts on narrow and wide screens', async ({
  page,
}) => {
  await page.route('https://api.github.com/**', (route) => {
    const url = new URL(route.request().url());
    const q = url.searchParams.get('q') ?? '';
    if (url.pathname === '/user/583231')
      return route.fulfill({ json: { login: 'alex', type: 'User' } });
    if (url.pathname === '/users/alex/orgs')
      return route.fulfill({ json: [{ login: 'example' }] });
    if (q.startsWith('user:alex org:example '))
      return route.fulfill({
        json: {
          incomplete_results: false,
          total_count: q.endsWith('is:pr')
            ? 4
            : q.endsWith('is:issue')
              ? 27
              : 16,
        },
      });
    return route.fulfill({ status: 404 });
  });
  await page.goto('/');
  const button = (name: string) =>
    page.getByRole('button', { name, exact: true });
  await expect(page.locator('.overview-header .meta')).toHaveCount(0);
  const repo = button('Repositories');
  await expect(button('Needs attention')).toHaveAttribute(
    'aria-expanded',
    'true',
  );
  await expect(repo).toHaveAccessibleDescription(
    '1 org 16 repos 27 open issues 4 open PRs 2 worktrees Branches ≈6 local / ≈4 remote',
  );
  for (const width of [1440, 390, 320]) {
    await page.setViewportSize({ width, height: 900 });
    await repo.click();
    await expect(page.getByText('How counts work')).toBeVisible();
    for (const name of ['Efforts', 'Epics', 'Tasks']) {
      const tab = button(name);
      await tab.click();
      await expect(tab).toHaveAttribute('aria-expanded', 'true');
      await expect(page.locator('.queue [aria-expanded=true]')).toHaveCount(1);
      await expect(page.locator('.queue .items')).toHaveCount(1);
      expect(
        await page
          .locator('.queue')
          .evaluate((el) => el.scrollWidth - el.clientWidth),
      ).toBeLessThan(2);
    }
    const tops = await page
      .locator('.shared .group')
      .evaluateAll((nodes) => nodes.map((n) => n.getBoundingClientRect().top));
    expect(new Set(tops).size).toBe(1);
    await button('Tasks').press('Enter');
    await expect(button('Tasks')).toHaveAttribute('aria-expanded', 'false');
    await expect(button('Tasks')).toBeFocused();
    await expect(page.locator('.queue [aria-expanded=true]')).toHaveCount(0);
    await expect(page.locator('.queue .items')).toHaveCount(0);
    await button('Tasks').press('Space');
    await expect(button('Tasks')).toHaveAttribute('aria-expanded', 'true');
    await page.getByRole('button', { name: /Ship new menu.*Studio/ }).click();
    await expect(
      page.getByRole('heading', { name: 'Ship new menu' }),
    ).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(page.locator('[cockpitDetail]')).toHaveCount(0);
  }
});
