import { expect, test, type Page } from '@playwright/test';
import type { KnowledgeMeme } from '../web/lib/orafo/knowledge';

const story = '新人替同事收拾烂摊子，决定把最后一个饭盒留给自己。';
const card = (): KnowledgeMeme => {
 const now = Date.now();
 return { id: '11111111-1111-4111-8111-111111111111', title: '原始职场灵感', summary: '保留原卡片', status: 'verified', revision: 2,
  observedAt: new Date(now - 3600_000).toISOString(), verifiedAt: new Date(now - 1800_000).toISOString(), expiresAt: new Date(now + 86400_000).toISOString(), tags: [], characters: [],
  mechanism: '信息差', uses: ['让误解推动选择'], pitfalls: ['不复制原台词'], sources: [{ title: '出处', url: 'https://example.com/source' }],
  modelInputPermission: { status: 'allowed', revision: 1, validUntil: new Date(now + 3600_000).toISOString() } };
};
async function prepare(page: Page, initial = card()) {
 let latest = initial, release: (() => void) | undefined, received: (() => void) | undefined;
 let gate: Promise<void> | undefined;
 let held = false, freezeResponse = false;
 const writes: string[] = [], errors: string[] = [];
 page.on('pageerror', error => errors.push(error.message));
 await page.route('**/api/v1/**', async route => {
  const request = route.request(), pathname = new URL(request.url()).pathname;
  if (request.method() !== 'GET') { writes.push(`${request.method()} ${pathname}`); return route.abort('blockedbyclient'); }
  if (pathname === '/api/v1/knowledge/memes') return route.fulfill({ json: { items: [initial], updatedAt: '', refresh: { state: 'idle', message: '' }, sources: [], automation: { enabled: false, intervalMinutes: 30 } } });
  if (pathname === `/api/v1/knowledge/memes/${initial.id}`) {
   if (gate && !held) { held = true; const frozen = freezeResponse ? structuredClone(latest) : undefined; received?.(); await gate; return route.fulfill({ json: frozen ?? latest }); }
   return route.fulfill({ json: latest });
  }
  return route.abort('blockedbyclient');
 });
 await page.goto('/');
 await page.getByRole('button', { name: new RegExp(initial.title) }).first().click();
 await page.getByRole('button', { name: '加入短剧灵感', exact: true }).click();
 await page.getByRole('textbox', { name: '故事想法', exact: true }).fill(story);
 return { writes, errors, setLatest: (next: KnowledgeMeme) => { latest = next; }, hold: (freeze = false) => { freezeResponse = freeze; gate = new Promise<void>(resolve => { release = resolve; }); return new Promise<void>(resolve => { received = resolve; }); }, release: () => release?.() };
}
const createButton = (page: Page) => page.getByRole('button', { name: '用这些灵感编写短剧', exact: true });
const creates = (page: Page) => page.evaluate(() => (window as unknown as { knowledgeCreates: { brief: { prompt: string } }[] }).knowledgeCreates);

for (const status of ['missing', 'candidate', 'revoked', 'expired'] as const) test(`${status} stays readable and selected but cannot be sent to creation`, async ({ page }) => {
 const initial = card();
 if (status === 'missing') delete initial.modelInputPermission;
 if (status === 'candidate') initial.status = 'candidate';
 if (status === 'revoked') initial.modelInputPermission!.status = 'revoked';
 if (status === 'expired') initial.modelInputPermission!.validUntil = new Date(Date.now() - 1).toISOString();
 const fixture = await prepare(page, initial);
 await expect(createButton(page)).toBeDisabled();
 await expect(page.locator('.knowledge-detail').getByText('信息差', { exact: true })).toBeVisible();
 await expect(page.locator('.knowledge-chosen')).toContainText(initial.title);
 await expect(page.getByRole('textbox', { name: '故事想法', exact: true })).toHaveValue(story);
 expect(await creates(page)).toHaveLength(0); expect(fixture.writes).toEqual([]); expect(fixture.errors).toEqual([]);
});

test('the original verified and permitted revision reaches creation once with the complete story', async ({ page }) => {
 const fixture = await prepare(page);
 await createButton(page).click(); await expect.poll(async () => (await creates(page)).length).toBe(1);
 expect((await creates(page))[0].brief.prompt).toContain(story);
 expect((await creates(page))[0].brief.prompt).toContain('信息差');
 expect(fixture.writes).toEqual([]); expect(fixture.errors).toEqual([]);
});

for (const mutation of ['withdraw', 'changed', 'permission-revision', 'expiry'] as const) test(`latest GET ${mutation} blocks the old selection without losing text or choice`, async ({ page }) => {
 const initial = card();
 if (mutation === 'expiry') initial.modelInputPermission!.validUntil = new Date(Date.now() + 60_000).toISOString();
 const fixture = await prepare(page, initial), started = fixture.hold();
 await createButton(page).click(); await started;
 if (mutation === 'expiry') await page.clock.setFixedTime(Date.now() + 120_000);
 else fixture.setLatest({ ...initial, revision: mutation === 'permission-revision' ? initial.revision : 3, ...(mutation === 'withdraw' ? { modelInputPermission: { ...initial.modelInputPermission!, status: 'revoked', revision: 2 } } : mutation === 'permission-revision' ? { modelInputPermission: { ...initial.modelInputPermission!, revision: 2 } } : { mechanism: '不应自动认领的新机制' }) });
 fixture.release();
 await expect(page.getByRole('button', { name: '正在准备短剧', exact: true })).toHaveCount(0);
 expect(await creates(page)).toHaveLength(0);
 await expect(page.getByText(/所选知识或模型输入许可已变化/)).toBeVisible();
 expect(await creates(page)).toHaveLength(0);
 await expect(page.getByRole('textbox', { name: '故事想法', exact: true })).toHaveValue(story);
 await expect(page.locator('.knowledge-chosen')).toContainText(initial.title);
 expect(fixture.writes).toEqual([]); expect(fixture.errors).toEqual([]);
});

for (const edit of ['story', 'remove', 'account'] as const) test(`pending read cannot claim a later ${edit} state`, async ({ page }) => {
 const fixture = await prepare(page), started = fixture.hold();
 await createButton(page).click(); await started;
 if (edit === 'story') await page.getByRole('textbox', { name: '故事想法', exact: true }).fill(`${story}保留后来输入。`);
 if (edit === 'remove') await page.locator('.knowledge-chosen button').click();
 if (edit === 'account') await page.getByRole('button', { name: '切换测试账户' }).click();
 fixture.release();
 await expect(page.getByRole('button', { name: '正在准备短剧', exact: true })).toHaveCount(0);
 expect(await creates(page)).toHaveLength(0);
 if (edit !== 'account') await expect(page.getByText('创作要求或灵感选择已变化，最新输入保留。请核对后再编写。')).toBeVisible();
 else await expect(page.getByRole('textbox', { name: '故事想法', exact: true })).toHaveValue('');
 expect(await creates(page)).toHaveLength(0);
 if (edit === 'story') await expect(page.getByRole('textbox', { name: '故事想法', exact: true })).toHaveValue(`${story}保留后来输入。`);
 if (edit === 'remove') await expect(page.locator('.knowledge-chosen')).not.toContainText('原始职场灵感');
 expect(fixture.writes).toEqual([]); expect(fixture.errors).toEqual([]);
});

for (const evergreen of [false, true]) test(`${evergreen ? 'evergreen mechanism' : 'original story alone'} keeps its existing creation behavior`, async ({ page }) => {
 const fixture = await prepare(page);
 await page.locator('.knowledge-chosen button').click();
 if (evergreen) await page.getByRole('button', { name: /身份错位/ }).click();
 await createButton(page).click(); await expect.poll(async () => (await creates(page)).length).toBe(1);
 expect((await creates(page))[0].brief.prompt).toContain(story);
 expect((await creates(page))[0].brief.prompt).not.toContain('原始职场灵感');
 expect(fixture.writes).toEqual([]); expect(fixture.errors).toEqual([]);
});

test('a response from an old namespace is neither merged nor sent even if the host keeps the component mounted', async ({ page }) => {
 const initial = card(), fixture = await prepare(page, initial), started = fixture.hold();
 await createButton(page).click(); await started;
 await page.getByRole('button', { name: '切换测试作用域' }).click();
 fixture.setLatest({ ...initial, revision: 3, mechanism: '旧作用域的迟到正文' });
 fixture.release();
 await expect(page.getByRole('button', { name: '正在准备短剧', exact: true })).toHaveCount(0);
 expect(await creates(page)).toHaveLength(0);
 await expect(page.locator('.knowledge-library')).not.toContainText('旧作用域的迟到正文');
 await expect(page.getByRole('textbox', { name: '故事想法', exact: true })).toHaveValue(story);
 expect(fixture.writes).toEqual([]); expect(fixture.errors).toEqual([]);
});

test('same-instance namespace A to B to A cannot restore an old creation or merge its response', async ({ page }) => {
 const initial = card(), fixture = await prepare(page, initial), started = fixture.hold();
 await createButton(page).click(); await started;
 await page.getByRole('button', { name: '切换测试作用域' }).click();
 await page.getByRole('button', { name: '切换测试作用域' }).click();
 fixture.setLatest({ ...initial, revision: 3, mechanism: 'ABA迟到正文不能合并' });
 fixture.release();
 await expect(page.getByRole('button', { name: '正在准备短剧', exact: true })).toHaveCount(0);
 expect(await creates(page)).toHaveLength(0);
 await expect(page.getByText('创作要求或灵感选择已变化，最新输入保留。请核对后再编写。')).toBeVisible();
 expect(await creates(page)).toHaveLength(0);
 await expect(page.locator('.knowledge-library')).not.toContainText('ABA迟到正文不能合并');
 await expect(page.getByRole('textbox', { name: '故事想法', exact: true })).toHaveValue(story);
 expect(fixture.writes).toEqual([]); expect(fixture.errors).toEqual([]);
});

test('an explicit withdrawal with an unknown receipt invalidates an older allowed GET and keeps the original operation', async ({ page }) => {
 const initial = card(), fixture = await prepare(page, initial), started = fixture.hold(true);
 const commands: { commandId: string; action: string }[] = [], receiptQueries: string[] = [];
 await page.route(`**/api/v1/knowledge/memes/${initial.id}/model-input/commands**`, async route => {
  if (route.request().method() === 'POST') {
   const headers = route.request().headers();
   expect(headers['x-orafo-workspace-id']).toBe('be5a394e-780c-4c2a-b8c1-c96ddf2b9459');
   expect(headers['x-orafo-actor-id']).toBe('fa417fb5-0d37-482d-851f-991adbf98511');
   expect(headers['x-csrf-token']).toBe('synthetic-knowledge-0-0');
   commands.push(route.request().postDataJSON()); return route.fulfill({ status: 503, json: { code: 'unavailable', message: '隔离夹具：原撤回回执尚未确认' } });
  }
  receiptQueries.push(route.request().url()); return route.abort('blockedbyclient');
 });
 await page.getByText('维护这条知识的模型输入许可', { exact: true }).click();
 await page.getByRole('checkbox', { name: '我已核对当前条目与模型输入许可依据', exact: true }).check();
 await createButton(page).click(); await started;
 await page.getByRole('button', { name: '撤回模型输入许可', exact: true }).click();
 await expect(page.getByText('隔离夹具：原撤回回执尚未确认', { exact: true })).toBeVisible();
 fixture.release();
 await expect(page.getByRole('button', { name: '正在准备短剧', exact: true })).toHaveCount(0);
 expect(await creates(page)).toHaveLength(0);
 await expect(createButton(page)).toBeDisabled();
 await expect(page.getByRole('textbox', { name: '故事想法', exact: true })).toHaveValue(story);
 await expect(page.locator('.knowledge-chosen')).toContainText(initial.title);
 expect(commands).toHaveLength(1); expect(commands[0].action).toBe('withdraw');
 const operations = await page.evaluate(() => Object.keys(localStorage).filter(key => key.startsWith('orafo:knowledge-model-input:v1:')).flatMap(key => JSON.parse(localStorage.getItem(key)!).operations));
 expect(operations).toHaveLength(1); expect(operations[0]).toMatchObject({ commandId: commands[0].commandId, knowledgeId: initial.id, action: 'withdraw', state: 'pending' });
 await expect(page.getByRole('button', { name: '查询此原许可操作', exact: true })).toBeVisible();
 await page.reload();
 await page.getByRole('button', { name: new RegExp(initial.title) }).first().click();
 await page.getByRole('button', { name: '加入短剧灵感', exact: true }).click();
 await page.getByRole('textbox', { name: '故事想法', exact: true }).fill(story);
 await createButton(page).click();
 await expect(page.locator('.knowledge-message')).toBeVisible();
 await expect(page.locator('.knowledge-message')).toContainText('所选知识的原许可操作结果待核对，尚未创建。故事和选择保留，请在原卡查询原许可操作。');
 expect(await creates(page)).toHaveLength(0); expect(commands).toHaveLength(1);
 const restored = await page.evaluate(() => Object.keys(localStorage).filter(key => key.startsWith('orafo:knowledge-model-input:v1:')).flatMap(key => JSON.parse(localStorage.getItem(key)!).operations));
 expect(restored).toHaveLength(1); expect(restored[0]).toMatchObject({ commandId: commands[0].commandId, state: 'pending' });
 expect(receiptQueries).toEqual([]); expect(fixture.writes).toEqual([]); expect(fixture.errors).toEqual([]);
});

for (const outcome of ['acknowledged', 'unknown'] as const) test(`editing the selected source with an ${outcome} result invalidates an older allowed GET`, async ({ page }) => {
 const initial = card(), fixture = await prepare(page, initial), started = fixture.hold(true);
 const edits: { expectedRevision: number; content: { id: string; mechanism: string } }[] = [];
 await page.route(`**/api/v1/knowledge/memes/${initial.id}`, async route => {
  if (route.request().method() !== 'PATCH') return route.fallback();
  edits.push(route.request().postDataJSON());
  if (outcome === 'unknown') return route.fulfill({ status: 503, json: { code: 'unavailable', message: '隔离夹具：原知识编辑回执未知' } });
  const updated: KnowledgeMeme = { ...initial, revision: 3, status: 'candidate', mechanism: edits[0].content.mechanism, modelInputPermission: { status: 'unknown', revision: 2 } };
  fixture.setLatest(updated); return route.fulfill({ json: updated });
 });
 await page.getByRole('button', { name: '完善拆解与核验', exact: true }).click();
 await page.getByRole('textbox', { name: '剧情机制 · 最多 1000 字', exact: true }).fill('作者正在保存的新机制');
 await createButton(page).click(); await started;
 await page.getByRole('button', { name: '保存拆解 · 待核验', exact: true }).click();
 if (outcome === 'unknown') await expect(page.getByText('保存结果暂未确认。本次内容已保留，可核对记录或重试同一次保存。', { exact: true })).toBeVisible();
 else await expect(page.getByRole('button', { name: '保存拆解 · 待核验', exact: true })).toHaveCount(0);
 fixture.release();
 await expect(page.getByRole('button', { name: '正在准备短剧', exact: true })).toHaveCount(0);
 expect(await creates(page)).toHaveLength(0);
 await expect(page.getByRole('textbox', { name: '故事想法', exact: true })).toHaveValue(story);
 await expect(page.locator('.knowledge-chosen')).toContainText(initial.title);
 expect(edits).toHaveLength(1); expect(edits[0]).toMatchObject({ expectedRevision: initial.revision, content: { id: initial.id, mechanism: '作者正在保存的新机制' } });
 if (outcome === 'unknown') {
  await expect(page.getByRole('textbox', { name: '剧情机制 · 最多 1000 字', exact: true })).toHaveValue('作者正在保存的新机制');
  await page.getByRole('button', { name: '关闭编辑表单', exact: true }).click();
  await expect(createButton(page)).toBeDisabled();
 }
 expect(fixture.writes).toEqual([]); expect(fixture.errors).toEqual([]);
});
