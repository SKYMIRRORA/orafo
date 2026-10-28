import { randomUUID } from 'node:crypto';
import { readFileSync, writeFileSync } from 'node:fs';
import { expect, test, type APIRequestContext, type Page } from '@playwright/test';
const BASE = 'http://127.0.0.1:5348', ROOT = '/runtime/drama-agents/v1';
const ownedContexts = new WeakSet<object>();
test.afterEach(async ({ context }, info) => { if (ownedContexts.has(context)) await context.storageState({ path: info.outputPath('owned-browser-storage-state.json') }); });
type Fixture = { api: string; webOrigin: string; mode: string; isolatedSchema: boolean; supplier: string; loginName: string; password: string; controlToken: string; session: { developer: boolean }; originalText: string; nativeText: string };
function fixture(): Fixture {
  const file = process.env.ORAFO_WRITING_BRIDGE_FIXTURE;
  if (!file) throw new Error('Set the exact ignored isolated writing fixture path.');
  const value = JSON.parse(readFileSync(file, 'utf8')) as Fixture;
  if (value.api !== 'http://127.0.0.1:8908' || value.webOrigin !== BASE || value.mode !== 'writing_plan_bridge' || !value.isolatedSchema || value.supplier !== 'deterministic-loopback-only' || value.session.developer !== false || !value.loginName || !value.password || !value.controlToken) throw new Error('Only the exact non-developer isolated fixture is allowed.');
  return value;
}
async function request(api: APIRequestContext, endpoint: string, method = 'GET', data?: unknown) {
  const sessionResponse = await api.get('/api/v1/auth/session');
  expect(sessionResponse.ok(), `isolated auth/session status ${sessionResponse.status()}`).toBe(true);
  const session = await sessionResponse.json();
  return api.fetch(`/api/v1${endpoint}`, { method, headers: { Origin: BASE, 'X-CSRF-Token': session.csrfToken }, ...(data === undefined ? {} : { data }) });
}
async function call(api: APIRequestContext, endpoint: string, method = 'GET', data?: unknown): Promise<any> {
  const response = await request(api, endpoint, method, data);
  expect(response.ok(), `${method} ${endpoint}: ${response.status()}`).toBe(true);
  const body = await response.json();
  expect(response.ok(), `${method} ${endpoint}: ${response.status()} ${JSON.stringify(body)}`).toBe(true); return body;
}
async function command(api: APIRequestContext, project: any, type: string, payload: unknown, entityId: string, revisions: Record<string, number> = {}) {
  const session = await call(api, '/auth/session'), id = randomUUID();
  return call(api, `/projects/${project.id}/commands`, 'POST', { schemaVersion: 1, commandId: id, correlationId: id, type, workspaceId: session.workspace.id, projectId: project.id, branchId: project.branchId, actor: { kind: 'user', id: session.user.id }, scope: { entityIds: [entityId] }, expectedRevisions: revisions, payload });
}
async function state(api: APIRequestContext, f: Fixture) { const response = await api.get(`${f.api}/__writing-bridge-fixture/state`, { headers: { 'X-Fixture-Control': f.controlToken } }); expect(response.ok()).toBe(true); return response.json(); }
const dialog = (page: Page) => page.getByRole('dialog', { name: '文字返工与审校', exact: true });
async function open(page: Page, project: any, title: string) {
  await page.goto(`/#editor/${project.id}`);
  if (!await dialog(page).isVisible()) {
    const script = page.getByRole('dialog', { name: `剧本编辑器 · ${title}`, exact: true });
    if (!await script.isVisible()) await page.getByRole('button', { name: title, exact: true }).last().click();
    await script.getByRole('button', { name: '文字返工', exact: true }).click();
  }
  await expect(dialog(page)).toBeVisible(); await expect(dialog(page).getByRole('button', { name: '刷新原任务', exact: true })).toBeEnabled();
}
async function refresh(page: Page) { await dialog(page).getByRole('button', { name: '刷新原任务', exact: true }).click(); await expect(dialog(page).getByRole('button', { name: '刷新原任务', exact: true })).toBeEnabled(); }
async function prepareAndRun(page: Page) {
  await dialog(page).getByRole('button', { name: '准备并核对执行范围', exact: true }).click();
  await expect(dialog(page).getByLabel('文字执行确认', { exact: true })).toBeVisible();
  const scope = dialog(page).getByLabel('本次团队与实际限额', { exact: true });
  for (const value of ['65,536', '69,632', '4,096']) await expect(scope).toContainText(value);
  await expect(dialog(page).getByRole('checkbox', { name: '确认以上原稿、要求与调用额度', exact: true })).not.toBeChecked();
  await expect(dialog(page).getByRole('button', { name: '确认并执行文字任务', exact: true })).toBeDisabled();
  await dialog(page).getByRole('checkbox', { name: '确认以上原稿、要求与调用额度', exact: true }).check();
  await dialog(page).getByRole('button', { name: '确认并执行文字任务', exact: true }).click();
  await expect(dialog(page).getByLabel('文字执行确认', { exact: true })).not.toBeVisible();
  await expect(dialog(page).getByRole('button', { name: '刷新原任务', exact: true })).toBeEnabled();
}
async function handoff(page: Page, label = '交给审校') { const button = dialog(page).getByRole('button', { name: label, exact: true }); await expect(button).toBeVisible(); await button.click(); await expect(dialog(page).getByRole('button', { name: '刷新原任务', exact: true })).toBeEnabled(); }
async function currentPlan(api: APIRequestContext, project: any) { const listing = await call(api, `/runtime/plans?projectId=${project.id}&branchId=${project.branchId}`); const summary = listing.plans.find((row: any) => row.domainProfile?.kind === 'drama-agents-v1'); return summary ? call(api, `${ROOT}/plans/${summary.id}`) : null; }
async function waitArtifact(api: APIRequestContext, project: any, type: string, generation?: number) {
  let result: any, plan: any;
  await expect.poll(async () => { plan = await currentPlan(api, project); result = plan?.artifacts?.find((artifact: any) => artifact.report?.taskType === type && artifact.contractPassed && (generation === undefined || artifact.generation === generation) && plan.tasks.some((task: any) => task.id === artifact.taskId && task.generation === artifact.generation && task.runId === artifact.runId && ['delivered', 'accepted'].includes(task.state))); return !!result; }, { timeout: 30_000 }).toBe(true);
  return { plan, artifact: result };
}
async function chooseProfessional(page: Page, artifact: any) { await refresh(page); await dialog(page).locator(`[data-artifact-id="${artifact.id}"]`).getByRole('button', { name: '查看专业方案与报告', exact: true }).click(); await expect(dialog(page).getByRole('region', { name: '专业文字方案与报告', exact: true }).first()).toBeVisible(); }
async function contained(page: Page) { await expect.poll(() => dialog(page).evaluate(node => { const rect = node.getBoundingClientRect(), body = node.querySelector('.drama-workspace-body')!; return document.documentElement.scrollWidth <= innerWidth + 1 && rect.left >= -1 && rect.right <= innerWidth + 1 && body.scrollWidth <= body.clientWidth + 1; })).toBe(true); }

test('actual preserved App + real ordinary HTTP/PG runs professional plan rework to native CAS adoption and original lost-ACK recovery', async ({ page, context }, info) => {
  test.skip(info.project.use.baseURL !== BASE, 'Run the dedicated isolated writing-plan-bridge config with its exact private ready file.');
  const f = fixture(); expect(info.project.use.baseURL).toBe(BASE);
  const login = await context.request.post('/api/v1/auth/login', { headers: { Origin: BASE }, data: { name: f.loginName, password: f.password } }); expect(login.ok(), `isolated login status ${login.status()}`).toBe(true);
  const session = await call(context.request, '/auth/session'); expect(session.developer).toBe(false);
  ownedContexts.add(context);
  const initial = await state(context.request, f); expect(initial.runs).toBe(0); expect(initial.wireCalls).toBe(0);
  const title = `写作闭环自有工程-${randomUUID().slice(0, 8)}`;
  const project = await call(context.request, '/projects', 'POST', { name: title, kind: 'blank', description: 'Dedicated isolated actual-App bridge acceptance, no shared data.' });
  const entity = randomUUID(), document = randomUUID(), heading = randomUUID(), action = randomUUID(), scene = randomUUID(), empty = randomUUID(), keep = randomUUID();
  await command(context.request, project, 'entity.create', { id: entity, type: 'script', title, content: `内景·门边\n${f.originalText}`, properties: {}, x: 240, y: 120 }, entity);
  await command(context.request, project, 'script.initialize', { id: document, entityId: entity, blocks: [{ id: heading, kind: 'scene', text: '内景·门边', sceneId: scene, lineage: [randomUUID()] }, { id: action, kind: 'action', text: f.originalText, sceneId: scene, lineage: [randomUUID()] }, { id: empty, kind: 'raw', text: '' }, { id: keep, kind: 'raw', text: '这一段与空块都必须逐字保留。' }], scenes: [{ id: scene, headingBlockId: heading, number: '01A' }] }, entity, { [entity]: 1 });
  const before = await call(context.request, `/projects/${project.id}`), original = before.scripts.find((row: any) => row.id === document);
  const originalEntity = before.entities.find((row: any) => row.id === entity);
  expect(originalEntity).toMatchObject({ id: entity, type: 'script', title, properties: {} });
  const originalBoardItem = before.boardItems.find((row: any) => row.entityId === entity);
  expect(originalBoardItem).toMatchObject({ entityId: entity, x: 240, y: 120, width: 300, height: 240 });
  const errors: string[] = [], writes: { path: string; commandId?: string; taskType?: string; generation?: number; budget?: { maxSteps: number; maxOutputTokens: number }; limits?: Record<string, number> }[] = [];
  const apiMutations: { method: string; path: string }[] = [];
  page.on('pageerror', error => errors.push(error.message));
  page.on('request', request => { const pathname = new URL(request.url()).pathname; if (pathname.startsWith('/api/v1/') && !['GET', 'HEAD', 'OPTIONS'].includes(request.method())) apiMutations.push({ method: request.method(), path: pathname }); });
  page.on('request', request => { const endpoint = new URL(request.url()).pathname; if (request.method() === 'POST' && endpoint.includes('/drama-agents/')) { const body = request.postDataJSON(); writes.push({ path: endpoint, commandId: body?.commandId, taskType: body?.taskType, generation: body?.generation, ...(endpoint.endsWith('/plans/prepare') ? { budget: body?.budget, limits: body?.limits } : {}) }); } });
  await open(page, project, title);
  const instruction = '保留原场景、空块与末段，只把钥匙刻痕写成支撑追问动机的可见线索。';
  await dialog(page).getByRole('textbox', { name: '文字返工要求', exact: true }).fill(instruction);
  await dialog(page).getByLabel('文字工作类型', { exact: true }).selectOption('professional.episode_writer');
  expect((await state(context.request, f)).runs).toBe(0); expect(writes).toHaveLength(0);
  await prepareAndRun(page); const first = await waitArtifact(context.request, project, 'professional.episode_writer', 1);
  await chooseProfessional(page, first.artifact);
  await dialog(page).getByRole('button', { name: '准备专业方案独审', exact: true }).click(); await prepareAndRun(page); await handoff(page);
  let findings: any[] = [];
  await expect.poll(async () => { findings = (await call(context.request, `${ROOT}/plans/${first.plan.id}/findings`)).findings; return findings.length; }).toBe(2);
  await chooseProfessional(page, first.artifact); await dialog(page).getByRole('button', { name: '沿原问题返工方案', exact: true }).click();
  const group = dialog(page).getByRole('group', { name: '沿原问题返工', exact: true }); await expect(group.getByRole('checkbox')).toHaveCount(2); for (const checkbox of await group.getByRole('checkbox').all()) await checkbox.check();
  await prepareAndRun(page); const revised = await waitArtifact(context.request, project, 'professional.episode_writer', 2); expect(revised.artifact.taskId).toBe(first.artifact.taskId);
  await chooseProfessional(page, revised.artifact); await dialog(page).getByRole('button', { name: '准备专业方案独审', exact: true }).click(); await prepareAndRun(page); await handoff(page);
  await expect.poll(async () => { findings = (await call(context.request, `${ROOT}/plans/${first.plan.id}/findings`)).findings; return findings.filter(finding => finding.resolved).length; }).toBe(2);
  const reviewedPlan = await call(context.request, `${ROOT}/plans/${first.plan.id}`);
  const writerTask = reviewedPlan.tasks.find((task: any) => task.id === revised.artifact.taskId);
  const review = reviewedPlan.artifacts.find((artifact: any) => artifact.report?.taskType === 'professional.script_reviewer' && artifact.report.payload?.candidateReview?.resolutions?.length === 2 && reviewedPlan.tasks.some((task: any) => task.id === artifact.taskId && ['delivered', 'accepted'].includes(task.state) && task.spec.dependsOn.includes(writerTask.spec.localId)));
  expect(review).toBeTruthy(); await chooseProfessional(page, revised.artifact); await dialog(page).getByRole('combobox', { name: '专业方案独审报告', exact: true }).selectOption(review.id);
  for (const width of [1440, 390, 320]) { await page.setViewportSize({ width, height: 900 }); await contained(page); await expect(dialog(page).getByRole('region', { name: '专业文字方案与报告', exact: true }).first()).toContainText('钥匙'); await expect(dialog(page).getByRole('region', { name: '专业原问题逐项复验', exact: true })).toContainText('有证据支持'); await dialog(page).getByRole('region', { name: '专业文字方案与报告', exact: true }).first().scrollIntoViewIfNeeded(); await page.screenshot({ path: info.outputPath(`actual-professional-plan-${width}.png`) }); }
  const beforeBridge = await state(context.request, f); expect(beforeBridge.runs).toBe(5); expect(beforeBridge.generations).toBe(4); expect(beforeBridge.runReceipts).toHaveLength(4); expect(beforeBridge.adoptions).toBe(0);
  const beforeSelectionWrites = writes.length;
  await dialog(page).getByRole('button', { name: '将方案选入原稿修订', exact: true }).click(); await expect(dialog(page).getByRole('textbox', { name: '文字返工要求', exact: true })).toHaveValue(instruction); expect((await state(context.request, f)).runs).toBe(5); expect(writes).toHaveLength(beforeSelectionWrites);
  await prepareAndRun(page); await handoff(page, '签收这份方案上下文'); await handoff(page, '签收这份方案上下文');
  const native = await waitArtifact(context.request, project, 'episode.revise', 1); await refresh(page); await dialog(page).locator(`[data-artifact-id="${native.artifact.id}"]`).getByRole('button', { name: '查看差异候选', exact: true }).click();
  await expect(dialog(page).getByLabel('原候选差异', { exact: true })).toContainText(f.originalText); await expect(dialog(page).getByLabel('原候选差异', { exact: true })).toContainText(f.nativeText);
  await expect(dialog(page).getByRole('button', { name: '采用到原稿并保存', exact: true })).toBeDisabled();
  await prepareAndRun(page); await handoff(page); await waitArtifact(context.request, project, 'script.recheck', 1);
  await refresh(page); await dialog(page).locator(`[data-artifact-id="${native.artifact.id}"]`).getByRole('button', { name: '查看差异候选', exact: true }).click();
  await expect(dialog(page).getByLabel('原审校结论', { exact: true })).toContainText('可提交人工采用');
  const beforeAdopt = await call(context.request, `/projects/${project.id}`); expect(beforeAdopt.scripts.find((row: any) => row.id === document).document).toEqual(original.document);
  let adoptionPosts = 0, adoptionId = '';
  await page.route('**/drama-agents/v1/plans/*/candidates/*/adopt', async route => { adoptionPosts++; adoptionId = route.request().postDataJSON().commandId; const response = await route.fetch(); expect(response.ok(), await response.text()).toBe(true); await route.abort('connectionclosed'); });
  await dialog(page).getByRole('checkbox', { name: '我已核对完整候选、差异和独立复验结论，采用到当前原稿。', exact: true }).check(); await dialog(page).getByRole('button', { name: '采用到原稿并保存', exact: true }).click();
  await expect(dialog(page).getByText(/原操作待核对/)).toBeVisible(); expect(adoptionPosts).toBe(1); await page.unroute('**/drama-agents/v1/plans/*/candidates/*/adopt');
  const beforeRecoveryWrites = writes.length;
  const beforeRecoveryAPIMutations = apiMutations.length, beforeRecoverySaves = (await state(context.request, f)).allScriptSaves;
  await page.reload(); await expect(dialog(page)).toBeVisible(); await expect(dialog(page).getByRole('textbox', { name: '文字返工要求', exact: true })).toHaveValue(instruction);
  await dialog(page).getByRole('button', { name: '查询原操作', exact: true }).click(); await expect(dialog(page).getByText('已核对原操作回执，没有重新派发模型。', { exact: true })).toBeVisible();
  await dialog(page).getByRole('combobox', { name: '原制作计划', exact: true }).selectOption(native.plan.id); await dialog(page).locator(`[data-artifact-id="${native.artifact.id}"]`).getByRole('button', { name: '查看差异候选', exact: true }).click(); await expect(dialog(page).getByText('这份候选曾人工采用，原回执已保留。', { exact: true })).toBeVisible();
  expect(adoptionPosts).toBe(1); expect(writes).toHaveLength(beforeRecoveryWrites); expect(writes.filter(write => write.path.endsWith('/adopt'))).toHaveLength(1);
  expect(apiMutations.slice(beforeRecoveryAPIMutations)).toEqual([]); expect((await state(context.request, f)).allScriptSaves).toBe(beforeRecoverySaves);
  const saved = await call(context.request, `/projects/${project.id}`), canonical = saved.scripts.find((row: any) => row.id === document);
  const savedEntity = saved.entities.find((row: any) => row.id === entity);
  expect(savedEntity).toBeTruthy();
  for (const field of ['id', 'type', 'title', 'properties', 'workspaceId', 'projectId', 'branchId', 'createdAt']) expect(savedEntity[field], `entity ${field} remains unchanged`).toEqual(originalEntity[field]);
  expect(saved.boardItems.find((row: any) => row.entityId === entity)).toEqual(originalBoardItem);
  expect(canonical.revision).toBe(original.revision + 1); expect(canonical.document.blocks.find((block: any) => block.id === action).text).toBe(f.nativeText);
  expect(canonical.document.blocks.filter((block: any) => block.id !== action)).toEqual(original.document.blocks.filter((block: any) => block.id !== action)); expect(canonical.document.scenes).toEqual(original.document.scenes); expect(canonical.document.blocks.find((block: any) => block.id === action).lineage).toEqual(original.document.blocks.find((block: any) => block.id === action).lineage);
  for (const width of [1440, 390, 320]) { await page.setViewportSize({ width, height: 900 }); await contained(page); await page.screenshot({ path: info.outputPath(`actual-adoption-recovered-${width}.png`) }); }
  const final = await state(context.request, f); expect(final).toMatchObject({ plans: 1, tasks: 5, generations: 6, runs: 7, artifacts: 6, findings: 2, closures: 2, adoptions: 1, scriptSaves: 1, allScriptSaves: 1, wireCalls: 18, developer: false });
  expect(final.runReceipts).toHaveLength(6); for (const run of final.runReceipts) { expect(run.finals).toBe(1); expect(run.succeededToolCalls).toBeGreaterThanOrEqual(2); expect(run.budgetOutputTokensPerCall).toBe(4096); expect(run.contextBytesCap).toBe(65536); expect(run.dramaContextBytes).toBeGreaterThan(0); expect(run.dramaContextBytes).toBeLessThanOrEqual(65536); expect(run.maxWireContextUTF8Bytes).toBeGreaterThan(0); expect(run.maxWireContextUTF8Bytes).toBeLessThanOrEqual(65536); }
  expect(final.runReceipts.map((run: any) => run.budgetMaxSteps).sort((a: number, b: number) => a - b)).toEqual([3, 4, 4, 4, 4, 6]);
  const preparations = writes.filter(write => write.path.endsWith('/plans/prepare'));
  expect(preparations.map(write => write.budget?.maxSteps)).toEqual([4, 4, 4, 4, 6, 3]);
  expect(preparations.reduce((sum, write) => sum + (write.budget?.maxSteps ?? 0), 0)).toBe(25);
  for (const prepared of preparations) { expect(prepared.limits).toMatchObject({ maxContextBytes: 65536, inputTokenLimit: 69632, outputTokenLimit: 4096 }); expect(prepared.budget?.maxOutputTokens).toBe(4096); }
  expect(errors).toEqual([]);
  writeFileSync(info.outputPath('actual-chain-result.json'), JSON.stringify({ scope: 'Actual preserved App + real ordinary HTTP/PG/Runtime; deterministic loopback supplier only; no shared origin, commercial model or quality claim.', source: 'actual-candidate', projectId: project.id, branchId: project.branchId, entityId: entity, documentId: document, professionalWriterTaskId: first.artifact.taskId, nativeTaskId: native.artifact.taskId, adoptionId, adoptionPosts, beforeCanonicalRevision: original.revision, savedCanonicalRevision: canonical.revision, state: final, writes, apiMutations, errors }, null, 2));
});
