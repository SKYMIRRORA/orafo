import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { expect, test, type APIRequestContext, type Page } from '@playwright/test';

const BASE = 'http://127.0.0.1:5299', ROOT = '/runtime/drama-agents/v1';
type Fixture = {
  api: string; mode: string; isolatedSchema: boolean; supplier: string; controlToken: string;
  projectId: string; branchId: string; targetObjectId: string; personaId: string; reviewerPersonaId: string;
  writerTaskType: string; reviewerTaskType: string; goal: string; reviewerGoal: string;
  knowledgeCanary: string; memoryCanary: string; memoryPredicate: string; memoryValue: string;
  permissionBasis: string; permissionValidUntil: string;
  knowledgeInput: { title: string; summary: string; observedAt: string; expiresAt: string; tags: string[]; mechanism: string; characters: string[]; uses: string[]; pitfalls: string[]; sources: { url: string }[] };
  session: { developer: boolean; role: string }; cookie: { name: string; value: string; domain: string; path: string; httpOnly: boolean; sameSite: 'Lax' };
};
type Write = { method: string; path: string; body: any };
const directory = (page: Page) => page.getByRole('region', { name: '系统智能体目录', exact: true });
const runner = (page: Page) => page.getByRole('region', { name: '运行系统智能体', exact: true });
const memory = (page: Page) => runner(page).locator('.drama-project-memory');
const knowledge = (page: Page) => runner(page).locator('.drama-project-knowledge');
async function get(api: APIRequestContext, path: string) { const response = await api.get(`/api/v1${path}`); expect(response.ok(), `${path}: ${response.status()}`).toBe(true); return response.json(); }
async function counts(api: APIRequestContext, f: Fixture) { const response = await api.get(`${f.api}/__professional-fixture/state`, { headers: { 'X-Fixture-Control': f.controlToken } }); expect(response.ok()).toBe(true); return response.json(); }
async function localDate(page: Page, value: string) { return page.evaluate(value => { const date = new Date(value); return new Date(date.getTime() - date.getTimezoneOffset() * 60_000).toISOString().slice(0, 16); }, value); }
async function uniquePanels(page: Page) { await expect(memory(page)).toHaveCount(1); await expect(knowledge(page)).toHaveCount(1); }
async function helpRoundtrip(page: Page, writes: Write[]) {
  const before = writes.length;
  await page.locator('button[data-help-topic="developer-agents"]').click();
  const help = page.getByRole('dialog', { name: '帮助中心', exact: true }); await expect(help).toBeVisible();
  await help.getByRole('button', { name: '关闭帮助', exact: true }).click();
  await uniquePanels(page); expect(writes).toHaveLength(before);
}
async function contained(page: Page) {
  await expect.poll(() => runner(page).evaluate(node => {
    const bounds = node.getBoundingClientRect();
    return { document: document.documentElement.scrollWidth <= innerWidth + 1, runner: bounds.left >= -1 && bounds.right <= innerWidth + 1, content: node.scrollWidth <= node.clientWidth + 1 };
  })).toEqual({ document: true, runner: true, content: true });
}
async function importAndPermit(page: Page, f: Fixture, writes: Write[]) {
  await page.goto('/#knowledge'); await page.getByRole('button', { name: '带来源导入', exact: true }).click();
  const form = page.locator('form.knowledge-import');
  await form.getByLabel('梗的名称', { exact: true }).fill(f.knowledgeInput.title);
  await form.getByLabel(/^出处链接/).fill(f.knowledgeInput.sources.map(value => value.url).join('\n'));
  await form.getByLabel('内容简述', { exact: true }).fill(f.knowledgeInput.summary);
  await form.getByLabel('发现时间', { exact: true }).fill(await localDate(page, f.knowledgeInput.observedAt));
  await form.getByLabel('有效至', { exact: true }).fill(await localDate(page, f.knowledgeInput.expiresAt));
  await form.getByLabel(/^剧情机制/).fill(f.knowledgeInput.mechanism);
  await form.getByLabel('适用人物', { exact: true }).fill(f.knowledgeInput.characters.join('，'));
  await form.getByLabel('标签', { exact: true }).fill(f.knowledgeInput.tags.join('，'));
  await form.getByLabel(/^短剧用法/).fill(f.knowledgeInput.uses.join('\n'));
  await form.getByLabel(/^使用避坑/).fill(f.knowledgeInput.pitfalls.join('\n'));
  await form.getByRole('button', { name: '保存为待核验', exact: true }).click(); await expect(form).not.toBeVisible();
  const imported = writes.find(value => value.path.endsWith('/knowledge/memes/import'))!; expect(imported).toBeTruthy();
  await page.locator('.knowledge-meme-open').filter({ hasText: f.knowledgeInput.title }).click();
  const card = page.getByRole('complementary', { name: `${f.knowledgeInput.title}的创作拆解`, exact: true });
  const permission = card.getByRole('region', { name: '知识模型输入许可', exact: true }); await expect(permission).toContainText('模型输入许可未确认');
  await card.getByRole('button', { name: '完善拆解与核验', exact: true }).click();
  await form.getByRole('checkbox', { name: '我已核对全部出处、发布时间和上述拆解', exact: true }).check();
  await form.getByRole('button', { name: '保存并标为已核验', exact: true }).click(); await expect(form).not.toBeVisible();
  // Verification alone must not confer model-input permission.
  await expect(permission).toContainText('模型输入许可未确认');
  await permission.getByText('维护这条知识的模型输入许可', { exact: true }).click();
  await permission.getByLabel('知识模型输入许可依据').fill(f.permissionBasis);
  await permission.getByLabel('知识模型输入许可有效期').fill(await localDate(page, f.permissionValidUntil));
  await permission.getByRole('checkbox', { name: '我已核对当前条目与模型输入许可依据', exact: true }).check();
  await permission.getByRole('button', { name: '允许本条模型输入', exact: true }).click(); await expect(permission).toContainText('已允许模型输入');
  return String(imported.body.id);
}
async function openWriter(page: Page, f: Fixture) {
  await page.goto('/#developer/agents');
  await directory(page).getByRole('searchbox', { name: '搜索系统智能体', exact: true }).fill(f.personaId);
  await expect(directory(page).locator('.sad-agent-row')).toHaveCount(1); await directory(page).locator('.sad-agent-row').click();
  await directory(page).getByRole('button', { name: '运行此岗位', exact: true }).click();
  await runner(page).getByLabel('智能体运行工程', { exact: true }).selectOption(f.projectId);
  await runner(page).getByLabel('智能体运行来源对象', { exact: true }).selectOption(f.targetObjectId);
  await runner(page).getByLabel('智能体运行要求', { exact: true }).fill(f.goal); await uniquePanels(page);
}
async function waitResult(page: Page, api: APIRequestContext, f: Fixture, type: string, planId?: string) {
  let plan: any, artifact: any;
  await expect.poll(async () => {
    const summaries = (await get(api, `/runtime/plans?projectId=${f.projectId}&branchId=${f.branchId}`)).plans;
    const summary = summaries.find((row: any) => row.domainProfile?.kind === 'drama-agents-v1' && (!planId || row.id === planId)); if (!summary) return false;
    plan = await get(api, `${ROOT}/plans/${summary.id}`); artifact = plan.artifacts?.find((row: any) => row.report?.taskType === type && row.contractPassed);
    return !!artifact;
  }, { timeout: 30_000 }).toBe(true);
  await runner(page).getByRole('region', { name: '原智能体运行结果', exact: true }).getByRole('button', { name: '读取原任务', exact: true }).click();
  await expect(runner(page).locator('.dar-result')).toHaveCount(1);
  return { plan, artifact };
}

test('professional writer uses two author-confirmed batches, explicitly hands its original candidate to an independent reviewer and preserves identity through help and revocation', async ({ page, context }, info) => {
  expect(info.project.use.baseURL).toBe(BASE);
  const fixtureDir = process.env.ORAFO_PROFESSIONAL_CONTEXT_BROWSER_FIXTURE_DIR ?? '.local/creative-team-verification/professional-context-browser';
  const f = JSON.parse(readFileSync(resolve(fixtureDir, 'fixture.json'), 'utf8')) as Fixture;
  expect(f.api).toBe('http://127.0.0.1:8897'); expect(f.mode).toBe('professional_context'); expect(f.isolatedSchema).toBe(true); expect(f.supplier).toBe('deterministic-loopback-only'); expect(f.session.developer).toBe(true);
  expect(f.writerTaskType).toBe('professional.episode_writer'); expect(f.reviewerTaskType).toBe('professional.script_reviewer');
  await context.addCookies([f.cookie]);
  const errors: string[] = [], writes: Write[] = [];
  page.on('pageerror', error => errors.push(error.message));
  page.on('console', entry => { if (entry.type() === 'error' || entry.type() === 'warning' && /same key|unique.*key|encountered.*key/i.test(entry.text())) errors.push(entry.text()); });
  page.on('request', request => { const path = new URL(request.url()).pathname; if (['POST', 'PATCH'].includes(request.method()) && path.startsWith('/api/v1/')) writes.push({ method: request.method(), path, body: request.postDataJSON() }); });
  const initial = await counts(context.request, f); expect(initial.runs).toBe(0); expect(initial.prepares).toBe(0); expect(initial.wireCalls).toBe(0);
  expect((await get(context.request, '/knowledge/memes')).items).toEqual([]);
  expect((await get(context.request, `${ROOT}/memories?projectId=${f.projectId}&branchId=${f.branchId}&targetObjectId=${f.targetObjectId}&limit=30`)).items).toEqual([]);
  const knowledgeId = await importAndPermit(page, f, writes); await openWriter(page, f);
  await knowledge(page).locator(':scope > summary').click(); await knowledge(page).getByRole('button', { name: '读取可用知识来源', exact: true }).click();
  await knowledge(page).getByRole('checkbox', { name: `选择知识 ${f.knowledgeInput.title}`, exact: true }).check();
  await knowledge(page).getByRole('button', { name: '固定并预览本次知识组', exact: true }).click();
  await expect(knowledge(page).getByRole('region', { name: '本次完整知识参考组', exact: true })).toContainText(f.knowledgeCanary);
  await knowledge(page).getByLabel('确认本次完整知识参考组').check();
  await memory(page).locator(':scope > summary').click(); await expect(memory(page).getByRole('button', { name: '刷新本稿记忆', exact: true })).toBeEnabled();
  await memory(page).getByLabel('制作记忆类型').selectOption('lesson'); await memory(page).getByLabel('制作记忆简述').fill(f.memoryPredicate);
  await memory(page).getByLabel('制作记忆内容').fill(f.memoryValue); await memory(page).getByLabel('制作记忆来源').fill('本次专业岗位作者的独立制作经验');
  await helpRoundtrip(page, writes); await expect(memory(page).getByLabel('制作记忆内容')).toHaveValue(f.memoryValue); await expect(knowledge(page).getByLabel('确认本次完整知识参考组')).toBeChecked();
  await memory(page).getByRole('button', { name: '保存为待确认记忆', exact: true }).click(); await expect(memory(page).getByRole('button', { name: '确认此记忆', exact: true })).toBeEnabled();
  await expect(knowledge(page).getByLabel('确认本次完整知识参考组')).toBeChecked(); await memory(page).getByRole('button', { name: '确认此记忆', exact: true }).click();
  await expect(memory(page).locator('.drama-memory-list')).toContainText('已确认'); await memory(page).getByRole('button', { name: '检索本次制作记忆', exact: true }).click();
  await expect(memory(page).getByLabel('本次完整记忆检索组')).toContainText(f.memoryCanary); await memory(page).getByLabel('确认本次整组制作记忆').check();
  await helpRoundtrip(page, writes); await expect(knowledge(page).getByLabel('确认本次完整知识参考组')).toBeChecked(); await expect(memory(page).getByLabel('确认本次整组制作记忆')).toBeChecked();
  const knowledgePreview = writes.find(row => row.path.endsWith('/knowledge-preview'))!.body.id, memoryPreview = writes.find(row => row.path.endsWith('/memory-preview'))!.body.id;
  let lostPrepare = '';
  await page.route('**/drama-agents/v1/plans/prepare', async route => { lostPrepare = route.request().postDataJSON().commandId; const response = await route.fetch(); expect(response.ok(), await response.text()).toBe(true); await route.fulfill({ response, body: '' }); });
  await runner(page).getByRole('button', { name: '准备并核对执行范围', exact: true }).click();
  await expect.poll(() => lostPrepare).toMatch(/^[a-f0-9-]{36}$/);
  const originalPrepareRow = runner(page).locator('.dar-journal article').filter({ hasText: lostPrepare }); await expect(originalPrepareRow).toContainText('结果待核对');
  const journalBefore = await page.evaluate(() => Object.entries(localStorage).filter(([key]) => key.startsWith('orafo:developer-agent-run:')));
  await helpRoundtrip(page, writes); expect(await page.evaluate(() => Object.entries(localStorage).filter(([key]) => key.startsWith('orafo:developer-agent-run:')))).toEqual(journalBefore);
  await page.unroute('**/drama-agents/v1/plans/prepare'); await originalPrepareRow.getByRole('button', { name: '读取原准备', exact: true }).click();
  await expect(runner(page).getByRole('region', { name: '专业任务执行确认', exact: true })).toBeVisible();
  const prepareWrites = () => writes.filter(row => row.path.endsWith('/plans/prepare'));
  expect(prepareWrites()).toHaveLength(1); expect(prepareWrites()[0].body.memoryRetrieval.id).toBe(memoryPreview); expect(prepareWrites()[0].body.knowledgePreview.id).toBe(knowledgePreview);
  const prepared = await get(context.request, `${ROOT}/prepares/${lostPrepare}?projectId=${f.projectId}&branchId=${f.branchId}`);
  expect(prepared.memorySelections[0].inherited).toBe(false); expect(prepared.knowledgeSelections[0].inherited).toBe(false); expect(JSON.stringify(prepared)).not.toContain(f.memoryCanary); expect(JSON.stringify(prepared)).not.toContain(f.knowledgeCanary);
  await expect(runner(page).getByRole('region', { name: '专业任务固定知识与记忆', exact: true })).toContainText(memoryPreview);
  await expect(runner(page).getByRole('region', { name: '专业任务固定知识与记忆', exact: true })).toContainText(knowledgePreview);
  await runner(page).getByLabel('确认岗位版本来源和文字调用费用范围').check(); await helpRoundtrip(page, writes);
  await expect(runner(page).getByLabel('确认岗位版本来源和文字调用费用范围')).toBeChecked(); expect((await counts(context.request, f)).runs).toBe(0);
  await runner(page).getByRole('button', { name: '确认并运行此岗位', exact: true }).click();
  const writer = await waitResult(page, context.request, f, f.writerTaskType); await expect(runner(page).locator('.dar-result')).toContainText(f.knowledgeCanary); await expect(runner(page).locator('.dar-result')).toContainText(f.memoryCanary);
  const usageBase = `${ROOT}/plans/${writer.plan.id}/tasks/${writer.artifact.taskId}/generations/${writer.artifact.generation}`;
  const writerKnowledge = await get(context.request, `${usageBase}/knowledge-usage?projectId=${f.projectId}&branchId=${f.branchId}`), writerMemory = await get(context.request, `${usageBase}/memory-usage?projectId=${f.projectId}&branchId=${f.branchId}`);
  expect(writerKnowledge.usages.some((row: any) => row.knowledgeIds.includes(knowledgeId) && row.selections.some((selection: any) => selection.pin.id === knowledgePreview && !selection.inherited))).toBe(true);
  expect(writerMemory.usages.some((row: any) => row.pins.some((pin: any) => pin.id === memoryPreview && !pin.inherited))).toBe(true);
  const trace = runner(page).locator('.drama-knowledge-trace'); await trace.locator(':scope > summary').click(); await trace.getByRole('button', { name: '查询本代实际知识输入', exact: true }).click();
  await expect(trace.getByLabel('原任务实际知识输入')).toContainText(knowledgeId);
  await runner(page).getByRole('button', { name: '交给独立审稿', exact: true }).click();
  await expect(runner(page).getByRole('region', { name: '本次独立审稿的原候选', exact: true })).toContainText(writer.artifact.id);
  await expect(runner(page).getByLabel('智能体运行工程')).toHaveValue(f.projectId); await expect(runner(page).getByLabel('智能体运行来源对象')).toHaveValue(f.targetObjectId); await uniquePanels(page);
  await runner(page).getByLabel('智能体运行要求').fill(f.reviewerGoal); await runner(page).getByRole('button', { name: '准备并核对执行范围', exact: true }).click();
  await expect(runner(page).getByRole('region', { name: '专业任务执行确认', exact: true })).toBeVisible(); expect(prepareWrites()).toHaveLength(2);
  const reviewRequest = prepareWrites()[1].body; expect(reviewRequest.taskType).toBe(f.reviewerTaskType); expect(reviewRequest.planId).toBe(writer.plan.id); expect(reviewRequest.candidateArtifactId).toBe(writer.artifact.id); expect(reviewRequest).not.toHaveProperty('memoryRetrieval'); expect(reviewRequest).not.toHaveProperty('knowledgePreview');
  const reviewPrepared = await get(context.request, `${ROOT}/prepares/${reviewRequest.commandId}?projectId=${f.projectId}&branchId=${f.branchId}`);
  expect(reviewPrepared.resources.map((row: any) => row.inputRefId)).toEqual(['professional-source', 'candidate-source']);
  expect(reviewPrepared.memorySelections).toHaveLength(1); expect(reviewPrepared.knowledgeSelections).toHaveLength(1); expect(reviewPrepared.memorySelections[0].pin.id).toBe(memoryPreview); expect(reviewPrepared.knowledgeSelections[0].pin.id).toBe(knowledgePreview);
  expect(reviewPrepared.memorySelections.every((row: any) => row.inherited)).toBe(true); expect(reviewPrepared.knowledgeSelections.every((row: any) => row.inherited)).toBe(true);
  await expect(runner(page).getByLabel('确认岗位版本来源和文字调用费用范围')).not.toBeChecked();
  await runner(page).getByLabel('确认岗位版本来源和文字调用费用范围').check(); await runner(page).getByRole('button', { name: '确认并运行此岗位', exact: true }).click();
  const handoff = runner(page).getByRole('region', { name: '专业岗位候选交接', exact: true }); await handoff.getByRole('button', { name: '核对并签收原候选', exact: true }).click(); await expect(handoff).toContainText('原候选已签收');
  const reviewer = await waitResult(page, context.request, f, f.reviewerTaskType, writer.plan.id); expect(reviewer.plan.id).toBe(writer.plan.id); expect(reviewer.artifact.taskId).not.toBe(writer.artifact.taskId); expect(reviewer.artifact.runId).not.toBe(writer.artifact.runId);
  expect(reviewer.artifact.report.payload.evidence.sourceRefIds).toEqual(['professional-source', 'candidate-source']); expect(new Set(reviewer.artifact.report.payload.evidence.readReceiptIds).size).toBe(2);
  const finalCounts = await counts(context.request, f); expect(finalCounts.plans).toBe(1); expect(finalCounts.runs).toBe(3); expect(finalCounts.prepares).toBe(2); expect(finalCounts.reads).toBe(3); expect(finalCounts.proposals).toBe(2); expect(finalCounts.attempts).toBe(6); expect(finalCounts.wireCalls).toBe(6);
  // Production owns a coordination Run in addition to its two actual text Runs.
  // Prove that exact third identity made zero attempts; do not allow an extra dispatch.
  const allRuns = (await get(context.request, `/runtime/runs?projectId=${f.projectId}&branchId=${f.branchId}`)).runs;
  expect(allRuns.map((row: any) => row.id).sort()).toEqual([reviewer.plan.runId, writer.artifact.runId, reviewer.artifact.runId].sort());
  const coordination = await get(context.request, `/runtime/runs/${reviewer.plan.runId}`);
  expect(coordination.modality).toBe('coordination'); expect(coordination.mode).toBe('delegated'); expect(coordination.state).toBe('waiting_input');
  expect((await get(context.request, `/runtime/runs/${reviewer.plan.runId}/attempts`)).attempts).toEqual([]);
  for (const runId of [writer.artifact.runId, reviewer.artifact.runId]) {
    const run = await get(context.request, `/runtime/runs/${runId}`), attempts = (await get(context.request, `/runtime/runs/${runId}/attempts`)).attempts;
    expect(run.modality).toBe('text'); expect(run.state).toBe('succeeded'); expect(attempts).toHaveLength(3);
    expect(attempts.map((row: any) => row.operationId)).toEqual([1, 2, 3].map(step => `${runId}-step-${String(step).padStart(4, '0')}`)); expect(attempts.every((row: any) => row.status === 'succeeded')).toBe(true);
  }
  const handoffWrites = writes.filter(row => row.path.endsWith('/handoffs')); expect(handoffWrites.map(row => row.body.action)).toEqual(['offer', 'validate', 'accept_for_context']); expect(new Set(handoffWrites.map(row => row.body.commandId)).size).toBe(3); expect(handoffWrites.every(row => row.body.artifactId === writer.artifact.id && row.body.recipientTaskId === reviewer.artifact.taskId)).toBe(true);
  const reviewUsage = await get(context.request, `${ROOT}/plans/${reviewer.plan.id}/tasks/${reviewer.artifact.taskId}/generations/${reviewer.artifact.generation}/knowledge-usage?projectId=${f.projectId}&branchId=${f.branchId}`); expect(reviewUsage.knowledgeSelections.every((row: any) => row.inherited)).toBe(true);
  for (const width of [1440, 390, 320]) { await page.setViewportSize({ width, height: 900 }); await handoff.scrollIntoViewIfNeeded(); await contained(page); await page.screenshot({ path: info.outputPath(`professional-handoff-${width}.png`), fullPage: false, animations: 'disabled' }); }
  expect(await page.evaluate(values => Object.entries(localStorage).filter(([key]) => key.startsWith('orafo:developer-agent-run:') || key.startsWith('orafo:drama-project-')).some(([key, text]) => !key.endsWith(':draft') && values.some(value => text.includes(value))), [f.memoryCanary, f.knowledgeCanary])).toBe(false);
  await page.setViewportSize({ width: 1440, height: 1000 }); const unsent = `${f.reviewerGoal}\n撤权前尚未发送的新审阅要求。`; await runner(page).getByLabel('智能体运行要求').fill(unsent);
  const beforeRevocation = writes.length; const revoke = await context.request.post(`${f.api}/__professional-fixture/revoke`, { headers: { 'X-Fixture-Control': f.controlToken } }); expect(revoke.ok()).toBe(true);
  await runner(page).getByRole('button', { name: '准备并核对执行范围', exact: true }).click(); await expect(directory(page)).toHaveCount(0); expect(writes).toHaveLength(beforeRevocation);
  expect(await page.evaluate(value => Object.entries(localStorage).some(([key, text]) => key.startsWith('orafo:developer-agent-run:') && key.endsWith(':draft') && text.includes(value)), '撤权前尚未发送的新审阅要求。')).toBe(true);
  const after = await counts(context.request, f); expect(after.runs).toBe(3); expect(after.attempts).toBe(6); expect(after.wireCalls).toBe(6); expect(after.prepares).toBe(2);
  expect(writes.filter(row => row.method === 'POST')).toHaveLength(13); expect(writes.filter(row => row.method === 'PATCH')).toHaveLength(1); expect(errors).toEqual([]);
  await info.attach('professional-context-identities.json', { body: JSON.stringify({ helpRoundtrips: 4, knowledgeId, knowledgePreview, memoryPreview, originalPrepareId: lostPrepare, writer: { planId: writer.plan.id, artifactId: writer.artifact.id, taskId: writer.artifact.taskId, generation: writer.artifact.generation, runId: writer.artifact.runId }, reviewer: { planId: reviewer.plan.id, artifactId: reviewer.artifact.id, taskId: reviewer.artifact.taskId, generation: reviewer.artifact.generation, runId: reviewer.artifact.runId, evidence: reviewer.artifact.report.payload.evidence }, initial, final: after, writes: writes.map(row => ({ method: row.method, path: row.path, commandId: row.body.commandId ?? row.body.id })), errors }), contentType: 'application/json' });
});
