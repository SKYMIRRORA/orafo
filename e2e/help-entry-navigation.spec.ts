import { mkdir, writeFile } from 'node:fs/promises';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { resolve } from 'node:path';
import { expect, test, type ElementHandle, type Locator, type Page } from '@playwright/test';
import { ids, snapshotFixture } from '../web/lib/orafo/fixtures';
import type { Snapshot } from '../web/lib/orafo/types';

const evidence = process.env.ORAFO_HELP_EVIDENCE ? resolve(process.env.ORAFO_HELP_EVIDENCE) : fileURLToPath(new URL('../.local/help-links-20261024/browser-evidence/', import.meta.url));
const catalog = JSON.parse(readFileSync(new URL('../docs/help/catalog.json', import.meta.url), 'utf8')) as { id: string; title: string; file: string }[];
const actions = JSON.parse(readFileSync(new URL('../docs/help/actions.json', import.meta.url), 'utf8')) as Record<string, { label: string; project: boolean }>;
const homeDraft = '首页尚未发送的构想，返回后继续修改这一句。';
const projectDraft = '工程里尚未发送的问题，保留人物与镜头。';
const scriptDraft = '这份剧本创作指令尚未发送，请保留原句和光标。';
const secondProjectId = '11111111-1111-4111-8111-111111111112';
const secondBranchId = '22222222-2222-4222-8222-222222222223';
const session = {
  role: 'owner', developer: false,
  user: { id: 'fa417fb5-0d37-482d-851f-991adbf98511', name: '帮助入口验收用户', role: 'owner' },
  workspace: { id: 'be5a394e-780c-4c2a-b8c1-c96ddf2b9459', name: '隔离帮助入口验收', role: 'owner' },
  csrfToken: 'help-entry-fixture-only',
};
type Ledger = { reads: string[]; writes: string[]; unhandled: string[]; documents: string[]; popups: number; pageErrors: string[]; externalNavigation: string[] };
const ledgers = new WeakMap<Page, Ledger>();
type Draft = { handle: ElementHandle<HTMLInputElement | HTMLTextAreaElement>; value: string; start: number; end: number; scroll: number };
const help = (page: Page) => page.getByRole('dialog', { name: '帮助中心', exact: true });
const reader = (page: Page) => help(page).getByRole('main', { name: '帮助正文', exact: true });
const original = (page: Page) => page.getByRole('button', { name: '返回原创作', exact: true });
const returnHelp = (page: Page) => page.getByRole('button', { name: '返回帮助', exact: true });

function projectFixture(): Snapshot {
  const snapshot = snapshotFixture();
  snapshot.project.name = '帮助入口只读工程';
  snapshot.assets = []; snapshot.takes = []; snapshot.clips = [];
  // A saved empty picture track is sufficient for viewing an existing timeline;
  // opening help must not assemble missing tracks or clips through commands.
  snapshot.tracks = [{ id: '7f571910-2a44-4c20-a474-d3457fded8cb', kind: 'video', name: '画面', order: 0, revision: 1 }];
  snapshot.entities = snapshot.entities.filter(entity => !['reference', 'image'].includes(entity.type));
  const retained = new Set(snapshot.entities.map(entity => entity.id));
  snapshot.boardItems = snapshot.boardItems.filter(item => retained.has(item.entityId));
  return snapshot;
}

async function prepare(page: Page, options: { project?: boolean; listedProject?: boolean; twoProjects?: boolean; unavailable?: 403 | 404; role?: 'owner' | 'editor' } = {}) {
  await mkdir(evidence, { recursive: true });
  const snapshot = projectFixture();
  const role = options.role ?? 'owner';
  const currentSession = { ...session, role, user: { ...session.user, role }, workspace: { ...session.workspace, role } };
  const remap = new Map([[ids.project, secondProjectId], [ids.branch, secondBranchId]]);
  const second = JSON.parse(JSON.stringify(snapshot).replace(/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/gi, value => {
    if (!remap.has(value)) remap.set(value, (0xe0000000 + remap.size).toString(16) + value.slice(8));
    return remap.get(value)!;
  })) as Snapshot;
  second.project.name = '另一个只读工程';
  const snapshots = options.twoProjects ? [snapshot, second] : [snapshot];
  type DelayedRead = { projectId: string; start: () => void; wait: Promise<void>; finish: () => void };
  let delayed: DelayedRead | undefined;
  const delayNextSnapshot = (projectId = ids.project) => {
    if (delayed) throw new Error('A delayed read is already pending');
    let start!: () => void, release!: () => void, finish!: () => void, received = false;
    const started = new Promise<void>(resolve => { start = () => { received = true; resolve(); }; });
    const wait = new Promise<void>(resolve => { release = resolve; });
    const completed = new Promise<void>(resolve => { finish = resolve; });
    delayed = { projectId, start, wait, finish };
    return { started, release, completed, get received() { return received; } };
  };
  const ledger: Ledger = { reads: [], writes: [], unhandled: [], documents: [], popups: 0, pageErrors: [], externalNavigation: [] };
  const configuredBaseURL = test.info().project.use.baseURL;
  if (typeof configuredBaseURL !== 'string') throw new Error('A loopback test baseURL is required.');
  const allowedOrigin = new URL(configuredBaseURL).origin;
  ledgers.set(page, ledger);
  await page.addInitScript(() => { Object.defineProperty(window, '__helpEntryPageIdentity', { value: crypto.randomUUID() }); });
  page.on('popup', popup => { ledger.popups++; void popup.close(); });
  page.on('pageerror', error => ledger.pageErrors.push(error.message));
  page.on('framenavigated', frame => { if (frame === page.mainFrame() && frame.url() !== 'about:blank' && new URL(frame.url()).origin !== allowedOrigin) ledger.externalNavigation.push(frame.url()); });
  page.on('request', request => { if (request.isNavigationRequest() && request.frame() === page.mainFrame()) ledger.documents.push(request.url()); });
  await page.route('**/__orafo/dev-session', route => route.abort('blockedbyclient'));
  await page.route('**/api/v1/**', async route => {
    const request = route.request(), url = new URL(request.url()), pathname = url.pathname;
    if (request.method() !== 'GET') { ledger.writes.push(`${request.method()} ${pathname}`); return route.abort('blockedbyclient'); }
    ledger.reads.push(pathname + url.search);
    const project = snapshots.find(value => pathname === `/api/v1/projects/${value.project.id}`);
    if (project) {
      if (options.unavailable && project === snapshot) return route.fulfill({ status: options.unavailable, json: { code: options.unavailable === 403 ? 'forbidden' : 'not_found', message: '隔离夹具：工程不可读取' } });
      const gate = delayed?.projectId === project.project.id ? delayed : undefined;
      if (gate) { delayed = undefined; gate.start(); await gate.wait; }
      try { await route.fulfill({ json: project }); } finally { gate?.finish(); }
      return;
    }
    if (pathname === '/api/v1/runtime/runs') {
      if (!snapshots.some(value => url.searchParams.get('projectId') === value.project.id && url.searchParams.get('branchId') === value.project.branchId)) { ledger.unhandled.push(pathname + url.search); return route.abort('blockedbyclient'); }
      return route.fulfill({ json: { runs: [] } });
    }
    const bodies: Record<string, unknown> = {
      '/api/v1/auth/status': { needsSetup: false }, '/api/v1/auth/session': currentSession,
      '/api/v1/projects/page': { projects: (options.project || options.listedProject) && !options.unavailable ? snapshots.map(value => value.project) : [], hasMore: false },
      '/api/v1/runtime/capabilities': { capabilities: [] },
      '/api/v1/runtime/usage': { caps: { images: null }, used: { images: 0, videoSeconds: 0, speechSeconds: 0, textTokens: 0 }, project: null },
      '/api/v1/messages/unread': { count: 0 }, '/api/v1/messages': { items: [], unread: 0, truncated: false },
      '/api/v1/messages/manage': { items: [], readers: 1, truncated: false },
      '/api/v1/runtime/personal/conversations': { conversations: [], nextCursor: null },
      '/api/v1/billing': { plans: [], paymentReady: false, balance: 0, subscriptionCredits: 0, topupCredits: 0, subscription: null, orders: [] },
      '/api/v1/personal-agent/profile': { name: '小拍', instructions: '', revision: 1 },
      '/api/v1/personal-agent/memories': { memories: [] },
      '/api/v1/runtime/node-conversations': { conversations: [], nextCursor: null },
      '/api/v1/uploads': { items: [], quota: { limits: { image: 10000, video: 10000, audio: 10000, text: 10000 }, usedBytes: 0, reservedBytes: 0, limitBytes: 10000 } },
      '/api/v1/knowledge/memes': { items: [], updatedAt: '2026-10-24T00:00:00Z', refresh: { state: 'idle', message: '' }, sources: [], automation: { enabled: false, intervalMinutes: 30 }, truncated: false },
      '/api/v1/members': { items: [{ id: currentSession.user.id, name: currentSession.user.name, role, revision: 1, disabled: false }] },
      '/api/v1/invitations': { items: [] },
      '/api/v1/workspace/audit': { items: [] },
      [`/api/v1/projects/${ids.project}/creation-process`]: { items: [], watermark: { asOf: '2026-10-24T00:00:00Z', projectRevision: snapshot.project.revision, commandCount: 0, runCount: 0, eventCount: 0, attemptCount: 0, privateScope: 'current-author', complete: true, omissions: [], runSequences: {} } },
      [`/api/v1/projects/${ids.project}/creation-versions`]: { items: [] },
      [`/api/v1/projects/${ids.project}/creation-shares`]: { items: [] },
    };
    if (Object.hasOwn(bodies, pathname)) return route.fulfill({ json: bodies[pathname] });
    ledger.unhandled.push(pathname + url.search);
    return route.abort('blockedbyclient');
  });
  await page.goto(options.project ? `/#editor/${ids.project}` : '/#home', { waitUntil: 'domcontentloaded' });
  if (options.project && !options.unavailable) await expect(page.locator('.free-workspace:visible')).toBeVisible();
  else if (!options.unavailable) await expect(page.getByRole('textbox', { name: '你的创作想法', exact: true })).toBeVisible();
  const identity = await page.evaluate(() => (window as Window & { __helpEntryPageIdentity: string }).__helpEntryPageIdentity);
  return { ledger, snapshot, identity, delayNextSnapshot };
}

test.afterEach(async ({ page }, testInfo) => {
  const ledger = ledgers.get(page);
  if (!ledger) return;
  await mkdir(evidence, { recursive: true });
  await writeFile(`${evidence}/entry-ledger-${testInfo.testId.replace(/[^a-zA-Z0-9_-]/g, '-')}.json`, JSON.stringify({ title: testInfo.title, status: testInfo.status, ...ledger }, null, 2));
  if (testInfo.status !== 'passed' && !page.isClosed()) {
    const geometry = await page.evaluate(() => [...document.querySelectorAll<HTMLElement>('[role="dialog"], [role="alertdialog"], [role="alert"], nav[aria-label="帮助功能返回"]')].map(element => {
      const rect = element.getBoundingClientRect(), style = getComputedStyle(element);
      const ancestors = []; let parent: HTMLElement | null = element;
      while (parent && ancestors.length < 7) { ancestors.push({ tag: parent.tagName, role: parent.getAttribute('role'), className: parent.className, ariaHidden: parent.getAttribute('aria-hidden'), inert: parent.inert, display: getComputedStyle(parent).display }); parent = parent.parentElement; }
      return { tag: element.tagName, className: element.className, role: element.getAttribute('role'), text: element.getAttribute('role') === 'alert' ? element.textContent : undefined, modal: element.getAttribute('aria-modal'), label: element.getAttribute('aria-label'), state: element.getAttribute('data-state'), rect: { x: rect.x, y: rect.y, width: rect.width, height: rect.height }, display: style.display, visibility: style.visibility, pointerEvents: style.pointerEvents, ancestors };
    }));
    await writeFile(`${evidence}/entry-modal-geometry-${testInfo.testId.replace(/[^a-zA-Z0-9_-]/g, '-')}.json`, JSON.stringify(geometry, null, 2));
  }
});

async function settle(dialog: Locator) {
  await expect(dialog).toBeVisible();
  await dialog.evaluate(async element => { await Promise.all(element.getAnimations({ subtree: true }).filter(animation => animation.effect?.getTiming().iterations !== Infinity).map(animation => animation.finished.catch(() => undefined))); });
}

async function openHelp(page: Page) {
  await page.getByRole('button', { name: '打开个人中心', exact: true }).click();
  await page.getByRole('button', { name: '帮助与反馈', exact: true }).click();
  await settle(help(page));
}

async function entry(page: Page, id: string) {
  const article = catalog.find(item => readFileSync(new URL(`../docs/help/${item.file}`, import.meta.url), 'utf8').includes(`](#orafo-open/${id})`));
  expect(article, `An actual Markdown entry exists for ${id}`).toBeTruthy();
  const menu = help(page).getByRole('button', { name: '打开文档目录', exact: true });
  if (await menu.isVisible()) await menu.click();
  await page.getByRole('navigation', { name: '帮助文档目录', exact: true }).getByRole('button', { name: article!.title, exact: true }).click();
  await expect(reader(page).getByRole('heading', { level: 1, name: article!.title, exact: true })).toBeVisible();
  const link = reader(page).locator(`[data-help-action="${id}"]`).first();
  await expect(link).toHaveRole('link');
  await expect(link).toHaveAttribute('type', 'button');
  await link.scrollIntoViewIfNeeded();
  const scroll = await reader(page).evaluate(element => element.scrollTop);
  return { link, article: article!, scroll };
}

async function launch(page: Page, id: string) {
  const source = await entry(page, id);
  await source.link.click();
  await expect(help(page)).toBeHidden();
  await expect(returnHelp(page)).toBeVisible();
  await expect(original(page)).toBeVisible();
  return source;
}

async function expectReading(page: Page, source: Awaited<ReturnType<typeof entry>>) {
  await settle(help(page));
  await expect(reader(page).getByRole('heading', { level: 1, name: source.article.title, exact: true })).toBeAttached();
  await expect.poll(() => reader(page).evaluate(element => element.scrollTop)).toBe(source.scroll);
  expect(await help(page).evaluate(element => element.contains(document.activeElement))).toBe(true);
}

async function capture(field: Locator, value: string): Promise<Draft> {
  await field.fill(value);
  await field.focus();
  const start = 3, end = 9;
  await field.evaluate((element, range) => { (element as HTMLInputElement).setSelectionRange(...range); }, [start, end] as [number, number]);
  const handle = await field.elementHandle() as ElementHandle<HTMLInputElement | HTMLTextAreaElement>;
  return { handle, value, start, end, scroll: await field.evaluate(element => element.scrollTop) };
}

async function expectDraft(field: Locator, saved: Draft, focused = true) {
  await expect(field.page().getByRole('navigation', { name: '帮助功能返回', exact: true })).toHaveCount(0);
  expect(await saved.handle.evaluate(element => element.isConnected), 'Original draft DOM remains mounted').toBe(true);
  expect(await field.evaluate((element, previous) => element === previous, saved.handle)).toBe(true);
  await expect(field).toHaveValue(saved.value);
  if (focused) await expect(field).toBeFocused();
  expect(await field.evaluate(element => ({ start: (element as HTMLInputElement).selectionStart, end: (element as HTMLInputElement).selectionEnd, scroll: element.scrollTop }))).toEqual({ start: saved.start, end: saved.end, scroll: saved.scroll });
}

async function proof(page: Page, name: string, prepared: Awaited<ReturnType<typeof prepare>>, extra: Record<string, unknown> = {}) {
  expect(prepared.ledger.writes).toEqual([]);
  expect(prepared.ledger.unhandled).toEqual([]);
  expect(prepared.ledger.popups).toBe(0);
  expect(prepared.ledger.pageErrors).toEqual([]);
  expect(prepared.ledger.externalNavigation).toEqual([]);
  expect(prepared.ledger.documents).toHaveLength(1);
  expect(await page.evaluate(() => (window as Window & { __helpEntryPageIdentity: string }).__helpEntryPageIdentity)).toBe(prepared.identity);
  await writeFile(`${evidence}/${name}.json`, JSON.stringify({ ...prepared.ledger, samePageInstance: true, finalHash: new URL(page.url()).hash, ...extra }, null, 2));
}

async function expectDestination(page: Page, id: string) {
  const selectors: Record<string, string> = {
    'nav.home': '.new-studio-home', 'nav.projects': '.dashboard',
    'nav.assets': '.project-asset-library', 'nav.skills': '.skill-library',
    'nav.knowledge': '.knowledge-library', 'nav.examples': '.inspiration-card',
    'nav.director': '.director-shelf-grid', 'nav.messages': '.platform-messages',
    'open.hooks': '.hook-settings', 'project.timeline': '.film-timeline',
    'project.history': '.generation-history-dialog', 'project.progress': '.progress-drawer',
    'project.shortcuts': '.canvas-shortcut-panel',
  };
  if (selectors[id]) {
    await expect(page.locator(`${selectors[id]}:visible`).first()).toBeVisible();
    if (id === 'nav.projects') expect(new URL(page.url()).hash).toBe('#projects');
    return;
  }
  if (id === 'nav.tools' || id === 'nav.connections') {
    await expect(page.getByRole('searchbox', { name: id === 'nav.tools' ? '搜索创作工具' : '搜索插件与连接', exact: true })).toBeVisible(); return;
  }
  if (id === 'open.settings') { await expect(page.getByRole('tablist', { name: '设置分区', exact: true })).toBeVisible(); return; }
  if (id === 'open.personal-settings') { await expect(page.getByRole('textbox', { name: '协作偏好', exact: true })).toBeVisible(); return; }
  const dialogs: Record<string, string> = { 'open.notifications': '创作动态', 'open.new-project': '新建', 'open.import-archive': '导入完整工程', 'open.team': '工作室成员' };
  if (dialogs[id]) { await expect(page.getByRole('dialog', { name: dialogs[id], exact: true })).toBeVisible(); return; }
  const billing: Record<string, string> = { 'open.membership': '会员订阅', 'open.topup': '积分加油包', 'open.orders': '订阅与订单' };
  if (billing[id]) {
    await expect(page.getByRole('dialog', { name: '会员与积分中心', exact: true })).toBeVisible();
    await expect(page.getByRole('navigation', { name: '会员中心导航', exact: true }).getByRole('button', { name: billing[id], exact: true })).toHaveAttribute('aria-pressed', 'true'); return;
  }
  const skills: Record<string, string> = { 'skill.dialogue': '对白打磨', 'skill.cast': '角色与视觉设定', 'skill.storyboard': '导演分镜' };
  if (skills[id]) { await expect(page.getByRole('heading', { level: 1, name: skills[id], exact: true })).toBeVisible(); return; }
  const views: Record<string, string> = { 'project.workflow': 'workflow', 'project.storyboard': 'dialogue', 'project.assets': 'assets', 'project.records': 'activity' };
  if (views[id]) { await expect(page.locator('.free-workspace:visible')).toHaveAttribute('data-view', views[id]); return; }
  if (id === 'project.script') { await expect(page.getByRole('textbox', { name: '剧本创作指令', exact: true })).toBeVisible(); return; }
  throw new Error(`No concrete destination assertion exists for registered action: ${id}`);
}

async function newProjectReturnLayout(page: Page) {
  const dialog = page.getByRole('dialog', { name: '新建', exact: true });
  await settle(dialog);
  const controls = page.getByRole('navigation', { name: '帮助功能返回', exact: true });
  const submit = dialog.getByRole('button', { name: '进入创作工作台', exact: true });
  await expect(controls).toBeVisible();
  await expect(submit).toBeVisible();
  const [bar, cta, modal] = await Promise.all([controls.boundingBox(), submit.boundingBox(), dialog.boundingBox()]);
  expect(bar).not.toBeNull(); expect(cta).not.toBeNull(); expect(modal).not.toBeNull();
  const overlap = Math.max(0, Math.min(bar!.x + bar!.width, cta!.x + cta!.width) - Math.max(bar!.x, cta!.x)) * Math.max(0, Math.min(bar!.y + bar!.height, cta!.y + cta!.height) - Math.max(bar!.y, cta!.y));
  expect(overlap, 'Help return controls must not cover the original creation CTA').toBe(0);
  expect(bar!.x).toBeGreaterThanOrEqual(modal!.x);
  expect(bar!.y).toBeGreaterThanOrEqual(modal!.y);
  expect(bar!.x + bar!.width).toBeLessThanOrEqual(modal!.x + modal!.width);
  expect(bar!.y + bar!.height).toBeLessThanOrEqual(modal!.y + modal!.height);
  await page.screenshot({ path: `${evidence}/entry-new-project-target.png` });
  return { controls: bar, cta, dialog: modal, overlap };
}

test('entry round trips and browser history preserve the home input DOM, caret and help position', async ({ page }) => {
  const prepared = await prepare(page);
  const field = page.getByRole('textbox', { name: '你的创作想法', exact: true });
  const saved = await capture(field, homeDraft);
  await openHelp(page);
  const source = await launch(page, 'nav.tools');
  await expect(page.getByRole('searchbox', { name: '搜索创作工具', exact: true })).toBeVisible();
  await expect(page.locator('[role="dialog"][aria-label="个人中心菜单"]:visible')).toHaveCount(0);
  await page.screenshot({ path: `${evidence}/entry-home-tools-target.png` });
  await returnHelp(page).click();
  await expectReading(page, source);
  await source.link.click();
  await expect(help(page)).toBeHidden();
  await original(page).click();
  await expectDraft(field, saved);
  expect(new URL(page.url()).hash).toBe('#home');
  await openHelp(page);
  const messageSource = await launch(page, 'nav.messages');
  await page.goBack();
  await expectReading(page, messageSource);
  expect(new URL(page.url()).hash).toBe('#home');
  await page.goForward();
  await expect(help(page)).toBeHidden();
  await expect(returnHelp(page)).toBeVisible();
  await original(page).click();
  await expectDraft(field, saved);
  await proof(page, 'entry-home-history', prepared, { actions: ['nav.tools', 'nav.messages'], sourceArticle: messageSource.article.id, sourceScroll: messageSource.scroll });
});

test('retained project ignores hidden Delete and paste and preserves unsent canvas and script instructions', async ({ page }) => {
  const prepared = await prepare(page, { project: true });
  const field = page.getByRole('textbox', { name: '给创作助手的要求', exact: true });
  const saved = await capture(field, projectDraft);
  const cards = await page.locator('.free-workspace article.free-node').count();
  await page.getByRole('button', { name: '查看创作帮助', exact: true }).click();
  await settle(help(page));
  await launch(page, 'nav.messages');
  await returnHelp(page).focus();
  await page.keyboard.press('Delete');
  await page.evaluate(() => { const data = new DataTransfer(); data.setData('text/plain', '这段粘贴不能进入隐藏工程'); document.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true, cancelable: true })); });
  expect(await page.locator('.free-workspace article.free-node').count()).toBe(cards);
  await original(page).click();
  await expectDraft(field, saved);
  await page.getByRole('button', { name: '故事', exact: true }).click();
  const instruction = page.getByRole('textbox', { name: '剧本创作指令', exact: true });
  const writing = await capture(instruction, scriptDraft);
  await page.getByRole('button', { name: '查看剧本帮助', exact: true }).click();
  await settle(help(page));
  await launch(page, 'nav.tools');
  await original(page).click();
  await settle(page.locator('.script-editor-dialog:visible'));
  await expectDraft(instruction, writing);
  await page.screenshot({ path: `${evidence}/entry-script-source-restored.png` });
  expect(new URL(page.url()).hash).toBe(`#editor/${ids.project}`);
  await proof(page, 'entry-project-drafts', prepared, { projectId: ids.project, branchId: ids.branch, cards, actions: ['nav.messages', 'nav.tools'], unsentScriptInstruction: true });
});

test('settings source dialog retains its unsaved preference DOM and caret across help destinations', async ({ page }) => {
  const prepared = await prepare(page);
  await page.getByRole('button', { name: '打开个人中心', exact: true }).click();
  await page.getByRole('button', { name: '个人中心', exact: true }).click();
  await page.getByRole('tab', { name: '个人智能体', exact: true }).click();
  const preferences = page.getByRole('textbox', { name: '协作偏好', exact: true });
  const preferenceDraft = await capture(preferences, '还没保存的偏好，请先给我三个具体选择。');
  await page.getByRole('button', { name: '查看设置帮助', exact: true }).click();
  await settle(help(page));
  await launch(page, 'nav.tools');
  const toolsSearch = page.getByRole('searchbox', { name: '搜索创作工具', exact: true });
  await toolsSearch.click();
  await toolsSearch.fill('图像');
  await expect(toolsSearch).toHaveValue('图像');
  await expect(toolsSearch).toBeFocused();
  await toolsSearch.clear();
  await returnHelp(page).click();
  await launch(page, 'nav.messages');
  await original(page).click();
  await settle(page.locator('.account-settings:visible'));
  await expectDraft(preferences, preferenceDraft);
  await page.screenshot({ path: `${evidence}/entry-settings-source-restored.png` });
  await proof(page, 'entry-settings-source', prepared, { actions: ['nav.tools', 'nav.messages'] });
});

test('new-project source dialog retains its unsubmitted name, idea, DOM and caret across help destinations', async ({ page }) => {
  const prepared = await prepare(page);
  await page.getByRole('button', { name: '新建创作', exact: true }).click();
  const form = page.getByRole('dialog', { name: '新建', exact: true });
  const title = form.getByRole('textbox', { name: '项目名称', exact: true });
  const titleDraft = await capture(title, '还没提交的新工程名称');
  const idea = form.getByPlaceholder('画面里有谁？故事在哪里发生？你希望它带来什么感受？', { exact: true });
  const ideaDraft = await capture(idea, '这段材料仍在新建表单里，不能因入口跳转而覆盖。');
  await form.getByRole('button', { name: '查看新建帮助', exact: true }).click();
  await settle(help(page));
  await launch(page, 'nav.messages');
  await returnHelp(page).click();
  await launch(page, 'nav.tools');
  const toolsSearch = page.getByRole('searchbox', { name: '搜索创作工具', exact: true });
  await toolsSearch.click();
  await toolsSearch.fill('图像');
  await expect(toolsSearch).toHaveValue('图像');
  await expect(toolsSearch).toBeFocused();
  await toolsSearch.clear();
  await original(page).click();
  await settle(form);
  await expectDraft(title, titleDraft, false);
  await expectDraft(idea, ideaDraft);
  await page.screenshot({ path: `${evidence}/entry-new-form-source-restored.png` });
  await proof(page, 'entry-new-form-source', prepared, { actions: ['nav.messages', 'nav.tools'] });
});

test('project entries without a current project keep help open and offer the existing-project list', async ({ page }) => {
  // A listed and readable project is deliberately not the current project.
  const prepared = await prepare(page, { listedProject: true });
  await openHelp(page);
  const blocked: string[] = [];
  for (const [id, definition] of Object.entries(actions).filter(([, value]) => value.project)) {
    const source = await entry(page, id);
    await source.link.click();
    await expect(help(page)).toBeVisible();
    await expect(help(page).getByRole('alert')).toBeVisible();
    await expect(help(page).getByRole('button', { name: '选择已有工程', exact: true })).toBeVisible();
    expect(new URL(page.url()).hash).toBe('#home');
    blocked.push(id);
    expect(definition.project).toBe(true);
  }
  await help(page).getByRole('button', { name: '选择已有工程', exact: true }).click();
  await expect(help(page)).toBeHidden();
  expect(new URL(page.url()).hash).toBe('#projects');
  await original(page).click();
  await expect(page.getByRole('navigation', { name: '帮助功能返回', exact: true })).toHaveCount(0);
  await proof(page, 'entry-no-project', prepared, { blocked });
});

test('a non-owner cannot open workspace member management through a public help entry', async ({ page }) => {
  const prepared = await prepare(page, { role: 'editor' });
  await openHelp(page);
  const source = await entry(page, 'open.team');
  await source.link.click();
  await expect(help(page)).toBeVisible();
  await expect(help(page).getByRole('alert')).toContainText('所有者');
  await expect(page.getByRole('dialog', { name: '工作室成员', exact: true })).toHaveCount(0);
  await expect(help(page).getByRole('button', { name: '选择已有工程', exact: true })).toHaveCount(0);
  expect(prepared.ledger.reads.some(url => /^\/api\/v1\/(?:members|invitations)(?:\?|$)/.test(url))).toBe(false);
  expect(new URL(page.url()).hash).toBe('#home');
  await proof(page, 'entry-member-permission', prepared, { role: 'editor', blocked: 'open.team' });
});

test('all registered global entries open concrete read-only destinations without creating or submitting work', async ({ page }) => {
  test.setTimeout(180_000);
  const prepared = await prepare(page);
  const field = page.getByRole('textbox', { name: '你的创作想法', exact: true });
  const saved = await capture(field, homeDraft);
  const visited: string[] = [];
  let newProjectLayout: Awaited<ReturnType<typeof newProjectReturnLayout>> | undefined;
  for (const [id] of Object.entries(actions).filter(([, definition]) => !definition.project)) {
    await test.step(id, async () => {
    await openHelp(page);
    await launch(page, id);
    await expectDestination(page, id);
    if (id === 'open.new-project') newProjectLayout = await newProjectReturnLayout(page);
    visited.push(id);
    await original(page).click();
    await expect(help(page)).toBeHidden();
    await expect(page.locator('[role="dialog"]:visible, [role="alertdialog"]:visible')).toHaveCount(0);
    await expectDraft(field, saved);
    });
  }
  expect(newProjectLayout).toBeDefined();
  await proof(page, 'entry-global-targets', prepared, { visited, newProjectLayout });
});

test('all registered project entries open the current project without replacing its draft or writing commands', async ({ page }) => {
  test.setTimeout(180_000);
  const prepared = await prepare(page, { project: true });
  const workspace = await page.locator('.free-workspace:visible').elementHandle();
  const field = page.getByRole('textbox', { name: '给创作助手的要求', exact: true });
  const saved = await capture(field, projectDraft);
  const visited: string[] = [];
  for (const [id] of Object.entries(actions).filter(([, definition]) => definition.project)) {
    await test.step(id, async () => {
    await page.getByRole('button', { name: '查看创作帮助', exact: true }).click();
    await settle(help(page));
    await launch(page, id);
    await expectDestination(page, id);
    visited.push(id);
    await original(page).click();
    await expect(page.locator('[role="dialog"]:visible, [role="alertdialog"]:visible')).toHaveCount(0);
    await expect(page.locator('.free-workspace:visible')).toHaveAttribute('data-view', 'dialogue');
    expect(await workspace!.evaluate(element => element.isConnected)).toBe(true);
    await expectDraft(field, saved);
    expect(new URL(page.url()).hash).toBe(`#editor/${ids.project}`);
    });
  }
  await proof(page, 'entry-project-targets', prepared, { visited, projectId: ids.project, branchId: ids.branch });
});

for (const status of [403, 404] as const) {
  test(`a ${status} project read cannot grant a project entry or create a replacement project`, async ({ page }) => {
    const prepared = await prepare(page, { project: true, unavailable: status });
    await openHelp(page);
    const source = await entry(page, 'project.script');
    await source.link.click();
    await expect(help(page)).toBeVisible();
    await expect(help(page).getByRole('alert')).toBeVisible();
    await expect(help(page).getByRole('button', { name: '选择已有工程', exact: true })).toBeVisible();
    await expect(page.locator('.free-workspace:visible')).toHaveCount(0);
    expect(prepared.ledger.reads.some(url => url === `/api/v1/projects/${ids.project}`)).toBe(true);
    await proof(page, `entry-project-${status}`, prepared, { refusedStatus: status, blocked: 'project.script' });
  });
}

for (const destination of ['forward', 'another-project'] as const) {
  test(`a delayed timeline read cannot launch after ordinary history navigation to ${destination}`, async ({ page }) => {
    const prepared = await prepare(page, { listedProject: true, twoProjects: true });
    await page.getByRole('button', { name: '项目', exact: true }).click();
    await page.locator('.project-card:visible').filter({ has: page.getByRole('heading', { level: 3, name: '帮助入口只读工程', exact: true }) }).locator('.project-open').click();
    await expect(page.locator('.free-workspace:visible')).toBeVisible();
    await page.getByRole('button', { name: '查看创作帮助', exact: true }).click();
    await settle(help(page));
    const source = await entry(page, 'project.timeline');
    const length = await page.evaluate(() => history.length);
    const gate = prepared.delayNextSnapshot();
    const response = page.waitForResponse(item => item.request().method() === 'GET' && new URL(item.url()).pathname === `/api/v1/projects/${ids.project}`);
    try {
      await source.link.click();
      await expect.poll(() => gate.received).toBe(true);
      await page.goBack();
      await expect.poll(() => new URL(page.url()).hash).toBe('#projects');
      if (destination === 'forward') {
        await page.goForward();
        await expect.poll(() => new URL(page.url()).hash).toBe(`#editor/${ids.project}`);
      } else {
        await help(page).getByRole('button', { name: '关闭帮助', exact: true }).click();
        await page.locator('.project-card:visible').filter({ has: page.getByRole('heading', { level: 3, name: '另一个只读工程', exact: true }) }).locator('.project-open').click();
        await expect(page.locator('.free-workspace:visible')).toBeVisible();
        await expect.poll(() => new URL(page.url()).hash).toBe(`#editor/${secondProjectId}`);
      }
      gate.release();
      await gate.completed;
      await response;
      await page.evaluate(async () => { await new Promise(requestAnimationFrame); await new Promise(requestAnimationFrame); });
      expect(new URL(page.url()).hash).toBe(`#editor/${destination === 'forward' ? ids.project : secondProjectId}`);
      expect(await page.evaluate(() => history.length)).toBe(length);
      expect(await page.evaluate(() => history.state?.orafoHelpJourney ?? null)).toBeNull();
      if (destination === 'forward') {
        await expect(help(page)).toBeVisible();
        await expect(help(page).getByRole('alert')).toBeVisible();
      } else {
        await expect(help(page)).toBeHidden();
        await expect(page.locator('.free-workspace:visible').getByRole('textbox', { name: '项目名称', exact: true })).toHaveValue('另一个只读工程');
      }
      await expect(returnHelp(page)).toBeHidden();
      await proof(page, `entry-late-timeline-${destination}`, prepared, { delayedProject: ids.project, destination, historyLength: length });
    } finally { gate.release(); }
  });
}
