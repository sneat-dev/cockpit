import { ok } from 'node:assert/strict';
import { expect, type Page, test } from '@playwright/test';

const guest =
  'http://127.0.0.1:' + (process.env['COCKPIT_LOGIN_TEST_PORT'] || 4215);

test('signed-out Sessions returns to the page after authentication', async ({
  page,
}) => {
  await page.goto(guest + '/sessions');
  await expect(page).toHaveURL(/\/login\?returnUrl=%2Fsessions/i);
  await expect(page.getByRole('heading', { name: 'Sessions' })).toHaveCount(0);
});

for (const { width, dismiss, chooseLaptop, expectStudioCount } of [
  {
    width: 1440,
    chooseLaptop: (page: Page) =>
      page.getByRole('button', { name: 'Laptop 0' }).click(),
    dismiss: (page: Page) => page.keyboard.press('Escape'),
    expectStudioCount: (page: Page) =>
      expect(page.getByRole('button', { name: 'Studio 3' })).toBeVisible(),
  },
  {
    width: 320,
    chooseLaptop: (page: Page) =>
      page
        .getByRole('combobox', { name: 'Filter by machine' })
        .selectOption('s'),
    dismiss: (page: Page) => page.goBack(),
    expectStudioCount: (page: Page) =>
      expect(
        page.getByRole('combobox', { name: 'Filter by machine' }),
      ).toContainText('Studio (3)'),
  },
]) {
  test(
    'Sessions separates blockers, failed runs, and stale machines at ' + width,
    async ({ page }) => {
      await page.setViewportSize({ width, height: 800 });
      await page.route('**/v0/cockpit/spaces', (r) =>
        r.fulfill({ json: { spaces: [{ id: 'me', personal: true }] } }),
      );
      const agents = [
        {
          id: '1',
          kind: 'session',
          state: 'live',
          activity: 'working',
          task: 'Review changes',
        },
        {
          id: '2',
          kind: 'session',
          state: 'live',
          activity: 'blocked',
          task: 'Choose layout',
        },
        {
          id: '3',
          kind: 'run',
          state: 'failed',
          task: 'Sync projects',
          exit_code: 4,
        },
        { id: '4', kind: 'run', state: 'completed', task: 'Compose report' },
        { id: '5', kind: 'run', state: 'timeout', task: 'Check builds' },
        { id: '6', kind: 'run', state: 'abandoned', task: 'Stopped early' },
      ];
      const machine = {
        machine_id: 'm',
        name: 'Studio',
        owner: { user_id: 'e2e-user-1' },
        cockpit_state: 'online',
        snapshot_at: '2026-12-15T12:15:00Z',
        summary: {
          repositories: 1,
          open_pull_requests: 2,
          failing_checks: 0,
          agents_by_state: {
            live: 2,
            failed: 1,
            completed: 1,
            timeout: 1,
            abandoned: 1,
          },
        },
        fleet: { agents },
      };
      await page.route('**/v0/cockpit/spaces/me/fleet', (r) =>
        r.fulfill({
          json: {
            space: { id: 'me' },
            machines: [
              machine,
              {
                ...machine,
                machine_id: 's',
                name: 'Laptop',
                cockpit_state: 'stale',
                fleet: {
                  agents: [{ ...agents[0], task: 'Last seen working' }],
                },
              },
            ],
          },
        }),
      );
      await page.goto('/');
      const nav = page.getByRole('navigation', { name: 'Main navigation' });
      const link = nav.getByRole('link', { name: 'Sessions' });
      await link.click();
      await expect(link).toHaveAttribute('aria-current', 'page');
      await expect(page).toHaveTitle('Sessions · Sneat.dev | Cockpit');
      const results = page.locator('#session-results');
      await expect(
        results.getByText('Review changes', { exact: false }),
      ).toBeVisible();
      await expect(results.getByRole('button')).toHaveCount(1);
      const status = page.getByRole('group', { name: 'Session status' });
      await status
        .getByRole('button', { name: /Questions.*1 reported/ })
        .click();
      const questions = status.getByRole('button', {
        name: /Questions.*1 reported/,
      });
      await questions.click();
      await expect(results).toBeHidden();
      await expect(questions).toHaveAttribute('aria-expanded', 'false');
      await questions.press('Space');
      await expect(results).toBeVisible();
      const question = results.getByRole('button', { name: /Choose layout/ });
      await question.click();
      const detail = page.getByRole('complementary', {
        name: 'Session details',
      });
      await expect(
        detail.getByText(/Open the session on Studio/),
      ).toBeVisible();
      await dismiss(page);
      await expect(question).toBeFocused();
      await status.getByRole('button', { name: /Died.*3 reported/ }).click();
      await expect(results.getByRole('button')).toHaveCount(3);
      await results.getByRole('button', { name: /Sync projects/ }).click();
      await expect(detail.getByText('Exit code 4')).toBeVisible();
      await detail.getByRole('button', { name: /Close/ }).click();
      await expect(detail).toHaveCount(0);
      const died = status.getByRole('button', { name: /Died.*3 reported/ });
      await died.click();
      await expect(results).toBeHidden();
      await expect(died).toHaveAttribute('aria-pressed', 'true');
      await expectStudioCount(page);
      await chooseLaptop(page);
      await expect(results).toBeVisible();
      await expect(
        status.getByRole('button', { name: /Died.*0 reported/ }),
      ).toHaveAttribute('aria-expanded', 'true');
      await expect(results.getByRole('button')).toHaveCount(0);
      await page.getByText(/Other reports · 1/).click();
      await expect(
        page.getByRole('button', { name: /Last seen working/ }),
      ).toBeVisible();
      expect(
        await status.evaluate((el) => el.scrollWidth - el.clientWidth),
      ).toBeLessThan(2);
      await page
        .getByRole('link', { name: 'Sneat.dev | Cockpit home' })
        .click();
      await expect(
        page.getByRole('heading', { name: 'Overview', exact: true }),
      ).toBeVisible();
    },
  );
}

test('machine badges track the view and keep an overflow selection visible on resize', async ({
  page,
}) => {
  await page.setViewportSize({ width: 920, height: 800 });
  await page.route('**/v0/cockpit/spaces', (r) =>
    r.fulfill({ json: { spaces: [{ id: 'me', personal: true }] } }),
  );
  await page.route('**/v0/cockpit/spaces/me/fleet', (r) =>
    r.fulfill({
      json: {
        space: { id: 'me' },
        machines: Array.from({ length: 8 }, (_, n) => ({
          machine_id: 'm' + n,
          name: 'Studio ' + n,
          owner: { user_id: 'e2e-user-1' },
          cockpit_state: 'online',
          snapshot_at: '2026-12-15T12:15:00Z',
          summary: {
            repositories: 0,
            open_pull_requests: 0,
            failing_checks: 0,
            agents_by_state: { live: 2 },
          },
          fleet: {
            agents: [
              {
                id: 'a',
                kind: 'session',
                state: 'live',
                activity: 'working',
                task: 'Work ' + n,
              },
              {
                id: 'b',
                kind: 'session',
                state: 'live',
                activity: n === 7 ? 'blocked' : 'working',
                task: 'Review ' + n,
              },
            ],
          },
        })),
      },
    }),
  );
  await page.goto('/sessions');
  const bar = page.getByRole('group', { name: 'Filter by machine' });
  const more = bar.getByRole('combobox', { name: 'More machines' });
  await expect(bar.getByRole('button', { name: 'All 15' })).toHaveAttribute(
    'aria-pressed',
    'true',
  );
  await expect(bar.getByRole('button', { name: 'Studio 0 2' })).toBeVisible();
  expect(
    await bar.evaluate((el) => el.scrollWidth - el.clientWidth),
  ).toBeLessThan(2);
  await expect(more).toBeVisible();
  const radius = await page
    .getByRole('link', { name: 'Sessions', exact: true })
    .evaluate((el) => getComputedStyle(el).borderRadius);
  await expect(bar.getByRole('button').first()).toHaveCSS(
    'border-radius',
    radius,
  );
  await expect(more).toHaveCSS('border-radius', radius);
  expect(
    await more.evaluate(
      (el) => getComputedStyle(el.parentElement ?? el, '::after').right,
    ),
  ).toBe('16px');
  const title = await page
    .getByRole('heading', { name: 'Sessions', exact: true })
    .boundingBox();
  const strip = await bar.boundingBox();
  ok(title && strip);
  expect(
    Math.abs(strip.y + strip.height / 2 - title.y - title.height / 2),
  ).toBeLessThan(2);
  await more.selectOption('m7');
  await expect(bar.getByRole('button', { name: 'Studio 7 1' })).toHaveAttribute(
    'aria-pressed',
    'true',
  );
  await expect(page.locator('#session-results .entry')).toHaveCount(1);
  await page.getByRole('button', { name: /Questions.*1 reported/ }).click();
  await expect(
    bar.getByRole('button', { name: 'All 1', exact: true }),
  ).toBeVisible();
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(
    page.getByRole('combobox', { name: 'Filter by machine' }),
  ).toHaveValue('m7');
  await page.setViewportSize({ width: 1600, height: 900 });
  await expect(bar.getByRole('button')).toHaveCount(9);
  await expect(more).toBeHidden();
  await bar.getByRole('button', { name: 'All 1', exact: true }).click();
  await expect(page.locator('#session-results')).toContainText('Review 7');
});
