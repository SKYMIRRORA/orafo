import { expect, test } from '@playwright/test';
import { prepare } from './help-test-fixtures';

test('a new delivered interface prompts without reloading the current page', async ({ page }) => {
 let release = 'a'.repeat(64);
 let reads = 0;
 await page.route('**/__orafo/frontend-delivery', route => { reads++; return route.fulfill({ json: { format: 1, release } }); });
 const { ledger } = await prepare(page, { savedDraft: '' });
 await expect.poll(() => reads).toBeGreaterThan(0);
 const identity = await page.evaluate(() => (window as Window & { __helpEntryPageIdentity: string }).__helpEntryPageIdentity);
 release = 'b'.repeat(64);
 await page.evaluate(() => window.dispatchEvent(new Event('focus')));
 const notice = page.getByRole('status', { name: '界面更新' });
 await expect(notice).toBeVisible();
 await expect(notice.getByRole('button', { name: '刷新界面', exact: true })).toBeVisible();
 expect(await page.evaluate(() => (window as Window & { __helpEntryPageIdentity: string }).__helpEntryPageIdentity)).toBe(identity);
 await notice.getByRole('button', { name: '稍后刷新', exact: true }).click();
 await expect(notice).toBeHidden();
 await page.evaluate(() => window.dispatchEvent(new Event('focus')));
 await expect(notice).toBeHidden();
 expect(ledger.writes).toEqual([]);
 expect(ledger.pageErrors).toEqual([]);
});

test('personal menu opens the current account and support destinations and fits narrow screens', async ({ page }) => {
 const { ledger } = await prepare(page, { savedDraft: '' });
 await page.setViewportSize({ width: 1440, height: 900 });
 await page.getByRole('button', { name: '打开个人中心', exact: true }).click();
 const panel = page.getByLabel('个人中心菜单', { exact: true });
 await expect(panel.getByRole('navigation', { name: '个人中心功能' })).toBeVisible();
 await expect(panel.getByRole('button', { name: '个人中心', exact: true })).toBeVisible();
 await expect(panel.getByRole('button', { name: /AI 水印设置/ })).toBeDisabled();
 await expect(panel.getByRole('button', { name: /ORAFO Plugin/ })).toBeDisabled();
 await panel.getByRole('button', { name: '个人中心', exact: true }).click();
 await expect(page).toHaveURL(/#account$/);
 const account = page.getByRole('main', { name: '个人中心', exact: true });
 await expect(account.getByRole('heading', { name: '个人中心', exact: true })).toBeVisible();
 await expect(account.getByRole('region', { name: '账户资料' })).toBeVisible();
 await account.getByRole('button', { name: '工作室设置', exact: true }).click();
 await expect(page.locator('.account-settings:visible')).toBeVisible();
 await page.keyboard.press('Escape');
 for (const width of [390, 320]) {
  await page.setViewportSize({ width, height: 844 });
  await page.getByRole('button', { name: '打开个人中心', exact: true }).click();
  await expect(panel).toBeVisible();
  await expect(panel.locator('.personal-identity')).toBeInViewport();
  const bounds = await panel.boundingBox();
  expect(bounds).not.toBeNull();
  expect(bounds!.x).toBeGreaterThanOrEqual(0);
  expect(bounds!.x + bounds!.width).toBeLessThanOrEqual(width);
  expect(await panel.evaluate(element => element.scrollWidth <= element.clientWidth + 1)).toBe(true);
  await panel.getByRole('button', { name: '退出登录', exact: true }).scrollIntoViewIfNeeded();
  await expect(panel.getByRole('button', { name: '退出登录', exact: true })).toBeInViewport();
  await page.keyboard.press('Escape');
 }
 await page.setViewportSize({ width: 1440, height: 900 });
 await page.getByRole('button', { name: '打开个人中心', exact: true }).click();
 await panel.getByRole('button', { name: '消息', exact: true }).click();
 await expect(page).toHaveURL(/#messages$/);
 await page.getByRole('button', { name: '打开个人中心', exact: true }).click();
 await panel.getByRole('button', { name: '帮助与反馈', exact: true }).click();
 await expect(page.getByRole('dialog', { name: '帮助中心', exact: true })).toBeVisible();
 expect(ledger.writes).toEqual([]);
 expect(ledger.pageErrors).toEqual([]);
 expect(ledger.unhandled).toEqual([]);
});

test('creative activity exposes a read gap and retries without creating a new task', async ({ page }) => {
 const { ledger } = await prepare(page, { savedDraft: '' });
 await page.waitForLoadState('networkidle');
 let reads = 0;
 let failReads = true;
 await page.route('**/api/v1/projects/page?**', route => {
  const url = new URL(route.request().url());
  if (url.searchParams.get('limit') !== '24') return route.fallback();
  reads++;
  return failReads
   ? route.fulfill({ status: 503, json: { code: 'read_unavailable', message: '隔离夹具：动态项目列表读取失败' } })
   : route.fulfill({ json: { projects: [], nextCursor: null } });
 });
 await page.getByRole('button', { name: '打开个人中心', exact: true }).click();
 await page.getByLabel('个人中心菜单', { exact: true }).getByRole('button', { name: '创作动态', exact: true }).click();
 const activity = page.locator('.activity-notices:visible');
 await expect(activity.locator('.activity-feedback.is-note')).toContainText('参数执行暂时没有读出来');
 await expect(activity.getByRole('heading', { name: '暂未读到制作记录', exact: true })).toBeVisible();
 failReads = false;
 await activity.getByRole('button', { name: '重新读取', exact: true }).click();
 await expect(activity.getByRole('heading', { name: '还没有制作动态', exact: true })).toBeVisible();
 await expect(activity.locator('.activity-feedback')).toHaveCount(0);
 expect(reads).toBeGreaterThanOrEqual(2);
 expect(ledger.writes).toEqual([]);
 expect(ledger.pageErrors).toEqual([]);
 expect(ledger.unhandled).toEqual([]);
});
