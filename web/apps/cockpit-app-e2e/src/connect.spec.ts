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

  await page.route('**/v0/cockpit/connect/grant**', async (route) => {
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

  await page.route('**/v0/cockpit/connect/decide', async (route) => {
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
  await expect(page.getByRole('heading', { name: 'My machines' })).toBeVisible();
  await page.getByTestId('home-connect-link').click();
  await expect(page.getByText('wb cockpit connect', { exact: true })).toBeVisible();
  await expect(page.getByText('Using an older Workbench release?', { exact: false })).toHaveCount(0);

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
  await expect(page.getByTestId('approved-message')).toBeFocused();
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
  await expect(page.getByTestId('denied-message')).toBeFocused();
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
  await page.getByTestId('account-menu-button').click();
  await page.getByTestId('sign-out-button').click();
  await expect(page).toHaveURL(/\/login$/);
  await expect(page.getByTestId('signed-out-message')).toBeVisible();

  // Verify Bearer token was attached by CockpitConnectApiService via the e2e stub bridge
  expect(authHeaders.every((h) => h === 'Bearer e2e-stub-firebase-token')).toBe(
    true,
  );
  expect(pageErrors).toEqual([]);
});

test('401 signs out to /login keeping returnUrl and shows error state instead of looping after fresh sign-in', async ({
  page,
}) => {
  const pageErrors: string[] = [];
  page.on('pageerror', (err) => pageErrors.push(String(err)));

  let grantRequests = 0;
  await page.route('**/v0/cockpit/connect/grant**', async (route) => {
    grantRequests++;
    await route.fulfill({
      status: 401,
      contentType: 'application/json',
      body: JSON.stringify({ error: 'unauthorized' }),
    });
  });

  // 1. Visiting /connect?code=BCDF-GHJK while authenticated hits 401 ->
  //    signs out BEFORE navigating to /login and preserves returnUrl.
  await page.goto('/connect?code=BCDF-GHJK');
  await expect(page).toHaveURL(/\/login\?returnUrl=%2Fconnect%3Fcode%3DBCDF-GHJK$/);
  await expect(page.getByTestId('signed-out-message')).toBeVisible();

  const requestsBeforeReauth = grantRequests;

  // 2. Simulate completing a fresh sign-in on /login.
  await page.evaluate(() => {
    (window as unknown as { __cockpitE2eSignIn?: () => void }).__cockpitE2eSignIn?.();
  });

  // 3. Returns to /connect?code=BCDF-GHJK, hits 401 again, and stops at the
  //    verification error state instead of looping back to /login.
  await expect(page).toHaveURL(/\/connect\?code=BCDF-GHJK$/);
  await expect(page.getByTestId('auth-error-message')).toContainText(
    'Sneat Cockpit could not verify your sign-in',
  );
  await expect(page.getByTestId('auth-error-sign-in-button')).toBeVisible();
  expect(grantRequests).toBeGreaterThan(requestsBeforeReauth);

  // Confirm no automatic redirect loop happens.
  await expect(page).toHaveURL(/\/connect\?code=BCDF-GHJK$/);

  // 4. Clicking "Sign in again" explicitly signs out and navigates to /login
  //    with the returnUrl preserved.
  await page.getByTestId('auth-error-sign-in-button').click();
  await expect(page).toHaveURL(/\/login\?returnUrl=%2Fconnect%3Fcode%3DBCDF-GHJK$/);
  await expect(
    page.getByTestId('signed-out-message').last(),
  ).toBeVisible();
  expect(pageErrors).toEqual([]);
});
