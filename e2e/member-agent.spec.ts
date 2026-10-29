import { readFileSync } from 'node:fs';
import { expect, test, type Page } from '@playwright/test';
import { prepare } from './help-test-fixtures';
import { parseTeamCatalog, type TeamDefinition } from '../web/lib/orafo/creative-team-center';

// Generate from actual Go defaults before running: go -C backend run ./cmd/member-agent-fixture
const catalog = parseTeamCatalog(JSON.parse(readFileSync('.local/member-agent-ui/catalog.json', 'utf8')));
const clock = '2026-10-28T09:50:00Z', digest = 'a'.repeat(64);
const base = '/api/v1/developer/creative-team';
const root = '/api/v1/runtime/personal/conversations';
type Head = { id: string; personaId: string; title: string; revision: number; createdAt: string; updatedAt: string };
type Turn = { id: string; historyOrder: string; text: string; createdAt: string; proposals: []; run: Record<string, unknown> };
const studio = (page: Page) => page.locator('.agent-studio');

async function exposedControl(page: Page, control: ReturnType<Page['locator']>) {
  const geometry = await control.evaluate(element => {
    const box = element.getBoundingClientRect();
    const at = document.elementFromPoint(box.x + box.width / 2, box.y + box.height / 2);
    return { x: box.x, y: box.y, right: box.right, bottom: box.bottom, width: box.width, height: box.height, viewportWidth: innerWidth, viewportHeight: innerHeight, exposed: at === element || !!at && element.contains(at) };
  });
  expect(geometry.x).toBeGreaterThanOrEqual(0);
  expect(geometry.y).toBeGreaterThanOrEqual(0);
  expect(geometry.right).toBeLessThanOrEqual(geometry.viewportWidth + 1);
  expect(geometry.bottom).toBeLessThanOrEqual(geometry.viewportHeight + 1);
  expect(geometry.exposed).toBe(true);
}

// Feature progress follows the explicit developer browser-session contract.
function featureProgressResponse() {
  return { status: 'current', changedSources: [], snapshot: { generatedAt: clock, version: 'owned-feature-permission-fixture', modules: [], requirements: [], advances: [], changes: [], details: [], checks: [], sources: [] } };
}

test('a developer without owner access can open and read feature progress', async ({ page }) => {
  const f = await prepare(page, { role: 'editor', developer: true, startPath: '/#home' });
  let reads = 0;
  await page.route('**/api/v1/feature-progress', route => {
    expect(route.request().method()).toBe('GET'); reads++;
    return route.fulfill({ json: featureProgressResponse() });
  });
  await expect(page.getByRole('button', { name: '开发者中心', exact: true })).toBeVisible();
  await page.getByRole('button', { name: '功能与进度', exact: true }).click();
  await expect(page).toHaveURL(/#features$/);
  await expect(page.getByRole('region', { name: '功能与进度', exact: true }).getByRole('textbox', { name: '搜索功能、编号或边界', exact: true })).toBeVisible();
  expect(reads).toBe(1);
  await page.reload();
  await expect(page.getByRole('region', { name: '功能与进度', exact: true })).toContainText('owned-feature-permission-fixture');
  expect(reads).toBe(2);
  expect(f.ledger.writes).toEqual([]); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

test('an owner without developer access cannot enter feature progress or read its API', async ({ page }) => {
  const f = await prepare(page, { role: 'owner', developer: false, startPath: '/#home' });
  let reads = 0;
  await page.route('**/api/v1/feature-progress', route => {
    reads++;
    return route.fulfill({ status: 403, json: { code: 'forbidden', message: '仅开发者登录会话可读取' } });
  });
  await expect(page.getByRole('button', { name: '开发者中心', exact: true })).toHaveCount(0);
  await expect(page.getByRole('button', { name: '功能与进度', exact: true })).toHaveCount(0);
  await page.goto('/#features');
  await expect(page).toHaveURL(/#home$/);
  await expect(page.getByRole('textbox', { name: '你的创作想法', exact: true })).toBeVisible();
  await expect(page.getByRole('region', { name: '功能与进度', exact: true })).toHaveCount(0);
  expect(reads).toBe(0);
  expect(f.ledger.writes).toEqual([]); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

async function fixture(page: Page, oldService = false, listedProject = false) {
  const setup = await prepare(page, { developer: true, savedDraft: '', startPath: '/#home', listedProject });
  const unknown: string[] = [], writes: { method: string; path: string; body: Record<string, unknown> }[] = [];
  const definitions = new Map<string, TeamDefinition>();
  const revisions = new Map<string, number>();
  const chats = new Map<string, { conversation: Head; turns: Turn[] }>();
  const fail = (route: Parameters<Parameters<Page['route']>[1]>[0]) => { const req = route.request(); unknown.push(`${req.method()} ${new URL(req.url()).pathname}`); return route.fulfill({ status: 500, json: { code: 'member_fixture_unknown', message: '未知成员夹具请求' } }); };
  await page.route('**/api/v1/developer/creative-team/**', async route => {
    const req = route.request(), url = new URL(req.url());
    if (req.method() === 'GET' && url.pathname === `${base}/catalog` && !url.search) return route.fulfill({ json: catalog });
    if (req.method() === 'GET' && url.pathname === `${base}/documents` && url.searchParams.get('kind') === 'definition' && [...url.searchParams.keys()].sort().join(',') === 'key,kind,limit' && ['20', '50'].includes(url.searchParams.get('limit')!)) {
      const id = url.searchParams.get('key')!, source = catalog.personas.find(row => row.personaId === id);
      if (!source) return fail(route);
      const document = definitions.get(id) ?? source.definition;
      const revision = revisions.get(id) ?? 1;
      const ref = { kind: 'definition', id, revision: 1, digest };
      const active = { kind: 'definition', key: id, revision: 1, digest, document: source.definition, state: 'active', createdBy: setup.session.user.id, createdAt: clock };
      return route.fulfill({ json: { kind: 'definition', key: id, workspaceId: setup.session.workspace.id, headRevision: revision, activationRevision: 1, enabled: true, activeRef: ref, versions: revision === 1 ? [active] : [{ ...active, revision, digest: 'b'.repeat(64), document, state: 'draft' }, active], coverage: 'all' } });
    }
    if (req.method() === 'POST' && url.pathname === `${base}/documents`) {
      const body = req.postDataJSON(); writes.push({ method: req.method(), path: url.pathname, body });
      expect(body.kind).toBe('definition'); expect(body.expectedRevision).toBe(revisions.get(body.key) ?? 1);
      definitions.set(body.key, body.document);
      revisions.set(body.key, body.expectedRevision + 1);
      return route.fulfill({ json: { commandId: body.commandId, kind: 'definition', key: body.key, action: 'save', ref: { kind: 'definition', id: body.key, revision: body.expectedRevision + 1, digest: 'b'.repeat(64) }, state: 'draft', headRevision: body.expectedRevision + 1, activationRevision: 1, enabled: true } });
    }
    return fail(route);
  });
  await page.route('**/api/v1/runtime/personal/conversations**', async route => {
    const req = route.request(), url = new URL(req.url()), body = req.method() === 'POST' ? req.postDataJSON() : undefined;
    if (url.pathname === root && req.method() === 'GET') {
      const personaId = url.searchParams.get('personaId');
      if (!personaId) return route.fulfill({ json: { conversations: [], nextCursor: null } });
      if (!catalog.personas.some(row => row.personaId === personaId)) return fail(route);
      return route.fulfill({ json: { conversations: [...chats.values()].filter(row => row.conversation.personaId === personaId).map(row => row.conversation), nextCursor: null, ...(!oldService ? { personaId, memberConversationsVersion: 1 } : {}) } });
    }
    if (url.pathname === root && req.method() === 'POST') {
      writes.push({ method: req.method(), path: url.pathname, body });
      expect(body.personaId).toBeTruthy(); expect(chats.has(body.id)).toBe(false);
      const conversation: Head = { id: body.id, personaId: body.personaId, title: '药铺对峙的对白', revision: 1, createdAt: clock, updatedAt: clock };
      chats.set(body.id, { conversation, turns: [] });
      return route.fulfill({ json: { conversation } });
    }
    const match = url.pathname.match(/^\/api\/v1\/runtime\/personal\/conversations\/([a-f0-9-]+)(\/messages)?$/), chat = match ? chats.get(match[1]) : undefined;
    if (!chat) return fail(route);
    if (req.method() === 'GET' && !match![2]) return route.fulfill({ json: { ...chat, olderCursor: null } });
    if (req.method() === 'POST' && match![2]) {
      writes.push({ method: req.method(), path: url.pathname, body }); expect(body.useMemories).toBe(false);
      expect(chat.turns.some(row => row.id === body.id)).toBe(false);
      chat.turns.push({ id: body.id, historyOrder: String(chat.turns.length + 1), text: body.text, createdAt: clock, proposals: [], run: { id: body.runId, state: 'succeeded', planRevision: 1, scope: { projectId: body.projectId }, createdAt: clock, updatedAt: clock, personalAgent: { useMemories: false, profileRevision: 0, memoryRevisions: {}, ...(body.projectId ? { projectId: body.projectId, branchId: body.branchId ?? setup.snapshot.project.branchId, ...(body.targetObjectId ? { targetObjectId: body.targetObjectId } : {}) } : {}), memberPersonaId: chat.conversation.personaId, memberDefinitionRef: { kind: 'definition', id: chat.conversation.personaId, revision: 1, digest }, memberPolicy: { toolIds: ['project_list'], maxSteps: 6 } }, result: { text: `已核对第${chat.turns.length + 1}轮，保留人物意图与原有事实。` } } });
      return route.fulfill({ json: { turn: chat.turns.at(-1) } });
    }
    return fail(route);
  });
  await page.route('**/api/v1/runtime/runs/*/events?after=*', route => route.fulfill({ json: { events: [], next: 0 } }));
  await page.goto('/#developer/creative-team');
  await expect(page.getByRole('region', { name: '创作团队成员', exact: true })).toBeVisible();
  return { ...setup, unknown, writes, chats, definitions };
}

test('team and agent directories open the same member workspace, with usable responsive configuration', async ({ page }, info) => {
  const f = await fixture(page);
  expect(catalog.personas).toHaveLength(36);
  await expect(page.locator('.tmd-member')).toHaveCount(36);
  const developerNav = page.getByRole('navigation', { name: '开发者工具', exact: true });
  await expect(developerNav.getByRole('button')).toHaveCount(6);
  const desktopNav = await developerNav.evaluate(element => ({ width: element.clientWidth, scroll: element.scrollWidth, buttons: [...element.querySelectorAll('button')].map(button => button.getBoundingClientRect().width) }));
  expect(Math.max(...desktopNav.buttons) - Math.min(...desktopNav.buttons)).toBeLessThan(1);
  expect(desktopNav.scroll).toBeLessThanOrEqual(desktopNav.width + 1);
  await page.screenshot({ path: info.outputPath('team-directory-1440.png') });
  for (const width of [390, 320]) {
    await page.setViewportSize({ width, height: 760 });
    await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
    const filters = page.locator('.tmd-filter-row select');
    const boxes = await filters.evaluateAll(elements => elements.map(element => { const box = element.getBoundingClientRect(); return { y: box.y, height: box.height }; }));
    expect(boxes).toHaveLength(2); expect(Math.abs(boxes[0].y - boxes[1].y)).toBeLessThan(2);
    expect(boxes.every(box => box.height >= 44)).toBe(true);
    await page.screenshot({ path: info.outputPath(`team-directory-${width}.png`) });
  }
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.getByRole('searchbox', { name: '搜索团队成员', exact: true }).fill('episode_writer');
  await expect(page.locator('.tmd-member')).toHaveCount(1);
  await page.screenshot({ path: info.outputPath('team-directory-filtered-1440.png') });
  await page.locator('.tmd-member-open').click();
  await expect(page).toHaveURL(/#developer\/creative-team\/episode_writer$/);
  const source = catalog.personas.find(row => row.personaId === 'episode_writer')!;
  await expect(studio(page).getByRole('textbox', { name: '专业系统提示词', exact: true })).toHaveValue(source.definition.professionalPrompt);
  for (const width of [1440, 390, 320]) {
    await page.setViewportSize({ width, height: width === 1440 ? 1000 : 760 });
    await studio(page).evaluate(element => { for (let parent = element.parentElement; parent; parent = parent.parentElement) parent.scrollTop = 0; window.scrollTo(0, 0); });
    await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
    if (width < 768) {
      const narrowNav = await developerNav.evaluate(element => ({ width: element.clientWidth, scroll: element.scrollWidth }));
      expect(narrowNav.scroll).toBeGreaterThan(narrowNav.width);
    }
    await page.screenshot({ path: info.outputPath(`member-prompt-${width}.png`) });
    await exposedControl(page, studio(page).getByRole('button', { name: '保存新修订', exact: true }));
    const more = studio(page).locator('.ct-more-actions > summary');
    if (width < 601) await more.click();
    for (const name of ['预览草稿装配', '读取版本']) await exposedControl(page, studio(page).getByRole('button', { name, exact: true }));
    if (width < 601) await more.click();
    expect(await studio(page).getByRole('textbox', { name: '专业系统提示词', exact: true }).evaluate(element => getComputedStyle(element).fontWeight)).toBe('400');
    const promptBox = await studio(page).getByRole('textbox', { name: '专业系统提示词', exact: true }).boundingBox();
    expect(promptBox!.y).toBeLessThan(width === 1440 ? 480 : 660);
    expect(await studio(page).getByRole('textbox', { name: '专业系统提示词', exact: true }).evaluate(element => { const box=element.getBoundingClientRect(); const at=document.elementFromPoint(box.x+24,box.y+32); return (at===element || !!at && element.contains(at)) && Math.min(box.bottom,innerHeight)-Math.max(box.y,0)>=100; })).toBe(true);
    await expect(studio(page).locator('.as-navigation > button[aria-current="page"]')).toHaveCount(1);
    await studio(page).getByRole('navigation', { name: '成员工作区' }).getByRole('button', { name: '工具', exact: true }).click();
    await expect(page.getByRole('checkbox', { name: '查找项目', exact: false })).toBeVisible();
    await page.screenshot({ path: info.outputPath(`member-tools-${width}.png`) });
    await studio(page).getByRole('navigation', { name: '成员工作区' }).getByRole('button', { name: '参数', exact: true }).click();
    await expect(page.getByRole('spinbutton', { name: '成员对话最多执行步数', exact: true })).toBeVisible();
    await page.screenshot({ path: info.outputPath(`member-parameters-${width}.png`) });
    await studio(page).getByRole('button', { name: '对话与历史', exact: true }).click();
    const send = page.getByRole('button', { name: `发送给${source.name}`, exact: true });
    await send.scrollIntoViewIfNeeded();
    await exposedControl(page, send);
    await page.screenshot({ path: info.outputPath(`member-conversation-${width}.png`) });
    await studio(page).getByRole('navigation', { name: '成员工作区' }).getByRole('button', { name: '提示词', exact: true }).click();
    await studio(page).scrollIntoViewIfNeeded();
  }
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.getByRole('button', { name: '全部团队成员', exact: true }).click();
  await expect(page.getByRole('searchbox', { name: '搜索团队成员' })).toHaveValue('episode_writer');
  await page.goto('/#developer/agents/episode_writer');
  await expect(studio(page).getByRole('textbox', { name: '专业系统提示词', exact: true })).toHaveValue(source.definition.professionalPrompt);
  await page.getByRole('button', { name: '全部智能体', exact: true }).click();
  await page.screenshot({ path: info.outputPath('agent-directory-1440.png') });
  expect(f.writes).toEqual([]); expect(f.unknown).toEqual([]); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

test('two member turns and an unsent draft survive reload, with separate history for another member', async ({ page }, info) => {
  const f = await fixture(page);
  await page.goto('/#developer/creative-team/episode_writer');
  const name = catalog.personas.find(row => row.personaId === 'episode_writer')!.name;
  await studio(page).getByRole('button', { name: '对话与历史', exact: true }).click();
  const input = () => page.getByRole('textbox', { name: `给${name}的请求`, exact: true });
  await expect(input()).toBeEnabled();
  for (const text of ['把药铺冲突拆成三次试探。', '第二次试探保留周衡的真实动机。']) {
    await input().fill(text); await page.getByRole('button', { name: `发送给${name}`, exact: true }).click();
    await expect(page.getByText(text, { exact: true })).toBeVisible();
  }
  await expect(page.locator('.paw-turn')).toHaveCount(2);
  await input().fill('第三轮还没发送的请求。');
  await page.reload();
  await studio(page).getByRole('button', { name: '对话与历史', exact: true }).click();
  await expect(page.locator('.paw-turn')).toHaveCount(2);
  await expect(input()).toHaveValue('第三轮还没发送的请求。');
  await page.getByRole('button', { name: '打开对话记录', exact: true }).click();
  await expect(page.getByText('药铺对峙的对白', { exact: true }).first()).toBeVisible();
  await page.screenshot({ path: info.outputPath('member-history-1440.png') });
  await page.goto('/#developer/agents/script_reviewer');
  await studio(page).getByRole('button', { name: '对话与历史', exact: true }).click();
  await expect(page.locator('.paw-turn')).toHaveCount(0);
  await expect(page.getByRole('textbox', { name: /^给.+的请求$/ })).toHaveValue('');
  expect(f.chats.size).toBe(1); expect([...f.chats.values()][0].turns).toHaveLength(2);
  expect(f.writes).toHaveLength(3); expect(f.unknown).toEqual([]); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

test('old empty-list service keeps member writes blocked', async ({ page }) => {
  const f = await fixture(page, true);
  await page.goto('/#developer/creative-team/episode_writer');
  await expect(studio(page)).toContainText('当前服务尚未支持此成员的独立对话');
  const name = catalog.personas.find(row => row.personaId === 'episode_writer')!.name;
  await page.getByRole('textbox', { name: `给${name}的请求`, exact: true }).fill('保留我的原问题');
  await expect(page.getByRole('button', { name: `发送给${name}`, exact: true })).toBeDisabled();
  await expect(studio(page)).toContainText('当前服务尚未支持此成员');
  expect(f.writes).toEqual([]); expect(f.chats.size).toBe(0); expect(f.unknown).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

test('prompt, tool and parameter edits stay in one draft and save a real revision without activation', async ({ page }) => {
  const f = await fixture(page);
  await page.goto('/#developer/creative-team/episode_writer');
  const nav = studio(page).getByRole('navigation', { name: '成员工作区' });
  const prompt = () => studio(page).getByRole('textbox', { name: '专业系统提示词', exact: true });
  await expect(prompt()).toBeEnabled();
  await prompt().fill('只修改这场药铺对峙的对白，并逐项核对人物所知事实。');
  await nav.getByRole('button', { name: '工具', exact: true }).click();
  await page.getByRole('checkbox', { name: '查找项目', exact: false }).uncheck();
  await nav.getByRole('button', { name: '参数', exact: true }).click();
  await page.getByRole('spinbutton', { name: '成员对话最多执行步数', exact: true }).fill('3');
  await nav.getByRole('button', { name: '提示词', exact: true }).click();
  await expect(prompt()).toHaveValue('只修改这场药铺对峙的对白，并逐项核对人物所知事实。');
  await studio(page).getByRole('button', { name: '保存新修订', exact: true }).click();
  await expect.poll(() => f.definitions.get('episode_writer')?.conversationPolicy?.maxSteps).toBe(3);
  const saved = f.definitions.get('episode_writer')!;
  expect(saved.conversationPolicy?.toolIds).not.toContain('project_list');
  expect(saved.professionalPrompt).toContain('药铺对峙');
  await page.reload();
  await expect(prompt()).toHaveValue(saved.professionalPrompt);
  expect(f.writes).toHaveLength(1); expect(f.writes[0].path).toBe(`${base}/documents`);
  expect(f.unknown).toEqual([]); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

test('a member explicitly selects a real object, restores its bound scope, and must choose again after project access disappears', async ({ page }) => {
  const f = await fixture(page, false, true);
  await page.goto('/#developer/creative-team/episode_writer');
  await studio(page).getByRole('button', { name: '对话与历史', exact: true }).click();
  const scope = () => page.getByRole('combobox', { name: '成员智能体本次范围', exact: true });
  await scope().selectOption(f.snapshot.project.id);
  const target = f.snapshot.entities[0]; expect(target).toBeTruthy();
  const objects = () => page.getByRole('combobox', { name: '成员智能体目标对象', exact: true });
  await objects().selectOption(target.id);
  expect(f.writes).toEqual([]);
  const name = catalog.personas.find(row => row.personaId === 'episode_writer')!.name;
  const input = () => page.getByRole('textbox', { name: `给${name}的请求`, exact: true });
  const send = () => page.getByRole('button', { name: `发送给${name}`, exact: true });
  await input().fill('先读取这个节点，再准备一张图片的制作提案。'); await send().click();
  await expect(studio(page).locator('.paw-turn')).toHaveCount(1);
  const body = f.writes.find(row => row.path.endsWith('/messages'))!.body;
  expect(body).toMatchObject({ projectId: f.snapshot.project.id, branchId: f.snapshot.project.branchId, targetObjectId: target.id, useMemories: false });
  expect(f.writes).toHaveLength(2);
  await page.reload(); await studio(page).getByRole('button', { name: '对话与历史', exact: true }).click();
  await expect(scope()).toHaveValue(f.snapshot.project.id); await expect(objects()).toHaveValue(target.id);
  expect(f.writes).toHaveLength(2);
  await scope().selectOption('');
  await page.getByRole('button', { name: '重新读取原对话与运行', exact: true }).click();
  await expect(scope()).toHaveValue('');
  await page.route('**/api/v1/projects/page?**', route => route.fulfill({ json: { projects: [], hasMore: false } }));
  await page.reload(); await studio(page).getByRole('button', { name: '对话与历史', exact: true }).click();
  await expect(studio(page)).toContainText('原对话使用的项目当前不可访问');
  await input().fill('这条仍未发送'); await expect(send()).toBeDisabled();
  await scope().selectOption(''); await expect(send()).toBeEnabled();
  expect(f.writes).toHaveLength(2);
  expect(f.writes.every(row => row.path === '/api/v1/runtime/personal/conversations' || row.path.endsWith('/messages'))).toBe(true);
  expect(f.unknown).toEqual([]); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});
