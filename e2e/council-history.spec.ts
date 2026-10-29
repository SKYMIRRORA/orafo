import { writeFile } from 'node:fs/promises';
import { expect, test, type Page, type Route } from '@playwright/test';
import { evidence, prepare, recordLedger } from './help-test-fixtures';
import type { CouncilAction, CouncilOverview, CouncilReport } from '../web/lib/orafo/council';

const id = (n: number) => `cf000000-0000-4000-8000-${String(n).padStart(12, '0')}`;
const stamp = '2026-10-25T12:00:00+08:00';
const config = { enabled: false, aiEnabled: false, dailyHour: 9, timezone: 'Asia/Singapore', maxModelCalls: 16, maxOutputTokens: 1500, revision: 1 };
const health = { projects: 0, activeRuns: 0, failedRuns: 0, unknownRuns: 0, observedAt: stamp, evidence: [], gaps: [] };
const event = (n: number) => ({ from: 'proposed', to: 'accepted', verification: `原事件${n}：当时记录的决定🙂\r\n保留原说明`, actorId: id(90), changedAt: stamp });
const action = (n: number, title: string, count = 3): CouncilAction => ({ id: id(n), title, rationale: '原行动依据', priority: 'P1', status: 'accepted', verification: '原决定说明', revision: count + 1, history: Array.from({ length: count }, (_, i) => event(i + 1)) });
function reports(offset = 0) {
 const base = { engine: 'rules' as const, state: 'succeeded', createdAt: stamp, updatedAt: stamp, config, health, findings: [], discussion: [], gaps: [], revision: 1 };
 const original = action(offset + 4, `${offset ? 'B' : 'A'}原行动当前存档`, 70);
 const prior = { ...base, id: id(offset + 2), day: '2026-10-24', summary: `${offset ? 'B' : 'A'}原日报摘要`, actions: [], repairReviews: [{ requestId: id(offset + 8), targetRunId: id(offset + 9), actorId: id(90), reviewedAt: stamp, reviewNotes: ['原修订说明'], previousActions: [original] }] } as CouncilReport;
 const second = { ...base, id: id(offset + 3), day: '2026-10-23', summary: '另一份原日报', actions: [action(offset + 5, '第二原行动正文')] } as CouncilReport;
 const main = { ...base, id: id(offset + 1), day: '2026-10-25', summary: `${offset ? 'B' : 'A'}当前日报`, actions: [action(offset + 6, '当前行动')], carryoverActions: [{ reportId: prior.id, day: prior.day, action: { ...original, title: '昨日快照行动', history: [event(1)] } }, { reportId: second.id, day: second.day, action: second.actions[0] }] } as CouncilReport;
 return { main, prior, second };
}

async function fixture(page: Page) {
 const consoleErrors: string[] = [];
 page.on('console', message => { if (message.type() === 'error') consoleErrors.push(message.text()); });
 const f = await prepare(page, { developer: true, savedDraft: '' });
 let current = reports();
 let read = async (route: Route, report: CouncilReport) => { await route.fulfill({ json: report }); };
 await page.route('**/api/v1/council**', async route => {
  const req = route.request(), url = new URL(req.url());
  if (req.method() !== 'GET') return route.fallback();
  f.ledger.reads.push(url.pathname + url.search);
  if (url.pathname === '/api/v1/council') {
   const overview = { config, health, reports: [current.main], signals: [], roster: [], productTeam: [], capabilities: { aiSupported: false, schedulerSupported: false, observationToolsSupported: false, externalMonitoring: false, automaticFixes: false, pollSeconds: 30 } } as CouncilOverview;
   return route.fulfill({ json: overview });
  }
  const report = [current.main, current.prior, current.second].find(report => url.pathname === `/api/v1/council/reports/${report.id}`);
  if (report) return read(route, report);
  f.ledger.unhandled.push(url.pathname); return route.abort('blockedbyclient');
 });
 return { ...f, consoleErrors, get reports() { return current; }, setReports(value: ReturnType<typeof reports>) { current = value; }, setRead(value: typeof read) { read = value; }, async open() { await page.evaluate(() => { location.hash = '#developer/council'; window.dispatchEvent(new PopStateEvent('popstate')); }); await expect(page.getByRole('heading', { name: '智囊团', exact: true })).toBeVisible(); await expect(page.getByText(current.main.summary, { exact: true })).toBeVisible(); } };
}
const reader = (page: Page) => page.getByRole('dialog', { name: '原日报与行动记录', exact: true });
const editor = (page: Page) => page.getByRole('dialog', { name: '记录处理决定', exact: true });
async function record(page: Page, f: Awaited<ReturnType<typeof fixture>>, name: string, expectedConsoleErrors: string[] = []) {
 expect(f.ledger.writes).toEqual([]); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]); expect(f.consoleErrors).toEqual(expectedConsoleErrors); expect(f.ledger.externalNavigation).toEqual([]); expect(f.ledger.popups).toBe(0);
 await writeFile(`${evidence}/${name}.json`, JSON.stringify({ scope: 'Actual ordinary App developer/council shell with explicit GET fixtures, no live business HTTP or provider.', consoleErrors: f.consoleErrors, ...f.ledger }, null, 2));
}
test.afterEach(recordLedger);

for (const width of [1280, 390, 320]) test(`ordinary Council history is complete and returns to the same unsent editor at ${width}`, async ({ page }) => {
 await page.clock.install();
 await page.setViewportSize({ width, height: width===320?650:width===390?844:900 }); const f = await fixture(page); await f.open();
 await expect(page.getByText(/以下是当时接续的历史快照/)).toBeVisible();
 await page.getByRole('button', { name: '读取原日报中的这项行动', exact: true }).first().click();
 await expect(reader(page)).toContainText('A原行动当前存档'); await expect(reader(page)).toContainText('原综合修订前的历史');
 const history = reader(page).locator('.council-action-history'); await history.locator('summary').click();
 await expect(history.locator('li')).toHaveCount(70); await history.locator('li').last().scrollIntoViewIfNeeded(); await expect(history.locator('li').last()).toContainText('原事件70');
 const size = await reader(page).evaluate(element => { const box = element.getBoundingClientRect(); return { left: box.left, right: box.right, viewport: innerWidth, scroll: element.scrollWidth, width: element.clientWidth }; });
 expect(size.left).toBeGreaterThanOrEqual(0); expect(size.right).toBeLessThanOrEqual(size.viewport); expect(size.scroll).toBeLessThanOrEqual(size.width + 1);
 await expect(reader(page).getByRole('button', { name: /保存决定|发起模型|生成报告/ })).toHaveCount(0);
 await page.screenshot({ path: `${evidence}/council-history-reader-${width}.png` });
 await reader(page).getByRole('button', { name: '返回当前编辑', exact: true }).click();
 await expect(page.getByRole('combobox', { name: '选择历史报告', exact: true })).toHaveValue(f.reports.main.id);
 await page.getByRole('button', { name: '记录处理决定', exact: true }).click();
 const input = editor(page).getByRole('textbox'), draft = '未发送的决定与验证说明🙂。\n'.repeat(30);
 await input.fill(draft); await input.evaluate(node => { (node as HTMLTextAreaElement).setSelectionRange(7, 19, 'forward'); node.scrollTop = 80; });
 const original = await input.elementHandle();
 await editor(page).getByRole('button', { name: '查看已记录处理历史', exact: true }).click(); await expect(reader(page)).toContainText('当前行动');
 // A quiet overview may advance the server revision while the original edit
 // remains open. Reading history must preserve the old text and disable stale saves.
 const changed = structuredClone(f.reports); changed.main.actions[0].revision++; changed.main.actions[0].verification = '其他窗口的新版本'; f.setReports(changed);
 const readsBefore = f.ledger.reads.filter(path => path === '/api/v1/council').length;
 await page.clock.fastForward(30_000);
 await expect.poll(() => f.ledger.reads.filter(path => path === '/api/v1/council').length).toBeGreaterThan(readsBefore);
 await reader(page).getByRole('button', { name: '返回当前编辑', exact: true }).click();
 await expect(input).toHaveValue(draft); expect(await input.evaluate((node, before) => node === before, original)).toBe(true);
 await input.focus(); expect(await input.evaluate(node => ({ start: (node as HTMLTextAreaElement).selectionStart, end: (node as HTMLTextAreaElement).selectionEnd }))).toEqual({ start: 7, end: 19 });
 await expect(editor(page).getByRole('button', { name: '保存决定', exact: true })).toBeDisabled();
 await expect(editor(page).locator('[data-slot="dialog-footer"] button')).toHaveCount(3);
 for(const button of await editor(page).locator('[data-slot="dialog-footer"] button').all()) {
  await button.scrollIntoViewIfNeeded();
  const box=await button.boundingBox(); expect(box).not.toBeNull(); expect(box!.x).toBeGreaterThanOrEqual(0); expect(box!.x+box!.width).toBeLessThanOrEqual(width);
 }
 await page.screenshot({ path: `${evidence}/council-history-${width}.png` });
 await record(page, f, `council-history-${width}`);
});

test('closed and late original reads cannot replace another action, and revoked reads clear the original body', async ({ page }) => {
 const f = await fixture(page); await f.open();
 let release!: () => void, start!: () => void, finish!: () => void;
 const held = new Promise<void>(resolve => { release = resolve; }), started = new Promise<void>(resolve => { start = resolve; }), completed = new Promise<void>(resolve => { finish = resolve; });
 f.setRead(async (route, report) => { if (report.id === f.reports.prior.id) { start(); await held; try { await route.fulfill({ json: report }); } finally { finish(); } } else await route.fulfill({ json: report }); });
 await page.getByRole('button', { name: '读取原日报中的这项行动', exact: true }).first().click(); await started;
 await reader(page).getByRole('button', { name: '返回当前编辑', exact: true }).click();
 await page.getByRole('button', { name: '读取原日报中的这项行动', exact: true }).nth(1).click(); await expect(reader(page)).toContainText('第二原行动正文');
 release(); await completed; await page.waitForLoadState('networkidle');
 await expect(reader(page)).toContainText('第二原行动正文'); await expect(reader(page)).not.toContainText('A原行动当前存档');
 f.setRead(async route => { await route.fulfill({ status: 403, json: { code: 'forbidden', message: 'fixture revoked' } }); });
 await reader(page).getByRole('button', { name: '重新读取原记录', exact: true }).click();
 await expect(reader(page).getByRole('alert')).toContainText('访问权限已失效'); await expect(reader(page)).not.toContainText('第二原行动正文');
 await record(page, f, 'council-history-late-revoked', ['Failed to load resource: the server responded with a status of 403 (Forbidden)']);
});

test('a pending A action GET cannot populate the Council after a verified B account switch', async ({ page }) => {
 const f = await fixture(page); await f.open();
 let release!: () => void, start!: () => void, finish!: () => void;
 const held = new Promise<void>(resolve => { release = resolve; }), started = new Promise<void>(resolve => { start = resolve; }), completed = new Promise<void>(resolve => { finish = resolve; });
 const originalId = f.reports.prior.id;
 f.setRead(async (route, report) => { if (report.id === originalId) { start(); await held; try { await route.fulfill({ json: report }); } finally { finish(); } } else await route.fulfill({ json: report }); });
 await page.getByRole('button', { name: '读取原日报中的这项行动', exact: true }).first().click(); await started;
 const b = { ...f.session, user: { ...f.session.user, id: id(91), name: 'B独立用户' }, workspace: { ...f.session.workspace, id: id(92), name: 'B独立工作室' }, csrfToken: 'council-history-B-fixture-only' };
 f.setReports(reports(100)); f.setSession(b);
 await page.evaluate(() => window.dispatchEvent(new StorageEvent('storage', { key: 'orafo:session-change:v1', newValue: JSON.stringify({ version: 1, source: 'council-history-independent-account', nonce: crypto.randomUUID() }) })));
 await expect(page.getByRole('button', { name: '设置', exact: true })).toContainText('B独立工作室');
 await f.open(); release(); await completed; await page.waitForLoadState('networkidle');
 await expect(page.getByText('B当前日报', { exact: true })).toBeVisible(); await expect(page.getByText('A原行动当前存档', { exact: true })).toHaveCount(0); await expect(reader(page)).toBeHidden();
 expect(await page.evaluate(() => (window as Window & { __helpEntryPageIdentity: string }).__helpEntryPageIdentity)).toBe(f.identity);
 await record(page, f, 'council-history-account-late');
});

test('fresh developer focus verification restores only explicit user input after an original GET and keeps its stale CAS baseline', async ({ page }) => {
 const f = await fixture(page); await f.open();
 await page.getByRole('button', { name: '记录处理决定', exact: true }).click();
 const draft = '仅人工输入的未发送说明🙂。\n'.repeat(15), input = editor(page).getByRole('textbox');
 await input.fill(draft); await editor(page).getByRole('combobox').selectOption('in_progress');
 const originalDOM = await input.elementHandle();
 const changed = structuredClone(f.reports); changed.main.actions[0].revision++; changed.main.actions[0].verification = '服务器新决定正文，不能从旧草稿缓存恢复'; f.setReports(changed);
 const reads = f.ledger.reads.filter(path => path === `/api/v1/council/reports/${changed.main.id}`).length;
 await page.evaluate(() => window.dispatchEvent(new Event('focus')));
 const recovery = page.getByRole('region', { name: '未发送的处理决定', exact: true });
 await expect(recovery.getByRole('button', { name: '核对原记录并恢复输入', exact: true })).toBeVisible();
 expect(await originalDOM!.evaluate(node => node.isConnected)).toBe(false);
 await expect(editor(page)).toBeHidden();
 expect(f.ledger.reads.filter(path => path === `/api/v1/council/reports/${changed.main.id}`).length).toBe(reads);
 await recovery.getByRole('button', { name: '核对原记录并恢复输入', exact: true }).click();
 await expect(editor(page).getByRole('textbox')).toHaveValue(draft); await expect(editor(page).getByRole('combobox')).toHaveValue('in_progress');
 await expect(editor(page)).toContainText('原行动版本或可用操作已变化'); await expect(editor(page).getByRole('button', { name: '保存决定', exact: true })).toBeDisabled();
 expect(f.ledger.reads.filter(path => path === `/api/v1/council/reports/${changed.main.id}`).length).toBe(reads + 1);
 await record(page, f, 'council-history-focus-recovery');
});

for (const patch of [{ authorityId: id(95) }, { accessEpoch: '2' }]) test(`a new verified cache scope ${JSON.stringify(patch)} cannot read an old pure action draft`, async ({ page }) => {
 const f = await fixture(page); await f.open();
 await page.getByRole('button', { name: '记录处理决定', exact: true }).click();
 await editor(page).getByRole('textbox').fill('旧服务的纯人工输入，不得读入新scope');
 let release!: () => void, start!: () => void, finish!: () => void;
 const held = new Promise<void>(resolve => { release = resolve; }), started = new Promise<void>(resolve => { start = resolve; }), completed = new Promise<void>(resolve => { finish = resolve; });
 f.setRead(async (route, report) => { start(); await held; try { await route.fulfill({ json: report }); } finally { finish(); } });
 await editor(page).getByRole('button', { name: '查看已记录处理历史', exact: true }).click(); await started;
 let bootstraps = 0;
 await page.route('**/api/v1/cache/bootstrap', async route => {
  if (route.request().method() !== 'GET') return route.fallback();
  bootstraps++; f.ledger.reads.push('/api/v1/cache/bootstrap');
  await route.fulfill({ json: { schemaVersion: 1, authorityId: 'df417fb5-0d37-482d-851f-991adbf98511', dataEpoch: '1', accessEpoch: '1', workspaceId: f.session.workspace.id, actorId: f.session.user.id, serverTime: stamp, ...patch } });
 });
 await page.route('**/api/v1/cache/drafts?*', async route => { if(route.request().method()!=='GET')return route.fallback();f.ledger.reads.push(new URL(route.request().url()).pathname);await route.fulfill({json:{draft:null}}); });
 await page.evaluate(() => window.dispatchEvent(new StorageEvent('storage', { key: 'orafo:session-change:v1', newValue: JSON.stringify({ version: 1, source: 'council-new-cache-scope', nonce: crypto.randomUUID() }) })));
 await expect.poll(() => bootstraps).toBeGreaterThan(0); await f.open();
 release(); await completed; await page.waitForLoadState('networkidle');
 await expect(reader(page)).toBeHidden();
 await expect(page.getByRole('region', { name: '未发送的处理决定', exact: true })).toHaveCount(0);
 await page.getByRole('button', { name: '记录处理决定', exact: true }).click();
 await expect(editor(page).getByRole('textbox')).toHaveValue('原决定说明');
 await record(page, f, `council-history-scope-${Object.keys(patch)[0]}`);
});

test('an old A draft recovery GET cannot populate B or create a B draft', async ({ page }) => {
 const f = await fixture(page); await f.open();
 await page.getByRole('button', { name: '记录处理决定', exact: true }).click(); await editor(page).getByRole('textbox').fill('A未发送的恢复文字');
 await page.evaluate(() => window.dispatchEvent(new Event('focus')));
 const recovery = page.getByRole('region', { name: '未发送的处理决定', exact: true });
 await expect(recovery.getByRole('button', { name: '核对原记录并恢复输入', exact: true })).toBeVisible();
 let release!: () => void, start!: () => void, finish!: () => void;
 const held = new Promise<void>(resolve => { release = resolve; }), started = new Promise<void>(resolve => { start = resolve; }), completed = new Promise<void>(resolve => { finish = resolve; });
 const originalId = f.reports.main.id;
 f.setRead(async (route, report) => { if (report.id === originalId) { start(); await held; try { await route.fulfill({ json: report }); } finally { finish(); } } else await route.fulfill({ json: report }); });
 await recovery.getByRole('button', { name: '核对原记录并恢复输入', exact: true }).click(); await started;
 f.setReports(reports(100)); f.setSession({ ...f.session, user: { ...f.session.user, id: id(91), name: 'B用户' }, workspace: { ...f.session.workspace, id: id(92), name: 'B独立工作室' }, csrfToken: 'council-draft-B-fixture' });
 await page.evaluate(() => window.dispatchEvent(new StorageEvent('storage', { key: 'orafo:session-change:v1', newValue: JSON.stringify({ version: 1, source: 'council-draft-recovery-B', nonce: crypto.randomUUID() }) })));
 await expect(page.getByRole('button', { name: '设置', exact: true })).toContainText('B独立工作室'); await f.open();
 release(); await completed; await page.waitForLoadState('networkidle');
 await expect(editor(page)).toBeHidden(); await expect(page.getByRole('region', { name: '未发送的处理决定', exact: true })).toHaveCount(0);
 await expect(page.getByText('B当前日报', { exact: true })).toBeVisible();
 await record(page, f, 'council-history-draft-recovery-account');
});
