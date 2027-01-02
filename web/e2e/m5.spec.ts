import { expect, test, type Page } from '@playwright/test';

async function reminders(page: Page) {
  return (await (await page.request.get('/api/reminders')).json()).reminders as any[];
}

test.describe('notifications allowed', () => {
test('add, edit, switch off and delete several reminders', async ({ page }) => {
  // Headless Chromium always reports notifications as denied; act like a phone that allowed them.
  await page.addInitScript(() => Object.defineProperty(Notification, 'permission', { get: () => 'granted' }));
  await page.goto('/');
  await expect(page.getByRole('button', { name: 'Something else…' })).toBeEnabled();
  await page.getByRole('button', { name: 'Settings' }).click();
  await page.getByRole('radio', { name: 'Reminders' }).click();

  // This browser supports push, so it offers to turn notifications on.
  await expect(page.getByRole('button', { name: 'Turn on notifications' })).toBeVisible();

  // First reminder: weekdays at 2:30 PM, only if nothing is logged yet.
  await page.getByRole('button', { name: '+ Add reminder' }).click();
  const editor = page.getByRole('region', { name: 'New reminder' });
  await editor.getByLabel('Title', { exact: true }).fill('Afternoon pick-me-up');
  await editor.getByLabel('Time', { exact: true }).fill('14:30');
  await editor.getByRole('button', { name: 'Weekdays' }).click();
  await editor.getByLabel("Only if I haven't logged one today").check();
  await editor.getByRole('button', { name: 'Save' }).click();

  // Second: every day at 8 PM, only if fewer than 3.
  await page.getByRole('button', { name: '+ Add reminder' }).click();
  await editor.getByLabel('Title', { exact: true }).fill('Evening check');
  await editor.getByLabel('Message', { exact: true }).fill('Still room for one?');
  await editor.getByLabel('Time', { exact: true }).fill('20:00');
  await editor.getByLabel("Only if I've logged fewer than").check();
  await editor.getByRole('button', { name: 'More' }).click();
  await editor.getByRole('button', { name: 'More' }).click();
  await editor.getByRole('button', { name: 'Save' }).click();

  const list = page.getByRole('list', { name: 'Reminders' });
  await expect(list.getByRole('listitem')).toHaveCount(2);
  await expect(list.getByRole('listitem').nth(0)).toContainText(/2:30 PM\s+Afternoon pick-me-up\s+Weekdays · only if nothing logged yet/);
  await expect(list.getByRole('listitem').nth(1)).toContainText(/8:00 PM\s+Evening check\s+Every day · only if fewer than 3 logged/);
  let rs = await reminders(page);
  expect(rs.map((r) => [r.minute, r.days, r.condition, r.threshold, r.message])).toEqual([
    [870, 62, 'none_today', 1, ''],
    [1200, 127, 'below', 3, 'Still room for one?'],
  ]);
  expect(rs[0].timezone).toBeTruthy();

  // Switch the first off from the list.
  await page.getByRole('switch', { name: 'Afternoon pick-me-up on' }).click({ force: true });
  await expect.poll(async () => (await reminders(page))[0].enabled).toBe(false);

  // Edit the second: weekends only, custom days.
  await page.getByRole('button', { name: /Edit Evening check/ }).click();
  const edit = page.getByRole('region', { name: 'Edit reminder' });
  await edit.getByRole('button', { name: 'Weekends' }).click();
  await edit.getByRole('button', { name: 'Wednesday' }).click();
  await edit.getByRole('button', { name: 'Save' }).click();
  await expect(list.getByRole('listitem').nth(1)).toContainText('Sun, Wed, Sat');

  // A day must be picked.
  await page.getByRole('button', { name: /Edit Evening check/ }).click();
  for (const d of ['Sunday', 'Wednesday', 'Saturday']) await edit.getByRole('button', { name: d }).click();
  await edit.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByText('Pick at least one day.')).toBeVisible();
  await edit.getByRole('button', { name: 'Cancel' }).click();

  // Delete both (the test database is shared).
  for (const name of ['Afternoon pick-me-up', 'Evening check']) {
    await page.getByRole('button', { name: new RegExp(`Edit ${name}`) }).click();
    await page.getByRole('region', { name: 'Edit reminder' }).getByRole('button', { name: 'Delete' }).click();
  }
  await expect(list.getByRole('listitem')).toHaveCount(0);
  rs = await reminders(page);
  expect(rs).toHaveLength(0);
});
});

test('blocked notifications explain how to allow them', async ({ page }) => {
  await page.goto('/');
  await expect(page.getByRole('button', { name: 'Something else…' })).toBeEnabled();
  await page.getByRole('button', { name: 'Settings' }).click();
  await page.getByRole('radio', { name: 'Reminders' }).click();
  await expect(page.getByText(/Notifications are blocked for this app/)).toBeVisible();
  await expect(page.getByRole('button', { name: '+ Add reminder' })).toBeVisible(); // reminders can still be set up
});
