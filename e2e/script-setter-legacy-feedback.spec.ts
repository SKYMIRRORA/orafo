import { expect, test, type Page } from '@playwright/test';
const dialog = (page: Page) => page.getByRole('dialog', { name: '剧本设定器', exact: true });
async function prepare(page: Page) {
  const writes: string[] = [], unknown: string[] = [], errors: string[] = [];
  page.on('pageerror', error => errors.push(error.message));
  const origin = new URL(test.info().project.use.baseURL as string).origin;
  await page.route('**/*', route => {
    const request = route.request(), url = new URL(request.url()), pathname = url.pathname;
    if (request.method() !== 'GET') {
      writes.push(request.method() + ' ' + pathname);
      return route.fulfill({ status: 405, json: { code: 'fixture_write_blocked' } });
    }
    if (url.origin !== origin) {
      unknown.push(request.method() + ' ' + url.origin + pathname);
      return route.abort('blockedbyclient');
    }
    if (pathname === '/api/v1/runtime/capabilities') return route.fulfill({ json: { models: [], capabilities: [] } });
    if (pathname === '/api' || pathname.startsWith('/api/')) {
      unknown.push(request.method() + ' ' + pathname);
      return route.fulfill({ status: 503, json: { code: 'unexpected_fixture_request' } });
    }
    return route.continue();
  });
  await page.goto('/'); await expect(dialog(page)).toBeVisible();
  return () => { expect(writes).toEqual([]); expect(unknown).toEqual([]); expect(errors).toEqual([]); };
}
test('busy is visible immediately and duplicate confirmation cannot invoke the callback again', async ({ page }) => {
  const strict = await prepare(page);
  await dialog(page).getByRole('button', { name: '确认', exact: true }).click();
  await expect.poll(() => page.evaluate(() => window.legacySetterFixture.calls.length)).toBe(1);
  await expect(dialog(page).getByRole('status')).toContainText('正在处理本次写作');
  await expect(dialog(page).getByRole('button', { name: '正在处理', exact: true })).toBeDisabled();
  await page.keyboard.press('Enter'); expect(await page.evaluate(() => window.legacySetterFixture.calls.length)).toBe(1); strict();
});
test('an async rejection is visible inside the same modal and preserves selected keywords and authored text', async ({ page }) => {
  const strict = await prepare(page);
  await dialog(page).getByRole('button', { name: '仙侠', exact: true }).click();
  await dialog(page).getByRole('textbox', { name: '补充故事', exact: true }).fill('原稿只保留这一句。');
  await dialog(page).getByRole('button', { name: '确认', exact: true }).click();
  await expect.poll(() => page.evaluate(() => window.legacySetterFixture.calls.length)).toBe(1);
  await page.evaluate(() => window.legacySetterFixture.reject());
  await expect(dialog(page).getByRole('alert')).toHaveText('当前文字通道暂未就绪，设定仍保留。');
  await expect(dialog(page).getByRole('textbox', { name: '补充故事', exact: true })).toHaveValue('原稿只保留这一句。');
  await expect(dialog(page).getByRole('button', { name: '仙侠', exact: true })).toHaveAttribute('aria-pressed', 'true');
  await expect(dialog(page).getByRole('button', { name: '确认', exact: true })).toBeEnabled();
  expect(await page.evaluate(() => window.legacySetterFixture.calls.length)).toBe(1); strict();
});
test('invalid local settings show an alert with zero callbacks, and editing clears the error without losing the choice', async ({ page }) => {
  const strict = await prepare(page);
  await dialog(page).locator('.script-setter-chip').filter({ hasText: '画风' }).click();
  await dialog(page).getByRole('button', { name: '自定义', exact: true }).click();
  await page.keyboard.press('Escape');
  await dialog(page).getByRole('button', { name: '确认', exact: true }).click();
  await expect(dialog(page).getByRole('alert')).toHaveText('选了其他或自定义，再补一句');
  expect(await page.evaluate(() => window.legacySetterFixture.calls.length)).toBe(0);
  await expect(dialog(page).locator('.script-setter-chip').filter({ hasText: '画风' })).toContainText('自定义');
  await dialog(page).getByRole('textbox', { name: '补充故事', exact: true }).fill('雨夜里的红灯');
  await expect(dialog(page).getByRole('alert')).toHaveCount(0);
  await dialog(page).getByRole('button', { name: '确认', exact: true }).click();
  await expect.poll(() => page.evaluate(() => window.legacySetterFixture.calls.length)).toBe(1); strict();
});
test('cancel and explicit reopen retain the selection and never send', async ({ page }) => {
  const strict = await prepare(page);
  await dialog(page).getByRole('button', { name: '仙侠', exact: true }).click();
  await dialog(page).getByRole('textbox', { name: '补充故事', exact: true }).fill('取消后保留。');
  await dialog(page).getByRole('button', { name: '取消', exact: true }).click(); await expect(dialog(page)).toHaveCount(0);
  await page.evaluate(() => window.legacySetterFixture.reopen());
  await expect(dialog(page).getByRole('textbox', { name: '补充故事', exact: true })).toHaveValue('取消后保留。');
  await expect(dialog(page).getByRole('button', { name: '仙侠', exact: true })).toHaveAttribute('aria-pressed', 'true');
  expect(await page.evaluate(() => window.legacySetterFixture.calls.length)).toBe(0); strict();
});

for (const width of [390, 320]) test(`feedback and confirmation remain reachable at ${width}px`, async ({ page }) => {
  await page.setViewportSize({ width, height: 844 });
  const strict = await prepare(page);
  await dialog(page).getByRole('button', { name: '确认', exact: true }).click();
  await expect.poll(() => page.evaluate(() => window.legacySetterFixture.calls.length)).toBe(1);
  await page.evaluate(() => window.legacySetterFixture.reject());
  const alert = dialog(page).getByRole('alert');
  await alert.scrollIntoViewIfNeeded(); await expect(alert).toBeInViewport();
  await expect(alert).toHaveText('当前文字通道暂未就绪，设定仍保留。');
  const confirm = dialog(page).getByRole('button', { name: '确认', exact: true });
  await confirm.scrollIntoViewIfNeeded(); await expect(confirm).toBeInViewport(); await expect(confirm).toBeEnabled();
  expect(await page.evaluate(() => window.legacySetterFixture.calls.length)).toBe(1); strict();
});
