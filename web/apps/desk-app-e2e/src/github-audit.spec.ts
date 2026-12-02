import { expect, test } from '@playwright/test';

const mainSHA = 'a'.repeat(40);
const topicSHA = 'b'.repeat(40);
const repo = (name: string, owner: string) => ({
  name,
  owner: { login: owner },
  private: false,
  fork: false,
  archived: false,
  default_branch: 'main',
  pushed_at: '2026-03-10T12:00:00Z',
});
const featurePath = 'spec/features/login/README.md';
const graphPath = 'codegraph/files/files.ingr';
const schemaPath = 'catalog/.collection/definition.yaml';
const recordsFile = 'catalog/items.json';
const artifacts: Record<string, string> = {
  [featurePath]: '# Account access\n\n### AC: public-account-repositories\n',
  [graphPath]:
    '# INGR.io | files: $ID, content_hash, language, size:int, node_count:int, errors\n"src/view.ts"\n"test-hash"\n"typescript"\n124\n4\nnull\n# 1 record\n',
  [schemaPath]:
    'record_file:\n  type: map[$record_id]map[$field_name]any\n  format: json\n  name: items.json\n',
  [recordsFile]: '{"item-1":{"status":"released"}}',
};

const branch = (name: string, sha: string) => ({
  name,
  protected: name === 'main',
  commit: { sha },
});

test('GitHub-linked user audits public branches and switches organization without a machine', async ({
  page,
}) => {
  const unexpected: string[] = [];
  const organizationHeaders: string[] = [];
  let compareAttempts = 0;
  await page.route('https://api.github.com/**', async (route) => {
    const req = route.request(),
      url = new URL(req.url());
    const endpoint = url.pathname;
    const token = req.headers()['authorization'];
    if (req.method() !== 'GET' || (endpoint !== '/user/orgs' && token))
      unexpected.push(endpoint);
    const ok = (body: unknown, headers?: Record<string, string>) =>
      route.fulfill({
        json: body,
        headers: {
          'access-control-expose-headers': 'Link, X-RateLimit-Remaining',
          ...headers,
        },
      });
    if (endpoint === '/user/583231') return ok({ login: 'alex', type: 'User' });
    if (endpoint === '/users/alex/orgs') return ok([{ login: 'open-tools' }]);
    if (endpoint === '/user/orgs') {
      organizationHeaders.push(token);
      return ok([{ login: 'members-only' }]);
    }
    if (endpoint === '/users/alex/repos') {
      if (url.searchParams.get('page') === '2')
        return ok([repo('archive', 'alex')]);
      return ok(
        [repo('demo', 'alex'), { ...repo('secret', 'alex'), private: true }],
        {
          link: '<https://api.github.com/users/alex/repos?page=2>; rel="next"',
        },
      );
    }
    if (endpoint === '/orgs/members-only/repos')
      return ok([repo('public-org-tool', 'members-only')]);
    if (endpoint === '/repos/alex/demo/branches')
      return ok([branch('main', mainSHA), branch('feature/preview', topicSHA)]);
    if (endpoint === '/repos/alex/demo/branches/main')
      return ok(branch('main', mainSHA));
    if (endpoint === '/repos/alex/demo/compare/' + mainSHA + '...' + topicSHA) {
      if (++compareAttempts === 1)
        return route.fulfill({
          status: 403,
          headers: {
            'x-ratelimit-remaining': '0',
            'access-control-expose-headers': 'X-RateLimit-Remaining',
          },
          json: {},
        });
      return ok({ ahead_by: 2, behind_by: 1 });
    }
    if (endpoint.startsWith('/repos/alex/demo/git/trees/'))
      return ok({
        tree: [...Object.keys(artifacts), '.ingitdb/root-collections.yaml'].map(
          (path) => ({ type: 'blob', path, sha: topicSHA }),
        ),
        truncated: false,
      });
    if (endpoint.startsWith('/repos/alex/demo/contents/')) {
      const file = decodeURIComponent(
        endpoint.slice('/repos/alex/demo/contents/'.length),
      );
      const ref = url.searchParams.get('ref');
      const text =
        ref === mainSHA && file === recordsFile
          ? '{"item-1":{"status":"draft"}}'
          : artifacts[file];
      if (!text || (ref !== mainSHA && ref !== topicSHA))
        throw new Error('Unrecognized fixture artifact or commit');
      return ok({
        type: 'file',
        encoding: 'base64',
        size: Buffer.byteLength(text),
        content: Buffer.from(text).toString('base64'),
      });
    }
    if (endpoint.startsWith('/repos/alex/demo/git/commits/'))
      return ok({ parents: [] });
    unexpected.push(endpoint);
    return route.fulfill({ status: 404, json: {} });
  });
  await page.goto('/');
  await page.getByTestId('github-audit-link').click();
  await expect(
    page.getByRole('heading', { name: 'GitHub repository audit' }),
  ).toBeVisible();
  await expect(page.getByRole('button', { name: 'open-tools' })).toBeVisible();
  await expect(page.getByRole('button', { name: 'secret' })).toHaveCount(0);
  await page.getByRole('button', { name: 'Next repositories' }).click();
  await expect(
    page.getByRole('button', { name: 'archive', exact: true }),
  ).toBeVisible();
  await page.getByRole('button', { name: 'Previous repositories' }).click();
  await page.getByRole('button', { name: 'demo', exact: true }).click();
  await page
    .getByRole('button', { name: 'feature/preview', exact: true })
    .click();
  await expect(page.getByRole('alert')).toContainText('rate limit');
  await page.getByRole('button', { name: 'Retry comparison' }).click();
  await expect(page.getByText('2 ahead · 1 behind')).toBeVisible();
  await expect(page.getByText(/Squashed or cherry-picked/)).toBeVisible();
  const inspector = page.getByRole('region', { name: 'Repository artifacts' });
  await inspector.getByRole('button', { name: 'Inspect repository' }).click();
  const kind = inspector.getByLabel('Artifact type');
  await kind.selectOption('spec');
  await inspector.getByRole('button', { name: 'Read artifact' }).click();
  await expect(
    inspector.getByText('public-account-repositories'),
  ).toBeVisible();
  await expect(
    inspector.getByRole('link', { name: 'Open feature in SpecScore Studio' }),
  ).toHaveAttribute('href', new RegExp(topicSHA + '$'));
  await inspector.getByText('Compare two code states', { exact: true }).click();
  const links = inspector.getByRole('navigation', {
    name: 'Repository review tools',
  });
  const studio = new URL(
    (await links
      .getByRole('link', { name: 'Open specification in SpecScore Studio' })
      .getAttribute('href')) ?? '',
  );
  expect(studio.origin + studio.pathname).toBe(
    'https://specscore.studio/app/github.com/alex/demo/spec/features/login',
  );
  expect(studio.searchParams.get('ref')).toBe(topicSHA);
  expect(Object.fromEntries(new URLSearchParams(studio.hash.slice(1)))).toEqual(
    { page: 'comparison', base: mainSHA, head: topicSHA },
  );
  const graphLink = new URL(
    (await links
      .getByRole('link', { name: 'Compare revisions in CodeGrapher' })
      .getAttribute('href')) ?? '',
  );
  expect(graphLink.origin + graphLink.pathname).toBe(
    'https://codegrapher.dev/compare/',
  );
  expect(Object.fromEntries(graphLink.searchParams)).toEqual({
    repository: 'github.com/alex/demo',
    base: mainSHA,
    head: topicSHA,
  });
  const viewer = inspector.locator('codegrapher-comparison');
  await expect(
    viewer.getByRole('heading', { name: 'Code comparison' }),
  ).toBeVisible();
  await viewer.locator('input[type=file]').setInputFiles({
    name: 'comparison.json',
    mimeType: 'application/json',
    buffer: Buffer.from(
      JSON.stringify({
        schemaVersion: 1,
        base: { ref: 'main', commit: mainSHA },
        head: { ref: 'feature/preview', commit: topicSHA },
        files: [{ status: 'modified', path: 'src/branch-picker.ts' }],
        symbols: [],
        relationships: [],
        warnings: [],
      }),
    ),
  });
  await expect(viewer.getByText('src/branch-picker.ts')).toBeVisible();
  await kind.selectOption('graph');
  await inspector.getByRole('button', { name: 'Read artifact' }).click();
  await expect(inspector.getByText('src/view.ts')).toBeVisible();
  await expect(
    inspector.getByRole('link', {
      name: 'Open published repository in CodeGrapher',
    }),
  ).toHaveAttribute('href', 'https://codegrapher.dev/github.com/alex/demo');
  await kind.selectOption('table');
  await inspector.getByRole('button', { name: 'Read artifact' }).click();
  await expect(
    inspector.getByRole('heading', { name: 'Record changes' }),
  ).toBeVisible();
  const diff = inspector.getByRole('table').last();
  await expect(diff.getByText('item-1')).toBeVisible();
  await expect(diff.getByText('"draft"')).toBeVisible();
  await expect(diff.getByText('"released"')).toBeVisible();
  await page.getByRole('button', { name: 'main', exact: true }).click();
  await expect(
    page.getByText('The default branch contains this branch tip.'),
  ).toBeVisible();
  await inspector.getByRole('button', { name: 'Inspect repository' }).click();
  await expect(
    inspector.getByText('No baseline commit is available for this comparison.'),
  ).toBeVisible();
  await expect(inspector.locator('codegrapher-comparison')).toHaveCount(0);
  await expect(inspector.locator('specscore-review-links')).toHaveCount(0);
  await page
    .getByRole('button', { name: 'Authorize organization access' })
    .click();
  await page.getByRole('button', { name: 'members-only', exact: true }).click();
  await expect(
    page.getByRole('button', { name: 'public-org-tool', exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole('heading', { name: 'Branches in demo' }),
  ).toHaveCount(0);
  expect(new Set(organizationHeaders)).toEqual(
    new Set(['Bearer e2e-org-membership-fixture']),
  );
  expect(unexpected).toEqual([]);
});

test('restores the requested audit after Sneat sign-in', async ({ page }) => {
  await page.route('https://api.github.com/**', async (route) =>
    route.fulfill({
      json:
        new URL(route.request().url()).pathname === '/user/583231'
          ? { login: 'alex', type: 'User' }
          : [],
    }),
  );
  await page.goto('/');
  await page.getByTestId('sign-out-button').click();
  await expect(page).toHaveURL(/\/login/);
  // A full reload initializes the E2E auth fixture again: navigate in this tab
  // through Angular's router by preserving the return URL on the login route.
  await page.evaluate(() => {
    window.history.pushState(null, '', '/github');
    window.dispatchEvent(new PopStateEvent('popstate'));
  });
  await expect(page).toHaveURL(/login\?returnUrl=%2Fgithub/);
  await expect(
    page.getByText('Choose GitHub to explore your repositories and branches.'),
  ).toBeVisible();
  await page.evaluate(() =>
    (window as Window & { __deskE2eSignIn(): void }).__deskE2eSignIn(),
  );
  await expect(page).toHaveURL(/\/github$/);
  await expect(
    page.getByRole('heading', { name: 'alex repositories' }),
  ).toBeVisible();
});
