import { mkdir, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { expect, test, type Page, type TestInfo } from '@playwright/test';
import { prepare, recordLedger } from './help-test-fixtures';

const tabNames = ['全部', '收藏', '故事', '图像', '视频', '声音', '已归档'];
const balance = 2_384_731;
const sizes = [[1280, 720], [1220, 720], [1280, 480], [1440, 900], [1600, 900], [390, 720], [320, 600]] as const;
test.afterEach(recordLedger);

async function geometry(page: Page) {
  return page.locator('.topbar').evaluate(header => {
    const box = (r: DOMRect | { left: number; top: number; right: number; bottom: number }) => ({ left: r.left, top: r.top, right: r.right, bottom: r.bottom, width: r.right - r.left, height: r.bottom - r.top });
    const measure = (element: HTMLElement) => {
      const rect = box(element.getBoundingClientRect()), style = getComputedStyle(element);
      let visible = { ...rect };
      for (let parent = element.parentElement; parent; parent = parent.parentElement) {
        const s = getComputedStyle(parent), r = parent.getBoundingClientRect();
        const left = r.left + parent.clientLeft, top = r.top + parent.clientTop;
        if (/^(auto|scroll|hidden|clip)$/.test(s.overflowX)) { visible.left = Math.max(visible.left, left); visible.right = Math.min(visible.right, left + parent.clientWidth); }
        if (/^(auto|scroll|hidden|clip)$/.test(s.overflowY)) { visible.top = Math.max(visible.top, top); visible.bottom = Math.min(visible.bottom, top + parent.clientHeight); }
      }
      visible.left = Math.max(visible.left, 0); visible.right = Math.min(visible.right, innerWidth);
      visible.top = Math.max(visible.top, 0); visible.bottom = Math.min(visible.bottom, innerHeight);
      visible = { ...visible, width: Math.max(0, visible.right - visible.left), height: Math.max(0, visible.bottom - visible.top) };
      const rendered = rect.width > 0 && rect.height > 0 && style.display !== 'none' && style.visibility !== 'hidden';
      const hit = rendered && visible.width > 0 && visible.height > 0 ? document.elementFromPoint((visible.left + visible.right) / 2, (visible.top + visible.bottom) / 2) : null;
      const text: { value: string; rect: ReturnType<typeof box> }[] = [];
      if (element.tagName === 'BUTTON') {
        const walker = document.createTreeWalker(element, NodeFilter.SHOW_TEXT);
        for (let node = walker.nextNode(); node; node = walker.nextNode()) {
          if (!node.textContent?.trim()) continue;
          const parent = node.parentElement!;
          const s = getComputedStyle(parent), r = parent.getBoundingClientRect();
          if (s.display === 'none' || s.visibility === 'hidden' || (r.width <= 1 && r.height <= 1) || s.clip !== 'auto') continue;
          const range = document.createRange(); range.selectNodeContents(node);
          for (const r of range.getClientRects()) if (r.width && r.height) text.push({ value: node.textContent.trim(), rect: box(r) });
        }
      }
      return {
        name: element.getAttribute('aria-label') || element.textContent?.trim() || element.tagName,
        tag: element.tagName, className: element.className, role: element.getAttribute('role'), searchInput: element.matches('.search-field input'), rect, visible, rendered,
        disabled: element.matches(':disabled,[aria-disabled="true"]'), hit: hit ? { tag: hit.tagName, className: (hit as HTMLElement).className, text: hit.textContent?.trim() } : null,
        hitOwnControl: !!hit && (hit === element || element.contains(hit)), text,
      };
    };
    const archived = header.querySelector<HTMLElement>('[role="tab"][data-state]') && [...header.querySelectorAll<HTMLElement>('[role="tab"]')].find(el => el.textContent?.trim() === '已归档');
    const importer = header.querySelector<HTMLElement>('[aria-label="导入完整工程"]');
    const tablist = header.querySelector<HTMLElement>('[role="tablist"]');
    if (!archived || !importer || !tablist) throw new Error('The real project toolbar controls are missing.');
    const a = measure(archived), b = measure(importer);
    return {
      viewport: { width: innerWidth, height: innerHeight }, header: box(header.getBoundingClientRect()),
      archived: a, importer: b,
      overlap: { width: Math.max(0, Math.min(a.rect.right, b.rect.right) - Math.max(a.rect.left, b.rect.left)), height: Math.max(0, Math.min(a.rect.bottom, b.rect.bottom) - Math.max(a.rect.top, b.rect.top)) },
      tablist: { rect: box(tablist.getBoundingClientRect()), clientWidth: tablist.clientWidth, scrollWidth: tablist.scrollWidth, scrollLeft: tablist.scrollLeft, overflowX: getComputedStyle(tablist).overflowX },
      controls: [...header.querySelectorAll<HTMLElement>('button,input,select')].map(measure),
      page: { clientWidth: document.documentElement.clientWidth, scrollWidth: document.documentElement.scrollWidth },
    };
  });
}

async function capture(page: Page, info: TestInfo, stage: string) {
  const value = await geometry(page), file = info.outputPath(`${stage}-geometry.json`);
  await mkdir(path.dirname(file), { recursive: true });
  await writeFile(file, JSON.stringify({ stage, syntheticBalance: balance, privateFixtureReload: true, ...value }, null, 2));
  await page.screenshot({ path: info.outputPath(`${stage}-viewport.png`), animations: 'disabled' });
  return value;
}

function assertLayout(g: Awaited<ReturnType<typeof geometry>>) {
  expect(g.overlap.width > 0.5 && g.overlap.height > 0.5, `archived/import overlap ${JSON.stringify(g.overlap)}`).toBe(false);
  for (const name of ['导入完整工程', '消息', '积分加油包，支付未开通', '会员中心', '查看积分余额', '打开个人中心', '新建']) {
    const matches = g.controls.filter(control => control.tag === 'BUTTON' && control.name === name);
    expect(matches, `required project action: ${name}`).toHaveLength(1);
    const control = matches[0]!;
    expect(control.rendered, `required project action rendered: ${name}`).toBe(true);
    expect(control.visible.width, `required project action visible width: ${name}`).toBeGreaterThan(0.5);
    expect(control.visible.height, `required project action visible height: ${name}`).toBeGreaterThan(0.5);
  }
  if (g.viewport.width >= 768) {
    const searches = g.controls.filter(control => control.searchInput);
    expect(searches, 'desktop project search input exists').toHaveLength(1);
    const search = searches[0]!;
    expect(search.rendered, 'desktop project search input rendered').toBe(true);
    expect(search.visible.width, 'desktop project search input visible width').toBeGreaterThan(0.5);
    expect(search.visible.height, 'desktop project search input visible height').toBeGreaterThan(0.5);
    expect(search.hitOwnControl, 'desktop project search input center hit-test').toBe(true);
  }
  for (const control of g.controls.filter(value => value.rendered)) {
    const label = `${control.name} ${JSON.stringify(control.rect)}`;
    // A horizontally scrollable tab may be partly outside its scrollport. All
    // other visible controls must keep their entire box inside the viewport.
    if (control.role !== 'tab') {
      expect(Math.abs(control.visible.width - control.rect.width), `entire control width visible: ${label}`).toBeLessThanOrEqual(0.5);
      expect(Math.abs(control.visible.height - control.rect.height), `entire control height visible: ${label}`).toBeLessThanOrEqual(0.5);
      expect(control.rect.left, label).toBeGreaterThanOrEqual(-0.5);
      expect(control.rect.top, label).toBeGreaterThanOrEqual(-0.5);
      expect(control.rect.right, label).toBeLessThanOrEqual(g.viewport.width + 0.5);
      expect(control.rect.bottom, label).toBeLessThanOrEqual(g.viewport.height + 0.5);
    }
    if (control.visible.width <= 0.5 || control.visible.height <= 0.5) continue;
    if (!control.disabled) expect(control.hitOwnControl, `center hit-test: ${label}; hit=${JSON.stringify(control.hit)}`).toBe(true);
    for (const text of control.text) {
      expect(text.rect.left, `${label}: ${text.value}`).toBeGreaterThanOrEqual(control.rect.left - 0.5);
      expect(text.rect.right, `${label}: ${text.value}`).toBeLessThanOrEqual(control.rect.right + 0.5);
      expect(text.rect.top, `${label}: ${text.value}`).toBeGreaterThanOrEqual(control.rect.top - 0.5);
      expect(text.rect.bottom, `${label}: ${text.value}`).toBeLessThanOrEqual(control.rect.bottom + 0.5);
    }
  }
  expect(g.page.scrollWidth).toBeLessThanOrEqual(g.page.clientWidth);
}

for (const [width, height] of sizes) test(`project toolbar ${width}x${height} keeps filters and actions reachable`, async ({ page }, info) => {
  await page.setViewportSize({ width, height });
  const f = await prepare(page, { listedProject: true, startPath: '/#projects' });
  // A seven-digit read DTO reproduces the real toolbar width pressure. This
  // exact override retains the helper's reject-all-writes/unknown-API boundary.
  await page.route('**/api/v1/billing', async route => {
    const request = route.request(), url = new URL(request.url());
    if (url.origin !== new URL(info.project.use.baseURL as string).origin || url.pathname !== '/api/v1/billing' || url.search) { f.ledger.unhandled.push(url.href); return route.abort('blockedbyclient'); }
    if (request.method() !== 'GET') { f.ledger.writes.push(`${request.method()} ${url.pathname}`); return route.abort('blockedbyclient'); }
    f.ledger.reads.push(url.pathname);
    await route.fulfill({ json: { plans: [], paymentReady: false, balance, subscriptionCredits: 0, topupCredits: balance, subscription: null, orders: [], planIntent: null, planIntentRevision: 0, settledCredits: 0, redemptionConfigured: false } });
  });
  await page.reload({ waitUntil: 'domcontentloaded' });
  await page.waitForFunction(() => document.querySelector('.entry-balance-value')?.textContent === '2,384,731');
  await page.locator('.project-card').first().waitFor({ state: 'visible' });
  await page.evaluate(async () => { await document.fonts.ready; });
  const unavailableTopup = page.getByRole('button', { name: '积分加油包，支付未开通', exact: true });
  await expect(unavailableTopup).toBeVisible();
  await expect(unavailableTopup).toHaveText('积分（未开通支付）');
  const initial = await capture(page, info, 'initial');
  assertLayout(initial);
  const list = page.locator('.topbar [role="tablist"]'), tabs = list.getByRole('tab');
  await expect(tabs).toHaveText(tabNames);
  const all = list.getByRole('tab', { name: '全部', exact: true });
  const archived = list.getByRole('tab', { name: '已归档', exact: true });
  await all.focus(); await page.keyboard.press('End');
  await expect(archived).toBeFocused(); await expect(archived).toHaveAttribute('aria-selected', 'true');
  const keyboardEnd = await capture(page, info, 'keyboard-end');
  assertLayout(keyboardEnd);
  expect(keyboardEnd.archived.visible.width).toBeGreaterThan(0);
  expect(keyboardEnd.archived.hitOwnControl).toBe(true);
  await page.keyboard.press('Home');
  for (let i = 0; i < tabNames.length; i++) {
    if (i) await page.keyboard.press('ArrowRight');
    const tab = list.getByRole('tab', { name: tabNames[i], exact: true });
    await expect(tab).toBeFocused(); await expect(tab).toHaveAttribute('aria-selected', 'true');
  }
  await page.keyboard.press('Home'); await expect(all).toHaveAttribute('aria-selected', 'true');
  await expect(page.locator('.project-card h3')).toHaveText([f.snapshot.project.name]);
  await page.getByRole('button', { name: '导入完整工程', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: '导入完整工程', exact: true });
  await expect(dialog).toBeVisible(); await page.keyboard.press('Escape'); await expect(dialog).toBeHidden();
  const final = await capture(page, info, 'after-import-escape'); assertLayout(final);
  await expect(page.locator('.project-card h3')).toHaveText([f.snapshot.project.name]);
  expect(f.ledger.writes).toEqual([]); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
  expect(f.ledger.popups).toBe(0); expect(f.ledger.externalNavigation).toEqual([]);
  expect(f.ledger.documents).toHaveLength(2); // Initial fixture entry plus its explicit private reload.
});
