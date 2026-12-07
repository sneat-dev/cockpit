import { expect, test } from '@playwright/test';

const metadata = {
  id: 123,
  name: 'demo',
  owner: { login: 'example' },
  private: false,
  visibility: 'public',
  default_branch: 'main',
  description: 'Public sample repository',
};
const head = 'c'.repeat(40);
const enter = (input: string) =>
  '/explore?' + new URLSearchParams({ url: input });

test('signed-out repository ID and deep link inspect public data without credentials', async ({
  page,
}) => {
  const calls: string[] = [];
  await page.route('https://api.github.com/**', async (route) => {
    const path = new URL(route.request().url()).pathname;
    calls.push(path);
    expect(await route.request().headerValue('authorization')).toBeNull();
    if (path === '/repositories/123' || path === '/repos/example/demo')
      return route.fulfill({ json: metadata });
    if (path === '/repos/example/demo/branches')
      return route.fulfill({
        json: [{ name: 'main', protected: false, commit: { sha: head } }],
      });
    if (path === '/repos/example/demo/commits/' + head)
      return route.fulfill({
        json: { sha: head, commit: { message: 'Fix index lookup' } },
      });
    throw new Error('Unexpected public read ' + path);
  });
  await page.goto(enter('123'));
  await expect(
    page.getByRole('heading', { name: 'example/demo' }),
  ).toBeVisible();
  await expect(
    page.getByRole('heading', { name: 'Explore a public repository' }),
  ).toBeHidden();
  await expect(page.getByRole('link', { name: head })).toHaveAttribute(
    'href',
    'https://github.com/example/demo/commit/' + head,
  );
  await page
    .getByLabel('GitHub repository URL or ID')
    .fill('https://github.com/example/demo/commit/' + head);
  await page.getByRole('button', { name: 'Explore', exact: true }).click();
  await expect(page.getByText('Fix index lookup')).toBeVisible();
  await expect(page.getByLabel('Commit SHA')).toHaveValue(head);
  await expect(
    page.getByLabel('Review target').locator('option[value="branch"]'),
  ).toHaveCount(0);
  expect(calls).toEqual([
    '/repositories/123',
    '/repos/example/demo/branches',
    '/repos/example/demo',
    '/repos/example/demo/commits/' + head,
  ]);
});

test('a late read cannot replace the next repository or invalid URL', async ({
  page,
}) => {
  let completeFirst!: () => void;
  const waiting = new Promise<void>((resolve) => {
    completeFirst = resolve;
  });
  let firstStarted!: () => void;
  const started = new Promise<void>((resolve) => {
    firstStarted = resolve;
  });
  await page.route('https://api.github.com/**', async (route) => {
    const path = new URL(route.request().url()).pathname;
    if (path === '/repositories/123') {
      firstStarted();
      await waiting;
      return route.fulfill({ json: metadata });
    }
    if (path === '/repositories/456')
      return route.fulfill({ json: { ...metadata, id: 456, name: 'empty' } });
    if (path === '/repos/example/empty/branches')
      return route.fulfill({ json: [] });
    throw new Error('Unexpected public read ' + path);
  });
  await page.goto(enter('123'));
  await started;
  await page.getByLabel('GitHub repository URL or ID').fill('456');
  await page.getByRole('button', { name: 'Explore', exact: true }).click();
  await expect(
    page.getByRole('heading', { name: 'No branches yet' }),
  ).toBeVisible();
  completeFirst();
  await expect(
    page.getByRole('heading', { name: 'example/empty' }),
  ).toBeVisible();
  await expect(
    page.getByRole('heading', { name: 'Explore a public repository' }),
  ).toBeHidden();
  await page
    .getByLabel('GitHub repository URL or ID')
    .fill('https://other.example/o/r');
  await page.getByRole('button', { name: 'Explore', exact: true }).click();
  await expect(page.getByRole('alert')).toContainText(
    'Enter a GitHub repository URL',
  );
  await expect(
    page.getByRole('heading', { name: 'example/empty' }),
  ).toHaveCount(0);
});

test('resubmitting the same branch retries failed reads and observes a moved tip', async ({
  page,
}) => {
  const previous = 'a'.repeat(40);
  let metadataReads = 0,
    branchReads = 0;
  await page.route('https://api.github.com/**', async (route) => {
    const path = new URL(route.request().url()).pathname;
    if (path === '/repos/example/demo') {
      if (++metadataReads === 1)
        return route.fulfill({ status: 404, json: {} });
      return route.fulfill({ json: metadata });
    }
    if (path === '/repos/example/demo/branches/main') {
      if (++branchReads === 1) return route.fulfill({ status: 429, json: {} });
      return route.fulfill({
        json: {
          name: 'main',
          commit: { sha: branchReads === 2 ? previous : head },
        },
      });
    }
    throw new Error('Unexpected public read ' + path);
  });
  const target = enter('https://github.com/example/demo/tree/main');
  await page.goto(target);
  const submit = page.getByRole('button', { name: 'Explore', exact: true });
  await expect(page.getByRole('alert')).toContainText('unavailable');
  await submit.click();
  await expect(page.getByRole('alert')).toContainText('rate limit');
  await submit.click();
  await expect(page.getByRole('link', { name: previous })).toBeVisible();
  await expect(page.getByLabel('Review target')).toHaveValue('branch');
  await submit.click();
  await expect(page.getByRole('link', { name: head })).toBeVisible();
  await expect(page.getByRole('link', { name: previous })).toHaveCount(0);
  expect([metadataReads, branchReads]).toEqual([4, 3]);
  await expect(page).toHaveURL(
    (url) =>
      url.pathname === '/repo/github.com/example/demo' &&
      url.searchParams.get('branch') === 'main',
  );
});

test('pull links enable the applicable review targets and refresh the PR observation', async ({
  page,
}) => {
  let title = 'Proposed update';
  await page.route('https://api.github.com/**', async (route) => {
    const path = new URL(route.request().url()).pathname;
    if (path === '/repos/example/demo')
      return route.fulfill({ json: metadata });
    if (path === '/repos/example/demo/pulls/4')
      return route.fulfill({
        json: {
          number: 4,
          title,
          state: 'open',
          merged_at: null,
          base: {
            ref: 'main',
            repo: { private: false, full_name: 'example/demo' },
          },
          head: { label: 'example:change', repo: { private: false } },
        },
      });
    throw new Error('Unexpected public read ' + path);
  });
  await page.goto(enter('https://github.com/example/demo/pull/4'));
  await expect(page.getByText(title, { exact: true })).toBeVisible();
  const mode = page.getByLabel('Review target');
  await expect(mode).toHaveValue('pull');
  await expect(mode.locator('option[value="branch"]')).toHaveCount(0);
  await mode.selectOption('commit');
  await expect(page.getByLabel('Commit SHA')).toBeVisible();
  title = 'Reviewed update';
  await page.getByRole('button', { name: 'Explore', exact: true }).click();
  await expect(page.getByText(title, { exact: true })).toBeVisible();
  await expect(mode).toHaveValue('pull');
  await expect(page.getByLabel('Pull request number')).toHaveValue('4');
});
