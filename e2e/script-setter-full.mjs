/** Real App -> HTTP -> Temporal Run/Attempt -> loopback fake -> atomic apply -> reload. */
import { chromium, expect } from '@playwright/test';
import { spawnSync } from 'node:child_process';
import { readFileSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import { fullConfig, fullRoot, sourceHashes, systemEnvironment } from './script-setter-full-server.mjs';

const config = fullConfig(), output = config.output;
const name = process.env.ORAFO_FULLTEST_ACTOR_NAME, password = process.env.ORAFO_FULLTEST_ACTOR_PASSWORD;
if (!/^setter-full-[a-z0-9-]{3,60}$/.test(name ?? '') || !password || password.length < 10 || password.length > 72) throw new Error('Explicit synthetic setter-full-* actor and 10..72 character test-only password are required');
const owner = await fetch(`http://127.0.0.1:${config.providerPort}/owner`).then(response => response.json());
if (owner.suite !== 'script-setter-full-app' || !owner.fakeOnly || owner.inheritedProviderCredentials !== false || owner.database !== config.database || owner.namespace !== config.namespace || owner.webPort !== config.webPort || owner.apiPort !== config.apiPort || owner.providerPort !== config.providerPort) throw new Error('The target is not the matching explicitly owned full-App service');
await expect.poll(async () => fetch(`${config.base}/health/ready`).then(response => response.status).catch(() => 0), { timeout: 60000 }).toBe(200);
const providerCalls = () => fetch(`http://127.0.0.1:${config.providerPort}/requests`).then(response => response.json());
const initialCalls = await providerCalls(); if (initialCalls.length) throw new Error('Use a fresh owned provider process so model-call counts cannot mix runs');
const browser = await chromium.launch({ channel: process.env.ORAFO_FULLTEST_BROWSER || 'msedge', headless: true }), context = await browser.newContext({ viewport: { width: 1440, height: 1000 } }), page = await context.newPage();
const trace = [], pending = [], errors = [], results = [];
const flush = () => writeFileSync(path.join(output, 'http-trace.json'), JSON.stringify(trace, null, 2));
// Diagnostic collection must not wait forever for an unloaded response body.
// Run and apply acknowledgements are read and asserted separately below.
const captureJSON = async response => {
  let timer;
  try { return await Promise.race([response.json().then(body => ({ body })).catch(() => ({ bodyUnavailable: 'response_unavailable' })), new Promise(resolve => { timer = setTimeout(() => resolve({ bodyUnavailable: 'capture_timeout' }), 10000); })]); }
  finally { clearTimeout(timer); }
};
page.on('pageerror', error => errors.push(error.message));
page.on('request', request => {
  if (!request.url().startsWith(config.base + '/api/v1/')) return;
  const url = new URL(request.url()), entry = { kind: 'request', method: request.method(), path: url.pathname + url.search };
  if (/runtime\/runs|script-setter\/v2/.test(url.pathname) && request.postData()) entry.body = request.postDataJSON(); trace.push(entry); flush();
});
page.on('response', response => {
  if (!response.url().startsWith(config.base + '/api/v1/')) return;
  pending.push((async () => { const url = new URL(response.url()), entry = { kind: 'response', method: response.request().method(), path: url.pathname + url.search, status: response.status() }; const stream = /text\/event-stream/i.test(response.headers()['content-type'] ?? ''); if (stream) entry.streamBodyCollected = false; else if (/runtime\/runs|script-setter\/v2|\/projects\/[^/]+$/.test(url.pathname)) Object.assign(entry, await captureJSON(response)); trace.push(entry); flush(); })());
});
const dialog = () => page.getByRole('dialog', { name: '剧本设定器', exact: true }), story = () => dialog().getByRole('textbox', { name: '补充故事', exact: true });
const ordinary = () => page.getByRole('textbox', { name: '给创作助手的要求', exact: true });
const sentinel = '这是一份仍未发送的普通对话草稿，设定器完成也必须保留。';
const shot = async label => { await page.screenshot({ path: path.join(output, `${label}.png`) }); writeFileSync(path.join(output, `${label}.txt`), await page.locator('body').innerText()); };
async function section(name) { await dialog().locator('[data-setter-chip]').filter({ has: page.locator('small', { hasText: name }) }).click(); const panel = dialog().locator('[data-setter-pop]'); await expect(panel.getByRole('heading', { name, exact: true })).toBeVisible(); return panel; }
async function closeSection(name) { await dialog().locator('[data-setter-pop]').getByRole('button', { name: `收起${name}`, exact: true }).click(); }
async function showOrdinary() { if (!await ordinary().isVisible()) await page.getByRole('button', { name: '打开创作对话', exact: true }).click(); await expect(ordinary()).toBeVisible(); }
const runPosts = () => trace.filter(entry => entry.kind === 'request' && entry.method === 'POST' && entry.path.endsWith('/runtime/runs'));
async function writeScene(number) {
  const parse = dialog().getByRole('button', { name: '解析预览', exact: true }), send = dialog().getByRole('button', { name: '写一场分镜', exact: true });
  await expect(parse).toBeEnabled(); await parse.click(); await expect(dialog().getByRole('region', { name: '设定解析结果', exact: true })).toBeVisible({ timeout: 60000 }); await expect(send).toBeEnabled(); await shot(`preview-${number}`);
  const acceptedPromise = page.waitForResponse(response => response.url().endsWith('/runtime/runs') && response.request().method() === 'POST', { timeout: 60000 });
  const applyPromise = page.waitForResponse(response => response.url().endsWith('/script-setter/v2/apply') && response.request().method() === 'POST', { timeout: 90000 }); applyPromise.catch(() => {});
  await send.click(); const accepted = await acceptedPromise, run = await accepted.json(); if (accepted.status() !== 202) throw new Error(`Runtime rejected ${accepted.status()}: ${JSON.stringify(run.error ?? {})}`);
  const applied = await applyPromise, receipt = await applied.json(); expect(applied.status()).toBe(200); expect(receipt.application.runId).toBe(run.id); expect(receipt.application.briefRef).toEqual(run.scriptSetter.briefRef);
  await expect(dialog()).toHaveCount(0); await expect(page.locator('body')).toContainText(`第${number}版货单`, { timeout: 60000 });
  await showOrdinary(); await expect(ordinary()).toHaveValue(sentinel);
  await expect.poll(async () => (await providerCalls()).length, { timeout: 60000 }).toBe(number);
  const terminal = await context.request.get(`${config.base}/api/v1/runtime/runs/${run.id}`); expect(terminal.status()).toBe(200); const actualRun = await terminal.json(); expect(actualRun.state).toBe('succeeded'); expect(actualRun.step).toBe(1); expect(actualRun.scope.allowedTools).toEqual([]);
  expect(actualRun.budget.maxImages).toBe(0); expect(actualRun.budget.maxAudio).toBe(0); expect(actualRun.budget.maxVideos).toBe(0);
  results.push({ run, terminal: actualRun, application: receipt.application }); writeFileSync(path.join(output, 'results.json'), JSON.stringify(results, null, 2)); await shot(`applied-${number}`);
}
try {
  let auth = await context.request.post(`${config.base}/api/v1/auth/setup`, { headers: { Origin: config.base }, data: { name, password } });
  if (auth.status() === 409) auth = await context.request.post(`${config.base}/api/v1/auth/login`, { headers: { Origin: config.base }, data: { name, password } });
  if (!auth.ok()) throw new Error(`Owned synthetic auth HTTP ${auth.status()}`);
  const identity = await auth.json();
  // Actual Meter remains enabled. Provision only complimentary fixture credit in the owned database.
  const grant = spawnSync(path.join(output, 'bin/api.exe'), ['--configure-developer-membership'], { cwd: path.join(fullRoot, 'backend'), env: { ...systemEnvironment(), DATABASE_URL: config.databaseUrl, ORAFO_PROFILE: 'dev', ORAFO_DEV_MEMBERSHIP_USER: name, ORAFO_MIGRATIONS_DIR: path.join(fullRoot, 'backend/migrations') }, encoding: 'utf8', windowsHide: true });
  if (grant.status !== 0) throw new Error('Owned complimentary membership fixture failed');
  await page.goto(config.base); await expect(page.getByRole('textbox', { name: '你的创作想法', exact: true })).toBeVisible({ timeout: 60000 });
  await page.getByRole('button', { name: '画布工作台：打开空白画布开始创作', exact: true }).click(); await page.waitForURL(/#editor\//);
  await page.getByRole('button', { name: '从灵感开始剧本原创', exact: true }).click(); await page.getByRole('button', { name: '返回画布', exact: true }).click();
  await ordinary().fill(sentinel); await page.getByRole('tab', { name: '工作流', exact: true }).click(); await expect(dialog()).toBeVisible();
  await story().fill('林岚在古代药铺识破被篡改的货单，周衡交出原账，两人靠专业判断保住药铺。只写本场三镜，规划二十集不增加调用次数。');
  let panel = await section('目标受众'); for (const label of ['女频', '银发']) await panel.getByRole('button', { name: label, exact: true }).click(); await closeSection('目标受众');
  panel = await section('角色设定'); await panel.getByRole('button', { name: '添加人物', exact: true }).click(); await panel.getByRole('textbox', { name: '人名', exact: true }).fill('林岚'); for (const label of ['医者', '专业型']) await panel.getByRole('group', { name: '这位人物的标签', exact: true }).getByRole('button', { name: label, exact: true }).click(); await panel.getByRole('button', { name: '添加人物', exact: true }).click(); await panel.getByRole('textbox', { name: '人名', exact: true }).fill('周衡'); await panel.getByRole('group', { name: '这位人物的标签', exact: true }).getByRole('button', { name: '腹黑', exact: true }).click(); await closeSection('角色设定');
  panel = await section('时代背景'); await panel.getByRole('button', { name: '添加时空线', exact: true }).click(); await panel.getByRole('group', { name: '所处时代', exact: true }).getByRole('button', { name: '古代', exact: true }).click(); await closeSection('时代背景');
  panel = await section('核心看点'); await panel.getByRole('group', { name: '看点标签', exact: true }).getByRole('button', { name: '真实成长', exact: true }).click(); await closeSection('核心看点');
  panel = await section('画风'); await panel.getByRole('group', { name: '主画风', exact: true }).getByRole('button', { name: '柔光古装言情', exact: true }).click(); await closeSection('画风');
  panel = await section('剧本结构'); await panel.getByRole('slider', { name: '篇幅集数', exact: true }).focus(); await page.keyboard.press('End'); for (const label of ['三幕式', '环形结构']) await panel.getByRole('group', { name: 'scene结构标签', exact: true }).getByRole('button', { name: label, exact: true }).click(); await closeSection('剧本结构');
  await writeScene(1);
  // Existing body stays visible until an explicit intent; close/reopen retains the private changed idea.
  await page.getByRole('button', { name: '打开剧本设定器', exact: true }).click(); await expect(story()).toHaveValue(/林岚/); const secondIdea = '保留古代药铺与林岚、周衡，重新核清第二版货单，用不同台词重写这一场。只写本场三镜，规划二十集不增加调用次数。'; await story().fill(secondIdea); await dialog().getByRole('button', { name: '关闭剧本设定', exact: true }).click(); await expect(dialog()).toHaveCount(0); await page.getByRole('button', { name: '打开剧本设定器', exact: true }).click(); await expect(story()).toHaveValue(secondIdea);
  await writeScene(2); expect(results[0].run.id).not.toBe(results[1].run.id); expect(results[1].application.result.revisions[results[1].application.scriptEntityId]).toBeGreaterThan(results[0].application.result.revisions[results[0].application.scriptEntityId]); expect(runPosts()).toHaveLength(2);
  const projectId = results[0].run.scope.projectId, scriptId = results[0].run.scope.objectIds[0];
  await page.reload(); await expect(page.locator('body')).toContainText('第2版货单', { timeout: 60000 }); await expect(dialog()).toHaveCount(0); await showOrdinary(); await expect(ordinary()).toHaveValue(sentinel); expect(runPosts()).toHaveLength(2); expect(await providerCalls()).toHaveLength(2);
  // Switching away and back to a written script cannot auto-open a prior setter intent.
  const other = page.locator(`.free-node:not([data-node="${scriptId}"])`).first(); await other.click({ position: { x: 40, y: 30 } }); await page.keyboard.press('Escape'); await expect(page.locator('.node-prompt')).toHaveCount(0); await page.locator(`.free-node[data-node="${scriptId}"]`).click({ position: { x: 40, y: 30 } }); await expect(dialog()).toHaveCount(0); await expect(page.getByRole('button', { name: '打开剧本设定器', exact: true })).toBeVisible(); await shot('final-after-refresh-and-node-switch');
  const foldChat = page.getByRole('button', { name: /^收起(对话浮窗|创作对话)$/ }); if (await foldChat.first().isVisible()) await foldChat.first().click();
  await page.setViewportSize({ width: 320, height: 780 }); const reopen = page.getByRole('button', { name: '打开剧本设定器', exact: true }); await reopen.focus(); const box = await reopen.boundingBox(); expect(box).not.toBeNull(); expect(box.x).toBeGreaterThanOrEqual(0); expect(box.x + box.width).toBeLessThanOrEqual(320); expect(box.height).toBeGreaterThanOrEqual(44); await shot('written-node-reopen-320'); await reopen.click(); await expect(dialog()).toBeVisible(); await dialog().getByRole('button', { name: '关闭剧本设定', exact: true }).click(); await expect(dialog()).toHaveCount(0); expect(runPosts()).toHaveLength(2);
  const calls = await providerCalls(); for (const [index, call] of calls.entries()) { expect(call.body.tools ?? []).toEqual([]); const prompt = call.body.messages.map(message => message.content).join('\n'); const compiled = call.body.messages.find(message => message.content.startsWith('[[script-assistant:v1]]\n'))?.content; expect(compiled).toBeTruthy(); const payload = JSON.parse(compiled.slice(compiled.indexOf('\n{') + 1)); expect(payload.selection.plannedEpisodes).toBe(20); expect(payload.selection.outputScope).toEqual({ kind: 'scene' }); expect(payload.briefRef).toEqual(results[index].run.scriptSetter.briefRef); expect(payload.scriptId).toBe(scriptId); expect(payload.constraints).toContainEqual(expect.objectContaining({ id: 'character:person1:doctor', scope: 'person1' })); expect(payload.constraints).toContainEqual(expect.objectContaining({ id: 'structure:scene:ring', scope: 'scene' })); if (index === 0) expect(payload.document).toBe(''); else expect(payload.document).toContain('第1版货单'); expect(prompt).toContain('医者仅作用于林岚'); expect(prompt).toContain('周衡'); expect(prompt).not.toContain('全能创作：故事大纲和人物小传还没有可拍摄正文'); expect(prompt).not.toContain('不要把它铺成分镜'); }
  const posts = runPosts(); for (const post of posts) { expect(post.body.nodeConversation.creativeMode).toBe('general'); expect(post.body.nodeConversation.task).toBeUndefined(); expect(post.body.budget.maxSteps).toBe(1); expect(post.body.scriptSetter.schemaVersion).toBe(2); }
  expect(errors).toEqual([]); expect(sourceHashes()).toEqual(owner.sourceHashes); await Promise.all(pending); flush();
  writeFileSync(path.join(output, 'report.json'), JSON.stringify({ passed: true, suite: owner.suite, owner: owner.owner, projectId, scriptId, actorId: identity.user.id, workspaceId: identity.workspace.id, namespace: config.namespace, runtimePosts: 2, providerCalls: 2, applications: results.map(result => ({ runId: result.run.id, commandId: result.application.commandId, revision: result.application.result.revisions[scriptId] })), preservedOrdinaryDraft: true, reloadPostedNewRun: false, sourceHashes: owner.sourceHashes, fakeProviderQualityReviewed: false }, null, 2));
  process.stdout.write('PASS: actual static App, two original Runs, one Attempt each, atomic writes, ordinary draft preservation and reload without new generation. Fake creative quality is not assessed.\n');
} catch (error) { await Promise.allSettled(pending); flush(); await shot('failure').catch(() => {}); writeFileSync(path.join(output, 'failure.json'), JSON.stringify({ error: String(error), pageErrors: errors }, null, 2)); throw error; }
finally { await browser.close(); }
