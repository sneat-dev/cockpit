import { readFile } from 'node:fs/promises';
import { createHash } from 'node:crypto';
import { test, expect, type Page } from '@playwright/test';

test('a Space opens on a fresh mobile browser, with independent team access and a local alternative', async ({
  page,
  browser,
  baseURL,
}) => {
  let saved = false;
  const selections: unknown[] = [];
  const forgotten: unknown[] = [];
  let blocked = '';
  const actions: string[] = [];
  async function mock(p: Page) {
    await p.route('**/v0/cockpit/spaces', (route) =>
      route.fulfill({
        json: {
          spaces: [
            {
              id: 'dev',
              type: 'team',
              title: 'Product team',
              personal: false,
              role: 'spectator',
            },
            {
              id: 'mine',
              type: 'personal',
              title: 'Me',
              personal: true,
              role: 'owner',
            },
          ],
        },
      }),
    );
    await p.route('**/v0/cockpit/portfolio', (route) => {
      const req = route.request().postDataJSON();
      actions.push(req.action + ' ' + req.spaceId);
      if (req.action === 'open' && blocked === 'limited')
        return route.fulfill({
          status: 429,
          headers: { 'Retry-After': '180' },
          json: { error: 'rate_limited' },
        });
      const team = req.spaceId === 'dev';
      if (req.action === 'select') {
        selections.push(req);
        saved = true;
      }
      if (req.action === 'forget') {
        forgotten.push(req.expectedRepositoryId);
        saved = false;
      }
      const source = {
        org: 'acme',
        repo: team ? 'shared' : 'pilot',
        repositoryId: team ? '42' : '41',
      };
      const result =
        !team && !saved
          ? {}
          : blocked
            ? { source, problem: blocked }
            : {
                source,
                revision: 'a'.repeat(40),
                files: {
                  'portfolio/focus.yaml': 'items: [product/test]',
                  'spec/ideas/market.md':
                    '# Idea: Test market\n**Status:** Approved',
                  'portfolio/products/$records/test.yaml':
                    'name: ' + (team ? 'Shared project' : 'Personal product'),
                },
              };
      return route.fulfill({ json: { spaceId: req.spaceId, ...result } });
    });
  }
  await mock(page);
  await page.goto('/portfolio');
  await page
    .getByLabel('Repository name or URL')
    .fill('https://github.com/acme/pilot');
  await page.getByRole('button', { name: 'Use for this Space' }).click();
  await expect(page.locator('.focus-name')).toContainText('Personal product');
  await expect(page.getByText(/acme\/pilot · aaaaaaaaaaaa/)).toBeVisible();
  await page
    .getByRole('button', { name: 'Remove Personal product from focus' })
    .click();
  await page.getByRole('button', { name: 'Review order' }).click();
  await expect(page.getByLabel('Portfolio repository')).toHaveValue(
    'acme/pilot',
  );
  const [file] = await Promise.all([
    page.waitForEvent('download'),
    page.getByRole('button', { name: 'Download order for Git review' }).click(),
  ]);
  expect(JSON.parse(await readFile(await file.path(), 'utf8'))).toEqual({
    kind: 'Focus',
    key: 'focus',
    repository: 'acme/pilot',
    githubId: '583231',
    items: [],
    expected: createHash('sha256')
      .update('items: [product/test]')
      .digest('hex'),
  });
  await page.getByRole('button', { name: 'Undo changes' }).click();
  await page.getByRole('button', { name: /Idea .*Test market/ }).click();
  await page
    .locator('section')
    .getByLabel('My role')
    .selectOption({ label: 'Owned' });
  await page.getByLabel('Proposed action').selectOption({ label: 'End' });
  await page.getByLabel('Reason for this decision').fill('Revisit later');
  await page.getByRole('button', { name: 'Stage decision' }).click();
  await page.getByRole('button', { name: /Review drafts/ }).click();
  await page.getByLabel('Decision to save').selectOption({ index: 1 });
  await page.getByLabel('GitHub repository').fill('acme/pilot');
  const [draft] = await Promise.all([
    page.waitForEvent('download'),
    page.getByRole('button', { name: 'Download for Git review' }).click(),
  ]);
  expect(JSON.parse(await readFile(await draft.path(), 'utf8'))).toMatchObject({
    kind: 'Idea',
    repository: 'acme/pilot',
    key: 'market',
    expected: createHash('sha256')
      .update('# Idea: Test market\n**Status:** Approved')
      .digest('hex'),
  });
  await page.reload();
  await expect(page.locator('.focus-name')).toContainText('Personal product');
  const mobile = await browser.newPage({
    baseURL,
    viewport: { width: 390, height: 810 },
  });
  try {
    await mobile.addInitScript(() =>
      Object.defineProperty(window, 'showDirectoryPicker', {
        value: undefined,
      }),
    );
    await mock(mobile);
    await mobile.goto('/portfolio');
    await expect(mobile.locator('.focus-name')).toContainText(
      'Personal product',
    );
    expect(actions).toEqual([
      'open mine',
      'select mine',
      'open mine',
      'open mine',
    ]);
    await mobile
      .getByRole('combobox', { name: 'Space', exact: true })
      .selectOption('dev');
    await expect(mobile.locator('.focus-name')).toContainText('Shared project');
    await expect(
      mobile.getByText('Personal product', { exact: false }),
    ).toHaveCount(0);
    await expect(
      mobile.getByRole('button', { name: 'Disconnect' }),
    ).toHaveCount(0);
    await mobile.getByRole('button', { name: 'Renewals', exact: true }).click();
    await expect(mobile.getByText('Load personal renewals')).toHaveCount(0);
    await mobile.getByRole('button', { name: 'Discover', exact: true }).click();
    blocked = 'unavailable';
    await mobile.getByRole('button', { name: 'Refresh' }).click();
    await expect(
      mobile.getByText(/Check your GitHub read access/),
    ).toBeVisible();
    await expect(mobile.locator('.focus-name')).toHaveCount(0);
    for (const [code, message] of [
      ['upstream', 'GitHub is temporarily unavailable'],
      ['invalid', 'Check the portfolio paths'],
      ['limited', 'Too many portfolio requests'],
    ]) {
      blocked = code;
      await mobile.getByRole('button', { name: 'Retry' }).click();
      await expect(mobile.getByRole('alert')).toContainText(message);
    }
    expect(
      await mobile
        .locator('main')
        .evaluate((el) => el.scrollWidth <= el.clientWidth),
    ).toBeTruthy();
  } finally {
    await mobile.close();
  }

  await page.getByRole('button', { name: 'Disconnect' }).click();
  await page.getByRole('button', { name: 'Confirm disconnect' }).click();
  await expect(page.getByLabel('Repository name or URL')).toBeVisible();
  expect(selections).toEqual([
    {
      spaceId: 'mine',
      action: 'select',
      org: 'acme',
      repo: 'pilot',
      expectedRepositoryId: '',
    },
  ]);
  expect(forgotten).toEqual(['41']);
  expect(saved).toBeFalsy();
});

test('a late GitHub result cannot replace a local selection', async ({
  page,
}) => {
  let release!: () => void;
  const wait = new Promise<void>((r) => (release = r));
  await page.route('**/v0/cockpit/spaces', (route) =>
    route.fulfill({
      json: { spaces: [{ id: 'p', personal: true, role: 'owner' }] },
    }),
  );
  await page.route('**/v0/cockpit/portfolio', async (route) => {
    await wait;
    await route.fulfill({
      json: {
        spaceId: 'p',
        source: { org: 'acme', repo: 'pilot', repositoryId: '41' },
        revision: 'b'.repeat(40),
        files: {
          'portfolio/products/$records/private.yaml': 'name: Late result',
        },
      },
    });
  });
  await page.addInitScript(() =>
    Object.assign(window, {
      showDirectoryPicker: async () => ({
        name: 'local',
        async *values() {
          yield { name: '.git', kind: 'directory' };
        },
      }),
    }),
  );
  const pending = page.waitForRequest('**/v0/cockpit/portfolio');
  await page.goto('/portfolio');
  await pending;
  await page.getByRole('button', { name: 'Choose folder' }).click();
  release();
  await expect(page.getByText(/local · 1 local candidates/)).toBeVisible();
  await expect(page.getByText('Late result')).toHaveCount(0);
});
