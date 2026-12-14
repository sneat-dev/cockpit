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
  await page.getByLabel('GitHub repository').fill('acme/sample');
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
  await page.getByRole('link', { name: 'Machines', exact: true }).click();
  await page.getByRole('link', { name: 'Portfolio', exact: true }).click();
  await expect(button(/Choose folder/)).toBeVisible();
  await expect(button(/Review drafts/)).toHaveCount(0);
  expect(outbound.join(' ')).not.toMatch(/privatefixturezebra|renewon\.app/i);
});
