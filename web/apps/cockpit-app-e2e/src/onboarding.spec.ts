import { expect, test } from '@playwright/test';

const productionURL =
  'http://127.0.0.1:' + (process.env['COCKPIT_LOGIN_TEST_PORT'] || 4215);

const mainSHA = 'a'.repeat(40);
const topicSHA = 'b'.repeat(40);

const SAMPLE_FILES_INGR = [
  '# INGR.io | files: $ID, content_hash, language, size:int, node_count:int, errors',
  '"internal/engine/graph.go"',
  '"hash1"',
  '"go"',
  '8420',
  '24',
  'null',
  '"web/tree.ts"',
  '"hash2"',
  '"typescript"',
  '2200',
  '9',
  'null',
].join('\n');

const SAMPLE_NODES_INGR = [
  '# INGR.io | nodes: $ID, kind, name, qualified_name, file_path, language, start_line:int, is_exported:bool',
  '"fn:1"',
  '"function"',
  '"BuildGraph"',
  '"engine.BuildGraph"',
  '"internal/engine/graph.go"',
  '"go"',
  '42',
  'true',
  '"fn:2"',
  '"function"',
  '"RenderTree"',
  '"ui.RenderTree"',
  '"web/tree.ts"',
  '"typescript"',
  '12',
  'true',
].join('\n');

const SAMPLE_SPECSCORE_YAML =
  'project:\n  id: codegrapher\n  name: CodeGrapher\n';

test('signed-out /onboarding shows privacy trust summary, zero-write guarantee, local bridge, and supports keyboard navigation', async ({
  page,
}) => {
  const pageErrors: string[] = [];
  const consoleErrors: string[] = [];
  const writeRequests: string[] = [];

  page.on('pageerror', (err) => pageErrors.push(String(err)));
  page.on('console', (msg) => {
    if (msg.type() === 'error') {
      consoleErrors.push(msg.text());
    }
  });
  await page.route('https://api.github.com/**', async (route) => {
    if (route.request().method() !== 'GET') {
      writeRequests.push(`${route.request().method()} ${route.request().url()}`);
    }
    await route.abort();
  });

  await page.goto(`${productionURL}/onboarding`);

  await expect(
    page.getByRole('heading', {
      name: 'Map your active repositories in under two minutes.',
    }),
  ).toBeVisible();

  const trustSummary = page.getByTestId('privacy-trust-summary');
  await expect(trustSummary).toBeVisible();
  await expect(trustSummary).toContainText('Private by default');
  await expect(trustSummary).toContainText('Read-only GitHub scan');
  await expect(trustSummary).toContainText('Zero repository writes');
  await expect(trustSummary).toContainText('zero prompt sync');

  await expect(
    page.getByRole('heading', { name: 'Connect with GitHub to start discovery' }),
  ).toBeVisible();
  await expect(
    page.getByRole('button', { name: 'Continue with GitHub' }),
  ).toBeVisible();

  const exploreLink = page.getByRole('link', {
    name: /Try public \/explore without login/,
  });
  await expect(exploreLink).toBeVisible();

  const bridge = page.getByTestId('local-bridge');
  await expect(bridge).toBeVisible();
  await expect(bridge).toContainText('$ wb cockpit connect');

  const connectLink = page.getByRole('link', {
    name: /Approve device connection/,
  });
  await expect(connectLink).toBeVisible();

  // Keyboard navigation across signed-out /onboarding actions.
  await exploreLink.focus();
  await expect(exploreLink).toBeFocused();
  await page.keyboard.press('Tab');
  await expect(connectLink).toBeFocused();
  await page.keyboard.press('Shift+Tab');
  await expect(exploreLink).toBeFocused();

  expect(writeRequests).toEqual([]);
  expect(consoleErrors).toEqual([]);
  expect(pageErrors).toEqual([]);
});

test('signed-in /onboarding scans read-only (zero writes) and renders interactive CodeGrapher SVG ego-graph', async ({
  page,
}) => {
  const pageErrors: string[] = [];
  const consoleErrors: string[] = [];
  const writeRequests: string[] = [];

  page.on('pageerror', (err) => pageErrors.push(String(err)));
  page.on('console', (msg) => {
    if (msg.type() === 'error') {
      consoleErrors.push(msg.text());
    }
  });

  const artifacts: Record<string, string> = {
    'specscore.yaml': SAMPLE_SPECSCORE_YAML,
    'codegraph/files/files.ingr': SAMPLE_FILES_INGR,
    'codegraph/nodes/nodes.ingr': SAMPLE_NODES_INGR,
  };

  await page.route('https://api.github.com/**', async (route) => {
    const req = route.request();
    const url = new URL(req.url());
    const endpoint = url.pathname;
    if (req.method() !== 'GET') {
      writeRequests.push(`${req.method()} ${endpoint}`);
    }

    const ok = (body: unknown) =>
      route.fulfill({
        json: body,
        headers: {
          'access-control-expose-headers': 'Link, X-RateLimit-Remaining',
        },
      });

    if (endpoint === '/user/583231') {
      return ok({ login: 'alex', type: 'User' });
    }
    if (endpoint === '/users/alex/orgs') {
      return ok([]);
    }
    if (endpoint === '/users/alex/repos') {
      return ok([
        {
          name: 'codegrapher',
          owner: { login: 'alex' },
          private: false,
          fork: false,
          archived: false,
          default_branch: 'main',
          pushed_at: '2026-03-10T12:00:00Z',
        },
      ]);
    }
    if (endpoint === '/repos/alex/codegrapher/branches') {
      return ok([
        { name: 'main', protected: true, commit: { sha: mainSHA } },
        { name: 'feat/egograph', protected: false, commit: { sha: topicSHA } },
      ]);
    }
    if (endpoint.startsWith('/repos/alex/codegrapher/git/trees/')) {
      return ok({
        tree: Object.keys(artifacts).map((path) => ({
          type: 'blob',
          path,
          sha: mainSHA,
        })),
        truncated: false,
      });
    }
    if (endpoint.startsWith('/repos/alex/codegrapher/contents/')) {
      const file = decodeURIComponent(
        endpoint.slice('/repos/alex/codegrapher/contents/'.length),
      );
      const text = artifacts[file];
      if (!text) {
        return route.fulfill({ status: 404, json: {} });
      }
      return ok({
        type: 'file',
        encoding: 'base64',
        size: Buffer.byteLength(text),
        content: Buffer.from(text).toString('base64'),
      });
    }
    return route.fulfill({ status: 404, json: {} });
  });

  await page.goto('/onboarding');

  await expect(page.getByTestId('privacy-trust-summary')).toContainText(
    'Zero repository writes',
  );
  await expect(page.getByTestId('fleet-stats')).toBeVisible();
  await expect(page.getByTestId('local-bridge')).toContainText(
    '$ wb cockpit connect',
  );

  const inspectBtn = page.getByTestId('codegrapher-inspect-btn');
  await expect(inspectBtn).toBeVisible();
  await inspectBtn.click();

  await expect(page.getByTestId('codegrapher-ego-graph')).toBeVisible();
  await expect(page.getByTestId('ego-graph-svg')).toBeVisible();
  await expect(page.getByTestId('ego-graph-hotspot')).toHaveCount(2);

  const graphHotspot = page.locator(
    '[data-testid="ego-graph-hotspot"][data-file-path="internal/engine/graph.go"]',
  );
  await graphHotspot.focus();
  await expect(page.getByTestId('ego-graph-callout')).toContainText(
    'internal/engine/graph.go',
  );
  await expect(page.getByTestId('codegrapher-symbols')).toContainText(
    'BuildGraph',
  );
  await expect(page.getByTestId('codegrapher-symbols')).not.toContainText(
    'RenderTree',
  );

  await page.keyboard.press('Enter');
  await expect(page.getByTestId('codegrapher-file-filter-badge')).toContainText(
    'internal/engine/graph.go',
  );

  await page.getByTestId('ego-graph-clear-btn').click();
  await expect(page.getByTestId('codegrapher-symbols')).toContainText(
    'RenderTree',
  );

  expect(writeRequests).toEqual([]);
  expect(consoleErrors).toEqual([]);
  expect(pageErrors).toEqual([]);
});
