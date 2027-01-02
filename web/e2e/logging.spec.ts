import { expect, test, type Page } from '@playwright/test';

async function serverCount(page: Page): Promise<number> {
  const res = await page.request.get('/api/bootstrap?tz=UTC');
  return (await res.json()).counts.year;
}

async function todayCount(page: Page) {
  return page.getByLabel('Summary').locator('.big strong');
}

async function ready(page: Page) {
  await page.goto('/');
  await expect(page.getByLabel('Log a drink').getByRole('button', { name: /Can · Regular · Home/ })).toBeVisible();
  // Wait until the service worker controls the page, so offline launches work.
  await page.evaluate(async () => {
    await navigator.serviceWorker.ready;
    if (!navigator.serviceWorker.controller) {
      await new Promise((r) => navigator.serviceWorker.addEventListener('controllerchange', r, { once: true }));
    }
  });
}

test('one tap logs a drink, undo removes it', async ({ page }) => {
  await ready(page);
  const before = await serverCount(page);
  const tile = page.getByLabel('Log a drink').getByRole('button', { name: /Can · Regular · Home/ });
  await tile.click();
  await expect(page.getByRole('status').filter({ hasText: 'Logged' })).toBeVisible();
  await expect(await todayCount(page)).toHaveText('1');
  await expect.poll(() => serverCount(page)).toBe(before + 1);

  // An accidental double tap logs once.
  await page.waitForTimeout(1100);
  await tile.click();
  await tile.click();
  await expect(await todayCount(page)).toHaveText('2');
  await expect.poll(() => serverCount(page)).toBe(before + 2);

  await page.getByRole('button', { name: 'Undo' }).click();
  await expect(await todayCount(page)).toHaveText('1');
  await expect.poll(() => serverCount(page)).toBe(before + 1);
});

test('five drinks logged offline sync exactly once', async ({ page, context }) => {
  await ready(page);
  const before = await serverCount(page);
  await context.setOffline(true);
  await page.reload(); // the app shell must load from the service worker
  const tile = page.getByLabel('Log a drink').getByRole('button', { name: /Can · Regular · Home/ });
  await expect(tile).toBeVisible();
  for (let i = 0; i < 5; i++) {
    await tile.click();
    await page.waitForTimeout(1100); // beyond the double-tap guard
  }
  await expect(page.getByText('5 waiting to sync')).toBeVisible();
  await context.setOffline(false);
  await page.evaluate(() => dispatchEvent(new Event('online')));
  await expect(page.getByText(/waiting to sync/)).toBeHidden();
  expect(await serverCount(page)).toBe(before + 5);
  // Reopening and flushing again does not duplicate anything.
  await page.reload();
  await expect(tile).toBeVisible();
  await page.waitForTimeout(500);
  expect(await serverCount(page)).toBe(before + 5);
});

test('an expired session shows the sign-in banner and keeps the entry', async ({ page }) => {
  await ready(page);
  const before = await serverCount(page);
  // Simulate Cloudflare Access answering an expired session with 401.
  await page.route('**/api/**', (route) => route.fulfill({ status: 401, body: '' }));
  await page.getByLabel('Log a drink').getByRole('button', { name: /Can · Regular · Home/ }).click();
  await expect(page.getByRole('button', { name: /Sign in to sync/ })).toBeVisible();
  await expect(page.getByText('1 waiting to sync')).toBeVisible();

  // Signing in is a full navigation to /reauth, which must not come from the cache.
  await page.unroute('**/api/**');
  await page.getByRole('button', { name: /Sign in to sync/ }).click();
  await page.waitForURL((u) => u.pathname === '/');
  await expect(page.getByText(/waiting to sync/)).toBeHidden();
  await expect(page.getByRole('button', { name: /Sign in to sync/ })).toBeHidden();
  expect(await serverCount(page)).toBe(before + 1);
});
