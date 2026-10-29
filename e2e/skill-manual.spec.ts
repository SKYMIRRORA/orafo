import { expect, test, type Page } from '@playwright/test';
import { randomUUID } from 'node:crypto';
import { prepare, recordLedger } from './help-test-fixtures';
import { manualSkillFixture as fixture } from './skill-manual-fixture';
import { skills } from '../web/lib/studio';
import { compileSkillDocument } from '../web/lib/orafo/skill-content';

const skill = skills.find(value => value.id === 'story-short')!;
const detail = (page: Page) => page.locator('.skill-detail');
const dialog = (page: Page) => page.getByRole('dialog', { name: '用于你的创作', exact: true });
const idea = (page: Page) => page.locator('#skill-idea');
async function navigate(page: Page, hash: string) { await page.evaluate(hash => { location.hash = hash; }, hash); }
async function form(page: Page) { await detail(page).getByRole('button', { name: '使用此 Skill', exact: true }).click(); await expect(idea(page)).toBeVisible(); }
test.afterEach(recordLedger);

for (const width of [1280, 390, 320]) test(`ordinary manual Skill creates and stops at ${width}`, async ({ page }, info) => {
  await page.setViewportSize({ width, height: 900 });
  const f = await fixture(page);
  const home = page.getByRole('textbox', { name: '你的创作想法', exact: true });
  await home.fill('首页未发送的材料和要求，创建 Skill 后还要继续。');
  // A local image remains home material; this workflow must not upload it.
  await page.locator('input[type=file][accept="image/jpeg,image/png,image/webp,image/avif"]').setInputFiles({ name: 'unsaved-home.png', mimeType: 'image/png', buffer: Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=', 'base64') });
  await expect(page.locator('.prompt-reference')).toBeVisible();
  await navigate(page, '#skill/story-short'); await form(page);
  const exact = '🎬'.repeat(599) + '界';
  await idea(page).fill(exact + '尾');
  await dialog(page).getByRole('button', { name: '创建项目并使用', exact: true }).click();
  await expect(idea(page)).toHaveValue(exact + '尾'); await expect(dialog(page).getByRole('alert')).toContainText('600'); expect(f.posts).toHaveLength(0);
  await idea(page).fill(exact); await expect(dialog(page)).toContainText('600 / 600');
  await page.screenshot({ path: info.outputPath(`skill-manual-${width}.png`) });
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  await dialog(page).getByRole('button', { name: '创建项目并使用', exact: true }).click();
  await expect(page.locator('.free-workspace:visible')).toBeVisible();
  expect(f.posts).toHaveLength(1); expect(f.posts[0].body.description).toBe(`${compileSkillDocument(skill)}\n\n创作需求：${exact}`);
  await navigate(page, '#home'); await expect(home).toHaveValue('首页未发送的材料和要求，创建 Skill 后还要继续。'); await expect(page.locator('.prompt-reference')).toBeVisible();
  await navigate(page, `#editor/${f.snapshot.project.id}`); await expect(page.locator('.free-workspace:visible')).toBeVisible();
  await page.reload(); await expect(page.locator('.free-workspace:visible')).toBeVisible(); expect(f.posts).toHaveLength(1);
  expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]); expect(f.ledger.writes.some(value => /runtime|quote|asset|take\.select/.test(value))).toBe(false);
});

test('lost create ACK refresh queries the original key; missing receipt never creates again', async ({ page }) => {
  const f = await fixture(page, true);
  await navigate(page, '#skill/story-short'); await form(page); await idea(page).fill('丢响应后保留的要求🎬');
  await dialog(page).getByRole('button', { name: '创建项目并使用', exact: true }).click();
  await expect.poll(() => f.posts.length).toBe(1); await expect(dialog(page).getByRole('button', { name: '查询原创建并打开', exact: true })).toBeEnabled();
  const original = f.posts[0].operationId;
  await page.reload(); await expect(detail(page)).toBeVisible(); await form(page); await expect(idea(page)).toHaveValue('丢响应后保留的要求🎬');
  f.missing(404); await dialog(page).getByRole('button', { name: '查询原创建并打开', exact: true }).click(); await expect.poll(() => f.gets.length).toBe(1);
  await expect(dialog(page).getByRole('button', { name: '查询原创建并打开', exact: true })).toBeEnabled(); expect(f.posts).toHaveLength(1);
  f.missing(200); await dialog(page).getByRole('button', { name: '查询原创建并打开', exact: true }).click(); await expect(page.locator('.free-workspace:visible')).toBeVisible();
  expect(f.gets).toEqual([`/api/v1/project-creation-requests/${original}`, `/api/v1/project-creation-requests/${original}`]); expect(f.posts).toHaveLength(1); expect(f.commands).toEqual([]);
  expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

test('full instruction and source copy exactly in an isolated headless clipboard context', async ({ page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  const f = await prepare(page, { savedDraft: '', startPath: '/#skill/story-short' });
  await detail(page).getByRole('button', { name: '完整指令', exact: true }).click();
  const viewer = page.getByRole('region', { name: '创作指令', exact: true });
  await viewer.getByRole('button', { name: '复制指令', exact: true }).click(); await expect(viewer.getByRole('status')).toHaveText('已复制原始 Markdown 全文');
  // Read only after this click has successfully written this known document.
  const expectedClipboard = process.platform === 'win32' ? compileSkillDocument(skill).replace(/\r?\n/g, '\r\n') : compileSkillDocument(skill);
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(expectedClipboard);
  await viewer.getByRole('button', { name: '原文', exact: true }).click(); await expect(viewer.getByLabel('创作指令 Markdown 原文', { exact: true })).toHaveText(compileSkillDocument(skill));
  expect(await viewer.getByLabel('创作指令 Markdown 原文', { exact: true }).textContent()).toBe(compileSkillDocument(skill));
  await viewer.getByRole('button', { name: '复制指令', exact: true }).click(); await expect(viewer.getByRole('status')).toHaveText('已复制原始 Markdown 全文');
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(expectedClipboard);
  // Native paste reads only the known document written by our preceding click.
  await form(page); await idea(page).focus(); await page.keyboard.press(process.platform === 'darwin' ? 'Meta+V' : 'Control+V');
  await expect(idea(page)).toHaveValue(compileSkillDocument(skill));
  await dialog(page).getByRole('button', { name: '创建项目并使用', exact: true }).click();
  await expect(dialog(page).getByRole('alert')).toContainText('600'); await expect(idea(page)).toHaveValue(compileSkillDocument(skill));
  expect(f.ledger.writes).toEqual([]); expect(f.ledger.unhandled).toEqual([]);
});

test('late account A creation cannot enter B or clear either original draft', async ({ page }) => {
  const f = await fixture(page); f.pause();
  await navigate(page, '#skill/story-short'); await form(page); await idea(page).fill('A原Skill要求');
  await dialog(page).getByRole('button', { name: '创建项目并使用', exact: true }).click(); await expect.poll(() => f.posts.length).toBe(1);
  const original = await page.evaluate(() => Object.entries(localStorage).find(([key]) => key.startsWith('orafo:skill-manual-project:v2:')));
  expect(original).toBeTruthy();
  const b = { ...f.session, user: { ...f.session.user, id: 'bb417fb5-0d37-482d-851f-991adbf98511', name: 'B Skill隔离账号' }, workspace: { ...f.session.workspace, id: 'bc5a394e-780c-4c2a-b8c1-c96ddf2b9459', name: 'B独立工作室' }, csrfToken: 'skill-B-fixture-only' };
  f.setSession(b); await page.evaluate(() => window.dispatchEvent(new StorageEvent('storage', { key: 'orafo:session-change:v1', newValue: JSON.stringify({ version: 1, source: 'skill-independent-account-context', nonce: crypto.randomUUID() }) })));
  await expect(page.getByRole('button', { name: '设置', exact: true })).toContainText('B独立工作室');
  await navigate(page, '#home');
  const home = page.getByRole('textbox', { name: '你的创作想法', exact: true }); await home.fill('B未发送的原输入');
  f.release(); await page.waitForLoadState('networkidle');
  await expect(home).toHaveValue('B未发送的原输入'); expect(page.url()).toContain('#home'); expect(f.commands).toEqual([]); expect(f.gets).toEqual([]);
  expect(await page.evaluate(key => localStorage.getItem(key!), original![0])).toBe(original![1]); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

test('leaving the manual page while creation is pending stops further preparation writes', async ({ page }) => {
  const f = await fixture(page); f.pause();
  await navigate(page, '#skill/story-short'); await form(page); await idea(page).fill('页面切走前的原要求');
  await dialog(page).getByRole('button', { name: '创建项目并使用', exact: true }).click(); await expect.poll(() => f.posts.length).toBe(1);
  await navigate(page, '#home'); await expect(page.getByRole('textbox', { name: '你的创作想法', exact: true })).toBeVisible();
  f.release(); await page.waitForLoadState('networkidle');
  expect(f.commands).toEqual([]); expect(f.gets).toEqual([]); expect(page.url()).toContain('#home');
});

test('existing-project creation Skill opens its original editor without dispatch', async ({ page }) => {
  const f = await prepare(page, { project: true, savedDraft: '' });
  await navigate(page, '#skill/script-rewrite'); await form(page);
  await dialog(page).getByRole('button', { name: '选择工程并使用', exact: true }).click();
  await page.getByRole('combobox', { name: '技能目标工程', exact: true }).selectOption(f.snapshot.project.id);
  await page.getByRole('button', { name: '在此工程中使用', exact: true }).click();
  await expect(page.locator('.free-workspace:visible')).toBeVisible(); expect(f.ledger.writes).toEqual([]); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

async function originalPending(page: Page) {
  const f = await fixture(page, true);
  await navigate(page, '#skill/story-short'); await form(page); await idea(page).fill('ORIGINAL_REALM_PRIVATE_IDEA');
  await dialog(page).getByRole('button', { name: '创建项目并使用', exact: true }).click();
  await expect(dialog(page).getByRole('button', { name: '查询原创建并打开', exact: true })).toBeEnabled();
  const original = await page.evaluate(() => Object.entries(localStorage).find(([key]) => key.startsWith('orafo:skill-manual-project:v2:')));
  expect(original).toBeTruthy();
  return { ...f, original: original! };
}
function bootstrap(f: Awaited<ReturnType<typeof fixture>>, patch: Record<string, string> = {}) {
  return { schemaVersion: 1, authorityId: 'df417fb5-0d37-482d-851f-991adbf98511', dataEpoch: '1', accessEpoch: '1', workspaceId: f.session.workspace.id, actorId: f.session.user.id, serverTime: '2026-10-25T00:00:00Z', ...patch };
}
async function blankServerDrafts(page: Page) {
  await page.route('**/api/v1/cache/drafts?*', async route => {
    expect(route.request().method()).toBe('GET'); return route.fulfill({ json: { draft: null } });
  });
}
for (const patch of [{ authorityId: 'cf417fb5-0d37-482d-851f-991adbf98511' }, { dataEpoch: '2' }]) test(`verified realm ${JSON.stringify(patch)} isolates old pending text and permits a separate explicit create`, async ({ page }) => {
  const f = await originalPending(page);
  await page.route('**/api/v1/cache/bootstrap', async route => { expect(route.request().method()).toBe('GET'); return route.fulfill({ json: bootstrap(f, patch) }); });
  await blankServerDrafts(page); await page.reload(); await form(page); await expect(idea(page)).toHaveValue('');
  await idea(page).fill('当前已核服务的新明确要求'); await dialog(page).getByRole('button', { name: '创建项目并使用', exact: true }).click();
  await expect.poll(() => f.posts.length).toBe(2); await expect(dialog(page).getByRole('button', { name: '查询原创建并打开', exact: true })).toBeEnabled();
  expect(f.posts[1].operationId).not.toBe(f.posts[0].operationId); expect(f.gets).toEqual([]);
  expect(await page.evaluate(key => localStorage.getItem(key), f.original[0])).toBe(f.original[1]);
  expect(await page.evaluate(() => Object.keys(localStorage).filter(key => key.startsWith('orafo:skill-manual-project:v2:')).length)).toBe(2);
  expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

test('changed access epoch and unscoped legacy record remain explicitly blocked without restoring text', async ({ page }) => {
  const f = await originalPending(page);
  await page.route('**/api/v1/cache/bootstrap', async route => route.fulfill({ json: bootstrap(f, { accessEpoch: '2' }) }));
  await blankServerDrafts(page); await page.reload();
  await expect(detail(page).getByRole('button', { name: '使用此 Skill', exact: true })).toBeDisabled(); await expect(detail(page).getByRole('status')).toContainText('权限代次');
  expect(await page.evaluate(key => localStorage.getItem(key), f.original[0])).toBe(f.original[1]); expect(f.posts).toHaveLength(1); expect(f.gets).toEqual([]);
  await page.evaluate(({ key, raw, legacy }) => { localStorage.removeItem(key); const decoded = JSON.parse(raw); const value = decoded.raw ? JSON.parse(decoded.raw) : decoded; delete value.namespace; delete value.cacheKey; value.version = 1; localStorage.setItem(legacy, JSON.stringify(value)); }, { key: f.original[0], raw: f.original[1], legacy: `orafo:skill-manual-project:v1:${f.session.workspace.id}:${f.session.user.id}` });
  const legacyBefore = await page.evaluate(() => Object.entries(localStorage).find(([key]) => key.startsWith('orafo:skill-manual-project:v1:')));
  await page.reload(); await expect(detail(page).getByRole('button', { name: '使用此 Skill', exact: true })).toBeDisabled(); await expect(detail(page).getByRole('status')).toContainText('人工核对');
  await detail(page).getByRole('button', { name: '完整指令', exact: true }).click(); await expect(page.getByRole('region', { name: '创作指令', exact: true })).toBeVisible();
  expect(await page.evaluate(key => localStorage.getItem(key), legacyBefore![0])).toBe(legacyBefore![1]); expect(f.posts).toHaveLength(1); expect(f.gets).toEqual([]); expect(f.ledger.unhandled).toEqual([]);
});

test('unknown namespace disables creation and a late old bootstrap cannot replace the newly verified realm', async ({ page }) => {
  const f = await originalPending(page);
  let release!: () => void, observed!: () => void;
  const held = new Promise<void>(resolve => { release = resolve; }), started = new Promise<void>(resolve => { observed = resolve; });
  let bootstraps = 0;
  await page.route('**/api/v1/cache/bootstrap', async route => {
    expect(route.request().method()).toBe('GET'); const attempt = ++bootstraps;
    if (attempt === 1) { observed(); await held; }
    return route.fulfill({ json: bootstrap(f, attempt === 1 ? {} : { dataEpoch: '2' }) });
  });
  await blankServerDrafts(page); await page.reload(); await started;
  await expect(detail(page).getByRole('button', { name: '使用此 Skill', exact: true })).toBeDisabled(); await expect(detail(page).getByRole('status')).toContainText('尚未核对'); expect(f.posts).toHaveLength(1);
  await page.evaluate(() => window.dispatchEvent(new StorageEvent('storage', { key: 'orafo:session-change:v1', newValue: JSON.stringify({ version: 1, source: 'same-account-new-service-bootstrap', nonce: crypto.randomUUID() }) })));
  await expect.poll(() => bootstraps).toBeGreaterThan(1); await form(page); await expect(idea(page)).toHaveValue('');
  release(); await page.waitForLoadState('networkidle'); await expect(idea(page)).toHaveValue('');
  await idea(page).fill('新核对服务的明确新创建'); await dialog(page).getByRole('button', { name: '创建项目并使用', exact: true }).click();
  await expect.poll(() => f.posts.length).toBe(2);
  const records = await page.evaluate(() => Object.entries(localStorage).filter(([key]) => key.startsWith('orafo:skill-manual-project:v2:')));
  expect(records.find(([key]) => key === f.original[0])?.[1]).toBe(f.original[1]); expect(records).toHaveLength(2); expect(JSON.parse(JSON.parse(records.find(([key]) => key !== f.original[0])![1]).raw).cacheKey).toContain('"2"');
  expect(f.gets).toEqual([]); expect(f.commands).toEqual([]); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

test('invalid NUL input remains in the form without establishing a pending journal or project', async ({ page }) => {
  const f = await fixture(page);
  await navigate(page, '#skill/story-short'); await form(page);
  const invalid = '原输入\u0000末尾'; await idea(page).fill(invalid); await expect(idea(page)).toHaveValue(invalid);
  await dialog(page).getByRole('button', { name: '创建项目并使用', exact: true }).click();
  await expect(idea(page)).toHaveValue(invalid); await expect(dialog(page).getByRole('button', { name: '创建项目并使用', exact: true })).toBeEnabled();
  expect(f.posts).toEqual([]); expect(f.commands).toEqual([]); expect(f.ledger.writes).toEqual([]);
  expect(await page.evaluate(() => Object.keys(localStorage).filter(key => key.startsWith('orafo:skill-manual-project:')).length)).toBe(0); expect(f.ledger.unhandled).toEqual([]);
});
