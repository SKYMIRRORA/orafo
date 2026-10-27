import { expect, test, type Page } from '@playwright/test';
import { prepare, ids, recordLedger } from './help-test-fixtures';
import { professionalResponseFixture } from '../web/lib/orafo/professional-response.fixture';

// Actual ordinary App and strict mocked HTTP. The distinct RuntimeHTTP + PG
// acceptance covers execution and CAS; these browser cases prove the UI chain.
const title = '专业方案落实原稿专项';
const originalInstruction = '  这份自定义要求原样保留\n只补动机，结尾不改。  ';
const id = (n: number) => `b3030000-0000-4000-8000-${String(n).padStart(12, '0')}`;
const digest = 'a'.repeat(64);
const dialog = (page: Page) => page.getByRole('dialog', { name: '文字返工与审校', exact: true });
const field = (page: Page) => dialog(page).getByRole('textbox', { name: '文字返工要求', exact: true });
const compose = (page: Page) => dialog(page).getByRole('region', { name: '准备文字任务', exact: true });
async function setup(page: Page, mode: 'normal' | 'unknown' | 'stale' | 'rework' | 'legacy' | 'real-response' = 'normal') {
  const f = await prepare(page, { project: true, developer: false, savedDraft: '工程对话草稿未发送', startPath: '/#home', mutateSnapshot: snapshot => { const story = snapshot.entities.find(row => row.id === ids.story)!; story.type = 'script'; story.title = title; story.content = '林岚：把信留下。\n必须保留的原稿结尾。'; } });
  const task = { id: id(2), generation: 2, revision: 4, runId: id(3), state: 'delivered', spec: { localId: 'writer', roleId: 'episode_writer', targetObjectId: ids.story, goal: '原写作方案', dependsOn: [], recipe: 'professional.episode_writer' }, frozen: { objectId: ids.story, objectRevision: 2 } };
  const reviewer = { ...task, id: id(4), generation: 1, runId: id(5), spec: { ...task.spec, localId: 'reviewer', roleId: 'script_reviewer', goal: '完整独审', dependsOn: [task.spec.localId], recipe: 'professional.script_reviewer' } };
  const evidence = { sourceRefIds: ['professional-source'], readReceiptIds: ['actual-professional-read'] };
  const writerReport = { schemaVersion: 1, taskType: 'professional.episode_writer', inputDigest: digest, unresolved: [], payload: { kind: 'professional_episode_writing_plan', summary: '钥匙动机写作方案', evidence, limitations: [], episodeObjective: '保留递信结果，只补追问动机', sceneBeats: [{ scene: '门前', goal: '追问钥匙来源', turn: '看到钥匙与门锁同一刻痕，停手追问' }], dialogueNotes: [{ speaker: '林岚', intent: '确认来信人身份', suggestedLine: '这道刻痕从哪来的？<script>不执行</script>' }] } };
  const reviewerReport = { schemaVersion: 1, taskType: 'professional.script_reviewer', inputDigest: digest, unresolved: [], payload: { kind: 'professional_script_review', summary: '当前方案完整独审', evidence: { sourceRefIds: ['professional-source', 'candidate-source'], readReceiptIds: ['read-source', 'read-candidate'] }, limitations: [], reviewCriteria: ['对白动机与可见线索'], findings: mode === 'rework' ? [{ sourceRefId: 'candidate-source', location: '/dialogueNotes/0/suggestedLine', severity: 'warning', issue: '需补清追问动机', suggestedRevision: '只改这句对白', findingId: 'dialogue-motive', code: 'PROFESSIONAL_EPISODE_REVISION', path: '/dialogueNotes/0/suggestedLine', recheckRule: '重新完整读取同一字段' }] : [], recheckPlan: ['完整核对两份固定来源与全部原问题'], candidateReview: { schemaVersion: 1, reviewerTaskType: 'professional.script_reviewer', subjectTaskType: 'professional.episode_writer', reviewedRefId: 'candidate-source', resolutions: mode === 'rework' ? [] : [{ findingId: id(10), path: '/dialogueNotes/0/suggestedLine', outcome: 'supported', evidence: '现句由可见刻痕支撑动机' }] } } };
  const artifact = { id: id(6), taskId: task.id, generation: task.generation, runId: task.runId, kind: 'drama.role.result', contractPassed: true, disposition: 'delivered', sourceRevision: 2, report: writerReport };
  const review = { ...artifact, id: id(7), taskId: reviewer.id, generation: reviewer.generation, runId: reviewer.runId, report: reviewerReport };
  const plan = { id: id(1), revision: 9, runId: id(8), scope: { workspaceId: f.session.workspace.id, actorId: f.session.user.id, projectId: ids.project, branchId: ids.branch, objectIds: [ids.story] }, domainProfile: { kind: 'drama-agents-v1' }, state: 'succeeded', spec: { goal: '原专业写作计划', tasks: [task.spec, reviewer.spec] }, tasks: [task, reviewer], artifacts: [artifact, review], handoffs: [], inputs: [] };
  if (mode === 'real-response') {
    const original = professionalResponseFixture();
    const remap = new Map([[original.scope.workspaceId, f.session.workspace.id], [original.scope.actorId, f.session.user.id], [original.scope.projectId, ids.project], [original.scope.branchId, ids.branch], [original.tasks![0].spec.targetObjectId, ids.story]]);
    const actual = JSON.parse(JSON.stringify(original).replace(/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/g, value => remap.get(value) ?? value));
    Object.assign(plan, actual);
    const actualWriter = plan.tasks.find(row => row.spec.roleId === 'episode_writer')!;
    const actualArtifact = plan.artifacts.find(row => row.taskId === actualWriter.id && row.generation === actualWriter.generation)!;
    const actualReviewer = plan.tasks.find(row => row.spec.roleId === 'script_reviewer' && row.state === 'delivered')!;
    const actualReview = plan.artifacts.find(row => row.taskId === actualReviewer.id && row.generation === actualReviewer.generation)!;
    Object.assign(task, actualWriter); Object.assign(artifact, actualArtifact); Object.assign(reviewer, actualReviewer); Object.assign(review, actualReview);
  }
  const finding = { id: id(10), taskId: reviewer.id, generation: reviewer.generation, artifactId: review.id, resolved: mode !== 'rework', targetTaskId: task.id, targetGeneration: task.generation, targetInputDigest: digest, finding: { findingId: 'dialogue-motive', code: 'PROFESSIONAL_EPISODE_REVISION', ownerTaskType: 'professional.episode_writer', anchorIds: ['/dialogueNotes/0/suggestedLine'], expectedChange: '补清追问动机，仅改定位对白', recheckRule: '完整读取返工字段' } };
  const limits = { inputTokenLimit: 200000, outputTokenLimit: 4096, maxModelSteps: 6, maxToolCalls: 8, maxContextBytes: 1000000, maxContextItems: 16, maxObservationFrames: 0, maxAudioSeconds: 0, deadlineMs: 900000, maxSchemaRepairRounds: 0, maxSemanticReworkRounds: 1 };
  const policy = (type: string) => { const roleId = type.includes('script_') || type.startsWith('script.') ? 'script_reviewer' : 'episode_writer'; return { projectId: ids.project, branchId: ids.branch, targetObjectId: ids.story, taskType: type, roleId, roleRevision: 1, available: true, policyDigest: digest, definitionSource: 'creative_team', definitionRef: { kind: 'definition', id: roleId, revision: 2, digest }, limits, memoryPolicy: { mode: 'disabled' }, knowledgePolicy: { mode: 'disabled' } }; };
  const posts: { path: string; body: Record<string, any> }[] = [], prepares = new Map<string, unknown>();
  await page.route('**/api/v1/runtime/**', async route => {
    const request = route.request(), url = new URL(request.url()), path = url.pathname, base = '/api/v1/runtime/drama-agents/v1';
    if (!path.startsWith(base) && path !== '/api/v1/runtime/plans') return route.fallback();
    if (request.method() === 'GET') {
      f.ledger.reads.push(path + url.search);
      if (path === '/api/v1/runtime/plans') return route.fulfill({ json: { plans: [plan], restrictedProfessionalPlans: mode === 'legacy' ? 1 : 0 } });
      if (path === `${base}/plans/${id(99)}` && mode === 'legacy') return route.fulfill({ status: 403, json: { error: { code: 'DRAMA_PROFESSIONAL_DEVELOPER_REQUIRED', message: '此原专业计划需要开发者身份' } } });
      if (path === `${base}/plans/${plan.id}`) return route.fulfill({ json: plan });
      if (path === `${base}/plans/${plan.id}/findings`) return route.fulfill({ json: { findings: [finding] } });
      if (path === `${base}/memories`) return route.fulfill({ json: { items: [], nextCursor: '', hasMore: false } });
      if (path === `${base}/prepare-policy`) return route.fulfill({ json: policy(url.searchParams.get('taskType')!) });
      if (path.startsWith(`${base}/prepares/`) && prepares.has(path.split('/').at(-1)!)) return route.fulfill({ json: prepares.get(path.split('/').at(-1)!) });
    }
    if (request.method() === 'POST') {
      const body = request.postDataJSON() as Record<string, any>; posts.push({ path, body });
      if (path === `${base}/plans/${plan.id}/reworks/prepare`) return route.fulfill({ json: { id: id(11), targetTaskId: task.id, generation: task.generation, inputDigest: digest, targetTaskType: 'professional.episode_writer', findingIds: [finding.id], retainTaskIds: [], invalidateTaskIds: [reviewer.id], requiresAdmission: true, reason: body.reason } });
      if (path === `${base}/plans/prepare`) {
        if (mode === 'stale') return route.fulfill({ status: 409, json: { error: { code: 'DRAMA_WRITING_PLAN_STALE', message: '原专业方案或复验已换代，请重新核对' } } });
        const result = { commandId: body.commandId, inputDigest: digest, configurationId: 'static-professional-only', roleId: policy(body.taskType).roleId, request: body, preparationPolicy: policy(body.taskType), frozen: { objectId: ids.story, objectRevision: body.expectedObjectRevision }, resources: [], inputVector: {}, approvalRequired: 'explicit' };
        prepares.set(body.commandId, result); if (mode === 'unknown') return route.abort('connectionclosed'); return route.fulfill({ json: result });
      }
    }
    f.ledger.unhandled.push(`${request.method()} ${path}${url.search}`); return route.abort('blockedbyclient');
  });
  await page.goto(`/#editor/${ids.project}`, { waitUntil: 'networkidle' }); await open(page); await field(page).fill(originalInstruction);
  await dialog(page).getByRole('combobox', { name: '原制作计划', exact: true }).selectOption(plan.id);
  await dialog(page).locator(`[data-artifact-id="${artifact.id}"]`).getByRole('button', { name: '查看专业方案与报告', exact: true }).click();
  return { ...f, plan, artifact, review, posts, finding };
}
async function open(page: Page) {
  if (!await dialog(page).isVisible()) { const script = page.getByRole('dialog', { name: `剧本编辑器 · ${title}`, exact: true }); if (!await script.isVisible()) await page.getByRole('button', { name: title, exact: true }).last().click(); await script.getByRole('button', { name: '文字返工', exact: true }).click(); }
  await expect(dialog(page)).toBeVisible();
}
async function selectBridge(page: Page, reviewId: string) {
  await dialog(page).getByRole('combobox', { name: '专业方案独审报告', exact: true }).selectOption(reviewId);
  await dialog(page).getByRole('button', { name: '将方案选入原稿修订', exact: true }).click();
  await expect(dialog(page).getByRole('region', { name: '选中的写作方案上下文', exact: true })).toBeVisible();
}
function clean(f: Awaited<ReturnType<typeof setup>>) { expect(f.ledger.writes).toEqual([]); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]); expect(f.ledger.popups).toBe(0); expect(f.ledger.externalNavigation).toEqual([]); }
test.afterEach(recordLedger);
for (const width of [1440, 390, 320]) test(`ordinary professional plan and independent review stay complete before explicit bridge prepare at ${width}`, async ({ page }, info) => {
  const f = await setup(page); await page.setViewportSize({ width, height: 900 });
  const report = dialog(page).getByRole('region', { name: '专业文字方案与报告', exact: true }).first();
  for (const value of ['保留递信结果', '追问钥匙来源', '同一刻痕', '确认来信人身份', '<script>不执行</script>']) await expect(report).toContainText(value);
  expect(f.posts).toEqual([]); await report.scrollIntoViewIfNeeded(); await page.screenshot({ path: info.outputPath(`professional-plan-${width}.png`) });
  await selectBridge(page, f.review.id); await expect(field(page)).toHaveValue(originalInstruction);
  await expect(dialog(page).getByRole('region', { name: '专业文字方案与报告', exact: true }).last()).toContainText('当前方案完整独审'); expect(f.posts).toEqual([]);
  await compose(page).getByRole('button', { name: '准备并核对执行范围', exact: true }).click();
  await expect(dialog(page).getByLabel('文字执行确认', { exact: true })).toBeVisible(); expect(f.posts).toHaveLength(1);
  expect(f.posts[0].body.taskType).toBe('episode.revise'); expect(f.posts[0].body.writingPlanContext).toEqual({ schemaVersion: 1, artifactId: f.artifact.id, reviewArtifactId: f.review.id }); expect(f.posts[0].body.candidateArtifactId).toBeUndefined(); expect(f.posts[0].body.budget.maxSteps).toBe(6);
  await expect(dialog(page).getByRole('checkbox', { name: '确认以上原稿、要求与调用额度' })).not.toBeChecked(); await expect(dialog(page).getByRole('button', { name: '确认并执行文字任务', exact: true })).toBeDisabled();
  await expect.poll(() => dialog(page).evaluate(element => { const body = element.querySelector('.drama-workspace-body')!; return body.scrollWidth <= body.clientWidth + 1; })).toBe(true); expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
  await dialog(page).getByLabel('文字执行确认', { exact: true }).scrollIntoViewIfNeeded(); await page.screenshot({ path: info.outputPath(`professional-bridge-prepare-${width}.png`) }); clean(f);
});
test('professional independent review prepares the exact current candidate and whole unresolved finding set', async ({ page }) => {
  const f = await setup(page, 'rework'); await dialog(page).getByRole('button', { name: '准备专业方案独审', exact: true }).click(); await compose(page).getByRole('button', { name: '准备并核对执行范围', exact: true }).click();
  await expect(dialog(page).getByLabel('文字执行确认', { exact: true })).toBeVisible(); expect(f.posts).toHaveLength(1); expect(f.posts[0].body.taskType).toBe('professional.script_reviewer'); expect(f.posts[0].body.candidateArtifactId).toBe(f.artifact.id); expect(f.posts[0].body.recheckFindingIds).toEqual([f.finding.id]); expect(f.posts[0].body.budget.maxSteps).toBe(4); await expect(field(page)).toHaveValue(originalInstruction); clean(f);
});
test('professional local rework uses original finding and writer Task ID without converting to native revision', async ({ page }) => {
  const f = await setup(page, 'rework'); await dialog(page).getByRole('button', { name: '沿原问题返工方案', exact: true }).click();
  await dialog(page).getByRole('group', { name: '沿原问题返工', exact: true }).getByRole('checkbox').check(); await compose(page).getByRole('button', { name: '准备并核对执行范围', exact: true }).click();
  await expect(dialog(page).getByLabel('文字执行确认', { exact: true })).toBeVisible(); expect(f.posts).toHaveLength(2); expect(f.posts[0].body.targetTaskId).toBe(f.artifact.taskId); expect(f.posts[0].body.findingIds).toEqual([f.finding.id]); expect(f.posts[1].body.taskType).toBe('professional.episode_writer'); expect(f.posts[1].body.replaceTaskId).toBe(f.artifact.taskId); expect(f.posts[1].body.candidateArtifactId).toBe(f.artifact.id); expect(f.posts[1].body.reworkReceiptId).toBe(id(11)); clean(f);
});
test('a lost bridge prepare response only recovers the original ID with GET across reload', async ({ page }) => {
  const f = await setup(page, 'unknown'); await selectBridge(page, f.review.id); await compose(page).getByRole('button', { name: '准备并核对执行范围', exact: true }).click(); await expect(dialog(page).getByRole('alert')).toContainText('原操作'); expect(f.posts).toHaveLength(1); const original = f.posts[0].body.commandId;
  await page.reload({ waitUntil: 'networkidle' }); await open(page); await expect(field(page)).toHaveValue(originalInstruction); await expect(dialog(page).getByRole('region', { name: '选中的写作方案上下文', exact: true })).toHaveCount(0);
  await dialog(page).getByRole('button', { name: '查询原操作', exact: true }).click(); await expect(dialog(page).getByLabel('文字执行确认', { exact: true })).toBeVisible(); await expect(dialog(page).getByRole('checkbox', { name: '确认以上原稿、要求与调用额度' })).not.toBeChecked(); expect(f.posts).toHaveLength(1); expect(f.ledger.reads.some(path => path.includes(`/prepares/${original}?`))).toBe(true); clean(f);
});
test('server stale proof refuses bridge preparation without resetting the author instruction', async ({ page }) => {
  const f = await setup(page, 'stale'); await selectBridge(page, f.review.id); await compose(page).getByRole('button', { name: '准备并核对执行范围', exact: true }).click(); await expect(dialog(page).getByRole('alert')).toContainText('换代'); await expect(dialog(page).getByLabel('文字执行确认', { exact: true })).toHaveCount(0); await expect(field(page)).toHaveValue(originalInstruction); expect(f.posts).toHaveLength(1); clean(f);
});
test('a current ordinary writing plan remains usable beside an explicitly restricted old professional plan', async ({ page }) => {
  const f = await setup(page, 'legacy'); await expect(dialog(page).getByRole('status').filter({ hasText: '需要开发者权限' })).toContainText('1 个原专业计划');
  await selectBridge(page, f.review.id); await compose(page).getByRole('button', { name: '准备并核对执行范围', exact: true }).click(); await expect(dialog(page).getByLabel('文字执行确认', { exact: true })).toBeVisible(); expect(f.posts).toHaveLength(1); expect(f.ledger.reads.some(path => path.includes(`/plans/${id(99)}`))).toBe(false); clean(f);
});
test('the ordinary App reads the real PG response shape and selects its current complete professional review', async ({ page }) => {
  const f = await setup(page, 'real-response');
  await expect(dialog(page).getByRole('region', { name: '专业文字方案与报告', exact: true }).first()).toContainText('雨夜门廊');
  await expect(dialog(page).getByRole('region', { name: '专业文字方案与报告', exact: true }).first()).toContainText('停手追问来源');
  await selectBridge(page, f.review.id); await expect(dialog(page).getByRole('region', { name: '专业文字方案与报告', exact: true }).last()).toContainText('实际读取当前专业分集候选');
  await compose(page).getByRole('button', { name: '准备并核对执行范围', exact: true }).click(); await expect(dialog(page).getByLabel('文字执行确认', { exact: true })).toBeVisible();
  expect(f.posts).toHaveLength(1); expect(f.posts[0].body.writingPlanContext.artifactId).toBe(f.artifact.id); expect(f.posts[0].body.writingPlanContext.reviewArtifactId).toBe(f.review.id); clean(f);
});
