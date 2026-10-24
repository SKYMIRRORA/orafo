import { randomUUID } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { expect, test, type APIRequestContext, type Page } from '@playwright/test';

// Actual ordinary creator, default published definition, isolated PG/Runtime,
// and deterministic local supplier. Only explicit UI actions admit text work.
const BASE = 'http://127.0.0.1:5287';
const ROOT = '/runtime/drama-agents/v1';
type Fixture = {
  api: string; isolatedSchema: boolean; supplier: string; schema: string;
  projectId: string; branchId: string; targetObjectId: string; scriptDocumentId: string; requirementId: string;
  session: { developer: boolean; workspace: { id: string }; user: { id: string } };
  cookie: { name: string; value: string; domain: string; path: string; httpOnly: boolean; sameSite: 'Lax' };
  preparationPolicy: { policyDigest: string; roleId: string; definitionRef: { id: string; revision: number }; limits: Record<string, number> };
};
function fixture(): Fixture {
  const value = JSON.parse(readFileSync(resolve('.local/creative-team-verification/director-browser/ready.json'), 'utf8')) as Fixture;
  expect(value.api).toBe('http://127.0.0.1:8886'); expect(value.isolatedSchema).toBe(true); expect(value.supplier).toBe('deterministic-loopback-only'); expect(value.session.developer).toBe(false);
  expect(value.preparationPolicy.roleId).toBe('director'); expect(value.preparationPolicy.limits).toMatchObject({ outputTokenLimit: 4000, deadlineMs: 600000, maxContextBytes: 131072 });
  return value;
}
async function get(api: APIRequestContext, path: string) { const response = await api.get(`/api/v1${path}`); expect(response.ok(), `${path}: ${response.status()}`).toBe(true); return response.json(); }
const dialog = (page: Page) => page.getByRole('dialog', { name: '文字返工与审校', exact: true });
async function open(page: Page, f: Fixture) {
  await page.goto(`/#editor/${f.projectId}`);
  await page.getByRole('button', { name: '信封与停手', exact: true }).last().click();
  await page.getByRole('button', { name: '文字返工', exact: true }).click();
  await expect(dialog(page)).toBeVisible(); await expect(dialog(page).getByRole('button', { name: '刷新原任务', exact: true })).toBeEnabled();
}
async function refresh(page: Page) { await dialog(page).getByRole('button', { name: '刷新原任务', exact: true }).click(); await expect(dialog(page).getByRole('button', { name: '刷新原任务', exact: true })).toBeEnabled(); }
async function contained(page: Page) {
  await expect.poll(() => dialog(page).evaluate(el => { const box = el.getBoundingClientRect(), body = el.querySelector('.drama-workspace-body')!; return { document: document.documentElement.scrollWidth <= innerWidth + 1, box: box.left >= -1 && box.right <= innerWidth + 1, content: body.scrollWidth <= body.clientWidth + 1 }; })).toEqual({ document: true, box: true, content: true });
}
async function saveHumanSource(api: APIRequestContext, f: Fixture, snapshot: any) {
  const session = await get(api, '/auth/session'), document = snapshot.scripts.find((row: any) => row.id === f.scriptDocumentId), entity = snapshot.entities.find((row: any) => row.id === f.targetObjectId);
  const id = randomUUID(), response = await api.post(`/api/v1/projects/${f.projectId}/commands`, { headers: { Origin: BASE, 'X-CSRF-Token': session.csrfToken }, data: { schemaVersion: 1, commandId: id, correlationId: id, type: 'script.save', workspaceId: session.workspace.id, projectId: f.projectId, branchId: f.branchId, actor: { kind: 'user', id: session.user.id }, scope: { entityIds: [f.targetObjectId] }, expectedRevisions: { [f.targetObjectId]: entity.revision, [f.scriptDocumentId]: document.revision }, payload: { id: f.scriptDocumentId, scenes: document.document.scenes, blocks: document.document.blocks.map((block: any, index: number) => index === 1 ? { ...block, text: `${block.text}人工之后补充的原稿必须保留。` } : block) } } });
  expect(response.ok(), await response.text()).toBe(true);
}

test('ordinary creator confirms actual configured limits, runs the real director, explicitly adopts initial shots and recovers only original identities', async ({ page, context }, info) => {
  expect(info.project.use.baseURL).toBe(BASE); const f = fixture(); await context.addCookies([f.cookie]);
  const before = await get(context.request, `/projects/${f.projectId}`), errors: string[] = [], posts: { path: string; body: any }[] = [], policyGets: string[] = [];
  page.on('pageerror', error => errors.push(error.message)); page.on('console', message => { if (message.type() === 'error') errors.push(message.text()); });
  page.on('request', request => { const path = new URL(request.url()).pathname; if (request.method() === 'POST' && path.includes('/drama-agents/')) posts.push({ path, body: request.postDataJSON() }); if (request.method() === 'GET' && path.endsWith('/prepare-policy')) policyGets.push(request.url()); });
  expect((await get(context.request, `/runtime/runs?projectId=${f.projectId}&branchId=${f.branchId}`)).runs).toHaveLength(0);
  await open(page, f); await dialog(page).getByRole('button', { name: '导演分镜', exact: true }).click();
  await expect(dialog(page).getByLabel('文字工作类型')).toHaveValue('shot.plan'); await expect(dialog(page).locator('.drama-budget')).toContainText('导演规划最多 6 次'); expect(posts).toEqual([]);
  // The server really commits; only its acknowledgement body is lost.
  let prepareId = '', preparePosts = 0;
  await page.route('**/drama-agents/v1/plans/prepare', async route => { preparePosts++; prepareId = route.request().postDataJSON().commandId; const response = await route.fetch(); expect(response.ok(), await response.text()).toBe(true); await route.fulfill({ response, body: '' }); });
  await dialog(page).getByRole('button', { name: '准备并核对执行范围', exact: true }).click(); await expect(dialog(page).getByText(/原操作待核对/)).toBeVisible();
  expect(posts).toHaveLength(1); expect(posts[0].body).toMatchObject({ expectedPolicyDigest: f.preparationPolicy.policyDigest, taskType: 'shot.plan', budget: { maxSteps: 6, maxOutputTokens: 4000, maxDurationSeconds: 600 }, limits: { maxContextBytes: 131072, maxModelSteps: 6, deadlineMs: 600000 } });
  expect((await get(context.request, `/runtime/runs?projectId=${f.projectId}&branchId=${f.branchId}`)).runs).toHaveLength(0);
  const frozen = await get(context.request, `${ROOT}/prepares/${prepareId}?projectId=${f.projectId}&branchId=${f.branchId}`); expect(frozen).not.toHaveProperty('creativeTeam'); expect(JSON.stringify(frozen)).not.toContain('professionalPrompt');
  const policyCount = policyGets.length; await page.unroute('**/drama-agents/v1/plans/prepare'); await page.reload(); await open(page, f);
  await expect(dialog(page).getByLabel('文字执行确认')).toBeVisible(); expect(preparePosts).toBe(1); expect(policyGets).toHaveLength(policyCount); expect(posts).toHaveLength(1);
  const execution = dialog(page).getByLabel('本次团队与实际限额'); await expect(execution).toContainText('director'); await expect(execution).toContainText(`v${f.preparationPolicy.definitionRef.revision}`); await expect(execution).toContainText('4,000'); await expect(execution).toContainText('600 秒'); await expect(execution).toContainText('131,072');
  await expect(dialog(page).getByRole('button', { name: '确认并执行文字任务', exact: true })).toBeDisabled();
  await dialog(page).getByRole('checkbox', { name: '确认以上原稿、要求与调用额度', exact: true }).check(); await dialog(page).getByRole('button', { name: '确认并执行文字任务', exact: true }).click(); await expect(dialog(page).getByRole('button', { name: '刷新原任务', exact: true })).toBeEnabled();
  let plan: any, artifact: any;
  await expect.poll(async () => { const listing = await get(context.request, `/runtime/plans?projectId=${f.projectId}&branchId=${f.branchId}`), summary = listing.plans.find((value: any) => value.domainProfile?.kind === 'drama-agents-v1'); if (!summary) return false; plan = await get(context.request, `${ROOT}/plans/${summary.id}`); artifact = plan.artifacts?.find((value: any) => value.report?.taskType === 'shot.plan' && value.contractPassed); return !!artifact; }, { timeout: 30_000 }).toBe(true);
  expect(plan.tasks).toHaveLength(1); expect(plan.tasks[0].spec.roleId).toBe('director'); expect(posts.filter(row => row.path.endsWith('/plans'))).toHaveLength(1);
  await refresh(page); await dialog(page).getByRole('button', { name: '查看导演分镜', exact: true }).click(); await expect(dialog(page).getByLabel('导演分镜候选')).toBeVisible();
  const candidate = (await get(context.request, `${ROOT}/plans/${plan.id}/shot-candidates/${artifact.id}?projectId=${f.projectId}&branchId=${f.branchId}`)).candidate;
  expect(candidate.adoptable).toBe(true); expect(candidate.requirementChoices.some((row: any) => row.id === f.requirementId)).toBe(true);
  const humanShot = dialog(page).getByLabel(`镜头规划 ${candidate.shots[0].shotId}`), planned = candidate.payload.shots.find((row: any) => row.shotId === candidate.shots[0].shotId);
  await expect(humanShot.getByLabel('镜头内容')).toContainText(planned.framing); await expect(humanShot.getByLabel('镜头内容')).toContainText(planned.cameraPath); await expect(humanShot.getByLabel('镜头内容')).toContainText(planned.actorRequirements[0]); await expect(humanShot.getByLabel('镜头内容')).toContainText(planned.executionBlockers[0]);
  await expect(humanShot.locator('details > p')).not.toBeVisible(); await expect(humanShot.getByLabel('镜头内容')).not.toContainText('sourceArtifactId');
  await expect(dialog(page).getByRole('button', { name: '采用导演分镜并保存', exact: true })).toBeDisabled(); await expect(dialog(page).getByLabel('分镜来源需求')).toHaveValue('');
  await dialog(page).getByLabel('分镜来源需求').selectOption(f.requirementId); await dialog(page).getByRole('checkbox', { name: '我已核对完整导演规划、来源需求及执行阻塞，明确保存为普通镜头编排。', exact: true }).check();
  let adoptionId = '', adoptionPosts = 0;
  await page.route('**/shot-candidates/*/adopt?*', async route => { adoptionPosts++; adoptionId = route.request().postDataJSON().commandId; const response = await route.fetch(); expect(response.ok(), await response.text()).toBe(true); await route.fulfill({ response, body: '' }); });
  await dialog(page).getByRole('button', { name: '采用导演分镜并保存', exact: true }).click(); await expect(dialog(page).getByText(/原操作待核对/)).toBeVisible();
  await dialog(page).getByRole('button', { name: '查询原操作', exact: true }).click(); await expect(dialog(page).getByText('这份文字分镜已有人工采用记录；请在原画布查看普通镜头。', { exact: true })).toBeVisible();
  expect(adoptionPosts).toBe(1); expect(posts.filter(row => row.path.includes('/shot-candidates/') && row.path.endsWith('/adopt'))).toHaveLength(1);
  const adopted = await get(context.request, `/projects/${f.projectId}`), oldDocument = before.scripts.find((row: any) => row.id === f.scriptDocumentId), document = adopted.scripts.find((row: any) => row.id === f.scriptDocumentId);
  expect(document.document.blocks).toEqual(oldDocument.document.blocks); expect(document.document.scenes).toEqual(oldDocument.document.scenes); expect(document.document.requirements).toEqual(oldDocument.document.requirements);
  const shots = adopted.entities.filter((row: any) => row.type === 'shot'); expect(shots).toHaveLength(candidate.shots.length);
  for (const proposal of candidate.shots) { const saved = document.document.proposals.find((row: any) => row.id === proposal.proposalId); expect(saved.state).toBe('applied'); expect(saved.description).toBe(proposal.description); expect(shots.find((row: any) => row.id === saved.targetEntityId).content).toBe(proposal.description); expect(saved.targetEntityId).not.toBe(proposal.shotId); }
  const admittedRuns = (await get(context.request, `/runtime/runs?projectId=${f.projectId}&branchId=${f.branchId}`)).runs.map((row: any) => row.id).sort(), expectedRunIds = new Set([plan.runId, ...plan.tasks.map((row: any) => row.runId)]);
  expect(admittedRuns).toContain(artifact.runId); expect(admittedRuns.every((id: string) => expectedRunIds.has(id))).toBe(true);
  await saveHumanSource(context.request, f, adopted); const postCount = posts.length;
  await page.unroute('**/shot-candidates/*/adopt?*'); await page.reload(); await open(page, f); await dialog(page).getByLabel('原制作计划').selectOption(plan.id); await refresh(page); await dialog(page).getByRole('button', { name: '查看导演分镜', exact: true }).click();
  await expect(dialog(page).getByLabel('导演分镜候选')).toContainText('已人工采用'); await expect(dialog(page).getByLabel('导演分镜候选')).toContainText(adoptionId); await expect(dialog(page).getByRole('button', { name: '采用导演分镜并保存', exact: true })).toHaveCount(0);
  await dialog(page).getByRole('button', { name: '查询原操作', exact: true }).click(); expect(posts).toHaveLength(postCount);
  expect((await get(context.request, `/projects/${f.projectId}`)).scripts.find((row: any) => row.id === f.scriptDocumentId).document.blocks[1].text).toContain('人工之后补充的原稿必须保留。');
  for (const width of [1440, 390, 320]) { await page.setViewportSize({ width, height: 850 }); await contained(page); const detail = dialog(page).getByText('完整导演规划 · 含执行阻塞与未决意见', { exact: true }); if (await detail.locator('..').getAttribute('open') !== null) await detail.click(); await dialog(page).getByLabel('导演分镜候选').evaluate(el => el.scrollIntoView({ block: 'start' })); await contained(page); await page.screenshot({ path: test.info().outputPath(`director-overview-${width}.png`), fullPage: true }); await detail.click(); await detail.focus(); await expect(detail).toBeFocused(); await contained(page); await page.screenshot({ path: test.info().outputPath(`director-${width}.png`), fullPage: true }); }
  expect((await get(context.request, `/runtime/runs?projectId=${f.projectId}&branchId=${f.branchId}`)).runs.map((row: any) => row.id).sort()).toEqual(admittedRuns);
  expect(errors).toEqual([]); expect(posts).toHaveLength(3); expect(policyGets).toHaveLength(policyCount);
  await test.info().attach('original-director-identities.json', { body: JSON.stringify({ prepareCommandId: prepareId, planId: plan.id, taskId: artifact.taskId, generation: artifact.generation, runId: artifact.runId, artifactId: artifact.id, adoptionCommandId: adoptionId, requirementId: f.requirementId, ordinaryShots: shots.length, originalPreparePosts: preparePosts, originalAdoptionPosts: adoptionPosts, explicitRuntimePosts: posts.map(row => row.path) }), contentType: 'application/json' });
});
