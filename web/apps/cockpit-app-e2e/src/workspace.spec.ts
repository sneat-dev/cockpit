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
  await page.getByRole('button', { name: 'One at a time' }).click();
  await page.getByRole('button', { name: 'Sessions', exact: true }).click();
  await expect(list.getByText('Studio')).toHaveCount(0);
  await page.getByText('Review changes 0').click();
  await expect(pane.getByText(/Steer, move and abort/)).toBeVisible();
  await page.getByRole('button', { name: 'Expand all' }).click();
  await expect(list.getByText('Studio')).toBeVisible();
});

test('phone Back closes a detail and retains the list, position and focus', async ({
  page,
}) => {
  await page.setViewportSize({ width: 375, height: 720 });
  await page.goto('/');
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
  await expect(
    page
      .getByRole('region', { name: 'History' })
      .getByText('Update documentation'),
  ).toBeVisible();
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
  await page
    .getByRole('navigation', { name: 'Main navigation' })
    .getByRole('link', { name: 'Overview' })
    .click();
  await expect(
    page.getByRole('heading', { name: 'Overview', exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole('heading', { name: 'Machines', exact: true }),
  ).toBeHidden();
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
