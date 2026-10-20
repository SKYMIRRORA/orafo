import { mkdir, writeFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import { expect, test, type Locator, type Page } from '@playwright/test';
import { projectSnapshot, signIn } from './helpers';

// The browser never fabricates runtime/proposal responses. Actual Go API,
// Temporal worker and Gateway call only the loopback HTTP supplier fixture.
const baseURL = process.env.ORAFO_PERSONAL_AGENT_E2E_BASE_URL ?? 'http://localhost:5174';
const apiURL = process.env.ORAFO_PERSONAL_AGENT_E2E_API_URL ?? 'http://127.0.0.1:8792';
const mockURL = process.env.ORAFO_PERSONAL_AGENT_E2E_MOCK_URL ?? 'http://127.0.0.1:8808';
const evidence = process.env.ORAFO_PERSONAL_AGENT_E2E_EVIDENCE_DIR ?? fileURLToPath(new URL('../evidence/personal-agent-rework-20261018/', import.meta.url));
const ROOT = '/runtime/personal/conversations';
const panel = (page: Page) => page.getByRole('region', { name: '小拍页面助手', exact: true });
const dialog = (page: Page) => page.getByRole('dialog', { name: '个人智能体', exact: true });
const full = (page: Page) => dialog(page).getByRole('region', { name: '小拍个人智能体工作区', exact: true });
const compact = (page: Page) => panel(page).getByRole('region', { name: '小拍个人智能体工作区', exact: true });
type Proof = { apiURL: string; mockURL: string; requests: { method: string; path: string; status: number }[]; messages: Record<string, unknown>[]; approvals: { path: string; body: unknown }[]; legacyWrites: number; directRuntimeCreates: number; sandboxInspectionPosts: number; projectCreates: number; blockedDevSessions: number };
type Proposal = { id: string; revision: number; childRunId: string; state: string; deliveryState: string; projectId: string; targetObjectId: string; model: string; count: number; size: string; quoteToken: string; quote: { version: string; credits: number; estimate: boolean }; artifactRefs: string[]; childRun?: { id: string; state: string } };
type Detail = { conversation: { id: string; title: string }; turns: { id: string; text: string; run: { id: string; state: string; scope: { projectId?: string } }; proposals: Proposal[] }[] };
type Memory = { id: string; text: string; status: string; supersedesId?: string };
type ProviderLog = { text: { body: { messages: { role: string; content?: string }[]; tools?: { function: { name: string } }[] } }[]; images: unknown[]; remaining: number };
const proofs = new WeakMap<Page, Proof>();
test.use({ baseURL });
test.describe.configure({ mode: 'serial' });
test.skip(!process.env.ORAFO_PERSONAL_AGENT_E2E_API_URL?.trim(), 'Opt-in: requires isolated API 8792 and HTTP supplier fixture 8808; see docs/testing/personal-agent-e2e.md.');
test.afterEach(async ({ page }, info) => {
  if (info.status === info.expectedStatus) return;
  const projection = await current(page).catch(() => null);
  await writeFile(info.outputPath('failure-server-facts.json'), JSON.stringify({ proof: proofs.get(page), projection, provider: await provider().catch(() => null) }, null, 2));
});

async function api<T = unknown>(page: Page, path: string, method = 'GET', body?: unknown): Promise<T> {
  return page.evaluate(async ({ path, method, body }) => {
    const session = await (await fetch('/api/v1/auth/session')).json();
    const response = await fetch(`/api/v1${path}`, { method, headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': session.csrfToken }, ...(body === undefined ? {} : { body: JSON.stringify(body) }) });
    if (!response.ok) throw new Error(`isolated api ${method} ${path} ${response.status}`);
    return response.json();
  }, { path, method, body }) as Promise<T>;
}
async function apiStatus(page: Page, path: string, method = 'GET', body?: unknown) {
  return page.evaluate(async ({ path, method, body }) => {
    const session = await (await fetch('/api/v1/auth/session')).json();
    const response = await fetch(`/api/v1${path}`, { method, headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': session.csrfToken }, ...(body === undefined ? {} : { body: JSON.stringify(body) }) });
    return { status: response.status, body: await response.json() };
  }, { path, method, body });
}
async function configure(responses: unknown[], options: { imageDelayMs?: number; reset?: boolean } = {}) {
  const response = await fetch(`${mockURL}/__mock/plan`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ responses, reset: options.reset ?? true, imageDelayMs: options.imageDelayMs ?? 0 }) });
  expect(response.status).toBe(200);
}
async function provider(): Promise<ProviderLog> { const response = await fetch(`${mockURL}/__mock/requests`); expect(response.status).toBe(200); return response.json() as Promise<ProviderLog>; }
async function isolate(page: Page): Promise<Proof> {
  page.setDefaultTimeout(25_000);
  const target = new URL(apiURL), model = new URL(mockURL);
  expect(['127.0.0.1', 'localhost']).toContain(target.hostname); expect(target.port, 'Only the dedicated personal-agent API is allowed').toBe('8792');
  expect(['127.0.0.1', 'localhost']).toContain(model.hostname); expect(model.port).toBe('8808');
  const proof: Proof = { apiURL, mockURL, requests: [], messages: [], approvals: [], legacyWrites: 0, directRuntimeCreates: 0, sandboxInspectionPosts: 0, projectCreates: 0, blockedDevSessions: 0 };
  proofs.set(page, proof);
  await page.route('**/api/**', async route => {
    const request = route.request(), original = new URL(request.url()), method = request.method();
    if (original.pathname === '/api/v1/personal-agent' && method !== 'GET') { proof.legacyWrites++; return route.fulfill({ status: 400, json: { code: 'obsolete_legacy_write_forbidden' } }); }
    if (original.pathname === '/api/v1/runtime/runs' && method === 'POST') { proof.directRuntimeCreates++; return route.fulfill({ status: 400, json: { code: 'browser_runtime_create_forbidden' } }); }
    if (new RegExp(`^/api/v1${ROOT}/[^/]+/messages$`).test(original.pathname) && method === 'POST') proof.messages.push(request.postDataJSON());
    if (original.pathname === '/api/v1/runtime/sandbox/inspections' && method === 'POST') proof.sandboxInspectionPosts++;
    if (original.pathname.includes('/proposals/') && method === 'POST') proof.approvals.push({ path: original.pathname, body: request.postDataJSON() });
    const response = await route.fetch({ url: `${target.origin}${original.pathname}${original.search}`, method, headers: await request.allHeaders(), postData: request.postDataBuffer() ?? undefined, maxRedirects: 0 });
    proof.requests.push({ method, path: original.pathname, status: response.status() });
    if (method === 'POST' && original.pathname === '/api/v1/projects' && response.ok()) proof.projectCreates++;
    await route.fulfill({ response });
  });
  await page.route('**/__orafo/dev-session', route => { proof.blockedDevSessions++; return route.fulfill({ status: 404, json: { code: 'test_dev_session_blocked' } }); });
  await signIn(page);
  expect((await api<{ user: { name: string } }>(page, '/auth/session')).user.name).toBe('测试工作室');
  return proof;
}
async function openCompact(page: Page) {
  if (!await panel(page).isVisible()) await page.getByRole('button', { name: '打开小拍', exact: true }).first().click();
  await expect(compact(page)).toBeVisible();
  await expect(compact(page).getByRole('button', { name: '新建个人对话', exact: true })).toBeEnabled();
  return compact(page);
}
async function settleDialog(page: Page) { await dialog(page).evaluate(async element => { await Promise.all(element.getAnimations().filter(animation => animation.effect?.getTiming().iterations !== Infinity).map(animation => animation.finished.catch(() => undefined))); }); }
async function openFull(page: Page) {
  if (new URL(page.url()).hash.startsWith('#editor/')) await page.getByRole('button', { name: '打开个人智能体工作区', exact: true }).click();
  else { const view = await openCompact(page); await view.getByRole('button', { name: '打开个人智能体工作区', exact: true }).click(); }
  await expect(full(page)).toBeVisible(); await expect(full(page).getByRole('tab', { name: '对话', exact: true })).toHaveAttribute('aria-selected', 'true'); await settleDialog(page); return full(page);
}
async function send(view: Locator, text: string) { await view.getByRole('textbox', { name: '给个人智能体的请求', exact: true }).fill(text); await view.getByRole('button', { name: '发送给个人智能体', exact: true }).click(); }
async function current(page: Page): Promise<Detail> {
  const id = await page.evaluate(() => {
    for (let index = 0; index < localStorage.length; index++) { const key = localStorage.key(index); if (key?.startsWith('orafo:personal-runtime:v1:')) { const parsed = JSON.parse(localStorage.getItem(key) || '{}'); if (parsed.conversationId) return parsed.conversationId as string; } }
    throw new Error('Missing conversation pointer');
  });
  return api<Detail>(page, `${ROOT}/${id}`);
}
async function pendingApproval(page: Page): Promise<Record<string, unknown> | undefined> {
  return page.evaluate(() => {
    for (let index = 0; index < localStorage.length; index++) { const key = localStorage.key(index); if (key?.startsWith('orafo:personal-runtime:v1:')) { const saved = JSON.parse(localStorage.getItem(key) || '{}'); const pending = saved.pendingSubmissions?.find((item: { kind: string }) => item.kind === 'proposal'); if (pending) return pending; } }
    return undefined;
  });
}
async function ownProject(page: Page, marker: string, withImage = false) {
  return page.evaluate(async ({ marker, withImage }) => {
    const session = await (await fetch('/api/v1/auth/session')).json(), headers = { 'Content-Type': 'application/json', 'X-CSRF-Token': session.csrfToken };
    const response = await fetch('/api/v1/projects', { method: 'POST', headers: { ...headers, 'Idempotency-Key': crypto.randomUUID() }, body: JSON.stringify({ name: `验收 · ${marker}`, kind: withImage ? 'visual' : 'narrative', description: '独立个人智能体验收项目，非共享样例' }) });
    if (!response.ok) throw new Error(`create ${response.status}`);
    const project = await response.json(), snapshot = await (await fetch(`/api/v1/projects/${project.id}`)).json();
    let target = snapshot.entities.find((row: { type: string }) => row.type === 'design');
    if (withImage && !target) {
      const id = crypto.randomUUID();
      const created = await fetch(`/api/v1/projects/${project.id}/commands`, { method: 'POST', headers, body: JSON.stringify({ schemaVersion: 1, commandId: crypto.randomUUID(), correlationId: crypto.randomUUID(), type: 'entity.create', workspaceId: session.workspace.id, projectId: project.id, branchId: snapshot.project.branchId, actor: { kind: 'user', id: session.user.id }, scope: { entityIds: [id] }, expectedRevisions: {}, payload: { id, type: 'design', title: '海边画面', content: '黄昏海边，静谧的码头。', x: 400, y: 220, properties: { elements: [] } } }) });
      if (!created.ok) throw new Error(`target ${created.status}`); target = { id, title: '海边画面' };
    }
    return { projectId: project.id as string, branchId: snapshot.project.branchId as string, targetId: target?.id as string | undefined, targetTitle: target?.title as string | undefined, title: `验收 · ${marker}` };
  }, { marker, withImage });
}
async function capture(page: Page, name: string, proof: Proof) {
  await mkdir(evidence, { recursive: true }); await page.mouse.move(0, 0);
  if (await dialog(page).isVisible()) await settleDialog(page);
  await page.screenshot({ path: `${evidence}/${name}.png`, animations: 'disabled' });
  expect(proof.legacyWrites).toBe(0); expect(proof.directRuntimeCreates).toBe(0); expect(proof.sandboxInspectionPosts).toBe(0);
  await writeFile(`${evidence}/${name}-verification.json`, `${JSON.stringify({ ...proof, provider: await provider() }, null, 2)}\n`);
}
async function bounds(page: Page, target: Locator) {
  const box = await target.boundingBox(), viewport = page.viewportSize()!; expect(box).not.toBeNull();
  expect(box!.x).toBeGreaterThanOrEqual(-1); expect(box!.y).toBeGreaterThanOrEqual(-1);
  expect(box!.x + box!.width).toBeLessThanOrEqual(viewport.width + 1); expect(box!.y + box!.height).toBeLessThanOrEqual(viewport.height + 1);
  expect(await target.evaluate(element => element.scrollWidth <= element.clientWidth + 1)).toBe(true);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
}
async function touchTarget(target: Locator) { await expect.poll(async () => { const box = await target.boundingBox(); return box ? Math.min(box.width, box.height) : 0; }, { timeout: 3000 }).toBeGreaterThanOrEqual(44); }

test('工作室两轮真实模型与工具续跑，刷新只恢复原运行', async ({ page }) => {
  const proof = await isolate(page), marker = `个人智能体目录 ${Date.now()}`, project = await ownProject(page, marker);
  await configure([
    { text: '我们可以从人物的一个选择开始，先把想法聊清楚。' },
    { message: { role: 'assistant', content: '', tool_calls: [{ id: 'personal-project-list-e2e', type: 'function', function: { name: 'project_list', arguments: JSON.stringify({ query: marker }) } }] } },
    { text: `我查到了「${project.title}」，可以继续选择这个项目。`, requireToolMessage: true, delayMs: 4500 },
  ]);
  let view = await openCompact(page); await view.getByRole('button', { name: '新建个人对话', exact: true }).click();
  await send(view, '先陪我讨论一个创作想法。');
  await expect(view.getByText('我们可以从人物的一个选择开始，先把想法聊清楚。', { exact: true })).toBeVisible({ timeout: 60_000 });
  expect((await current(page)).turns[0].run.scope.projectId || '').toBe('');
  await send(view, `帮我找项目，名称包含「${marker}」。`); await expect.poll(async () => (await provider()).text.length, { timeout: 60_000 }).toBe(3);
  const before = await current(page), original = before.turns[1].run.id; expect(before.turns).toHaveLength(2);
  await page.reload(); view = await openCompact(page);
  await expect(view.getByText(`我查到了「${project.title}」，可以继续选择这个项目。`, { exact: true })).toBeVisible({ timeout: 60_000 });
  const after = await current(page); expect(after.turns).toHaveLength(2); expect(after.turns[1].run.id).toBe(original); expect(after.turns[1].run.state).toBe('succeeded'); expect(after.conversation.title).toContain('先陪我讨论');
  expect(proof.messages).toHaveLength(2); expect(proof.messages.every(row => !row.projectId)).toBe(true); expect(proof.projectCreates).toBe(1);
  const calls = await provider(); expect(calls.text).toHaveLength(3); expect(calls.images).toHaveLength(0);
  expect(calls.text[2].body.messages.some(message => message.role === 'tool' && message.content?.includes(project.projectId) && message.content.includes(project.title))).toBe(true);
  await view.getByRole('button', { name: '打开个人智能体工作区', exact: true }).click();
  await full(page).getByRole('button', { name: '查看执行经过', exact: true }).last().click(); await expect(full(page).locator('.paw-execution li')).not.toHaveCount(0);
  await capture(page, '1440-workspace-tools-and-history', proof);
});

test('真实记忆保存、更正、停启、遗忘和本次关闭，供应商载荷遵守策略', async ({ page }) => {
  const proof = await isolate(page), marker = `MEMORY_${Date.now()}`, profileMarker = `${marker}_PROFILE`, oldText = `${marker}_OLD 我偏好竖屏自然光`, newText = `${marker}_NEW 我偏好横屏克制对白`;
  await configure([]);
  const view = await openFull(page); await view.getByRole('button', { name: '新建个人对话', exact: true }).click();
  const openSettings = async () => { await full(page).getByRole('button', { name: '个人资料与记忆', exact: true }).click(); await expect(dialog(page).getByRole('textbox', { name: '助手名字', exact: true })).toBeEnabled(); };
  const back = async () => { await dialog(page).getByRole('button', { name: '打开个人智能体对话', exact: true }).click(); await expect(full(page)).toBeVisible(); };
  const memories = () => api<{ memories: Memory[] }>(page, '/personal-agent/memories');
  const row = (text: string) => dialog(page).locator('.pa-memories > li').filter({ has: page.getByText(text, { exact: true }) });
  await openSettings(); await dialog(page).getByRole('textbox', { name: '助手名字', exact: true }).fill('记忆验收助手');
  await dialog(page).getByRole('textbox', { name: '协作偏好', exact: true }).fill(`${profileMarker} 默认中文，先讨论再动作品。`); await dialog(page).getByRole('button', { name: '保存偏好', exact: true }).click();
  await expect.poll(async () => (await api<{ instructions: string }>(page, '/personal-agent/profile')).instructions).toContain(profileMarker);
  await dialog(page).getByRole('textbox', { name: '新增个人记忆', exact: true }).fill(oldText); await dialog(page).getByRole('button', { name: '记住', exact: true }).click();
  await expect.poll(async () => (await memories()).memories.find(item => item.text === oldText)?.status).toBe('active'); const original = (await memories()).memories.find(item => item.text === oldText)!;
  await row(oldText).getByRole('button', { name: '更正并替代', exact: true }).click(); await dialog(page).getByRole('textbox', { name: '修改个人记忆', exact: true }).fill(newText); await dialog(page).getByRole('button', { name: '保存更正并替代旧记录', exact: true }).click();
  await expect.poll(async () => (await memories()).memories.find(item => item.text === newText)?.status).toBe('active'); const corrected = (await memories()).memories.find(item => item.text === newText)!;
  expect(corrected.supersedesId).toBe(original.id); expect((await memories()).memories.find(item => item.id === original.id)?.status).toBe('inactive'); await capture(page, '1440-semantic-memory-correction', proof); await back();
  const ask = async (text: string, search = true) => { await configure([...(search ? [{ message: { role: 'assistant', content: '', tool_calls: [{ id: `memory-search-${Date.now()}`, type: 'function', function: { name: 'personal_memory_search', arguments: JSON.stringify({ query: marker }) } }] } }] : []), { text: `已收到${text}。`, requireToolMessage: search }], { reset: false }); await send(full(page), text); const answer = full(page).getByText(`已收到${text}。`, { exact: true }); await expect(answer).toBeVisible({ timeout: 60_000 }); await expect(answer).toBeInViewport({ ratio: 0.5 }); return (await provider()).text.at(-1)!.body; };
  const enabled = await ask('记忆启用后的建议'); expect(JSON.stringify(enabled)).toContain(profileMarker); expect(JSON.stringify(enabled)).toContain(newText); expect(JSON.stringify(enabled)).not.toContain(oldText);
  await openSettings(); await row(newText).getByRole('button', { name: '停用', exact: true }).click(); await expect.poll(async () => (await memories()).memories.find(item => item.id === corrected.id)?.status).toBe('inactive');
  await back(); const inactive = await ask('记忆停用后的建议'); expect(JSON.stringify(inactive)).not.toContain(newText); expect(JSON.stringify(inactive)).toContain(profileMarker);
  await full(page).getByRole('checkbox', { name: '使用个人记忆', exact: true }).uncheck(); const optedOut = await ask('本次关闭个人记忆', false);
  expect(JSON.stringify(optedOut)).not.toContain(profileMarker); expect(JSON.stringify(optedOut)).not.toContain(newText); expect(optedOut.tools?.some(tool => tool.function.name === 'personal_memory_search')).toBe(false); expect(proof.messages.at(-1)?.useMemories).toBe(false);
  await openSettings(); await row(newText).getByRole('button', { name: '启用', exact: true }).click(); await expect.poll(async () => (await memories()).memories.find(item => item.id === corrected.id)?.status).toBe('active');
  await row(newText).getByRole('button', { name: '遗忘', exact: true }).click(); await row(newText).getByRole('button', { name: '确认遗忘', exact: true }).click(); await expect.poll(async () => (await memories()).memories.some(item => item.id === corrected.id)).toBe(false);
  await back(); await full(page).getByRole('checkbox', { name: '使用个人记忆', exact: true }).check(); const forgotten = await ask('遗忘后的新建议'); expect(JSON.stringify(forgotten)).not.toContain(newText); expect(JSON.stringify(forgotten)).not.toContain(oldText);
  expect(proof.messages).toHaveLength(4); expect((await provider()).images).toHaveLength(0); await capture(page, '1440-memory-optout-and-forgetting', proof);
});

test('真实图片审批到稳定子运行和未采用候选，390/320触控工作区可用', async ({ page, browser }) => {
  const proof = await isolate(page), project = await ownProject(page, `个人智能体图片 ${Date.now()}`, true);
  await configure([
    { message: { role: 'assistant', content: '', tool_calls: [{ id: 'personal-image-proposal-e2e', type: 'function', function: { name: 'image_propose', arguments: JSON.stringify({ prompt: '验收图片：黄昏海边，静谧的码头，柔和自然光。' }) } }] } },
    { text: '已准备一张海边画面的制作提案，等你审阅后再开始制作。', requireToolMessage: true },
  ], { imageDelayMs: 20_000 });
  await page.goto(`/#editor/${project.projectId}`); await page.getByRole('tab', { name: '工作流', exact: true }).click();
  const card = page.locator(`article.free-node[data-node="${project.targetId}"]`); await expect(card).toBeVisible(); await card.locator('.free-frame').click({ position: { x: 16, y: 16 } });
  await page.getByRole('button', { name: '打开个人智能体工作区', exact: true }).click(); await expect(full(page)).toBeVisible();
  await full(page).getByRole('button', { name: '新建个人对话', exact: true }).click();
  const rebind = full(page).getByRole('button', { name: '使用当前项目与选中对象', exact: true }); if (await rebind.isVisible()) await rebind.click();
  await send(full(page), '请为当前卡制作一张黄昏海边图片。'); const confirm = full(page).getByRole('button', { name: '确认制作 1 张 · 冻结 25 积分', exact: true }); await expect(confirm).toBeEnabled({ timeout: 60_000 });
  const before = await current(page), pending = before.turns[0].proposals[0]; expect(pending.targetObjectId).toBe(project.targetId); expect(pending.state).toBe('pending'); expect((await provider()).images).toHaveLength(0);
  expect(pending.model).toBe('image-01'); expect(pending.count).toBe(1); expect(pending.quoteToken).toMatch(/^[a-f0-9]{64}$/); expect(pending.quote).toMatchObject({ credits: 25, estimate: false, version: 'api-cost-2026-10-19' });
  const costs = full(page).getByRole('group', { name: '本次图片费用', exact: true });
  await expect(costs).toContainText('image-01'); await expect(costs).toContainText(`1 张 · ${pending.size}`); await expect(costs).toContainText('25 积分'); await expect(costs).toContainText('api-cost-2026-10-19');
  const approvePath = `${ROOT}/${before.conversation.id}/proposals/${pending.id}/confirm`;
  expect(before.turns[0].run.state).toBe('succeeded');
  const billingBefore = await api<{ balance: number }>(page, '/billing');
  const missing = await apiStatus(page, approvePath, 'POST', { messageId: crypto.randomUUID(), expectedRevision: pending.revision });
  expect(missing.status).toBe(409); expect(missing.body.code ?? missing.body.error?.code).toBe('PERSONAL_QUOTE_CONFLICT');
  const alteredToken = `${pending.quoteToken[0] === '0' ? '1' : '0'}${pending.quoteToken.slice(1)}`;
  const altered = await apiStatus(page, approvePath, 'POST', { messageId: crypto.randomUUID(), expectedRevision: pending.revision, quoteToken: alteredToken });
  expect(altered.status).toBe(409); expect(altered.body.code ?? altered.body.error?.code).toBe('PERSONAL_QUOTE_CONFLICT');
  const unchanged = (await current(page)).turns[0].proposals[0]; expect(unchanged).toMatchObject({ id: pending.id, revision: pending.revision, state: 'pending', quoteToken: pending.quoteToken, childRunId: pending.childRunId });
  const billingAfterRefusals = await api<{ balance: number }>(page, '/billing'); expect(billingAfterRefusals.balance).toBe(billingBefore.balance);
  expect((await apiStatus(page, `/runtime/runs/${pending.childRunId}`)).status).toBe(404); expect((await provider()).images).toHaveLength(0);
  expect(project.targetTitle).toBeTruthy(); await expect(full(page).locator('.paw-proposal-target')).toContainText(project.targetTitle!);
  for (const width of [390, 320]) {
    const priceContext = await browser.newContext({ baseURL, storageState: await page.context().storageState(), viewport: { width, height: width === 320 ? 640 : 844 }, hasTouch: true, isMobile: true });
    const mobile = await priceContext.newPage(), mobileProof = await isolate(mobile), view = await openFull(mobile);
    const price = view.getByRole('group', { name: '本次图片费用', exact: true }), approve = view.getByRole('button', { name: '确认制作 1 张 · 冻结 25 积分', exact: true });
    await expect(price).toContainText('image-01'); await expect(price).toContainText('25 积分'); await expect(price).toContainText('api-cost-2026-10-19');
    await price.evaluate(element => element.scrollIntoView({ block: 'start' })); await bounds(mobile, dialog(mobile));
    await expect(price).toBeInViewport({ ratio: 1 }); await expect(approve).toBeInViewport({ ratio: 1 }); await touchTarget(approve);
    await capture(mobile, `${width}-image-frozen-quote`, mobileProof); expect(mobileProof.approvals).toHaveLength(0); await priceContext.close();
  }
  let lostResponse = false, blockedReads = 0, holdReadback = true;
  const naturalApproval: { body?: Record<string, unknown>; backendStatus?: number; pointer?: Record<string, unknown> } = {};
  await page.route(`**/api/v1${ROOT}/${before.conversation.id}`, async route => {
    if (lostResponse && holdReadback && route.request().method() === 'GET') { blockedReads++; return route.abort('failed'); }
    return route.fallback();
  });
  await page.route(`**/api/v1${approvePath}`, async route => {
    const request = route.request(), body = request.postDataJSON() as Record<string, unknown>;
    if (request.method() !== 'POST' || body.quoteToken !== pending.quoteToken || lostResponse) return route.fallback();
    const original = new URL(request.url());
    const response = await route.fetch({ url: `${new URL(apiURL).origin}${original.pathname}`, method: 'POST', headers: await request.allHeaders(), postData: request.postDataBuffer()!, maxRedirects: 0 });
    expect(response.status()).toBe(200); const actual = await response.json(); expect(actual.proposal.childRunId).toBe(pending.childRunId);
    proof.approvals.push({ path: original.pathname, body }); proof.requests.push({ method: 'POST', path: original.pathname, status: response.status() });
    naturalApproval.body = body; naturalApproval.backendStatus = response.status();
    naturalApproval.pointer = await pendingApproval(page);
    lostResponse = true; await route.abort('failed');
  });
  await capture(page, '1440-image-approval', proof); await confirm.click();
  await expect.poll(() => lostResponse).toBe(true); await expect.poll(() => blockedReads).toBeGreaterThan(0);
  expect(naturalApproval.pointer).toMatchObject({ kind: 'proposal', proposalId: pending.id, runId: pending.childRunId, messageId: naturalApproval.body!.messageId, decision: 'confirm' });
  expect(await pendingApproval(page)).toMatchObject(naturalApproval.pointer!); await expect(confirm).toBeDisabled();
  await page.addInitScript(() => {
    for (let index = 0; index < localStorage.length; index++) { const key = localStorage.key(index); if (key?.startsWith('orafo:personal-runtime:v1:')) { const saved = JSON.parse(localStorage.getItem(key) || '{}'); const pending = saved.pendingSubmissions?.find((item: { kind: string }) => item.kind === 'proposal'); if (pending) { (window as Window & { approvalAtReload?: unknown }).approvalAtReload = pending; break; } } }
  });
  page.once('framenavigated', () => { holdReadback = false; }); await page.reload(); await openFull(page);
  expect(await page.evaluate(() => (window as Window & { approvalAtReload?: unknown }).approvalAtReload)).toMatchObject({ proposalId: pending.id, messageId: naturalApproval.body!.messageId, runId: pending.childRunId });
  await expect.poll(async () => (await current(page)).turns[0].proposals[0].state).toBe('confirmed');
  expect(proof.approvals.filter(item => (item.body as { quoteToken?: string })?.quoteToken === pending.quoteToken)).toHaveLength(1);
  // Repeat the exact approval command after its HTTP response, using the same ID.
  const confirmCall = proof.requests.filter(item => item.path.endsWith('/confirm') && item.status === 200); expect(confirmCall).toHaveLength(1);
  const approved = proof.approvals.find(item => (item.body as { quoteToken?: string })?.quoteToken === pending.quoteToken); expect(approved).toBeTruthy();
  expect(approved!.body).toMatchObject({ expectedRevision: pending.revision, quoteToken: pending.quoteToken });
  const duplicate = await api<{ proposal: Proposal }>(page, approvePath, 'POST', approved!.body); expect(duplicate.proposal.childRunId).toBe(pending.childRunId);
  await mkdir(evidence, { recursive: true }); await writeFile(`${evidence}/image-quote-and-lost-approval-proof.json`, JSON.stringify({ quote: pending.quote, model: pending.model, count: pending.count, size: pending.size, quoteToken: pending.quoteToken, missingStatus: missing.status, alteredStatus: altered.status, naturalApproval, blockedReads, manualSameIdReplay: approved!.body, childRunId: pending.childRunId }, null, 2));
  await expect.poll(async () => (await provider()).images.length, { timeout: 60_000 }).toBe(1);
  const imageTask = full(page).getByRole('region', { name: '图片制作提案', exact: true });
  await imageTask.getByRole('button', { name: '暂停后续', exact: true }).click();
  await expect.poll(async () => (await current(page)).turns[0].proposals[0].childRun?.state, { timeout: 60_000 }).toBe('paused');
  await expect(imageTask.getByText('图片制作已暂停', { exact: true })).toBeVisible();
  await capture(page, '1440-image-child-paused', proof);
  await imageTask.getByRole('button', { name: '继续', exact: true }).click();
  await page.reload(); await page.goto('/'); const view = await openFull(page); await expect(view.getByText('候选已保存，尚未采用。', { exact: true })).toBeVisible({ timeout: 60_000 });
  const delivered = (await current(page)).turns[0].proposals[0]; expect(delivered.childRunId).toBe(pending.childRunId); expect(delivered.deliveryState).toBe('candidate_ready'); expect(delivered.artifactRefs.length).toBeGreaterThan(0);
  const candidateImage = view.getByRole('img', { name: '本次生成的图片候选', exact: true }); await expect(candidateImage).toBeVisible();
  expect(await candidateImage.evaluate(image => (image as HTMLImageElement).complete && (image as HTMLImageElement).naturalWidth > 0)).toBe(true);
  const imageURL = await candidateImage.getAttribute('src'); expect(imageURL).toMatch(/^\/api\/v1\/assets\/[0-9a-f-]{36}\/file$/);
  expect(await page.evaluate(async url => (await fetch(url!)).status, imageURL)).toBe(200);
  const snapshot = await projectSnapshot(page, project.projectId), takes = snapshot.takes.filter((take: { entityId: string }) => take.entityId === project.targetId); expect(takes).toHaveLength(1); expect(takes[0].selected).toBe(false);
  const billingAfterCandidate = await api<{ balance: number }>(page, '/billing'); expect(billingBefore.balance - billingAfterCandidate.balance).toBe(pending.quote.credits);
  const replayAfterCandidate = await api<{ proposal: Proposal }>(page, approvePath, 'POST', approved!.body); expect(replayAfterCandidate.proposal.childRunId).toBe(pending.childRunId);
  await page.reload(); await openFull(page);
  const billingAfterReplay = await api<{ balance: number }>(page, '/billing'); expect(billingAfterReplay.balance).toBe(billingAfterCandidate.balance);
  await writeFile(`${evidence}/image-billing-proof.json`, JSON.stringify({ parentRunId: before.turns[0].run.id, parentStateAtBaseline: before.turns[0].run.state, childRunId: pending.childRunId, quote: pending.quote, beforeApproval: billingBefore, afterMissingAndTampered: billingAfterRefusals, afterUniqueCandidate: billingAfterCandidate, afterSameIdReplayAndReload: billingAfterReplay, imageDebit: billingBefore.balance - billingAfterCandidate.balance }, null, 2));
  const childControls = proof.requests.filter(row => row.method === 'POST' && row.path.endsWith('/inputs')); expect(childControls).toHaveLength(2); expect(childControls.every(row => row.path === `/api/v1/runtime/runs/${pending.childRunId}/inputs` && row.status === 202)).toBe(true);
  expect((await provider()).images).toHaveLength(1); expect((await provider()).text).toHaveLength(2); expect(proof.messages).toHaveLength(1); await capture(page, '1440-image-candidate-not-adopted', proof);
  for (const width of [390, 320]) {
    const context = await browser.newContext({ baseURL, storageState: await page.context().storageState(), viewport: { width, height: width === 320 ? 640 : 844 }, hasTouch: true, isMobile: true });
    const mobile = await context.newPage(), mobileProof = await isolate(mobile), small = await openCompact(mobile);
    await small.getByRole('textbox', { name: '给个人智能体的请求', exact: true }).fill('还没发送的个人草稿'); await touchTarget(small.getByRole('button', { name: '打开个人智能体工作区', exact: true })); await small.getByRole('button', { name: '打开个人智能体工作区', exact: true }).click();
    const large = full(mobile); await expect(large.getByRole('tab', { name: '对话', exact: true })).toHaveAttribute('aria-selected', 'true'); await expect(large.getByRole('textbox', { name: '给个人智能体的请求', exact: true })).toHaveValue('还没发送的个人草稿'); await settleDialog(mobile); await bounds(mobile, dialog(mobile));
    await touchTarget(large.getByRole('button', { name: '发送给个人智能体', exact: true })); await touchTarget(large.getByRole('button', { name: '打开对话历史', exact: true })); await touchTarget(large.locator('.paw-memory-toggle')); await touchTarget(large.getByRole('combobox', { name: '个人智能体本次范围', exact: true }));
    await capture(mobile, `${width}-workspace-candidate-and-draft`, mobileProof); await large.getByRole('button', { name: '打开对话历史', exact: true }).click(); await expect(large.getByRole('navigation')).toBeVisible(); await bounds(mobile, dialog(mobile)); await touchTarget(large.getByRole('button', { name: '返回', exact: true })); await capture(mobile, `${width}-workspace-history`, mobileProof); await context.close();
  }
});

test('自然语言记住先审阅再保存，不调用供应商', async ({ page }) => {
  const proof = await isolate(page), marker = `自然记忆_${Date.now()}`; await configure([]);
  const view = await openCompact(page); await send(view, `记住我喜欢竖图 ${marker}`);
  const review = page.getByRole('region', { name: '个人记忆审阅', exact: true }); await expect(review).toBeVisible();
  await review.getByRole('textbox', { name: '待审阅记忆正文', exact: true }).fill(`我喜欢竖图和自然光 ${marker}`); await capture(page, '1440-natural-memory-review-before-save', proof); await review.getByRole('button', { name: '保存这条记忆', exact: true }).click();
  await expect.poll(async () => (await api<{ memories: Memory[] }>(page, '/personal-agent/memories')).memories.find(item => item.text === `我喜欢竖图和自然光 ${marker}`)?.status).toBe('active');
  expect((await provider()).text).toHaveLength(0); expect((await provider()).images).toHaveLength(0); expect(proof.messages).toHaveLength(0); await capture(page, '1440-natural-memory-reviewed', proof);
});

test('真实多步运行暂停与继续保持原身份，停止不重新建任务', async ({ page }) => {
  const proof = await isolate(page);
  await configure([
    { delayMs: 1800, message: { role: 'assistant', content: '', tool_calls: [{ id: 'pause-read-projects', type: 'function', function: { name: 'project_list', arguments: '{"query":""}' } }] } },
    { text: '原运行已经继续，项目目录核对完成。', requireToolMessage: true, delayMs: 1200 },
  ]);
  const view = await openFull(page); await view.getByRole('button', { name: '新建个人对话', exact: true }).click(); await send(view, '先查询项目目录，再告诉我结果。');
  await expect.poll(async () => (await provider()).text.length, { timeout: 60_000 }).toBe(1);
  const original = (await current(page)).turns[0].run.id;
  await view.getByRole('button', { name: '暂停后续', exact: true }).click();
  await expect(view.getByRole('button', { name: '继续', exact: true })).toBeVisible({ timeout: 60_000 }); expect((await provider()).text).toHaveLength(1);
  await capture(page, '1440-real-paused-run', proof); await view.getByRole('button', { name: '继续', exact: true }).click();
  await expect.poll(() => proof.requests.filter(row => row.method === 'POST' && row.path.endsWith('/inputs') && row.status === 202).length).toBe(2);
  await page.reload(); await openFull(page);
  await expect(view.getByText('原运行已经继续，项目目录核对完成。', { exact: true })).toBeVisible({ timeout: 60_000 });
  expect((await current(page)).turns[0].run.id).toBe(original); expect(proof.messages).toHaveLength(1); expect((await provider()).text).toHaveLength(2);
  await configure([{ delayMs: 1800, message: { role: 'assistant', content: '', tool_calls: [{ id: 'stop-read-projects', type: 'function', function: { name: 'project_list', arguments: '{"query":""}' } }] } }]);
  await send(view, '再核对一下项目目录。'); await expect.poll(async () => (await provider()).text.length, { timeout: 60_000 }).toBe(1); const cancelled = (await current(page)).turns[1].run.id;
  await view.getByRole('button', { name: '停止后续', exact: true }).click(); await expect.poll(async () => (await current(page)).turns[1].run.state, { timeout: 60_000 }).toBe('cancelled');
  expect((await current(page)).turns[1].run.id).toBe(cancelled); expect((await provider()).text).toHaveLength(1); expect(proof.messages).toHaveLength(2); expect(proof.requests.filter(row => row.method === 'POST' && row.path.endsWith('/inputs'))).toHaveLength(3); await capture(page, '1440-real-stopped-run', proof);
});
