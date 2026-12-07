import { expect, test } from '@playwright/test';

function luminance(color: string) {
  const values = color.match(/[\d.]+/g);
  if (!values || values.length !== 3)
    throw new Error('Expected an opaque RGB surface.');
  const channels = values.map((value) => {
    const n = Number(value) / 255;
    return n <= 0.04045 ? n / 12.92 : ((n + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * channels[0] + 0.7152 * channels[1] + 0.0722 * channels[2];
}

function contrast(text: string, background: string) {
  const a = luminance(text),
    b = luminance(background);
  return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
}

test('keeps native fields, cards and provider labels readable as the system theme changes', async ({
  page,
}) => {
  await page.goto('/login?returnUrl=%2Frepositories');
  await page.getByRole('button', { name: 'Appearance' }).click();
  await page
    .getByRole('group', { name: 'Color theme' })
    .getByRole('button', { name: 'System' })
    .click();
  await expect(
    page.getByRole('button', { name: 'Continue with GitHub' }),
  ).toBeVisible();
  await page.getByText('Other sign-in options', { exact: true }).click();
  await expect(
    page.getByText('Login with Google', { exact: true }),
  ).toBeVisible();
  await expect(page.locator('sneat-login-with-telegram')).toHaveCount(0);
  await expect(page.getByText(/log(?:in| in) with telegram/i)).toHaveCount(0);
  const email = page.locator('ion-input#email input:not(.cloned-input)');
  for (const scheme of ['light', 'dark'] as const) {
    await page.emulateMedia({ colorScheme: scheme });
    await expect(email).toHaveCSS('color-scheme', scheme);
    // Ionic animates the field surface when the system appearance changes.
    await expect(async () => {
      const colors = await page.locator('cockpit-login-page').evaluate((login) => {
        const field = login.querySelector('ion-input#email');
        const item = field
          ?.closest('ion-item')
          ?.shadowRoot?.querySelector('[part="native"]');
        const card = field?.closest('ion-card');
        const apple = Array.from(login.querySelectorAll('ion-label')).find(
          (label) => label.textContent?.trim() === 'Login with Apple',
        );
        if (!item || !card || !apple || !field)
          throw new Error('Missing production sign-in controls.');
        return {
          card: getComputedStyle(card).backgroundColor,
          field: getComputedStyle(item).backgroundColor,
          ink: getComputedStyle(field).color,
          provider: getComputedStyle(apple).color,
        };
      });
      expect(contrast(colors.ink, colors.field)).toBeGreaterThanOrEqual(4.5);
      expect(contrast(colors.provider, colors.field)).toBeGreaterThanOrEqual(
        4.5,
      );
      expect(luminance(colors.card) < 0.25).toBe(scheme === 'dark');
      expect(luminance(colors.field) < 0.25).toBe(scheme === 'dark');
    }).toPass({ timeout: 3000 });
    await email.focus();
    await page.keyboard.press('Tab');
    await page.keyboard.press('Shift+Tab');
    await expect(email).toBeFocused();
    await expect(page.locator('ion-item').filter({ has: email })).toHaveCSS(
      'outline-style',
      'solid',
    );
  }

  const input = page.locator('ion-input input[type=password]');
  expect((await input.boundingBox())?.width).toBeGreaterThan(85);
});

test('opens the existing-account sign-in options from GitHub recovery', async ({
  page,
}) => {
  await page.goto(
    '/login?returnUrl=%2Frepositories&method=other&githubRecovery=1',
  );
  await expect(
    page.getByText('Sign in with the method you used for your Sneat account.', {
      exact: false,
    }),
  ).toBeVisible();
  await expect(
    page.getByText('Login with Google', { exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole('button', { name: 'Continue with GitHub' }),
  ).toHaveCount(0);
});
