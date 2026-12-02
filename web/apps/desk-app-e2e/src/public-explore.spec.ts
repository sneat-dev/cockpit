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
