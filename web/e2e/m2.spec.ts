import { expect, test, type Page } from '@playwright/test';

async function entries(page: Page, from = '2026-01-01', to = '2027-12-31') {
  const res = await page.request.get(`/api/entries?from=${from}&to=${to}`);
  return (await res.json()).entries as any[];
}

async function open(page: Page) {
  await page.goto('/');
  await expect(page.getByRole('button', { name: 'Something else…' })).toBeEnabled();
}

function isoDaysAgo(n: number) {
  const d = new Date(Date.now() - n * 86_400_000);
  return d.toLocaleDateString('en-CA');
}

test('log a drink at a picked past time, then edit its time', async ({ page }) => {
  await open(page);
  const before = (await entries(page)).length;
  const day = isoDaysAgo(3);

  await page.getByRole('button', { name: 'Something else…' }).click();
  await page.getByRole('radio', { name: 'Pick…' }).click();
  await page.getByLabel('Date', { exact: true }).fill(day);
  await page.getByLabel('Time', { exact: true }).fill('21:45');
  await page.getByRole('radio', { name: 'Fountain' }).click();
  await page.getByRole('radio', { name: 'Large' }).click();
  await page.getByRole('radio', { name: 'Fast food' }).click();
  await page.getByPlaceholder('Place name (optional)').fill("Sonic");
  await page.getByRole('button', { name: 'Log it' }).click();

  await expect.poll(async () => (await entries(page)).length).toBe(before + 1);
  let e = (await entries(page)).find((x) => x.place === 'Sonic');
  expect(e.local_date).toBe(day);
  expect(e.local_minute).toBe(21 * 60 + 45);
  expect(e.volume_ml).toBe(887);

  // It shows under its own day, and tapping it opens the editor.
  await page.getByRole('button', { name: /9:45 PM, Large fountain/ }).click();
  await expect(page.getByRole('heading', { name: 'Edit drink' })).toBeVisible();
  await page.getByLabel('Time', { exact: true }).fill('08:05');
  await page.getByRole('button', { name: 'Save changes' }).click();
  await expect.poll(async () => (await entries(page)).find((x) => x.id === e.id).local_minute).toBe(8 * 60 + 5);
  e = (await entries(page)).find((x) => x.id === e.id);
  expect(e.local_date).toBe(day);
  expect(e.place).toBe('Sonic');
});

test('time unknown backfill and delete with undo', async ({ page }) => {
  await open(page);
  const day = isoDaysAgo(5);
  await page.getByRole('button', { name: 'Something else…' }).click();
  await page.getByRole('radio', { name: 'Pick…' }).click();
  await page.getByLabel('Date', { exact: true }).fill(day);
  await page.getByLabel('Time unknown').check();
  await page.getByRole('button', { name: 'Log it' }).click();
  await expect.poll(async () => (await entries(page, day, day)).length).toBe(1);
  const [e] = await entries(page, day, day);
  expect(e.time_known).toBe(false);
  expect(e.local_minute).toBeNull();

  await page.getByRole('button', { name: /^—,/ }).first().click();
  await page.getByRole('button', { name: 'Delete this drink' }).click();
  await expect.poll(async () => (await entries(page, day, day)).length).toBe(0);
  await page.getByRole('button', { name: 'Undo' }).click();
  await expect.poll(async () => (await entries(page, day, day)).length).toBe(1);
});

test('refuses a future time', async ({ page }) => {
  await open(page);
  await page.getByRole('button', { name: 'Something else…' }).click();
  await page.getByRole('radio', { name: 'Pick…' }).click();
  await page.getByLabel('Time', { exact: true }).fill('23:59');
  await page.getByLabel('Date', { exact: true }).fill(new Date(Date.now() + 86_400_000 * 2).toLocaleDateString('en-CA'));
  await page.getByRole('button', { name: 'Log it' }).click();
  await expect(page.getByRole('alert')).toContainText(/hasn't happened/);
});

test('save as preset adds a tile; rating chip on the toast updates the entry', async ({ page }) => {
  await open(page);
  await page.getByRole('button', { name: 'Something else…' }).click();
  await page.getByRole('radio', { name: '20 oz bottle' }).click();
  await page.getByRole('radio', { name: 'Work', exact: true }).click();
  await page.getByLabel('Save as preset').check();
  await page.getByPlaceholder(/20 oz bottle/).fill('Work bottle');
  await page.getByRole('button', { name: 'Log it' }).click();
  await expect(page.getByRole('button', { name: /Work bottle/ })).toBeVisible();

  await page.getByRole('button', { name: 'Rate 4' }).click();
  await expect.poll(async () => (await entries(page)).some((x) => x.rating === 4 && x.volume_ml === 591)).toBe(true);
});

test('import previews, then imports once', async ({ page }) => {
  await open(page);
  const csv = 'date,time,vessel,variety,location,place,note\n2026-06-10,12:30,12 oz can,Regular,Home,,imported one\n2026-06-11,,20 oz bottle,Cherry,Car,,\n2026-06-11,99:00,12 oz can,Regular,Home,,\n';
  await page.getByRole('button', { name: 'Settings' }).click();
  await page.getByRole('radio', { name: 'Data' }).click();
  await page.locator('textarea').fill(csv);
  await page.getByRole('button', { name: 'Preview' }).click();
  await expect(page.getByText(/2 new/)).toBeVisible();
  await expect(page.getByText(/Line 4:/)).toBeVisible();
  await page.getByRole('button', { name: 'Import 2 drinks' }).click();
  await expect(page.getByText('Imported 2.')).toBeVisible();
  expect((await entries(page, '2026-06-10', '2026-06-11')).length).toBe(2);
  // Same paste again: nothing new.
  await page.getByRole('button', { name: 'Preview' }).click();
  await expect(page.getByText(/0 new · 2 already imported/)).toBeVisible();
});

test('swipe left deletes; long-press a tile opens it for adjusting', async ({ page }) => {
  await open(page);
  const tile = page.getByLabel('Log a drink').getByRole('button', { name: /Can · Regular · Home/ });
  const today = new Date().toLocaleDateString('en-CA');
  const count = async () => (await entries(page, today, today)).length;
  const start = await count();
  await tile.click();
  // Wait until the new drink is saved and drawn before swiping.
  await expect(page.getByRole('status').filter({ hasText: 'Logged' })).toBeVisible();
  await expect.poll(count).toBe(start + 1);
  await expect(page.locator('.list .dot')).toHaveCount(0);
  const before = start + 1;

  // Real touch events (as on the phone), not a mouse drag.
  const row = page.getByLabel('Drinks').getByRole('button', { name: /Tap to edit/ }).first();
  const box = (await row.boundingBox())!;
  const cdp = await page.context().newCDPSession(page);
  const y = box.y + box.height / 2;
  const at = (x: number) => [{ x, y, id: 1 }];
  await cdp.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: at(box.x + box.width - 20) });
  for (let i = 1; i <= 12; i++) {
    await cdp.send('Input.dispatchTouchEvent', { type: 'touchMove', touchPoints: at(box.x + box.width - 20 - i * 18) });
  }
  await cdp.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
  await expect(page.getByText(/^Deleted/)).toBeVisible();
  await expect.poll(count).toBe(before - 1);

  // Long-press: hold 600 ms, the adjust sheet opens and nothing is logged yet.
  const tb = (await tile.boundingBox())!;
  await page.mouse.move(tb.x + 20, tb.y + 20);
  await page.mouse.down();
  await page.waitForTimeout(650);
  await page.mouse.up();
  await expect(page.getByRole('heading', { name: /Adjust: Can · Regular · Home/ })).toBeVisible();
  await page.waitForTimeout(300);
  expect(await count()).toBe(before - 1);
  await page.getByRole('button', { name: 'Cancel' }).click();
});
