import { test, expect } from '@playwright/test';
import { readFile } from 'node:fs/promises';
import { createHash } from 'node:crypto';

const spaces = [
  { id: 'mine', role: 'owner', personal: true, title: 'Me' },
  { id: 'team', role: 'spectator', personal: false, title: 'Product team' },
];
const source = { org: 'acme', repo: 'pilot', repositoryId: '41' };
const config = 'repository: acme/docs\npath: specscore.yaml\n';
const files = {
  'portfolio/projects/$records/docs.yaml': config,
  'portfolio/projects/$records/core.yaml':
    'repository: alex/demo\npath: specscore.yaml',
  'portfolio/projects/$records/api.yaml':
    'repository: acme/api\npath: specscore.yaml\nrepositories: [ALEX/demo]',
};

test.beforeEach(async ({ page }) => {
  await page.route('**/v0/cockpit/spaces', (route) =>
    route.fulfill({ json: { spaces } }),
  );
});

test('all views can choose and initialize a repository and stay on the selected view', async ({
  page,
}) => {
  let connected = false;
  const selections: unknown[] = [];
  await page.route('**/v0/cockpit/github/repositories', (r) =>
    r.fulfill({ json: { repositories: [{ full_name: 'acme/pilot' }] } }),
  );
  await page.route('**/v0/cockpit/portfolio', (route) => {
    const req = route.request().postDataJSON();
    if (req.action === 'select') {
      selections.push({ org: req.org, repo: req.repo });
      connected = true;
    }
    return route.fulfill({
      json: {
        spaceId: req.spaceId,
        ...(connected ? { source, revision: 'a'.repeat(40), files } : {}),
      },
    });
  });
  await page.goto('/portfolio');
  const button = (name: string) =>
    page.getByRole('button', { name, exact: true });
  for (const name of ['Discover', 'Flow', 'Grow', 'Renewals', 'Develop']) {
    await button(name).click();
    await expect(button('Choose existing repository')).toBeVisible();
    await expect(button('Create new repository')).toBeVisible();
  }
  await button('Create new repository').click();
  await expect(
    page.getByRole('link', { name: /Create on GitHub/ }),
  ).toHaveAttribute('href', 'https://github.com/new');
  await page.getByLabel('Repository name or URL').fill('acme/new');
  await expect(
    page.getByRole('link', { name: /Add starter file/ }),
  ).toHaveAttribute(
    'href',
    /acme\/new\/new\/main\?filename=portfolio%2Ffocus.yaml/,
  );
  expect(connected).toBeFalsy();
  await button('Choose existing repository').click();
  await page.getByLabel('GitHub App repositories').selectOption('acme/pilot');
  await button('Use for this Space').click();
  await expect(button('Develop')).toHaveAttribute('aria-pressed', 'true');
  await expect(
    page.getByText('acme/docs', { exact: true }).first(),
  ).toBeVisible();
  expect(selections).toEqual([{ org: 'acme', repo: 'pilot' }]);
  await button('Change repository').click();
  await expect(button('Create new repository')).toBeVisible();
  await page
    .getByRole('combobox', { name: 'Space', exact: true })
    .selectOption('team');
  await expect(button('Change repository')).toHaveCount(0);
  await expect(button('Develop')).toHaveAttribute('aria-pressed', 'true');
});

test('directory and owner views show project links, propose a reviewed link and reload after merge', async ({
  page,
}) => {
  const reads: string[] = [];
  let merged = false;
  const demo = {
    name: 'demo',
    owner: { login: 'alex' },
    private: false,
    archived: false,
    fork: false,
    default_branch: 'main',
    pushed_at: null,
  };
  await page.route('https://api.github.com/**', (r) => {
    const path = new URL(r.request().url()).pathname;
    return r.fulfill({
      json:
        path === '/user/583231'
          ? { login: 'alex', type: 'User' }
          : path === '/users/alex/repos'
            ? [demo, { ...demo, name: 'other' }]
            : [],
    });
  });
  await page.route('**/v0/cockpit/portfolio', (route) => {
    const req = route.request().postDataJSON();
    expect(req.action).toBe('open');
    reads.push(req.spaceId);
    return route.fulfill({
      json: {
        spaceId: req.spaceId,
        ...(req.spaceId === 'team'
          ? {}
          : {
              source,
              revision: 'a'.repeat(40),
              files: merged
                ? {
                    ...files,
                    'portfolio/projects/$records/docs.yaml':
                      config + 'repositories: [alex/demo]',
                  }
                : files,
            }),
      },
    });
  });
  await page.goto('/repositories');
  const row = page
    .locator('.repo-row')
    .filter({ has: page.getByRole('link', { name: 'demo', exact: true }) });
  await expect(row.locator('.project-label')).toHaveCount(2);
  expect(reads).toEqual(['mine']);
  await row.getByRole('button', { name: /Repository actions/ }).click();
  await expect(page.getByRole('dialog')).toHaveCount(0);
  const pane = page.getByRole('complementary', { name: 'Repository actions' });
  await pane.getByText('Assign to a project').click();
  await expect(pane.getByRole('radio', { name: /acme\/api/ })).toBeDisabled();
  await pane.getByRole('radio', { name: /acme\/docs/ }).check();
  const [file] = await Promise.all([
    page.waitForEvent('download'),
    pane.getByText('Download assignment for Git review').click(),
  ]);
  expect(JSON.parse(await readFile(await file.path(), 'utf8'))).toEqual({
    kind: 'Project',
    key: 'docs',
    githubId: '583231',
    repository: 'acme/pilot',
    repositoryId: '41',
    linkedRepository: 'alex/demo',
    expected: createHash('sha256').update(config).digest('hex'),
  });
  await expect(pane.getByText(/takes effect after merge/)).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(row.locator('.project-label')).toHaveCount(2);
  merged = true;
  await page.getByRole('button', { name: 'Refresh projects' }).click();
  await expect(row.locator('.project-label')).toHaveCount(3);
  await page.getByRole('button', { name: /^alex/ }).first().click();
  await expect(row.locator('.project-label')).toHaveCount(3);
  await page.setViewportSize({ width: 390, height: 840 });
  await row.click({ button: 'right' });
  await expect(pane.getByText('Assign to a project')).toBeVisible();
  await pane.getByText('Assign to a project').click();
  await expect(pane.getByRole('radio', { name: /acme\/docs/ })).toBeDisabled();
  expect(
    await pane.evaluate((el) => el.clientWidth >= el.scrollWidth),
  ).toBeTruthy();
  await page.keyboard.press('Escape');
  await page.getByLabel('Portfolio Space').selectOption('team');
  await expect(row.locator('.project-label')).toHaveCount(0);
  await expect(page.getByText('Connect a portfolio repository')).toBeVisible();
  expect(reads).toEqual(['mine', 'mine', 'team']);
  await page.getByText('Connect a portfolio repository').click();
  await expect(
    page.getByRole('combobox', { name: 'Space', exact: true }),
  ).toHaveValue('team');
  await expect(page.getByText(/Ask a Space owner/)).toBeVisible();
});
