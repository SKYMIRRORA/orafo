import { expect, test, type Locator, type Page } from '@playwright/test';
import { prepare } from './help-test-fixtures';

async function fits(page: Page, surface: Locator) {
 await expect(surface).toBeVisible();
 expect(await surface.evaluate(element => element.scrollWidth <= element.clientWidth + 1)).toBe(true);
 expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
}

test('account and storage cards retain real counters, scoped file pagination and narrow layouts', async ({ page }) => {
 const { ledger, session, snapshot } = await prepare(page, { savedDraft: '' });
 const mib = 1024 * 1024;
 await page.route('**/api/v1/billing', route => route.request().method() === 'GET' ? route.fulfill({ json: {
  plans: [{ id: 'yuhua', name: '羽化', credits: 2400000, monthFen: 264000, yearFen: 3024000 }], paymentReady: false,
  balance: 2380706, subscriptionCredits: 2300000, topupCredits: 80000, allowanceCredits: 706, orders: [],
  subscription: { tier: 'yuhua', cycle: 'year', monthlyCredits: 2400000, startsAt: '2026-10-01T00:00:00Z', endsAt: '2027-10-01T00:00:00Z' },
  capacity: { storageUsedBytes: 20 * mib, storageReservedBytes: 30 * mib, storageBytesEffective: 100 * mib, storageBytes: 100 * mib, memberCount: 1, members: 3, tokenCount: 0, tokens: 2, generationConcurrent: 2 },
 } }) : route.fallback());
 const names = ['这是一份需要保留完整名称的工作室已登记原始素材文件.png', '另一份来自归档项目的原件.png'];
 await page.route('**/api/v1/storage/files?**', route => {
  const next = new URL(route.request().url()).searchParams.get('cursor') === 'second';
  ledger.reads.push(new URL(route.request().url()).pathname + new URL(route.request().url()).search);
  return route.fulfill({ json: { scope: { workspaceId: session.workspace.id, includesArchived: true },
   items: [{ id: next ? '11111111-1111-4111-8111-111111111112' : '11111111-1111-4111-8111-111111111111', name: names[next ? 1 : 0], mimeType: 'image/png', size: mib, projectId: snapshot.project.id, projectName: '原工程', projectStatus: next ? 'archived' : 'active', createdAt: '2026-10-27T00:00:00Z' }],
   nextCursor: next ? '' : 'second', summary: { usedBytes: 20 * mib, reservedBytes: 30 * mib, limitBytes: 100 * mib, fileCount: 2, asOf: '2026-10-27T00:00:00Z' }, filtered: { count: 2, bytes: 2 * mib }, coverage: { complete: true, pageSnapshotOnly: true },
  } });
 });
 await page.getByRole('button', { name: '打开个人中心', exact: true }).click();
 await page.getByLabel('个人中心菜单', { exact: true }).getByRole('button', { name: '个人中心', exact: true }).click();
 const account = page.getByRole('main', { name: '个人中心', exact: true });
 await expect(account).toHaveClass(/account-card-surface/);
 await expect(account.getByText('羽化会员', { exact: true })).toBeVisible();
 await expect(account.locator('.account-resource-membership')).toHaveClass(/account-surface-hero/);
 for (const [action, tab] of [['充值', '积分加油包'], ['订阅与订单', '订阅与订单']]) {
  await account.getByRole('button', { name: action, exact: true }).click();
  const billing = page.getByRole('dialog', { name: '会员与积分中心', exact: true });
  await expect(billing.getByRole('navigation', { name: '会员中心导航' }).getByRole('button', { name: tab, exact: true })).toHaveAttribute('aria-pressed', 'true');
  await page.keyboard.press('Escape');
 }
 for (const width of [1440, 390, 320]) { await page.setViewportSize({ width, height: 900 }); await fits(page, account); }
 await account.getByRole('button', { name: /管理空间/ }).click();
 const storage = page.locator('.storage-space');
 await expect(storage).toHaveClass(/account-card-surface/);
 await expect(storage.getByText(names[0], { exact: true })).toBeVisible();
 await storage.getByRole('button', { name: /加载更多/ }).click();
 await expect(storage.getByText(names[1], { exact: true })).toBeVisible();
 expect(ledger.reads.some(path => path.includes('cursor=second'))).toBe(true);
 for (const width of [1440, 390, 320]) {
  await page.setViewportSize({ width, height: 900 }); await fits(page, storage);
  if (await storage.locator('.legacy-storage-files').count()) {
   const quota = await storage.getByRole('region', { name: '存储概况', exact: true }).boundingBox();
   const files = await storage.locator('.legacy-storage-files').boundingBox();
   expect(quota).not.toBeNull(); expect(files).not.toBeNull();
   expect(files!.y - (quota!.y + quota!.height)).toBeGreaterThanOrEqual(16);
  }
 }
 expect(ledger.writes).toEqual([]);
 expect(ledger.pageErrors).toEqual([]);
 expect(ledger.unhandled).toEqual([]);
});

test('message, help and studio cards preserve reading and their existing destinations', async ({ page }) => {
 const { ledger, session } = await prepare(page, { savedDraft: '' });
 await page.route('**/api/v1/assets/trash?**', route => route.request().method() === 'GET' ? route.fulfill({ json: { items: [], nextCursor: '', workspaceId: session.workspace.id, retainsOriginals: true, releasesQuota: false } }) : route.fallback());
 await page.getByRole('button', { name: '消息', exact: true }).first().click();
 const messages = page.locator('.platform-messages');
 await expect(messages).toHaveClass(/account-card-surface/);
 for (const width of [1440, 390, 320]) { await page.setViewportSize({ width, height: 900 }); await fits(page, messages); }
 await page.setViewportSize({ width: 1440, height: 900 });
 await page.getByRole('button', { name: '帮助', exact: true }).click();
 const help = page.getByRole('dialog', { name: '帮助中心', exact: true });
 await expect(help).toBeVisible();
 if (await help.locator('.legacy-help-center').count()) {
  await expect.poll(async () => (await help.boundingBox())?.width ?? 0).toBeGreaterThanOrEqual(900);
  await expect.poll(async () => (await help.locator('.legacy-help-layout article').boundingBox())?.width ?? 0).toBeGreaterThanOrEqual(500);
  await help.getByRole('textbox', { name: '搜索使用指南', exact: true }).fill('保存');
  await expect(help.getByRole('heading', { name: '保存与重新打开', exact: true })).toBeVisible();
 } else {
  await help.getByRole('button', { name: '搜索帮助', exact: true }).click();
  await page.getByRole('combobox', { name: '搜索帮助', exact: true }).fill('画布');
  await expect(page.getByRole('listbox', { name: '搜索结果', exact: true })).toBeVisible();
  await page.getByRole('button', { name: '关闭搜索', exact: true }).click();
 }
 for (const width of [1440, 390, 320]) { await page.setViewportSize({ width, height: 900 }); await fits(page, help); }
 await page.keyboard.press('Escape');
 await page.setViewportSize({ width: 1440, height: 900 });
 await page.getByRole('button', { name: '打开个人中心', exact: true }).click();
 await page.getByLabel('个人中心菜单', { exact: true }).getByRole('button', { name: '个人中心', exact: true }).click();
 await page.getByRole('main', { name: '个人中心', exact: true }).getByRole('button', { name: '工作室设置', exact: true }).first().click();
 const studio = page.locator('.workspace-settings:visible');
 await expect(studio.locator('.workspace-overview')).toHaveClass(/account-card-surface/);
 for (const width of [1440, 390, 320]) { await page.setViewportSize({ width, height: 900 }); await fits(page, studio); }
 await studio.getByRole('button', { name: /创作素材/ }).click();
 await expect(page).toHaveURL(/#assets$/);
 expect(ledger.writes).toEqual([]);
 expect(ledger.pageErrors).toEqual([]);
 expect(ledger.unhandled).toEqual([]);
});
