import { mkdir, writeFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import { expect, test, type Page } from '@playwright/test';

const evidence = fileURLToPath(new URL('../.local/help-apifox-evidence/', import.meta.url));
const draft = '保留这份尚未发送的创作想法，阅读帮助后继续。';
const session = {
  role: 'member', developer: false,
  user: { id: 'fa417fb5-0d37-482d-851f-991adbf98511', name: '帮助验收用户', role: 'member' },
  workspace: { id: 'be5a394e-780c-4c2a-b8c1-c96ddf2b9459', name: '隔离帮助验收', role: 'member' },
  csrfToken: 'help-ui-fixture-only',
};

test.afterEach(async ({ page }, info) => {
  if (info.status === info.expectedStatus) return;
  const dialog = page.locator('.help-center');
  if (!await dialog.count()) return;
  const diagnostic = await dialog.evaluate(element => {
    const style = getComputedStyle(element);
    return { state: element.getAttribute('data-state'), opacity: style.opacity, display: style.display, visibility: style.visibility, animationName: style.animationName, animationDuration: style.animationDuration,
      animations: element.getAnimations({ subtree: true }).map(animation => ({ playState: animation.playState, currentTime: animation.currentTime, timing: animation.effect?.getComputedTiming() })), active: document.activeElement?.outerHTML.slice(0, 600) };
  });
  await writeFile(`${evidence}/failure-diagnostic-${info.title.replace(/[^a-zA-Z0-9]+/g, '-').slice(0, 90)}.json`, JSON.stringify(diagnostic, null, 2));
});

async function prepare(page: Page) {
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
  await page.goto('/', { waitUntil: 'domcontentloaded' });
  await expect(page.getByRole('textbox', { name: '你的创作想法' })).toBeVisible();
  await page.getByRole('textbox', { name: '你的创作想法' }).fill(draft);
  return { writes, unhandled };
}

async function openFromProfile(page: Page) {
  await page.getByRole('button', { name: '打开个人中心', exact: true }).click();
  await page.getByRole('button', { name: '帮助与反馈', exact: true }).click();
  await expect(page.getByRole('dialog', { name: '帮助中心', exact: true })).toBeVisible();
  await settleHelp(page);
}

async function settleHelp(page: Page) {
  const dialog = page.getByRole('dialog', { name: '帮助中心', exact: true });
  await dialog.evaluate(async element => {
    await Promise.all(element.getAnimations({ subtree: true })
      .filter(animation => animation.effect?.getTiming().iterations !== Infinity)
      .map(animation => animation.finished.catch(() => undefined)));
  });
  await expect(dialog).toHaveCSS('opacity', '1');
}

async function proof(page: Page, name: string, requests: { writes: string[]; unhandled: string[] }) {
  expect(requests.writes).toEqual([]);
  expect(requests.unhandled).toEqual([]);
  await mkdir(evidence, { recursive: true });
  await writeFile(`${evidence}/${name}.json`, JSON.stringify(requests, null, 2));
}

test('real sidebar help supports search, categories, recovery and leaves the home draft intact', async ({ page }) => {
  const requests = await prepare(page);
  await page.getByRole('button', { name: '帮助', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: '帮助中心', exact: true });
  await expect(dialog).toBeVisible();
  await settleHelp(page);
  await expect(page.getByRole('textbox', { name: '搜索帮助' })).toBeFocused();
  await expect(dialog.getByText('站内帮助可用 · Apifox 文档站待发布')).toBeVisible();
  await expect(dialog.getByRole('link', { name: /Apifox/ })).toHaveCount(0);
  await page.screenshot({ path: `${evidence}/desktop-list.png` });

  await dialog.getByRole('button', { name: /^画布与素材\s*2$/ }).click();
  await expect(dialog.locator('.help-result-list > li')).toHaveCount(2);
  await expect(dialog.getByRole('button', { name: /^画布与素材\s*2$/ })).toHaveAttribute('aria-pressed', 'true');
  await dialog.getByRole('textbox', { name: '搜索帮助' }).fill('不可能命中的帮助搜索词');
  await expect(dialog.getByText('还没找到对应文档')).toBeVisible();
  await dialog.getByRole('button', { name: '查看全部文档', exact: true }).click();
  await expect(dialog.locator('.help-result-list > li')).toHaveCount(8);
  // This phrase is present in the Markdown body, not its title or summary.
  await dialog.getByRole('textbox', { name: '搜索帮助' }).fill('1 GB');
  await expect(dialog.locator('.help-result-list > li')).toHaveCount(1);
  await expect(dialog.locator('.help-result-list button')).toContainText('保存、归档与完整工程回开');
  await dialog.getByRole('textbox', { name: '搜索帮助' }).fill('unknown');
  await expect(dialog.locator('.help-result-list > li')).toHaveCount(1);
  await dialog.locator('.help-result-list button').click();
  await expect(dialog.getByRole('heading', { name: '结果待核对或 unknown', exact: true })).toBeVisible();
  await expect(dialog.getByRole('link', { name: /Apifox/ })).toHaveCount(0);
  await page.keyboard.press('Escape');
  await expect(dialog).toBeHidden();
  await expect(page.getByRole('textbox', { name: '你的创作想法' })).toHaveValue(draft);
  await expect(page.getByRole('button', { name: '帮助', exact: true })).toBeFocused();
  await proof(page, 'desktop-search', requests);
});

test('article and related navigation retain query, category and draft after outside close', async ({ page }) => {
  const requests = await prepare(page);
  await openFromProfile(page);
  const dialog = page.getByRole('dialog', { name: '帮助中心', exact: true });
  await dialog.getByRole('button', { name: /^工程与记录\s*2$/ }).click();
  await dialog.getByRole('textbox', { name: '搜索帮助' }).fill('保存');
  await dialog.locator('.help-result-list button').filter({ hasText: '保存、归档与完整工程回开' }).click();
  await expect(dialog.getByRole('heading', { name: '保存、归档与完整工程回开', exact: true })).toBeFocused();
  await dialog.getByRole('navigation', { name: '相关阅读' }).getByRole('button', { name: '失败、断线和结果待核对怎么办', exact: true }).click();
  await expect(dialog.getByRole('heading', { name: '失败、断线和结果待核对怎么办', exact: true })).toBeFocused();
  await dialog.getByRole('button', { name: '返回文档列表', exact: true }).click();
  await expect(dialog.getByRole('textbox', { name: '搜索帮助' })).toHaveValue('保存');
  await expect(dialog.getByRole('button', { name: /^工程与记录\s*2$/ })).toHaveAttribute('aria-pressed', 'true');
  await dialog.getByRole('button', { name: '清除帮助搜索', exact: true }).click();
  await expect(dialog.getByRole('textbox', { name: '搜索帮助' })).toHaveValue('');
  await expect(dialog.locator('.help-result-list > li')).toHaveCount(2);
  await page.mouse.click(5, 5);
  await expect(dialog).toBeHidden();
  await expect(page.getByRole('textbox', { name: '你的创作想法' })).toHaveValue(draft);
  await expect(page.getByRole('button', { name: '打开个人中心', exact: true })).toBeFocused();
  await proof(page, 'article-navigation', requests);
});

test('returning from articles and reopening restores the document list scroll position', async ({ page }) => {
  const requests = await prepare(page);
  await openFromProfile(page);
  const dialog = page.getByRole('dialog', { name: '帮助中心', exact: true });
  const list = dialog.locator('.help-results');
  const scroll = await list.evaluate(element => { element.scrollTop = element.scrollHeight; return element.scrollTop; });
  expect(scroll).toBeGreaterThan(0);
  await dialog.locator('.help-result-list button').last().click();
  await dialog.getByRole('navigation', { name: '相关阅读' }).getByRole('button').first().click();
  await dialog.getByRole('button', { name: '返回文档列表', exact: true }).click();
  await expect.poll(() => list.evaluate(element => element.scrollTop)).toBe(scroll);
  await dialog.getByRole('button', { name: '关闭帮助', exact: true }).click();
  await expect(dialog).toBeHidden();
  await openFromProfile(page);
  await expect.poll(() => list.evaluate(element => element.scrollTop)).toBe(scroll);
  await page.keyboard.press('Escape');
  await expect(dialog).toBeHidden();
  await expect(page.getByRole('textbox', { name: '你的创作想法' })).toHaveValue(draft);
  await proof(page, 'list-scroll', requests);
});

for (const [width, height] of [[1440, 900], [390, 844], [320, 480]]) {
  test(`article remains readable at ${width}x${height}, including its end and close control`, async ({ page }) => {
    await page.setViewportSize({ width, height });
    const requests = await prepare(page);
    await openFromProfile(page);
    const dialog = page.getByRole('dialog', { name: '帮助中心', exact: true });
    await page.screenshot({ path: `${evidence}/list-${width}x${height}.png` });
    await dialog.getByRole('textbox', { name: '搜索帮助' }).fill('unknown');
    await dialog.locator('.help-result-list button').click();
    const reader = dialog.locator('.help-reader');
    await reader.evaluate(el => { el.scrollTop = el.scrollHeight; });
    await expect(dialog.getByText('记录出现问题的步骤、页面中文提示、发生时间和原任务编号。', { exact: false })).toBeVisible();
    await expect(dialog.getByRole('navigation', { name: '相关阅读' })).toBeVisible();
    const dimensions = await dialog.evaluate(el => {
      const reader = el.querySelector('.help-reader')!;
      const close = el.querySelector<HTMLButtonElement>('[aria-label="关闭帮助"]')!.getBoundingClientRect();
      const rect = el.getBoundingClientRect();
      return { left: rect.left, right: rect.right, width: innerWidth, horizontal: reader.scrollWidth - reader.clientWidth, closeTop: close.top, closeBottom: close.bottom, viewportHeight: innerHeight };
    });
    expect(dimensions.left).toBeGreaterThanOrEqual(0);
    expect(dimensions.right).toBeLessThanOrEqual(width + 1);
    expect(dimensions.horizontal).toBeLessThanOrEqual(1);
    expect(dimensions.closeTop).toBeGreaterThanOrEqual(0);
    expect(dimensions.closeBottom).toBeLessThanOrEqual(height);
    await settleHelp(page);
    await page.screenshot({ path: `${evidence}/reader-end-${width}x${height}.png` });
    await dialog.getByRole('button', { name: '关闭帮助', exact: true }).click();
    await expect(dialog).toBeHidden();
    await expect(page.getByRole('textbox', { name: '你的创作想法' })).toHaveValue(draft);
    await proof(page, `reader-${width}x${height}`, requests);
  });
}
