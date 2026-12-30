import { ok } from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { expect, test } from '@playwright/test';

test('ending an Idea leaves SEO and domain expiry decisions independent', async ({
  page,
}) => {
  page.on('pageerror', (error) => {
    throw error;
  });
  const outbound: string[] = [];
  page.on('request', (req) =>
    outbound.push(req.url() + ' ' + (req.postData() || '')),
  );
  await page.addInitScript(() => {
    const file = (name: string, text: string) => ({
      name,
      kind: 'file',
      getFile: async () => new File([text], name),
    });
    const dir = (name: string, ...entries: unknown[]) => ({
      name,
      kind: 'directory',
      async *values() {
        yield* entries;
      },
    });
    Object.assign(window, {
      showDirectoryPicker: async () =>
        dir(
          'sample',
          dir('.git'),
          dir(
            'spec',
            dir(
              'ideas',
              file(
                'alpha.md',
                '# Idea: PrivateFixtureZebra\n**Status:** Approved',
              ),
            ),
          ),
          dir(
            'data',
            file(
              'domains.json',
              '{"domains":{"privatefixturezebra.test":{"expiration_date":"2027-01-03"}}}',
            ),
          ),
        ),
    });
  });
  await page.goto('/portfolio');
  const button = (name: RegExp) => page.getByRole('button', { name }).first();
  await button(/Choose folder/).click();
  await button(/Idea .*PrivateFixtureZebra/).click();
  await page
    .locator('section')
    .getByLabel('My role')
    .selectOption({ label: 'Owned' });
  await page.getByLabel('Proposed action').selectOption({ label: 'End' });
  await expect(button(/Stage decision/)).toBeDisabled();
  await page.getByLabel('Reason for this decision').fill('No demand');
  await button(/Stage decision/).click();
  await expect(button(/Ended · 0/)).toBeVisible();
  await expect(button(/Idea .*PrivateFixtureZebra/)).toContainText(
    'Proposed · End',
  );
  await button(/Grow/).click();
  await button(/privatefixturezebra.test/).click();
  await page
    .locator('section')
    .getByLabel('My role')
    .selectOption({ label: 'Managed' });
  await page
    .getByLabel('Proposed action')
    .selectOption({ label: 'Keep for SEO' });
  await page.getByLabel('Reason for this decision').fill('Useful tutorial');
  await page
    .getByLabel('Renewal preference')
    .selectOption({ label: 'Let expire' });
  await button(/Stage decision/).click();
  await button(/Renewals/).click();
  await expect(button(/privatefixturezebra.test/)).toContainText('Let expire');
  await expect(
    page.getByRole('link', { name: /Open RenewOn/ }),
  ).toHaveAttribute('href', 'https://renewon.app/login');
  await button(/Load personal renewals/).click();
  await expect(page.getByText(/Personal renewals unavailable/)).toBeVisible();
  await button(/Review drafts/).click();
  await expect(page.getByLabel('Private draft decisions')).toHaveValue(
    /No demand[\s\S]*Keep for SEO[\s\S]*Let expire/i,
  );
  const choice = page.getByLabel('Decision to save');
  await choice.selectOption({ index: 1 });
  await page.getByLabel('GitHub repository').fill('acme/other');
  await expect(page.getByRole('alert')).toContainText('original record');
  const verification = page.getByRole('checkbox', {
    name: /I verified that this differently named folder/,
  });
  await verification.check();
  await expect(page.getByRole('alert')).toHaveCount(0);
  await page.getByLabel('GitHub repository').fill('acme/sample');
  await expect(verification).toHaveCount(0);
  const download = async () => {
    const [file] = await Promise.all([
      page.waitForEvent('download'),
      button(/Download for Git review/).click(),
    ]);
    return JSON.parse(await readFile(await file.path(), 'utf8'));
  };
  expect(await download()).toEqual({
    kind: 'Idea',
    repository: 'acme/sample',
    key: 'alpha',
    expected: expect.stringMatching(/^[0-9a-f]{64}$/),
    githubId: '583231',
    action: 'End',
    reason: 'No demand',
  });
  await choice.selectOption({ index: 2 });
  await page.getByLabel('GitHub repository').fill('my-org/portfolio');
  expect(await download()).toEqual({
    kind: 'Website',
    repository: 'my-org/portfolio',
    key: 'privatefixturezebra.test',
    host: 'privatefixturezebra.test',
    expected: null,
    githubId: '583231',
    action: 'Keep for SEO',
    reason: 'Useful tutorial',
    renewalIntent: 'Let expire',
  });
  const machines = page.getByRole('link', { name: 'Machines', exact: true });
  await machines.click();
  const prompt = page.getByRole('dialog', { name: 'Leave Portfolio?' });
  await expect(prompt).toContainText('Unsaved portfolio changes');
  await prompt.getByRole('button', { name: 'Cancel' }).click();
  await expect(page).toHaveURL(/\/portfolio$/);
  await expect(button(/Review drafts/)).toBeVisible();
  await machines.click();
  await prompt.getByRole('button', { name: 'Discard changes' }).click();
  await expect(page).toHaveURL(/\/machines$/);
  await page.getByRole('link', { name: 'Portfolio', exact: true }).click();
  await expect(button(/Choose folder/)).toBeVisible();
  await expect(button(/Review drafts/)).toHaveCount(0);
  expect(outbound.join(' ')).not.toMatch(/privatefixturezebra|renewon\.app/i);
});

test('reorders the shared focus list by dragging and using buttons, then exports only that order', async ({
  page,
}) => {
  await page.addInitScript(() => {
    const f = (name: string, text: string) => ({
      name,
      kind: 'file',
      getFile: async () => new File([text], name),
    });
    const d = (name: string, ...entries: unknown[]) => ({
      name,
      kind: 'directory',
      async *values() {
        yield* entries;
      },
    });
    Object.assign(window, {
      showDirectoryPicker: async () =>
        d(
          'sample',
          d('.git'),
          d(
            'portfolio',
            f('focus.yaml', 'items: [product/alpha, product/beta]'),
            d(
              'products',
              d(
                '$records',
                f('alpha.yaml', 'name: Alpha'),
                f('beta.yaml', 'name: Beta'),
              ),
            ),
            d(
              'projects',
              d(
                '$records',
                f('docs.yaml', 'repository: org/docs\npath: specscore.yaml'),
              ),
            ),
          ),
        ),
    });
  });
  await page.goto('/portfolio');
  const button = (name: string) =>
    page.getByRole('button', { name, exact: true });
  await button('Choose folder').click();
  const handles = page.locator('ion-reorder');
  await expect(handles).toHaveCount(2);
  await expect(handles.first()).toBeVisible();
  const a = await handles.first().boundingBox(),
    b = await handles.last().boundingBox();
  ok(a && b, 'Missing drag handles');
  await page.mouse.move(a.x + 10, a.y + 12);
  await page.mouse.down();
  await page.mouse.move(b.x + 10, b.y + b.height - 3, { steps: 18 });
  await page.mouse.up();
  const names = page.locator('.focus-name');
  await expect(names.first()).toContainText('Beta');
  await button('Move Alpha up').click();
  await expect(names.first()).toContainText('Alpha');
  await expect(button('Review order')).toHaveCount(0);
  await page
    .getByLabel('Add product or project')
    .selectOption({ value: 'project/docs' });
  await button('Add to focus').click();
  await button('Remove Beta from focus').click();
  await button('Review order').click();
  await page.getByLabel('Portfolio repository').fill('org/sample');
  const [file] = await Promise.all([
    page.waitForEvent('download'),
    button('Download order for Git review').click(),
  ]);
  expect(JSON.parse(await readFile(await file.path(), 'utf8'))).toEqual({
    kind: 'Focus',
    githubId: '583231',
    key: 'focus',
    repository: 'org/sample',
    items: ['product/alpha', 'project/docs'],
    expected: expect.stringMatching(/^[0-9a-f]{64}$/),
  });
  await button('Undo changes').click();
  await expect(names.last()).toContainText('Beta');
  await button('Clear session').click();
  await expect(handles).toHaveCount(0);
});

for (const viewport of [
  { width: 390, height: 844 },
  { width: 1280, height: 800 },
])
  test(`an edit survives a cancelled leave at ${viewport.width}`, async ({
    page,
  }) => {
    await page.setViewportSize(viewport);
    await page.addInitScript(() => {
      const f = (name: string, text: string) => ({
        name,
        kind: 'file',
        getFile: async () => new File([text], name),
      });
      const d = (name: string, ...entries: unknown[]) => ({
        name,
        kind: 'directory',
        async *values() {
          yield* entries;
        },
      });
      const records = d(
        '$records',
        f('alpha.yaml', 'name: Alpha'),
        f('beta.yaml', 'name: Beta'),
      );
      Object.assign(window, {
        showDirectoryPicker: async () =>
          d(
            'sample',
            d('.git'),
            d(
              'portfolio',
              f('focus.yaml', 'items: [product/alpha, product/beta]'),
              d('products', records),
            ),
          ),
      });
    });
    const link = (name: string) =>
      page.getByRole('link', { name, exact: true });
    const button = (name: string) =>
      page.getByRole('button', { name, exact: true });
    const prompt = page.getByRole('dialog', { name: 'Leave Portfolio?' });
    const back = () => page.evaluate(() => history.back());
    await page.goto('/repositories');
    await link('Machines').click();
    await expect(page).toHaveURL(/\/machines$/);
    await link('Portfolio').click();
    await button('Choose folder').click();
    await button('Move Beta up').click();

    // Every Back asks: the question itself adds nothing to the history.
    for (let i = 0; i < 2; i++) {
      await back();
      await expect(prompt).toBeVisible();
      await expect(
        prompt.getByRole('button', { name: 'Cancel' }),
      ).toBeFocused();
      await page.keyboard.press('Escape');
      await expect(prompt).toBeHidden();
      await expect(page).toHaveURL(/\/portfolio$/);
      await expect(button('Undo changes')).toBeVisible();
    }
    await button('Undo changes').click();

    if (viewport.width > 899) {
      // On a phone the open item covers the links.
      await page.getByRole('button', { name: /Product .*Alpha/ }).click();
      const editor = page.getByRole('complementary', {
        name: 'Portfolio details',
      });
      const reason = editor.getByLabel('Reason for this decision');
      await editor.getByLabel('My role').selectOption({ label: 'Owned' });
      await editor.getByLabel('Proposed action').selectOption({ label: 'End' });
      await reason.fill('No demand');
      await link('Machines').click();
      await page.keyboard.press('Escape');
      await expect(prompt).toBeHidden();
      await expect(reason).toHaveValue('No demand');
      await link('Machines').click();
      await button('Discard changes').click();
    } else await link('Machines').click();
    await expect(page).toHaveURL(/\/machines$/);
  });
