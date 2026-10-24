import { mkdir, writeFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import { expect, test, type Locator, type Page } from '@playwright/test';

const evidence = fileURLToPath(new URL('../.local/help-redesign-20261024/', import.meta.url));
const draft = '保留这份尚未发送的创作想法，阅读帮助后继续。';
const titles = {
  gettingStarted: '开始你的第一次创作',
  canvas: '在画布里制作图片、声音和视频',
  assets: '上传素材与设置参考',
  projects: '保存、归档与完整工程回开',
  history: '查看创作记录与分享作品',
  recovery: '失败、断线和结果待核对怎么办',
};
const session = {
  role: 'member', developer: false,
  user: { id: 'fa417fb5-0d37-482d-851f-991adbf98511', name: '帮助验收用户', role: 'member' },
  workspace: { id: 'be5a394e-780c-4c2a-b8c1-c96ddf2b9459', name: '隔离帮助验收', role: 'member' },
  csrfToken: 'help-ui-fixture-only',
};
type Requests = { writes: string[]; unhandled: string[] };
type ClipboardProbeWindow = Window & { __helpClipboardProbe: { pending: { body: string; resolve: () => void }[] } };

async function prepare(page: Page): Promise<Requests> {
  await mkdir(evidence, { recursive: true });
  const writes: string[] = [], unhandled: string[] = [];
  await page.route('**/__orafo/dev-session', route => route.abort('blockedbyclient'));
  await page.route('**/api/v1/**', async route => {
    const req = route.request(), path = new URL(req.url()).pathname;
    if (req.method() !== 'GET') { writes.push(`${req.method()} ${path}`); await route.abort('blockedbyclient'); return; }
    const bodies: Record<string, unknown> = {
      '/api/v1/auth/status': { needsSetup: false },
      '/api/v1/auth/session': session,
      '/api/v1/projects/page': { projects: [], hasMore: false },
      '/api/v1/runtime/capabilities': { capabilities: [] },
      '/api/v1/runtime/usage': { caps: { images: null }, used: { images: 0, videoSeconds: 0, speechSeconds: 0, textTokens: 0 }, project: null },
      '/api/v1/messages/unread': { count: 0 },
      '/api/v1/messages': { items: [], unread: 0, truncated: false },
      '/api/v1/runtime/personal/conversations': { conversations: [], nextCursor: null },
      '/api/v1/billing': { plans: [], paymentReady: false, balance: 0, subscriptionCredits: 0, topupCredits: 0, subscription: null, orders: [] },
      '/api/v1/personal-agent/profile': { name: '小拍', instructions: '', revision: 1 },
    };
    if (Object.hasOwn(bodies, path)) await route.fulfill({ json: bodies[path] });
    else { unhandled.push(path); await route.abort('blockedbyclient'); }
  });
  await page.goto('/#home', { waitUntil: 'domcontentloaded' });
  await expect(page.getByRole('textbox', { name: '你的创作想法' })).toBeVisible();
  await page.getByRole('textbox', { name: '你的创作想法' }).fill(draft);
  return { writes, unhandled };
}

const help = (page: Page) => page.getByRole('dialog', { name: '帮助中心', exact: true });
const search = (page: Page) => page.getByRole('dialog', { name: '搜索帮助', exact: true });
const reader = (page: Page) => help(page).getByRole('main', { name: '帮助正文', exact: true });

async function settle(dialog: Locator) {
  await expect(dialog).toBeVisible();
  await dialog.evaluate(async element => {
    await Promise.all(element.getAnimations({ subtree: true })
      .filter(animation => animation.effect?.getTiming().iterations !== Infinity)
      .map(animation => animation.finished.catch(() => undefined)));
  });
  await expect(dialog).toHaveCSS('opacity', '1');
}

async function openFromProfile(page: Page) {
  await page.getByRole('button', { name: '打开个人中心', exact: true }).click();
  await page.getByRole('button', { name: '帮助与反馈', exact: true }).click();
  await settle(help(page));
}

async function openArticle(page: Page, title: string) {
  const menu = help(page).getByRole('button', { name: '打开文档目录', exact: true });
  if (await menu.isVisible()) await menu.click();
  const tree = page.getByRole('navigation', { name: '帮助文档目录', exact: true });
  await tree.getByRole('button', { name: title, exact: true }).click();
  await expect(help(page).getByRole('heading', { name: title, exact: true })).toBeVisible();
}

async function openSearch(page: Page) {
  await page.keyboard.press('Control+k');
  await settle(search(page));
  await expect(search(page).getByRole('combobox', { name: '搜索帮助', exact: true })).toBeFocused();
}

async function releaseClipboard(page: Page) {
  return page.evaluate(async () => {
    const pending = (window as ClipboardProbeWindow).__helpClipboardProbe.pending.shift();
    if (!pending) throw new Error('No pending clipboard operation');
    pending.resolve();
    await new Promise(requestAnimationFrame);
    await new Promise(requestAnimationFrame);
    return pending.body;
  });
}

async function fullscreen(page: Page) {
  const bounds = await help(page).boundingBox();
  const style = await help(page).evaluate(element => {
    const value = getComputedStyle(element);
    return { top: value.top, left: value.left, right: value.right, bottom: value.bottom, width: value.width, height: value.height, translate: value.translate, transform: value.transform, background: value.backgroundColor, borderRadius: value.borderRadius, boxShadow: value.boxShadow, position: value.position, opacity: value.opacity };
  });
  await writeFile(`${evidence}/geometry-${page.viewportSize()!.width}.json`, JSON.stringify({ bounds, style }, null, 2));
  expect(bounds).not.toBeNull();
  expect(Math.abs(bounds!.x)).toBeLessThanOrEqual(1);
  expect(Math.abs(bounds!.y)).toBeLessThanOrEqual(1);
  expect(Math.abs(bounds!.width - page.viewportSize()!.width)).toBeLessThanOrEqual(1);
  expect(Math.abs(bounds!.height - page.viewportSize()!.height)).toBeLessThanOrEqual(1);
  expect(await help(page).evaluate(element => element.scrollWidth - element.clientWidth)).toBeLessThanOrEqual(1);
}

async function snapshot(page: Page, filename: string, active = help(page)) {
  await settle(active);
  // Let finite CSS animations finish naturally. Fast-forwarding them in a
  // screenshot can race Radix Presence's animationend-based close handling.
  await page.screenshot({ path: `${evidence}/${filename}.png` });
}

async function proof(page: Page, name: string, requests: Requests) {
  expect(requests.writes).toEqual([]);
  expect(requests.unhandled).toEqual([]);
  expect(new URL(page.url()).hash).toBe('#home');
  await writeFile(`${evidence}/${name}.json`, JSON.stringify({ ...requests, hash: new URL(page.url()).hash }, null, 2));
}

test('sidebar opens a full-page document site and search selects Markdown body matches', async ({ page }) => {
  const requests = await prepare(page);
  const entry = page.getByRole('button', { name: '帮助', exact: true });
  await entry.click();
  await settle(help(page));
  await fullscreen(page);
  const tree = help(page).getByRole('navigation', { name: '帮助文档目录', exact: true });
  await expect(tree.getByRole('button', { name: titles.projects, exact: true })).toBeVisible();
  await expect(help(page).getByRole('link', { name: /Apifox/ })).toHaveCount(0);
  await openSearch(page);
  const query = search(page).getByRole('combobox', { name: '搜索帮助', exact: true });
  // This phrase belongs to the Markdown body, rather than title or summary.
  await query.fill('1 GB');
  await expect(search(page).getByRole('option')).toHaveCount(1);
  await expect(search(page).getByRole('option')).toContainText(titles.projects);
  await query.dispatchEvent('keydown', { key: 'Enter', code: 'Enter', bubbles: true, isComposing: true });
  await expect(search(page)).toBeVisible();
  await query.evaluate(element => {
    const event = new KeyboardEvent('keydown', { key: 'Enter', code: 'Enter', keyCode: 229, bubbles: true });
    if (event.keyCode !== 229) throw new Error('IME test event lost keyCode 229');
    element.dispatchEvent(event);
  });
  await expect(search(page)).toBeVisible();
  await query.press('ArrowDown');
  await query.press('Enter');
  await expect(search(page)).toBeHidden();
  await expect(help(page).getByRole('heading', { name: titles.projects, exact: true })).toBeFocused();
  await page.keyboard.press('Escape');
  await expect(help(page)).toBeHidden();
  await expect(entry).toBeFocused();
  await expect(page.getByRole('textbox', { name: '你的创作想法' })).toHaveValue(draft);
  await proof(page, 'body-search', requests);
});

test('document tree, heading navigation, adjacent pages and related reading keep the host route', async ({ page }) => {
  const requests = await prepare(page);
  await openFromProfile(page);
  await openArticle(page, titles.projects);
  const tree = help(page).getByRole('navigation', { name: '帮助文档目录', exact: true });
  await expect(tree.getByRole('button', { name: titles.projects, exact: true })).toHaveAttribute('aria-current', 'page');
  const toc = help(page).getByRole('navigation', { name: '本文目录', exact: true });
  const jump = toc.getByRole('button', { name: '归档与恢复', exact: true });
  const id = await jump.getAttribute('data-heading-id');
  expect(id).toBeTruthy();
  await jump.click();
  const heading = reader(page).locator(`[id="${id}"]`);
  await expect(heading).toBeFocused();
  await expect(heading).toBeInViewport();
  expect(await reader(page).evaluate(element => element.scrollTop)).toBeGreaterThan(0);
  // The delayed clipboard is confined to this page; it never changes the OS
  // clipboard. A completion from a previous visit must not label a new visit.
  await page.evaluate(() => {
    const probe = { pending: [] as { body: string; resolve: () => void }[] };
    Object.defineProperty(window, '__helpClipboardProbe', { configurable: true, value: probe });
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: {
      writeText: (body: string) => new Promise<void>(resolve => probe.pending.push({ body, resolve })),
    } });
  });
  await help(page).getByRole('button', { name: '复制页面', exact: true }).click();
  await help(page).getByRole('button', { name: `下一页：${titles.history}`, exact: true }).click();
  await expect(reader(page).getByRole('heading', { name: titles.history, exact: true })).toBeFocused();
  await help(page).getByRole('button', { name: `上一页：${titles.projects}`, exact: true }).click();
  await expect(reader(page).getByRole('heading', { name: titles.projects, exact: true })).toBeFocused();
  expect(await releaseClipboard(page)).toContain('## 归档与恢复');
  await expect(help(page).getByRole('button', { name: '复制页面', exact: true })).not.toContainText('已复制');
  await expect(help(page).getByRole('button', { name: '复制页面', exact: true })).toBeVisible();
  await help(page).getByRole('button', { name: '复制页面', exact: true }).click();
  expect(await releaseClipboard(page)).toContain(titles.projects);
  await expect(help(page).getByRole('button', { name: '复制页面', exact: true })).toContainText('已复制');
  await help(page).getByRole('navigation', { name: '相关阅读', exact: true }).getByRole('button', { name: titles.recovery, exact: true }).click();
  await expect(reader(page).getByRole('heading', { name: titles.recovery, exact: true })).toBeFocused();
  await expect(tree.getByRole('button', { name: titles.recovery, exact: true })).toHaveAttribute('aria-current', 'page');
  await help(page).getByRole('button', { name: '关闭帮助', exact: true }).click();
  await expect(help(page)).toBeHidden();
  await expect(page.getByRole('button', { name: '打开个人中心', exact: true })).toBeFocused();
  await expect(page.getByRole('textbox', { name: '你的创作想法' })).toHaveValue(draft);
  await proof(page, 'document-navigation', requests);
});

test('search keyboard, empty results and cancellation preserve the current document and reopen state', async ({ page }) => {
  const requests = await prepare(page);
  await openFromProfile(page);
  await openArticle(page, titles.projects);
  await reader(page).evaluate(element => { element.scrollTop = element.scrollHeight; });
  const originalScroll = await reader(page).evaluate(element => element.scrollTop);
  await openSearch(page);
  const query = search(page).getByRole('combobox', { name: '搜索帮助', exact: true });
  await query.fill('');
  const firstActive = await query.getAttribute('aria-activedescendant');
  await query.press('ArrowDown');
  await expect(query).not.toHaveAttribute('aria-activedescendant', firstActive ?? '');
  await query.press('ArrowUp');
  if (firstActive) await expect(query).toHaveAttribute('aria-activedescendant', firstActive);
  await query.fill('不可能命中的帮助搜索词');
  await expect(search(page).getByRole('option')).toHaveCount(0);
  await expect(search(page).getByText('没有找到相关文档', { exact: true })).toBeVisible();
  await search(page).getByRole('button', { name: '清除帮助搜索', exact: true }).click();
  await expect(query).toHaveValue('');
  await expect(search(page).getByRole('option')).toHaveCount(8);
  await query.fill('unknown');
  await expect(search(page).getByRole('option')).toHaveCount(1);
  await query.press('Escape');
  await expect(search(page)).toBeHidden();
  await expect(help(page)).toBeVisible();
  await expect(reader(page).getByRole('heading', { name: titles.projects, exact: true })).toBeAttached();
  await expect.poll(() => reader(page).evaluate(element => element.scrollTop)).toBe(originalScroll);
  await help(page).getByRole('button', { name: '关闭帮助', exact: true }).click();
  await expect(help(page)).toBeHidden();
  await openFromProfile(page);
  await expect(reader(page).getByRole('heading', { name: titles.projects, exact: true })).toBeAttached();
  await expect.poll(() => reader(page).evaluate(element => element.scrollTop)).toBe(originalScroll);
  await page.keyboard.press('Escape');
  await expect(help(page)).toBeHidden();
  await expect(page.getByRole('textbox', { name: '你的创作想法' })).toHaveValue(draft);
  await proof(page, 'search-and-reopen', requests);
});

for (const [width, height] of [[1440, 900], [390, 844], [320, 480]]) {
  test(`document site home, article, search and article end fit ${width}x${height}`, async ({ page }) => {
    await page.setViewportSize({ width, height });
    const requests = await prepare(page);
    await openFromProfile(page);
    await fullscreen(page);
    await snapshot(page, `home-${width}x${height}`);
    await openArticle(page, titles.projects);
    await expect(help(page).getByRole('button', { name: '复制页面', exact: true })).toBeVisible();
    await snapshot(page, `article-${width}x${height}`);
    if (width < 700) {
      const toc = help(page).getByRole('button', { name: '本文目录', exact: true });
      await toc.click();
      await help(page).getByRole('navigation', { name: '本文目录', exact: true }).getByRole('button', { name: '归档与恢复', exact: true }).click();
      await expect(reader(page).getByRole('heading', { name: '归档与恢复', exact: true })).toBeInViewport();
    }
    await openSearch(page);
    await search(page).getByRole('combobox', { name: '搜索帮助', exact: true }).fill('保存');
    await expect(search(page).getByRole('option').first()).toBeVisible();
    const searchBox = await search(page).boundingBox();
    expect(searchBox!.x).toBeGreaterThanOrEqual(0);
    expect(searchBox!.y).toBeGreaterThanOrEqual(0);
    expect(searchBox!.x + searchBox!.width).toBeLessThanOrEqual(width + 1);
    expect(searchBox!.y + searchBox!.height).toBeLessThanOrEqual(height + 1);
    await snapshot(page, `search-${width}x${height}`, search(page));
    await page.keyboard.press('Escape');
    await expect(search(page)).toBeHidden();
    await reader(page).evaluate(element => { element.scrollTop = element.scrollHeight; });
    await expect(help(page).getByRole('button', { name: `下一页：${titles.history}`, exact: true })).toBeInViewport();
    expect(await reader(page).evaluate(element => element.scrollWidth - element.clientWidth)).toBeLessThanOrEqual(1);
    const close = help(page).getByRole('button', { name: '关闭帮助', exact: true });
    const closeBox = await close.boundingBox();
    expect(closeBox!.y).toBeGreaterThanOrEqual(0);
    expect(closeBox!.y + closeBox!.height).toBeLessThanOrEqual(height);
    await snapshot(page, `article-end-${width}x${height}`);
    await close.click();
    await expect(help(page)).toBeHidden();
    await expect(page.getByRole('textbox', { name: '你的创作想法' })).toHaveValue(draft);
    await proof(page, `layout-${width}x${height}`, requests);
  });
}
