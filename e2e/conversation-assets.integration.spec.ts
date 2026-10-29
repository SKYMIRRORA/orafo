import { createHash, randomUUID } from 'node:crypto';
import { expect, test, type APIRequestContext, type Page } from '@playwright/test';
import { encodePng } from '../scripts/lib/png.mjs';

// Real isolated HTTP + PostgreSQL + compiled application. There is no model
// fixture or provider here. The one intercepted request is deliberately never
// sent, to exercise the create-thread/accept-message interruption window.
const BASE = process.env.ORAFO_INTEGRATION_BASE_URL ?? 'http://127.0.0.1:5276';
type Session = { csrfToken: string; workspace: { id: string }; user: { id: string } };
type Snapshot = { project: { id: string; branchId: string; boardId: string }; entities: any[]; takes: any[]; assets: any[]; referenceBindings: any[] };
let serial = 0;
const interruptedRequests = new Set<() => void>();
async function call(api: APIRequestContext, path: string, method = 'GET', data?: unknown) {
  const session = await (await api.get('/api/v1/auth/session')).json() as Session;
  const response = await api.fetch(`/api/v1${path}`, { method, headers: { Origin: BASE, 'X-CSRF-Token': session.csrfToken, 'Idempotency-Key': randomUUID() }, ...(data === undefined ? {} : { data }) });
  const body = await response.json();
  expect(response.ok(), `${method} ${path}: ${response.status()} ${JSON.stringify(body).slice(0, 400)}`).toBe(true);
  return body;
}
async function setup(api: APIRequestContext) {
  expect(new URL(BASE).hostname).toBe('127.0.0.1');
  expect(new URL(BASE).port).toBe('5276');
  const auth = { name: '集成验收账户', password: 'integration-local-test-only' };
  const existing = await api.get('/api/v1/auth/session');
  if (existing.ok()) return;
  const created = await api.post('/api/v1/auth/setup', { headers: { Origin: BASE }, data: auth });
  if (created.status() === 409) expect((await api.post('/api/v1/auth/login', { headers: { Origin: BASE }, data: auth })).ok()).toBe(true);
  else expect(created.status()).toBe(201);
}
async function project(api: APIRequestContext, label: string): Promise<Snapshot> {
  const value = await call(api, '/projects', 'POST', { name: `${label}-${Date.now()}-${++serial}`, kind: 'visual', description: '本任务隔离验收，零收费模型调用' });
  await test.info().attach('isolated-project.json', { body: JSON.stringify({ label, projectId: value.id, branchId: value.branchId }), contentType: 'application/json' });
  return call(api, `/projects/${value.id}`);
}
async function command(api: APIRequestContext, snapshot: Snapshot, type: string, payload: any, ids: string[], revisions: Record<string, number> = {}) {
  const session = await (await api.get('/api/v1/auth/session')).json() as Session;
  const id = randomUUID();
  return call(api, `/projects/${snapshot.project.id}/commands`, 'POST', { schemaVersion: 1, commandId: id, correlationId: id, type, workspaceId: session.workspace.id, projectId: snapshot.project.id, branchId: snapshot.project.branchId, actor: { kind: 'user', id: session.user.id }, scope: { entityIds: ids }, expectedRevisions: revisions, payload });
}
async function noRuns(api: APIRequestContext, p: Snapshot) {
  const body = await call(api, `/runtime/runs?projectId=${p.project.id}&branchId=${p.project.branchId}`);
  expect(Array.isArray(body.runs)).toBe(true);
  expect(body.runs).toHaveLength(0);
}
async function openPersonal(page: Page) {
  const open = page.getByRole('button', { name: '打开小拍', exact: true });
  await expect(open.or(page.getByRole('button', { name: '收起小拍', exact: true }))).toBeVisible();
  if (await open.isVisible()) await open.click();
  await expect(page.getByRole('textbox', { name: '给个人智能体的请求', exact: true })).toBeVisible();
}
test.beforeEach(async ({ context }) => { await setup(context.request); });
test.afterEach(() => { for (const release of interruptedRequests) release(); interruptedRequests.clear(); });

test('sidebar upload, fixed project reference, canvas and refresh use the same original bytes', async ({ page, context }) => {
  const p = await project(context.request, '素材同源');
  await page.goto(`/#assets/${p.project.id}`);
  await expect(page.getByRole('heading', { name: '项目素材', exact: true })).toBeVisible();
  const bytes = encodePng(32, 24, (x: number, y: number) => [x * 7, y * 9, 120]);
  await page.getByLabel('上传项目素材文件').setInputFiles({ name: 'integration-original.png', mimeType: 'image/png', buffer: bytes });
  const preview = page.getByRole('button', { name: /预览integration-original/ });
  await expect(preview).toBeVisible({ timeout: 30_000 });
  let actual = await call(context.request, `/projects/${p.project.id}`) as Snapshot;
  expect(actual.assets).toHaveLength(1);
  const asset = actual.assets[0], take = actual.takes.find(row => row.assetId === asset.id);
  await test.info().attach('original-asset.json', { body: JSON.stringify({ projectId: p.project.id, entityId: take.entityId, assetId: asset.id, takeId: take.id, sha256: asset.sha256 }), contentType: 'application/json' });
  expect(asset.sha256).toBe(createHash('sha256').update(bytes).digest('hex'));
  expect(take.selected).toBe(false);
  const original = await context.request.get(`/api/v1/assets/${asset.id}/file`);
  expect(original.ok()).toBe(true); expect(await original.body()).toEqual(bytes);
  await preview.click();
  await page.getByRole('button', { name: '设为项目参考', exact: true }).click();
  await expect(page.getByRole('button', { name: '解除此原件的项目参考', exact: true })).toBeVisible();
  actual = await call(context.request, `/projects/${p.project.id}`);
  const binding = actual.referenceBindings.find(row => row.spec.status === 'confirmed');
  expect(binding.spec.takeId).toBe(take.id); expect(binding.spec.versionPolicy).toBe('fixed');
  await page.reload();
  await page.getByRole('button', { name: /预览integration-original/ }).click();
  await expect(page.getByRole('button', { name: '解除此原件的项目参考', exact: true })).toBeVisible();
  await page.keyboard.press('Escape');
  await page.getByRole('button', { name: '进入项目画布', exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`#editor/${p.project.id}`));
  await expect(page.locator(`img[src="/api/v1/assets/${asset.id}/file"]`).first()).toBeAttached();
  const draft = '基于这份原件写的未发送草稿';
  await page.getByRole('textbox', { name: '给创作助手的要求', exact: true }).fill(draft);
  await page.goto(`/#assets/${p.project.id}`);
  await page.getByRole('button', { name: /预览integration-original/ }).click();
  await page.getByRole('button', { name: '解除此原件的项目参考', exact: true }).click();
  await expect(page.getByRole('button', { name: '设为项目参考', exact: true })).toBeVisible();
  actual = await call(context.request, `/projects/${p.project.id}`);
  expect(actual.referenceBindings.filter(row => row.spec.status === 'confirmed')).toHaveLength(0);
  expect(actual.assets[0].id).toBe(asset.id); expect(actual.takes.find(row => row.id === take.id).selected).toBe(false);
  const usage = await call(context.request, `/assets/${asset.id}/usage-impact?scope=workspace&limit=100`);
  expect(usage.coverage.complete).toBe(true);
  await page.goto(`/#editor/${p.project.id}`);
  await expect(page.getByRole('textbox', { name: '给创作助手的要求', exact: true })).toHaveValue(draft);
  await expect(page.getByRole('button', { name: '已核对当前来源，保留文字继续', exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: '发送创作要求', exact: true })).toBeDisabled();
  await noRuns(context.request, p);
  await page.screenshot({ path: test.info().outputPath('assets-unbound-original-retained.png'), fullPage: true });
});

test('browser storage failure preserves the unsent original and blocks personal POST admission', async ({ page, context }) => {
  const registered = await context.request.post('/api/v1/auth/register', { headers: { Origin: BASE }, data: { name: `存储验收-${randomUUID().slice(0, 8)}`, password: 'integration-local-test-only' } });
  expect(registered.status()).toBe(201);
  await page.goto('/#projects'); await openPersonal(page);
  const text = `存储不足仍保留原文-${randomUUID()}`;
  await page.getByRole('textbox', { name: '给个人智能体的请求', exact: true }).fill(text);
  let posts = 0;
  page.on('request', req => { if (req.method() === 'POST' && req.url().includes('/runtime/personal/conversations')) posts++; });
  await page.evaluate(() => {
    const original = Storage.prototype.setItem;
    Storage.prototype.setItem = function(key, value) {
      if (key.startsWith('orafo:personal-runtime:v1:')) throw new DOMException('Isolated quota test', 'QuotaExceededError');
      return original.call(this, key, value);
    };
  });
  await page.getByRole('button', { name: '发送给个人智能体', exact: true }).click();
  await expect(page.getByText('原请求编号尚未保存到本机，没有提交请求；请保留草稿并恢复浏览器存储。', { exact: true })).toBeVisible();
  expect(posts).toBe(0);
  await page.reload(); await openPersonal(page);
  await expect(page.getByRole('textbox', { name: '给个人智能体的请求', exact: true })).toHaveValue(text);
  expect(posts).toBe(0);
});

test('server transcript reads all 110 turns through the real history UI without generating', async ({ page, context }) => {
  const p = await project(context.request, '完整会话');
  const target = p.entities.find(row => row.type === 'script') ?? p.entities[0];
  const id = randomUUID();
  await call(context.request, '/runtime/node-conversations', 'POST', { id, projectId: p.project.id, branchId: p.project.branchId, targetObjectId: target.id });
  let head = '0';
  await test.info().attach('thread-identity.json', { body: JSON.stringify({ projectId: p.project.id, threadId: id, targetId: target.id, expectedTurns: 110 }), contentType: 'application/json' });
  for (let i = 0; i < 110; i++) {
    const body = await call(context.request, `/runtime/node-conversations/${id}/notices`, 'POST', { id: randomUUID(), baseHead: head, instruction: `真实持久会话-${String(i).padStart(3, '0')}`, creativeMode: 'general', notice: { kind: 'general_prerequisite', text: `本地规则提示-${i}（没有调用模型）`, issues: [] } });
    head = body.conversation.headOrder;
  }
  const writes: string[] = [];
  page.on('request', req => { if (req.method() === 'POST' && /runtime\/(runs|node-conversations)/.test(req.url())) writes.push(req.url()); });
  await page.goto(`/#editor/${p.project.id}`);
  await page.getByRole('button', { name: '对话记录', exact: true }).last().click();
  await page.getByRole('button', { name: /真实持久会话-000/ }).click();
  await expect(page.getByText('真实持久会话-109', { exact: true })).toBeVisible();
  for (let i = 0; i < 2; i++) await page.getByRole('button', { name: '查看更早记录', exact: true }).click();
  await expect(page.getByText('真实持久会话-000', { exact: true }).last()).toBeAttached();
  expect(writes).toEqual([]);
  await page.reload();
  await expect(page.getByText('真实持久会话-109', { exact: true })).toBeAttached();
  expect(writes).toEqual([]); await noRuns(context.request, p);
  await page.screenshot({ path: test.info().outputPath('server-history-refresh.png'), fullPage: true });
});

test('unmigrated old transcript survives a short legacy save and imports the full long original', async ({ context }) => {
  const p = await project(context.request, '旧页面防裁短');
  const entity = { id: randomUUID(), revision: 1 };
  const messages = Array.from({ length: 61 }, (_, i) => ({ role: i % 2 ? 'agent' : 'user', text: i === 1 ? `长回复开头${'原文'.repeat(4000)}长回复结尾` : `旧完整消息-${i}` }));
  const content = { format: 'orafo-script-v1', text: '正文第一版', messages };
  await command(context.request, p, 'entity.create', { id: entity.id, type: 'script', title: '原生剧本旧会话', content: JSON.stringify(content), properties: {}, x: 240, y: 120 }, [entity.id]);
  let actual = await call(context.request, `/projects/${p.project.id}`) as Snapshot;
  let row = actual.entities.find(row => row.id === entity.id);
  await command(context.request, actual, 'entity.update', { id: row.id, content: JSON.stringify({ ...content, text: '正文第二版仍可保存', messages: messages.slice(-40).map(m => ({ ...m, text: m.text.slice(0, 4000) })) }) }, [row.id], { [row.id]: row.revision });
  actual = await call(context.request, `/projects/${p.project.id}`); row = actual.entities.find(row => row.id === entity.id);
  const saved = JSON.parse(row.content); expect(saved.text).toBe('正文第二版仍可保存'); expect(saved.messages).toEqual(messages);
  const imported = await call(context.request, '/runtime/node-conversations/import-legacy', 'POST', { projectId: p.project.id, branchId: p.project.branchId, targetObjectId: entity.id, sourceEntityId: entity.id, expectedSourceRevision: row.revision, legacyTopicId: `current:${entity.id}` });
  const read = await call(context.request, `/runtime/node-conversations/${imported.conversation.id}`);
  expect(read.turns[0].legacy.messages).toEqual(messages); await noRuns(context.request, p);
});

test('a deleted node transcript opens as its own read-only history with no current-node actions', async ({ page, context }) => {
  const p = await project(context.request, '删除来源只读历史');
  const target = randomUUID(), id = randomUUID();
  await command(context.request, p, 'entity.create', { id: target, type: 'character', title: '已删除B的专用标题', content: '只属于B的来源', properties: {}, x: 480, y: 240 }, [target]);
  await call(context.request, '/runtime/node-conversations', 'POST', { id, projectId: p.project.id, branchId: p.project.branchId, targetObjectId: target });
  await call(context.request, `/runtime/node-conversations/${id}/notices`, 'POST', { id: randomUUID(), baseHead: '0', instruction: 'B的原始会话', creativeMode: 'general', notice: { kind: 'general_prerequisite', text: 'B原规则提示，未运行模型', issues: [] } });
  await command(context.request, p, 'entity.delete', { id: target }, [target], { [target]: 1 });
  const stored = await call(context.request, `/runtime/node-conversations/${id}`);
  expect(stored.conversation.sourceAvailable).toBe(false); expect(stored.conversation.readOnly).toBe(true);
  await page.goto(`/#editor/${p.project.id}`);
  await page.getByRole('button', { name: '对话记录', exact: true }).last().click();
  await page.getByRole('button', { name: /B的原始会话/ }).click();
  const history = page.getByRole('region', { name: '原节点只读对话', exact: true });
  await expect(history).toBeVisible();
  await expect(history.getByRole('heading', { name: '已删除B的专用标题', exact: true })).toBeVisible();
  await expect(history.getByText('B原规则提示，未运行模型', { exact: true })).toBeVisible();
  await expect(history.getByRole('textbox')).toHaveCount(0);
  await expect(history.getByRole('button', { name: /采用|生成|定位|发送/ })).toHaveCount(0);
  await noRuns(context.request, p);
});

test('first personal message interrupted after real thread creation keeps its UUID draft after reload', async ({ page, context }) => {
  const registered = await context.request.post('/api/v1/auth/register', { headers: { Origin: BASE }, data: { name: `首发验收-${randomUUID().slice(0, 8)}`, password: 'integration-local-test-only' } });
  expect(registered.status()).toBe(201);
  await page.goto('/#projects');
  await openPersonal(page);
  const input = page.getByRole('textbox', { name: '给个人智能体的请求', exact: true });
  const text = `首发中断草稿-${randomUUID()}`;
  await input.fill(text);
  let id = '';
  let release!: () => void;
  const gate = new Promise<void>(resolve => { release = resolve; });
  interruptedRequests.add(release);
  let posts = 0;
  await page.route('**/api/v1/runtime/personal/conversations/*/messages', async route => {
    posts++; id = route.request().url().split('/').at(-2)!;
    await gate; await route.abort('failed').catch(() => undefined);
  });
  await page.getByRole('button', { name: '发送给个人智能体', exact: true }).click();
  await expect.poll(() => id, { timeout: 15_000 }).not.toBe('');
  // A second actual application page reads the already persisted UUID pointer,
  // while the first page has not received either acceptance or an error.
  const recovered = await context.newPage();
  await recovered.goto('/#projects');
  await openPersonal(recovered);
  await expect(recovered.getByRole('textbox', { name: '给个人智能体的请求', exact: true })).toHaveValue(text);
  release(); await page.close(); await recovered.reload();
  await openPersonal(recovered);
  await expect(recovered.getByRole('textbox', { name: '给个人智能体的请求', exact: true })).toHaveValue(text);
  const actual = await call(context.request, `/runtime/personal/conversations/${id}`);
  expect(actual.turns).toHaveLength(0); expect(posts).toBe(1);
  await test.info().attach('interrupted-identity.json', { body: JSON.stringify({ conversationId: id, expectedTurns: 0, interceptedMessages: posts, draft: text }), contentType: 'application/json' });
  await recovered.screenshot({ path: test.info().outputPath('first-message-draft-recovered.png'), fullPage: true });
  await recovered.close();
});
