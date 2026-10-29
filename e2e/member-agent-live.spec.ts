import { readFileSync, writeFileSync } from 'node:fs';
import { createHash } from 'node:crypto';
import { resolve } from 'node:path';
import { expect, test, type APIRequestContext, type Page } from '@playwright/test';

type Fixture = {
  api: string; isolatedSchema: boolean; schema: string; userId: string; workspaceId: string;
  projectId: string; branchId: string; personaId: string; otherPersonaId: string;
  promptMarker: string; replyMarker: string;
  cookie: { name: string; value: string; domain: string; path: string; httpOnly: boolean; sameSite: 'Lax' };
};
type Turn = { id: string; text: string; run: { id: string; state: string; result?: { text?: string }; personalAgent?: { projectId?: string; branchId?: string; memberPersonaId: string; memberDefinitionRef: { id: string; revision: number }; memberPolicy: { toolIds: string[]; maxSteps: number } } } };
type Conversation = { conversation: { id: string; personaId: string }; turns: Turn[] };
const fixtureDirectory = resolve(process.env.ORAFO_MEMBER_AGENT_FIXTURE_DIR ?? '.local/member-agent-live');
const fixture = () => JSON.parse(readFileSync(resolve(fixtureDirectory, 'fixture.json'), 'utf8')) as Fixture;
const studio = (page: Page) => page.locator('.agent-studio');
async function get<T>(request: APIRequestContext, path: string): Promise<T> {
  const response = await request.get(`/api/v1${path}`);
  expect(response.ok(), `${path}: HTTP${response.status()}`).toBe(true);
  return response.json();
}

test('normal App restores two real member turns after reload and continues the same history through HTTP, PG and tools', async ({ page, context }, info) => {
  const f = fixture();
  expect(f.api).toBe('http://127.0.0.1:18791'); expect(f.isolatedSchema).toBe(true);
  expect(f.schema).toBeTruthy(); expect(f.promptMarker).toBeTruthy(); expect(f.replyMarker).toBeTruthy();
  await context.addCookies([f.cookie]);
  const dist = process.env.ORAFO_MEMBER_AGENT_DIST;
  expect(dist, 'explicit frozen production build').toBeTruthy();
  const sha256 = (raw: Buffer) => createHash('sha256').update(raw).digest('hex');
  const indexResponse = await context.request.get('/');
  expect(indexResponse.ok()).toBe(true);
  const index = await indexResponse.body();
  const indexSha256 = sha256(index);
  expect(indexSha256).toBe(sha256(readFileSync(resolve(dist!, 'index.html'))));
  const assetPaths = [...new Set([...index.toString('utf8').matchAll(/\b(?:src|href)="(\/assets\/[^"?]+)"/g)].map(match => match[1]))];
  expect(assetPaths.length).toBeGreaterThan(0);
  const assets: { path: string; sha256: string }[] = [];
  for (const path of assetPaths) {
    expect(path).not.toContain('..');
    const response = await context.request.get(path);
    expect(response.ok(), path).toBe(true);
    const hash = sha256(await response.body());
    expect(hash, path).toBe(sha256(readFileSync(resolve(dist!, path.slice(1)))));
    assets.push({ path, sha256: hash });
  }
  const errors: string[] = [], requests: { method: string; path: string; body?: Record<string, unknown> }[] = [], foreign: string[] = [];
  await context.route(url => ['http:', 'https:'].includes(url.protocol) && url.origin !== 'http://127.0.0.1:5421', route => route.abort('blockedbyclient'));
  page.on('pageerror', error => errors.push(error.message));
  page.on('request', request => {
    const url = new URL(request.url());
    if (!['http:', 'https:'].includes(url.protocol)) return;
    if (url.origin !== 'http://127.0.0.1:5421') { foreign.push(url.origin); return; }
    if (url.pathname.startsWith('/api/v1/')) requests.push({ method: request.method(), path: url.pathname + url.search, ...(request.method() === 'POST' ? { body: request.postDataJSON() as Record<string, unknown> } : {}) });
  });
  await page.goto(`/#developer/creative-team/${f.personaId}`);
  await expect(studio(page)).toBeVisible();
  await expect(studio(page).getByRole('textbox', { name: '专业系统提示词', exact: true })).toHaveValue(new RegExp(f.promptMarker));
  await page.screenshot({ path: info.outputPath('real-member-configuration-1440.png') });
  const catalog = await get<{ personas: { personaId: string; name: string }[] }>(context.request, '/developer/creative-team/catalog');
  const name = catalog.personas.find(row => row.personaId === f.personaId)!.name;
  await studio(page).getByRole('button', { name: '对话与历史', exact: true }).click();
  await page.getByRole('combobox', { name: '成员智能体本次范围', exact: true }).selectOption(f.projectId);
  const input = () => page.getByRole('textbox', { name: `给${name}的请求`, exact: true });
  const texts = ['先读取项目目录，再说明当前可继续的创作任务。', '接着上一轮，重新读取项目目录并核对下一步。'];
  for (const text of texts) {
    await expect(input()).toBeEnabled(); await input().fill(text);
    await page.getByRole('button', { name: `发送给${name}`, exact: true }).click();
    const turn = studio(page).locator('.paw-turn').filter({ has: page.locator('.paw-user-message', { hasText: text }) });
    await expect(turn).toHaveCount(1);
    await expect(turn.locator('.paw-reply-text')).toContainText(f.replyMarker);
    await expect(turn.locator('.paw-task-status')).toContainText('本轮处理完成');
  }
  const list = await get<{ personaId: string; memberConversationsVersion: number; conversations: { id: string; personaId: string }[] }>(context.request, `/runtime/personal/conversations?personaId=${f.personaId}`);
  expect(list.personaId).toBe(f.personaId); expect(list.memberConversationsVersion).toBe(1); expect(list.conversations).toHaveLength(1);
  const conversationId = list.conversations[0].id;
  const original = await get<Conversation>(context.request, `/runtime/personal/conversations/${conversationId}`);
  expect(original.conversation.personaId).toBe(f.personaId); expect(original.turns.map(turn => turn.text)).toEqual(texts);
  expect(new Set(original.turns.map(turn => turn.run.id)).size).toBe(2);
  for (const turn of original.turns) {
    expect(turn.run.state).toBe('succeeded'); expect(turn.run.result?.text).toContain(f.replyMarker);
    expect(turn.run.personalAgent?.memberPersonaId).toBe(f.personaId);
    expect(turn.run.personalAgent?.projectId).toBe(f.projectId);
    expect(turn.run.personalAgent?.branchId).toBe(f.branchId);
    expect(turn.run.personalAgent?.memberDefinitionRef.id).toBe(f.personaId);
    expect(turn.run.personalAgent?.memberPolicy.toolIds).toContain('project_list');
  }
  const lastTurn = studio(page).locator('.paw-turn').last();
  await lastTurn.getByRole('button', { name: '查看执行经过', exact: true }).click();
  await expect(lastTurn.locator('.paw-execution li').first()).toBeVisible();
  const events = await Promise.all(original.turns.map(async turn => {
    const body = await get<{ events: { runId: string; eventType: string; seq: number }[] }>(context.request, `/runtime/runs/${turn.run.id}/events?after=0`);
    expect(body.events.length).toBeGreaterThan(0); expect(body.events.every(event => event.runId === turn.run.id)).toBe(true);
    return { runId: turn.run.id, eventTypes: body.events.map(event => event.eventType) };
  }));
  const draft = '下一轮先核对对白，保留这条尚未发送的要求。';
  await input().fill(draft);
  const writesBeforeReload = requests.filter(request => request.method === 'POST').length;
  await page.reload();
  await studio(page).getByRole('button', { name: '对话与历史', exact: true }).click();
  await expect(input()).toHaveValue(draft); await expect(studio(page).locator('.paw-turn')).toHaveCount(2);
  await expect(studio(page).locator('.paw-reply-text')).toHaveCount(2);
  await expect(page.getByRole('combobox', { name: '成员智能体本次范围', exact: true })).toHaveValue(f.projectId);
  expect(requests.filter(request => request.method === 'POST')).toHaveLength(writesBeforeReload);
  await page.getByRole('button', { name: `发送给${name}`, exact: true }).click();
  await expect(studio(page).locator('.paw-turn')).toHaveCount(3);
  await expect(studio(page).locator('.paw-turn').last().locator('.paw-reply-text')).toContainText(f.replyMarker);
  const continued = await get<Conversation>(context.request, `/runtime/personal/conversations/${conversationId}`);
  expect(continued.turns.slice(0, 2).map(turn => [turn.id, turn.run.id])).toEqual(original.turns.map(turn => [turn.id, turn.run.id]));
  expect(continued.turns[2].run.personalAgent?.projectId).toBe(f.projectId);
  expect(continued.turns[2].run.personalAgent?.branchId).toBe(f.branchId);
  const thirdEvents = await get<{ events: { runId: string; eventType: string }[] }>(context.request, `/runtime/runs/${continued.turns[2].run.id}/events?after=0`);
  expect(thirdEvents.events.length).toBeGreaterThan(0);
  expect(thirdEvents.events.every(event => event.runId === continued.turns[2].run.id)).toBe(true);
  events.push({ runId: continued.turns[2].run.id, eventTypes: thirdEvents.events.map(event => event.eventType) });
  await input().fill(draft);
  await page.goto(`/#developer/agents/${f.personaId}`);
  await studio(page).getByRole('button', { name: '对话与历史', exact: true }).click();
  await expect(input()).toHaveValue(draft); await expect(studio(page).locator('.paw-turn')).toHaveCount(3);
  await page.screenshot({ path: info.outputPath('real-member-history-1440.png') });
  const other = await get<{ conversations: { id: string }[] }>(context.request, `/runtime/personal/conversations?personaId=${f.otherPersonaId}`);
  expect(other.conversations).toEqual([]);
  await page.goto(`/#developer/creative-team/${f.otherPersonaId}`);
  await studio(page).getByRole('button', { name: '对话与历史', exact: true }).click();
  await expect(studio(page).locator('.paw-turn')).toHaveCount(0);
  await expect(page.getByRole('textbox', { name: /^给.+的请求$/ })).toHaveValue('');
  await page.goto(`/#developer/creative-team/${f.personaId}`);
  await studio(page).getByRole('button', { name: '对话与历史', exact: true }).click();
  await expect(input()).toHaveValue(draft); await expect(studio(page).locator('.paw-turn')).toHaveCount(3);
  const after = await get<Conversation>(context.request, `/runtime/personal/conversations/${conversationId}`);
  expect(after.turns.map(turn => [turn.id, turn.run.id])).toEqual(continued.turns.map(turn => [turn.id, turn.run.id]));
  const creates = requests.filter(request => request.method === 'POST' && request.path === '/api/v1/runtime/personal/conversations');
  const sends = requests.filter(request => request.method === 'POST' && request.path.endsWith('/messages'));
  expect(creates).toHaveLength(1); expect(sends).toHaveLength(3);
  expect(creates[0].body?.personaId).toBe(f.personaId); expect(sends.every(request => request.body?.useMemories === false)).toBe(true);
  expect(errors).toEqual([]); expect(foreign).toEqual([]);
  writeFileSync(resolve(fixtureDirectory, 'browser-proof.json'), JSON.stringify({
    scope: 'normal App → real Go HTTP → isolated PG → member tool loop → real reply → reload',
    api: f.api, preview: 'http://127.0.0.1:5421', isolatedSchema: f.isolatedSchema, schema: f.schema,
    workspaceId: f.workspaceId, userId: f.userId, personaId: f.personaId, conversationId,
    turnIds: continued.turns.map(turn => turn.id), runIds: continued.turns.map(turn => turn.run.id),
    turns: continued.turns.map(turn => ({ turnId: turn.id, runId: turn.run.id, state: turn.run.state, definitionRef: turn.run.personalAgent?.memberDefinitionRef })),
    events, creates: creates.length, sends: sends.length, draftRestored: true, sameHistoryInBothDirectories: true,
    otherMemberHistoryEmpty: true, reloadCreatedNoRun: true, apiRouteMocks: 0, errors, foreign,
    servedApp: { indexSha256, assets },
  }, null, 2));
});
