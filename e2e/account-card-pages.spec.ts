import { expect, test, type Locator, type Page } from '@playwright/test';
import { prepare } from './help-test-fixtures';

async function fits(page: Page, surface: Locator) {
 await expect(surface).toBeVisible();
 const layout = await surface.evaluate(element => {
  const right = element.getBoundingClientRect().right;
  return { viewport: innerWidth, client: element.clientWidth, scroll: element.scrollWidth, overflow: Array.from(element.querySelectorAll('*')).filter(child => child.getBoundingClientRect().right > right + 1).slice(0, 8).map(child => ({ tag: child.tagName, class: child.className, right: child.getBoundingClientRect().right })) };
 });
 expect(layout.scroll <= layout.client + 1, JSON.stringify(layout)).toBe(true);
 expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
}

async function matchesHomeSurface(surface: Locator) {
 const style = await surface.evaluate(element => {
  const home = getComputedStyle(document.documentElement), panel = getComputedStyle(element);
  const hex = home.getPropertyValue('--surface').trim();
  const rgb = /^#[0-9a-f]{6}$/i.test(hex) ? `rgb(${[1, 3, 5].map(i => parseInt(hex.slice(i, i + 2), 16)).join(', ')})` : hex;
  return { background: panel.backgroundColor, expected: rgb, font: panel.fontFamily, homeFont: getComputedStyle(document.body).fontFamily };
 });
 expect(style.background).toBe(style.expected);
 expect(style.font).toBe(style.homeFont);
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
 await matchesHomeSurface(account.locator('.account-identity-card'));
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
 await matchesHomeSurface(storage.locator('.storage-capacity'));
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
 await matchesHomeSurface(messages.locator('.platform-message-reading'));
 for (const width of [1440, 390, 320]) { await page.setViewportSize({ width, height: 900 }); await fits(page, messages); }
 await page.setViewportSize({ width: 1440, height: 900 });
 await page.getByRole('button', { name: '帮助', exact: true }).click();
 const help = page.getByRole('dialog', { name: '帮助中心', exact: true });
 await expect(help).toBeVisible();
 if (await help.locator('.legacy-help-center').count()) {
  await matchesHomeSurface(help.locator('.legacy-help-layout article'));
  await expect.poll(async () => (await help.boundingBox())?.width ?? 0).toBeGreaterThanOrEqual(900);
  await expect.poll(async () => (await help.locator('.legacy-help-layout article').boundingBox())?.width ?? 0).toBeGreaterThanOrEqual(500);
  await help.getByRole('textbox', { name: '搜索使用指南', exact: true }).fill('保存');
  await expect(help.getByRole('heading', { name: '保存与重新打开', exact: true })).toBeVisible();
 } else {
  await matchesHomeSurface(help.locator('.help-article, .help-start-card').first());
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
 await matchesHomeSurface(studio.locator('.workspace-overview-resources'));
 for (const width of [1440, 390, 320]) { await page.setViewportSize({ width, height: 900 }); await fits(page, studio); }
 await studio.getByRole('button', { name: /创作素材/ }).click();
 await expect(page).toHaveURL(/#assets$/);
 expect(ledger.writes).toEqual([]);
 expect(ledger.pageErrors).toEqual([]);
 expect(ledger.unhandled).toEqual([]);
});

test('knowledge index preserves source reading, search and status filters across widths', async ({ page }) => {
 const { ledger } = await prepare(page, { savedDraft: '' });
 const at = new Date(Date.now() - 3600000).toISOString(), until = new Date(Date.now() + 172800000).toISOString();
 const item = { id: '7e222222-2222-4222-8222-222222222222', title: '隔离文库·雨夜来信', summary: '一封错投的信让两个人误解了彼此。', status: 'verified', observedAt: at, lastObservedAt: at, verifiedAt: at, expiresAt: until, revision: 1, tags: ['原创练习', '信息差'], mechanism: '让两个人持有不同信息，推动同一场行动。', characters: ['修复师', '送信人'], uses: ['先交代目标，再让错投造成转折。'], pitfalls: Array.from({ length: 6 }, (_, index) => `第${index + 1}处返看：不要把误会写成角色降智，应保留各自能看到的信息。`), sources: [{ title: '隔离资料出处', url: 'https://example.com/knowledge/fixture', publishedAt: at, checkedAt: at }], modelInputPermission: { status: 'unknown', revision: 0 } };
 await page.route('**/api/v1/knowledge/memes**', route => {
  const url = new URL(route.request().url());
  if (url.pathname !== '/api/v1/knowledge/memes' || route.request().method() !== 'GET') return route.fallback();
  const query = url.searchParams.get('q') ?? '', status = url.searchParams.get('status') ?? 'all';
  const matches = (!query || [item.title, item.summary, ...item.tags].some(value => value.includes(query))) && (status === 'all' || status === item.status);
  return route.fulfill({ json: { items: matches ? [item] : [], updatedAt: at, refresh: { state: 'idle', message: '', lastSuccessAt: at }, sources: [], automation: { enabled: false, intervalMinutes: 30 }, truncated: false } });
 });
 await page.getByRole('button', { name: '创作知识库：方法、规范与参考文档', exact: true }).click();
 const library = page.locator('.knowledge-library-editorial');
 await expect(library).toBeVisible();
 await library.locator('.knowledge-meme-open').click();
 const detail = library.getByRole('complementary', { name: `${item.title}的创作拆解`, exact: true });
 await expect(detail.getByRole('link', { name: '隔离资料出处', exact: true })).toHaveAttribute('href', item.sources[0].url);
 await matchesHomeSurface(detail);
 for (const width of [1440, 390, 320]) {
  await page.setViewportSize({ width, height: 900 }); await fits(page, library);
  await expect(detail).toBeVisible();
  expect(await detail.evaluate(element => element.scrollWidth <= element.clientWidth + 1)).toBe(true);
 }
 await library.getByRole('button', { name: '关闭梗详情', exact: true }).click();
 const search = library.getByRole('textbox', { name: '搜索热梗、人物或剧情机制', exact: true });
 await search.fill('信息差'); await expect(library.locator('.knowledge-meme-open')).toHaveCount(1);
 await search.fill('不存在的词'); await expect(library.locator('.knowledge-meme-open')).toHaveCount(0);
 await search.fill(''); await expect(library.locator('.knowledge-meme-open')).toHaveCount(1);
 await library.locator('.knowledge-filters').getByRole('button', { name: '待核验', exact: true }).click();
 await expect(library.locator('.knowledge-meme-open')).toHaveCount(0);
 expect(ledger.writes).toEqual([]); expect(ledger.pageErrors).toEqual([]); expect(ledger.unhandled).toEqual([]);
});
