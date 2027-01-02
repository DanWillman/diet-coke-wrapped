import { expect, test, type Page } from '@playwright/test';

const year = new Date().getFullYear();

async function openStats(page: Page) {
  await page.goto('/');
  await expect(page.getByRole('button', { name: 'Something else…' })).toBeEnabled();
  await page.getByRole('tab', { name: 'Stats' }).click();
}

const story = (page: Page) => page.getByRole('dialog', { name: /Wrapped/ });
const kind = (page: Page) => page.locator('.wrapped .card').getAttribute('data-kind');

test.describe('with reduced motion', () => {
  test.use({ reducedMotion: 'reduce' });

  test('a sample Wrapped plays every card, hides places, and shares a PNG', async ({ page }) => {
    const sample = await (await page.request.get(`/api/wrapped/${year}?sample=full`)).json();
    const total = sample.cards.find((c: any) => c.kind === 'total').data.drinks as number;

    await openStats(page);
    await page.getByRole('button', { name: 'Full year' }).click();
    await expect(story(page)).toBeVisible();
    await expect(page.locator('.count')).toHaveText(`1 / ${sample.cards.length}`);
    await expect(story(page).getByText('SAMPLE DATA')).toBeVisible();

    // Reduced motion: the count is final as soon as the card shows.
    await page.keyboard.press('ArrowRight');
    expect(await kind(page)).toBe('total');
    await expect(story(page).getByText(total.toLocaleString('en-US'), { exact: true })).toBeVisible();

    // Tapping the left third goes back; the right side goes forward.
    const stage = page.locator('.stage');
    const box = (await stage.boundingBox())!;
    await stage.click({ position: { x: 10, y: box.height / 2 } });
    expect(await kind(page)).toBe('opening');
    await stage.click({ position: { x: box.width - 10, y: box.height / 2 } });
    expect(await kind(page)).toBe('total');

    // Places: the top spot shows, and disappears when hidden for sharing.
    for (let i = 0; i < 20 && (await kind(page)) !== 'places'; i++) await page.keyboard.press('ArrowRight');
    const top = sample.cards.find((c: any) => c.kind === 'places').data.top_places[0].name as string;
    await expect(story(page).getByText(top, { exact: true })).toBeVisible();
    await page.getByLabel('Hide places & cost').check();
    await expect(story(page).getByText(top, { exact: true })).toBeHidden();
    await expect(story(page).getByText('Hidden for sharing')).toBeVisible();

    // Every card in the sample is reachable, ending on the summary.
    for (let i = 0; i < 20; i++) await page.keyboard.press('ArrowRight');
    expect(await kind(page)).toBe('summary');
    await expect(page.locator('.count')).toHaveText(`${sample.cards.length} / ${sample.cards.length}`);

    // Share: without a share sheet (desktop Chromium) it downloads the prepared PNG.
    const share = page.getByRole('button', { name: 'Share' });
    await expect(share).toBeEnabled();
    const [download] = await Promise.all([page.waitForEvent('download'), share.click()]);
    expect(download.suggestedFilename()).toMatch(new RegExp(`^diet-coke-${year}-sample-\\d\\d-summary\\.png$`));
    const png = await (await download.createReadStream()).toArray();
    const bytes = Buffer.concat(png);
    expect(bytes.subarray(1, 4).toString()).toBe('PNG');
    expect(bytes.readUInt32BE(16)).toBe(1080); // width
    expect(bytes.readUInt32BE(20)).toBe(1920); // height

    await page.keyboard.press('Escape');
    await expect(story(page)).toBeHidden();
  });

  test('empty and one-drink samples tell a short story', async ({ page }) => {
    await openStats(page);
    await page.getByRole('button', { name: 'Empty' }).click();
    await expect(page.locator('.count')).toHaveText('1 / 2');
    await page.keyboard.press('ArrowRight');
    await expect(story(page).getByText('No drinks', { exact: true })).toBeVisible();
    await page.getByRole('button', { name: 'Close' }).click();

    await page.getByRole('button', { name: 'One drink' }).click();
    await expect(page.locator('.count')).toHaveText('1 / 6');
    await page.keyboard.press('ArrowRight');
    await expect(story(page).getByText('Diet Coke', { exact: true })).toBeVisible(); // singular
  });
});

test('the real Wrapped opens for this year, with no sample label', async ({ page }) => {
  await openStats(page);
  await page.getByRole('button', { name: new RegExp(`^Play ${year}`) }).click();
  await expect(story(page)).toBeVisible();
  expect(await kind(page)).toBe('opening');
  await expect(story(page).getByText('SAMPLE DATA')).toHaveCount(0);
  // Without reduced motion, numbers count up and land on the real value.
  const real = await (await page.request.get(`/api/wrapped/${year}`)).json();
  const total = real.cards.find((c: any) => c.kind === 'total');
  if (total) {
    await page.keyboard.press('ArrowRight');
    await expect(story(page).getByText(total.data.drinks.toLocaleString('en-US'), { exact: true })).toBeVisible();
  }
  await page.getByRole('button', { name: 'Close' }).click();
  await expect(story(page)).toBeHidden();
});
