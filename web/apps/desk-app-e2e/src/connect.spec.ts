import { expect, test } from '@playwright/test';

const SAMPLE_GRANT = {
  machine: {
    id: '0123456789abcdef0123456789abcdef',
    name: 'workstation-01',
  },
  wb_version: '0.211.0',
  os: 'linux',
  arch: 'amd64',
  detail: 'repositories',
  detail_description:
    'Sends repository status and aggregate counts while withholding task names, worktree names, and non-default branch names.',
  started_at: new Date(Date.now() - 20_000).toISOString(),
  expires_at: new Date(Date.now() + 300_000).toISOString(),
  personal_space_id: 'personal-e2e',
  eligible_spaces: [
    {
      space_id: 'team-platform',
      space_type: 'team',
      title: 'Platform Team',
      role: 'contributor',
      require_share_confirmation: false,
      requested_level: 'full',
      preselected_level: 'repositories',
      selected: true,
    },
  ],
};

test('connect approval page: approve, deny, and expired-code journeys', async ({
  page,
}) => {
  const pageErrors: string[] = [];
  page.on('pageerror', (err) => pageErrors.push(String(err)));

  const decidePayloads: Array<Record<string, unknown>> = [];
  const authHeaders: string[] = [];

  await page.route('**/v0/desk/connect/grant**', async (route) => {
    const url = new URL(route.request().url());
    const userCode = url.searchParams.get('user_code');
    const auth = route.request().headers()['authorization'] ?? '';
    authHeaders.push(auth);

    if (userCode === 'XXXX-ZZZZ') {
      await route.fulfill({
        status: 404,
        contentType: 'application/json',
        body: JSON.stringify({ error: 'unknown_code' }),
      });
      return;
    }

    await route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify(SAMPLE_GRANT),
    });
  });

  await page.route('**/v0/desk/connect/decide', async (route) => {
    const payload = route.request().postDataJSON() as Record<string, unknown>;
    decidePayloads.push(payload);
    const approve = Boolean(payload['approve']);
    await route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify(
        approve
          ? {
              status: 'approved',
              personal_space_id: 'personal-e2e',
              shares: [
                {
                  space_id: 'team-platform',
                  level: 'repositories',
                  state: 'active',
                },
              ],
            }
          : { status: 'denied' },
      ),
    });
  });

  // 1. Signed-in home page loads and links to /connect
  await page.goto('/');
  await expect(page.getByText('Connected machines appear here')).toBeVisible();
  await expect(page.getByText('wb desk connect')).toBeVisible();

  // 2. Approve journey via /connect?code=BCDF-GHJK
  await page.goto('/connect?code=BCDF-GHJK');
  await expect(page.getByTestId('grant-machine-name')).toHaveText(
    'workstation-01',
  );
  await expect(page.getByTestId('grant-machine-id')).toContainText(
    '0123456789abcdef0123456789abcdef',
  );
  await expect(page.getByTestId('grant-wb-version')).toContainText('0.211.0');
  await expect(page.getByTestId('grant-platform')).toContainText(
    'linux / amd64',
  );
  await expect(page.getByTestId('grant-detail-level')).toContainText(
    'repositories',
  );
  await expect(page.getByTestId('grant-detail-description')).toContainText(
    'withholding task names',
  );
  await expect(page.getByTestId('grant-countdown')).toBeVisible();
  await expect(page.getByTestId('personal-space-checkbox')).toBeDisabled();

  await page.getByTestId('approve-button').click();
  await expect(page.getByTestId('approved-message')).toHaveText(
    'Machine connected; return to your terminal',
  );
  expect(decidePayloads[0]).toEqual({
    user_code: 'BCDF-GHJK',
    approve: true,
    shares: [{ space_id: 'team-platform', level: 'repositories' }],
  });

  // 3. Deny journey via /connect?code=LMNP-QRST
  await page.goto('/connect?code=LMNP-QRST');
  await expect(page.getByTestId('grant-machine-name')).toHaveText(
    'workstation-01',
  );
  await page.getByTestId('deny-button').click();
  await expect(page.getByTestId('denied-message')).toContainText(
    'Connection request denied',
  );
  expect(decidePayloads[1]).toEqual({
    user_code: 'LMNP-QRST',
    approve: false,
  });

  // 4. Expired / unknown / used code journey via /connect?code=XXXX-ZZZZ
  await page.goto('/connect?code=XXXX-ZZZZ');
  await expect(page.getByTestId('unknown-code-message')).toContainText(
    'This code is invalid, expired, or has already been used.',
  );

  // 5. Sign out from the header
  await page.getByTestId('sign-out-button').click();
  await expect(page).toHaveURL(/\/login$/);
  await expect(page.getByTestId('signed-out-message')).toBeVisible();

  // Verify Bearer token was attached by SneatApiService via the e2e stub bridge
  expect(authHeaders.every((h) => h === 'Bearer e2e-stub-firebase-token')).toBe(
    true,
  );
  expect(pageErrors).toEqual([]);
});
