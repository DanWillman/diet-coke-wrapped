import { expect, test, type Page } from '@playwright/test';

// 2025 belongs to this file alone, so other tests' drinks never change these numbers.
const seed = [
  { id: 'e3e30000-0000-4000-8000-000000000001', at: '2025-02-10T20:00:00Z', vessel: 1, variety: 1, location: 1, ml: 355 },
  { id: 'e3e30000-0000-4000-8000-000000000002', at: '2025-03-03T14:00:00Z', vessel: 1, variety: 1, location: 1, ml: 355 },
  { id: 'e3e30000-0000-4000-8000-000000000003', at: '2025-03-03T19:30:00Z', vessel: 7, variety: 1, location: 3, ml: 621, place: 'Pho House' },
  { id: 'e3e30000-0000-4000-8000-000000000004', at: '2025-03-04T15:00:00Z', vessel: 1, variety: 3, location: 2, ml: 355 },
];

async function open(page: Page) {
  await page.goto('/');
  await expect(page.getByRole('button', { name: 'Something else…' })).toBeEnabled();
  const ok = await page.evaluate(async (rows) => {
    for (const r of rows) {
      const res = await fetch(`/api/entries/${r.id}`, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json', 'X-Requested-With': 'dcw' },
        body: JSON.stringify({
          consumed_at: r.at, timezone: 'America/Chicago', time_known: true, vessel_id: r.vessel,
          variety_id: r.variety, location_id: r.location, volume_ml: r.ml, place: r.place ?? null, rev: 1,
        }),
      });
      if (!res.ok) return `${r.id}: ${res.status} ${await res.text()}`;
    }
    return 'ok';
  }, seed);
  expect(ok).toBe('ok');
}

test('stats for a past year', async ({ page }) => {
  await open(page);
  await page.getByRole('tab', { name: 'Stats' }).click();
  await page.getByRole('radio', { name: '2025' }).click();

  await expect(page.getByRole('heading', { name: 'Your 2025' })).toBeVisible();
  // The current year stays selectable even when it has no drinks yet.
  await expect(page.getByRole('radio', { name: String(new Date().getFullYear()) })).toBeVisible();
  const totals = page.getByLabel('Totals');
  await expect(totals).toContainText('4drinks');
  await expect(totals).toContainText('≈ 5 cans'); // 1686 ml
  const cards = page.getByLabel('Streaks and records');
  await expect(cards).toContainText('Longest streak2 daysMar 3 – Mar 4');
  await expect(cards).toContainText('Biggest day2 drinksMar 3');
  await expect(cards).not.toContainText('Current streak'); // a finished year has none
  await expect(page.getByLabel('Vessels')).toContainText(/12 oz can\s+3\s·\s75%/);
  await expect(page.getByLabel('Top places')).toContainText('Pho House');

  // Bars answer a tap, and switching to months keeps working.
  await page.getByRole('radio', { name: 'Month' }).click();
  await page.getByRole('button', { name: 'Mar 2025: 3' }).click();
  await expect(page.getByText('Mar 2025: 3 drinks')).toBeVisible();

  // The numbers are also available as a table.
  await page.getByRole('button', { name: 'Show numbers as tables' }).click();
  await expect(page.getByRole('table', { name: 'Drinks per month' })).toContainText('Feb1');
});

test('calendar navigation and filtering', async ({ page }) => {
  await open(page);
  await page.getByRole('tab', { name: 'History' }).click();
  const cal = page.getByLabel('Calendar');
  const next = page.getByRole('button', { name: 'Next month' });
  await expect(next).toBeDisabled(); // can't go past this month

  for (let i = 0; i < 48 && !(await cal.getByRole('heading').textContent())?.startsWith('Mar 2025'); i++) {
    await page.getByRole('button', { name: 'Previous month' }).click();
  }
  await expect(cal.getByRole('heading')).toHaveText('Mar 2025 · 3 drinks');

  // Tap a day: only that day's drinks are listed.
  const day = page.getByRole('button', { name: 'Mon, Mar 3, 2025: 2 drinks' });
  await day.click();
  await expect(day).toHaveAttribute('aria-pressed', 'true');
  await expect(page.getByRole('heading', { name: /Mon, Mar 3, 2025/ })).toBeVisible();
  await expect(page.locator('.history li')).toHaveCount(2);

  // Filter within the day, then drop the day filter.
  await page.getByRole('button', { name: 'Filter' }).click();
  await page.getByRole('combobox', { name: 'Location' }).selectOption({ label: 'Restaurant' });
  await expect(page.locator('.history li')).toHaveCount(1);
  await expect(page.locator('.history li')).toContainText('Pho House');
  await page.getByRole('button', { name: /Mon, Mar 3, 2025 ✕/ }).click();
  await page.getByRole('combobox', { name: 'Location' }).selectOption({ label: 'Any' });
  await page.getByPlaceholder('Search places and notes').fill('pho');
  await expect(page.locator('.history li')).toHaveCount(1);
  await page.getByRole('button', { name: 'Clear' }).click();
  await expect(page.getByPlaceholder('Search places and notes')).toHaveValue('');

  // Edits work from History too.
  await page.getByRole('button', { name: 'Filter •' }).or(page.getByRole('button', { name: 'Filter' })).first().click();
  await day.click();
  await page.locator('.history li').filter({ hasText: 'Pho House' }).getByRole('button').first().click();
  await expect(page.getByRole('dialog')).toBeVisible();
});
