import { mkdir, writeFile } from 'node:fs/promises';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { resolve } from 'node:path';
import { expect, test, type Locator, type Page } from '@playwright/test';

const evidence = process.env.ORAFO_HELP_EVIDENCE ? resolve(process.env.ORAFO_HELP_EVIDENCE) : fileURLToPath(new URL('../.local/help-links-20261024/browser-evidence/', import.meta.url));
const draft = '保留这份尚未发送的创作想法，阅读帮助后继续。';
type HelpArticle = { id: string; title: string; category: string; summary: string; keywords: string[]; file: string; related: string[] };
const catalog = JSON.parse(readFileSync(new URL('../docs/help/catalog.json', import.meta.url), 'utf8')) as HelpArticle[];
const articles = [...new Set(catalog.map(article => article.category))].flatMap(category => catalog.filter(article => article.category === category));
const articleById = (id: string) => {
  const value = articles.find(article => article.id === id);
  if (!value) throw new Error(`Missing expected help article: ${id}`);
  return value;
};
const articleBody = (article: HelpArticle) => readFileSync(new URL(`../docs/help/${article.file}`, import.meta.url), 'utf8');
const projectArticle = articleById('projects-and-reopen');
const nextToProjects = articles[articles.indexOf(projectArticle) + 1];
const relatedToProjects = articleById(projectArticle.related[0]);
const titles = {
  projects: projectArticle.title,
  recovery: articleById('recovery').title,
};
const newTopics = ['editing-and-delivery', 'messages-and-notifications', 'preferences-and-shortcuts', 'tools-and-plugins', 'director-3d', 'knowledge-and-inspiration'];
const entryDefinitions = JSON.parse(readFileSync(new URL('../docs/help/actions.json', import.meta.url), 'utf8')) as Record<string, { label: string; project: boolean }>;
const homeTopic = (JSON.parse(readFileSync(new URL('../docs/help/topics.json', import.meta.url), 'utf8')) as Record<string, { article: string; heading: string }>).home;
const newTopicBodyQueries: Record<string, string> = {
  'editing-and-delivery': '预览精确移动',
  'messages-and-notifications': '核对原消息状态',
  'preferences-and-shortcuts': '启用 Hooks',
  'tools-and-plugins': '准备工程并打开画布',
  'director-3d': '素模站位参考.png',
  'knowledge-and-inspiration': '常青机制',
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
    // This help fixture deliberately exercises local draft retention while
    // server draft persistence is unavailable; no write fallback is allowed.
    if (path === '/api/v1/cache/bootstrap') { await route.fulfill({ status: 503, json: { code: 'temporarily_unavailable', message: '隔离帮助夹具：服务端草稿暂不可用' } }); return; }
    const bodies: Record<string, unknown> = {
      '/api/v1/auth/status': { needsSetup: false },
      '/api/v1/auth/session': session,
      '/api/v1/auth/profile': { userId: session.user.id, loginName: session.user.name, displayName: session.user.name, revision: 0, updatedAt: null },
      '/api/v1/projects/page': { projects: [], hasMore: false },
      '/api/v1/runtime/capabilities': { capabilities: [] },
      '/api/v1/runtime/usage': { caps: { images: null }, used: { images: 0, videoSeconds: 0, speechSeconds: 0, textTokens: 0 }, project: null },
      '/api/v1/messages/unread': { count: 0 },
      '/api/v1/messages': { items: [], unread: 0, truncated: false },
      '/api/v1/runtime/personal/conversations': { conversations: [], nextCursor: null },
      '/api/v1/billing': { plans: [], paymentReady: false, balance: 0, subscriptionCredits: 0, topupCredits: 0, subscription: null, orders: [], planIntent: null, planIntentRevision: 0, settledCredits: 0, redemptionConfigured: false },
      '/api/v1/account/preferences': { revision: 0, appearance: 'dark', watermarkShow: true, watermarkText: 'AI生成', pluginIds: [], pluginsAllDisabled: false, budgetEnabled: false, budgetThreshold: 1000, generation: 'manual' },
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
  await page.getByRole('dialog', { name: '个人中心菜单', exact: true }).getByRole('button', { name: '帮助与反馈', exact: true }).click();
  await settle(help(page));
  await expect(reader(page).getByRole('heading', { level: 1, name: articleById(homeTopic.article).title, exact: true })).toBeAttached();
  const heading = reader(page).getByRole('heading', { name: homeTopic.heading, exact: true });
  await expect(heading).toBeFocused();
  await expect(heading).toBeInViewport();
}

async function openArticle(page: Page, title: string) {
  const menu = help(page).getByRole('button', { name: '打开文档目录', exact: true });
  if (await menu.isVisible()) await menu.click();
  const tree = page.getByRole('navigation', { name: '帮助文档目录', exact: true });
  await tree.getByRole('button', { name: title, exact: true }).click();
  await expect(reader(page).getByRole('heading', { level: 1, name: title, exact: true })).toBeVisible();
}

async function headingJump(page: Page) {
  const outlineToggle = help(page).getByRole('button', { name: '本文目录', exact: true });
  if (await outlineToggle.isVisible()) {
    if (await outlineToggle.getAttribute('aria-expanded') !== 'true') await outlineToggle.click();
  }
  const toc = help(page).getByRole('navigation', { name: '本文目录', exact: true });
  const jump = toc.getByRole('button').last();
  const id = await jump.getAttribute('data-heading-id');
  const text = await jump.innerText();
  expect(id).toBeTruthy();
  await jump.click();
  const target = reader(page).locator(`[id="${id}"]`);
  await expect(target).toHaveText(text);
  await expect(target).toBeFocused();
  await expect(target).toBeInViewport();
  // Active-outline updates must not remount the heading or consume its focus.
  await page.evaluate(async () => { await new Promise(requestAnimationFrame); await new Promise(requestAnimationFrame); });
  await expect(target).toBeFocused();
  return target;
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
  const bodyPhrase = articleBody(projectArticle).match(/1\s*GB/i)?.[0];
  expect(bodyPhrase, 'Project reopen help documents the actual ZIP size limit').toBeTruthy();
  await query.fill(bodyPhrase!);
  await expect(search(page).locator('#help-search-option-projects-and-reopen')).toBeVisible();
  await expect(search(page).locator('#help-search-option-projects-and-reopen')).toContainText(titles.projects);
  await query.dispatchEvent('keydown', { key: 'Enter', code: 'Enter', bubbles: true, isComposing: true });
  await expect(search(page)).toBeVisible();
  await query.evaluate(element => {
    const event = new KeyboardEvent('keydown', { key: 'Enter', code: 'Enter', keyCode: 229, bubbles: true });
    if (event.keyCode !== 229) throw new Error('IME test event lost keyCode 229');
    element.dispatchEvent(event);
  });
  await expect(search(page)).toBeVisible();
  const options = await search(page).getByRole('option').evaluateAll(elements => elements.map(element => element.id));
  const initialActive = await query.getAttribute('aria-activedescendant');
  const nextActive = options[(options.indexOf(initialActive ?? '') + 1) % options.length];
  await query.press('ArrowDown');
  await expect(query).toHaveAttribute('aria-activedescendant', nextActive);
  const selectedArticle = articleById(nextActive.replace('help-search-option-', ''));
  await query.press('Enter');
  await expect(search(page)).toBeHidden();
  await expect(reader(page).getByRole('heading', { level: 1, name: selectedArticle.title, exact: true })).toBeFocused();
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
  await headingJump(page);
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
  expect(nextToProjects).toBeTruthy();
  await help(page).getByRole('button', { name: `下一页：${nextToProjects.title}`, exact: true }).click();
  await expect(reader(page).getByRole('heading', { name: nextToProjects.title, exact: true })).toBeFocused();
  await help(page).getByRole('button', { name: `上一页：${titles.projects}`, exact: true }).click();
  await expect(reader(page).getByRole('heading', { name: titles.projects, exact: true })).toBeFocused();
  expect(await releaseClipboard(page)).toBe(articleBody(projectArticle));
  await expect(help(page).getByRole('button', { name: '复制页面', exact: true })).not.toContainText('已复制');
  await expect(help(page).getByRole('button', { name: '复制页面', exact: true })).toBeVisible();
  await help(page).getByRole('button', { name: '复制页面', exact: true }).click();
  expect(await releaseClipboard(page)).toBe(articleBody(projectArticle));
  await expect(help(page).getByRole('button', { name: '复制页面', exact: true })).toContainText('已复制');
  await help(page).getByRole('navigation', { name: '相关阅读', exact: true }).getByRole('button', { name: relatedToProjects.title, exact: true }).click();
  await expect(reader(page).getByRole('heading', { name: relatedToProjects.title, exact: true })).toBeFocused();
  await expect(tree.getByRole('button', { name: relatedToProjects.title, exact: true })).toHaveAttribute('aria-current', 'page');
  await help(page).getByRole('button', { name: '关闭帮助', exact: true }).click();
  await expect(help(page)).toBeHidden();
  await expect(page.getByRole('button', { name: '打开个人中心', exact: true })).toBeFocused();
  await expect(page.getByRole('textbox', { name: '你的创作想法' })).toHaveValue(draft);
  await proof(page, 'document-navigation', requests);
});

test('search cancellation preserves reading while a fresh profile help request opens the current home topic', async ({ page }) => {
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
  await expect(search(page).getByRole('option')).toHaveCount(catalog.length);
  await query.fill(titles.recovery);
  await expect(search(page).locator('#help-search-option-recovery')).toBeVisible();
  await query.press('Escape');
  await expect(search(page)).toBeHidden();
  await expect(help(page)).toBeVisible();
  await expect(reader(page).getByRole('heading', { name: titles.projects, exact: true })).toBeAttached();
  await expect.poll(() => reader(page).evaluate(element => element.scrollTop)).toBe(originalScroll);
  await help(page).getByRole('button', { name: '关闭帮助', exact: true }).click();
  await expect(help(page)).toBeHidden();
  await openFromProfile(page);
  await expect(reader(page).getByRole('heading', { level: 1, name: articleById(homeTopic.article).title, exact: true })).toBeAttached();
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
    await help(page).getByRole('button', { name: '返回帮助首页', exact: true }).click();
    await expect(reader(page).getByRole('heading', { level: 1, name: '帮助中心', exact: true })).toBeVisible();
    await fullscreen(page);
    await snapshot(page, `home-${width}x${height}`);
    await openArticle(page, titles.projects);
    await expect(help(page).getByRole('button', { name: '复制页面', exact: true })).toBeVisible();
    await snapshot(page, `article-${width}x${height}`);
    if (width < 700) {
      await headingJump(page);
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
    await expect(help(page).getByRole('button', { name: `下一页：${nextToProjects.title}`, exact: true })).toBeInViewport();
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

test('every catalog article exposes a usable entry, FAQ, stable outline and searchable new topics', async ({ page }) => {
  test.setTimeout(120_000);
  const requests = await prepare(page);
  await openFromProfile(page);
  expect(catalog.map(article => article.id)).toEqual(expect.arrayContaining(newTopics));
  const visited: { id: string; title: string; entryText: string; faqHeading: string }[] = [];
  for (const article of articles) {
    await openArticle(page, article.title);
    const body = reader(page);
    await expect(body.getByRole('heading', { level: 1 })).toHaveCount(1);
    const entry = body.locator('[data-help-action]').first();
    await expect(entry).toHaveRole('link');
    const action = await entry.getAttribute('data-help-action');
    expect(action && entryDefinitions[action], `${article.id} exposes a registered application entry`).toBeTruthy();
    expect(articleBody(article)).toContain(`](#orafo-open/${action})`);
    const faq = body.getByRole('heading', { level: 2, name: /常见问题/ }).first();
    await entry.scrollIntoViewIfNeeded();
    await expect(entry).toBeInViewport();
    await faq.scrollIntoViewIfNeeded();
    await expect(faq).toBeInViewport();
    await headingJump(page);
    expect(await body.evaluate(element => element.scrollWidth - element.clientWidth)).toBeLessThanOrEqual(1);
    visited.push({ id: article.id, title: article.title, entryText: await entry.innerText(), faqHeading: await faq.innerText() });
  }
  for (const id of newTopics) {
    const article = articleById(id);
    const bodyQuery = newTopicBodyQueries[id];
    expect(articleBody(article)).toContain(bodyQuery);
    const metadata = [article.title, article.summary, ...article.keywords].join('\n').toLowerCase();
    expect(metadata, `${id} query must require Markdown body indexing`).not.toContain(bodyQuery.toLowerCase());
    await openSearch(page);
    await search(page).getByRole('combobox', { name: '搜索帮助', exact: true }).fill(bodyQuery);
    const option = search(page).locator(`#help-search-option-${id}`);
    await expect(option).toBeVisible();
    await option.click();
    await expect(search(page)).toBeHidden();
    await expect(reader(page).getByRole('heading', { level: 1, name: article.title, exact: true })).toBeFocused();
  }
  await writeFile(`${evidence}/article-coverage-detail.json`, JSON.stringify({ visited, searchableNewTopics: newTopicBodyQueries }, null, 2));
  await help(page).getByRole('button', { name: '关闭帮助', exact: true }).click();
  await expect(page.getByRole('textbox', { name: '你的创作想法' })).toHaveValue(draft);
  await proof(page, 'article-coverage', requests);
});
