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
  await page.route('**/v0/cockpit/github/installations', (route) =>
    route.fulfill({ json: { configured: false, installations: [] } }),
  );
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
    if (endpoint.startsWith('/search/'))
      return ok({ total_count: 1, incomplete_results: false });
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
        [
          { ...repo('demo', 'alex'), description: 'Primary demo repo' },
          { ...repo('forked-lib', 'alex'), fork: true },
          { ...repo('secret', 'alex'), private: true },
        ],
        {
          link: '<https://api.github.com/users/alex/repos?page=2>; rel="next"',
        },
      );
    }
    if (endpoint === '/orgs/open-tools/repos')
      return ok([repo('open-cli', 'open-tools')]);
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
    if (
      /^\/repos\/[^/]+\/[^/]+\/branches$/.test(endpoint) &&
      url.searchParams.get('per_page') === '1'
    )
      return ok([{ name: 'main', protected: true, commit: { sha: mainSHA } }]);
    unexpected.push(endpoint);
    return route.fulfill({ status: 404, json: {} });
  });
  await page.goto('/');
  await page.getByRole('button', { name: 'Repositories', exact: true }).click();
  await page.getByTestId('github-audit-link').click();
  await expect(
    page.getByRole('heading', { name: 'Repositories', exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole('button', { name: /^open-tools\b/ }),
  ).toBeVisible();
  await expect(
    page.getByRole('region', { name: 'alex repositories' }),
  ).toBeVisible();
  await expect(
    page.getByRole('region', { name: 'open-tools repositories' }),
  ).toBeVisible();
  await expect(
    page.getByRole('link', { name: 'demo', exact: true }),
  ).toHaveAttribute('href', '/repo/github.com/alex/demo');
  const other = page.getByRole('button', { name: /^open-tools\b/ });
  await expect(other).toHaveAttribute('aria-expanded', 'false');
  await other.click();
  await expect(
    page.getByRole('link', { name: 'demo', exact: true }),
  ).toBeHidden();
  await expect(page.getByRole('link', { name: 'open-cli' })).toBeVisible();
  await page.getByRole('button', { name: /^alex\b/ }).click();
  await expect(page.getByRole('link', { name: 'forked-lib' })).toBeVisible();
  await expect(page.getByRole('link', { name: 'secret' })).toHaveCount(0);
  await expect(
    page.getByRole('button', { name: /add to repositories/i }),
  ).toHaveCount(0);

  // Search and Hide forks filtering
  await page.getByRole('button', { name: 'Hide forks' }).click();
  await expect(page.getByRole('link', { name: 'forked-lib' })).toHaveCount(0);
  await page.getByLabel('Search repositories').fill('open-cli');
  await expect(page.getByRole('link', { name: 'open-cli' })).toBeVisible();
  await expect(
    page.getByRole('link', { name: 'demo', exact: true }),
  ).toHaveCount(0);
  await page.getByLabel('Search repositories').fill('');
  await page.getByRole('button', { name: 'Hide forks' }).click();

  // Paging scopes the directory to the expanded owner.
  await page.getByRole('button', { name: 'Next repositories' }).click();
  await expect(
    page.getByRole('link', { name: 'archive', exact: true }),
  ).toBeVisible();
  await page.getByRole('button', { name: 'Previous repositories' }).click();
  await page
    .getByRole('button', { name: /^Inspect branches for demo/ })
    .click();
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
    inspector.getByRole('link', { name: 'Open feature in SpecsCore Studio' }),
  ).toHaveAttribute('href', new RegExp(topicSHA + '$'));
  await inspector.getByText('Compare two code states', { exact: true }).click();
  const links = inspector.getByRole('navigation', {
    name: 'Repository review tools',
  });
  const studio = new URL(
    (await links
      .getByRole('link', { name: 'Open specification in SpecsCore Studio' })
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
  // Angular supplies these revision attributes to the locally bundled viewer.
  // Change the requested revision while the very first file is still reading.
  const input = viewer.locator('input[type=file]');
  await input.evaluate(async (element, originalHead) => {
    const picker = element as HTMLInputElement;
    const host = (picker.getRootNode() as ShadowRoot).host;
    const pending = new File([], 'pending-first.json');
    let complete = (text: string) => {
      void text;
    };
    pending.text = () =>
      new Promise((resolve) => {
        complete = resolve;
      });
    const files = new DataTransfer();
    files.items.add(pending);
    picker.files = files.files;
    picker.dispatchEvent(new Event('change'));
    host.setAttribute('head-ref', 'f'.repeat(40));
    complete(
      JSON.stringify({
        schemaVersion: 1,
        base: { ref: 'main' },
        head: { ref: originalHead },
        files: [{ status: 'modified', path: 'obsolete-first-result.ts' }],
        symbols: [],
        relationships: [],
        warnings: [],
      }),
    );
    // Allow the File.text continuation and ensuing rendering to finish.
    await new Promise((resolve) => requestAnimationFrame(resolve));
  }, topicSHA);
  await expect(viewer.getByText('obsolete-first-result.ts')).toHaveCount(0);
  await viewer.evaluate(
    (host, head) => host.setAttribute('head-ref', head),
    topicSHA,
  );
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
  await page.getByRole('button', { name: 'Grant organization access' }).click();
  await page.getByLabel('Filter by account').selectOption('members-only');
  await expect(
    page.getByRole('link', { name: 'public-org-tool', exact: true }),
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
  // The header is there first, and the end of a navigation closes its menu.
  await expect(page.getByRole('heading', { name: 'Overview' })).toBeVisible();
  await page.getByTestId('account-menu-button').click();
  await page.getByTestId('sign-out-button').click();
  await expect(page).toHaveURL(/\/login/);
  // A full reload initializes the E2E auth fixture again: navigate in this tab
  // through Angular's router by preserving the return URL on the login route.
  await page.evaluate(() => {
    window.history.pushState(null, '', '/login?returnUrl=%2Frepositories');
    window.dispatchEvent(new PopStateEvent('popstate'));
  });
  await expect(page).toHaveURL(/login\?returnUrl=%2Frepositories/);
  await page.getByRole('button', { name: 'Continue with GitHub' }).click();
  await expect(page).toHaveURL(/\/repositories$/);
  await expect(
    page.getByRole('heading', { name: /^alex Personal 0 repos$/ }),
  ).toBeVisible();
});

test('reviews a fork pull request, a whole-file reference, and the initial commit in place', async ({
  page,
}) => {
  const common = 'c'.repeat(40),
    removed = 'spec/features/retired/README.md',
    idea = 'spec/ideas/approval.md';
  const unexpected: string[] = [];
  let checks = 0;
  await page.route('https://api.github.com/**', async (route) => {
    const url = new URL(route.request().url()),
      path = url.pathname;
    const ok = (data: unknown) => route.fulfill({ json: data });
    if (
      route.request().method() !== 'GET' ||
      route.request().headers()['authorization']
    )
      unexpected.push(path);
    if (path.startsWith('/search/'))
      return ok({ total_count: 1, incomplete_results: false });
    if (path === '/user/583231') return ok({ login: 'alex', type: 'User' });
    if (path === '/users/alex/orgs') return ok([]);
    if (path === '/users/alex/repos') return ok([repo('demo', 'alex')]);
    if (path.endsWith('/branches'))
      return ok([branch('main', mainSHA), branch('topic', topicSHA)]);
    if (path.endsWith('/branches/main')) return ok(branch('main', mainSHA));
    if (path.endsWith('/branches/topic')) return ok(branch('topic', topicSHA));
    if (path === '/repos/alex/demo/pulls/4') {
      checks++;
      return ok({
        number: 4,
        changed_files: 2,
        base: { sha: mainSHA, repo: repo('demo', 'alex') },
        head: { sha: topicSHA, repo: repo('forked', 'dev') },
      });
    }
    const files = [
      {
        filename: 'src/user.ts',
        status: 'modified',
        patch: '@@ -40 +40 @@\n-return 1;\n+return 2;',
      },
      { filename: removed, status: 'removed' },
    ];
    if (path === '/repos/alex/demo/pulls/4/files') return ok(files);
    if (path.includes('/compare/'))
      return ok({
        ahead_by: 1,
        behind_by: 1,
        files,
        merge_base_commit: { sha: common },
      });
    if (path.endsWith('/commits/' + mainSHA))
      return ok({
        sha: mainSHA,
        parents: [],
        files: [{ filename: idea, status: 'added' }],
      });
    if (path.includes('/git/trees/')) {
      const paths = path.endsWith(common)
        ? [removed]
        : [featurePath, 'src/user.ts', idea];
      return ok({
        truncated: false,
        tree: paths.map((p) => ({
          type: 'blob',
          path: p,
          size: 123,
          sha: topicSHA,
        })),
      });
    }
    if (path.includes('/contents/')) {
      const content = path.endsWith('user.ts')
        ? '// specscore:implements feature/login#req:auth\nconst value = 2;'
        : '# Document';
      return ok({
        type: 'file',
        size: content.length,
        encoding: 'base64',
        content: Buffer.from(content).toString('base64'),
      });
    }
    unexpected.push(path);
    return route.fulfill({ status: 404, json: {} });
  });
  await page.goto('/');
  await page.getByRole('button', { name: 'Repositories', exact: true }).click();
  await page.getByTestId('github-audit-link').click();
  await page.getByRole('button', { name: 'Inspect branches for demo' }).click();
  const review = page.getByRole('region', { name: 'Relevant specs' });
  const target = review.getByLabel('Review target'),
    run = review.getByRole('button', { name: 'Find relevant specs' });
  await target.selectOption('pull');
  await review.getByLabel('Pull request number').fill('4');
  await run.click();
  const row = review.getByRole('listitem').filter({ hasText: featurePath });
  await expect(
    row.getByRole('link', { name: 'View pinned source' }),
  ).toHaveAttribute(
    'href',
    'https://github.com/dev/forked/blob/' + topicSHA + '/' + featurePath,
  );
  await expect(
    row.getByRole('link', { name: 'Open in Studio' }),
  ).toHaveAttribute('href', new RegExp(topicSHA + '$'));
  await expect(row.getByText('Evidence files')).toBeVisible();
  const evidence = row.getByRole('link', { name: 'src/user.ts' });
  const expectedEvidence =
    'https://github.com/dev/forked/blob/' + topicSHA + '/src/user.ts';
  await expect(evidence).toHaveAttribute('href', expectedEvidence);
  // Only serve the pinned fixture in the separate source tab.
  await page.context().route(expectedEvidence, (route) =>
    route.fulfill({
      contentType: 'text/plain',
      body: 'source at fixture revision',
    }),
  );
  const opened = page.waitForEvent('popup');
  await evidence.click();
  const sourceTab = await opened;
  await expect(sourceTab).toHaveURL(expectedEvidence);
  await sourceTab.close();
  await expect(
    review
      .getByRole('listitem')
      .filter({ hasText: removed })
      .getByRole('link', { name: 'View pinned source' }),
  ).toHaveAttribute(
    'href',
    'https://github.com/alex/demo/blob/' + common + '/' + removed,
  );
  expect(checks).toBe(2);
  await target.selectOption('commit');
  await review.getByLabel('Commit SHA').fill(mainSHA);
  await run.click();
  await expect(
    review.getByText('Initial commit · empty baseline'),
  ).toBeVisible();
  await expect(
    review.getByRole('link', { name: 'View pinned source' }),
  ).toHaveAttribute(
    'href',
    'https://github.com/alex/demo/blob/' + mainSHA + '/' + idea,
  );
  await expect(
    review.getByRole('link', { name: 'Open in Studio' }),
  ).toHaveCount(0);
  await target.selectOption('branch');
  await page.getByRole('button', { name: 'topic', exact: true }).click();
  await run.click();
  await expect(review.getByText('Merge base')).toBeVisible();
  await expect(
    review.getByRole('listitem').filter({ hasText: featurePath }),
  ).toBeVisible();
  // Changing target cancels a read in flight and clears the previous evidence.
  const slowSha = 'e'.repeat(40);
  let release = () => {
    /* assigned by the promise executor */
  };
  const hold = new Promise<void>((resolve) => {
    release = resolve;
  });
  await page.route('**/commits/' + slowSha + '?*', async (route) => {
    await hold;
    await route.fulfill({ json: { sha: slowSha, parents: [], files: [] } });
  });
  await target.selectOption('commit');
  await review.getByLabel('Commit SHA').fill(slowSha);
  const started = page.waitForRequest((request) =>
    request.url().includes('/commits/' + slowSha),
  );
  await run.click();
  await started;
  await expect(
    review.getByRole('button', { name: 'Cancel review' }),
  ).toBeVisible();
  await target.selectOption('pull');
  release();
  await expect(
    review.getByRole('button', { name: 'Cancel review' }),
  ).toHaveCount(0);
  await expect(review.getByText('Reviewed head')).toHaveCount(0);
  expect(unexpected).toEqual([]);
});
