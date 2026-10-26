import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { expect, test, type APIRequestContext, type Locator, type Page } from '@playwright/test';

// Consume the existing real PG human evaluation and original two Production
// generations. Candidate persistence is local metadata; every backend read is
// real HTTP. The unchanged fixture asserts wireCount remains four when stopped.
const BASE = 'http://127.0.0.1:5287', API = '/api/v1/developer/creative-team';
type Ref = { kind: string; id: string; revision: number; digest: string };
type Fixture = {
  api: string; isolatedSchema: boolean; supplier: string; schema: string; projectId: string; branchId: string; personaId: string; wireCount: number;
  cookie: { name: string; value: string; domain: string; path: string; httpOnly: boolean; sameSite: 'Lax' };
  versions: { ref: Ref; taskId: string; generation: number; runId: string; planId: string; artifactId: string; sourceDigest: string; inputDigest: string; promptMarker: string }[];
  evaluation: { commandId: string; comment: string; artifactId: string; score: number; verdict: string };
};
type Candidate = {
  kind: string; caseId: string; revisionId: string; parentRevisionId?: string; digest: string; state: string; modelCalled: boolean;
  scope: { projectId: string; branchId: string; target: string; artifactId?: string };
  origin: { definitionRef: Ref; evaluationCommandId: string; taskId: string; generation: number; runId: string; planId: string; inputDigest: string; sourceDigest: string };
  rubric: { criteria: string[] }; gaps: string[]; observed: { score: number; verdict: string; readReceiptIds: string[]; sourceReferences: { kind: string; entryId: string; readReceiptId?: string }[]; knownArtifacts: string[] };
};
type ReadRef = { id: string; readReceiptId: string };
function fixture(): Fixture {
  const value = JSON.parse(readFileSync(resolve(process.env.ORAFO_HARNESS_FIXED_FIXTURE || '.local/r1026-02-execution/creative-fixture/fixture.json'), 'utf8')) as Fixture;
  expect(value.api).toBe('http://127.0.0.1:8886'); expect(value.isolatedSchema).toBe(true);
  expect(value.supplier).toBe('deterministic-loopback-only'); expect(value.wireCount).toBe(4);
  expect(value.versions).toHaveLength(2); expect(value.evaluation.commandId).toMatch(/^[a-f0-9-]{36}$/);
  return value;
}
const center = (page: Page) => page.getByRole('region', { name: '创作团队中心', exact: true });
const builder = (page: Page) => center(page).getByRole('region', { name: '整理固定评测候选', exact: true });
async function get(api: APIRequestContext, path: string) {
  const response = await api.get(path); expect(response.ok(), `${path}: ${response.status()}`).toBe(true); return response.json();
}
async function runIds(api: APIRequestContext, f: Fixture) {
  const value = await get(api, `/api/v1/runtime/runs?projectId=${f.projectId}&branchId=${f.branchId}`);
  return value.runs.map((row: { id: string }) => row.id).sort();
}
async function openOriginalEvaluation(page: Page, f: Fixture) {
  await page.goto('/#developer/creative-team');
  await expect(center(page).getByRole('heading', { name: '创作团队', exact: true })).toBeVisible();
  await center(page).getByRole('button', { name: '运行与评价', exact: true }).click();
  await center(page).getByRole('textbox', { name: '原工程 ID', exact: true }).fill(f.projectId);
  await center(page).getByRole('textbox', { name: '原分支 ID', exact: true }).fill(f.branchId);
  await center(page).getByRole('button', { name: '读取原任务', exact: true }).click();
  await expect(center(page).locator('.ct-trace-table tbody tr')).toHaveCount(2);
  await center(page).locator('.ct-trace-table tbody tr').filter({ hasText: `配置 v${f.versions[0].ref.revision}` }).getByRole('button').click();
  const review = center(page).locator('.ct-human-review').filter({ hasText: f.evaluation.commandId });
  await expect(review).toContainText(f.evaluation.comment);
  await expect(center(page).locator('.ct-trace-detail')).toContainText(f.versions[0].runId);
  await review.getByRole('button', { name: '整理为固定评测候选', exact: true }).click();
  await expect(builder(page)).toContainText(`原人评绑定的产物 ${f.evaluation.artifactId}`);
}
async function exported(page: Page): Promise<{ raw: string; candidate: Candidate }> {
  await builder(page).getByRole('button', { name: '生成白名单导出 JSON', exact: true }).click();
  const field = builder(page).getByRole('textbox', { name: '固定评测候选导出 JSON', exact: true });
  await expect(field).toBeVisible(); await expect(field).not.toHaveValue('');
  const raw = await field.inputValue(); return { raw, candidate: JSON.parse(raw) as Candidate };
}
function verifyExport(raw: string, candidate: Candidate, f: Fixture, reads: ReadRef[]) {
  const original = f.versions[0];
  expect(candidate.kind).toBe('creative_team_case_candidate'); expect(candidate.state).toBe('candidate'); expect(candidate.modelCalled).toBe(false);
  expect(candidate.caseId).toBe(f.evaluation.commandId); expect(candidate.origin.evaluationCommandId).toBe(f.evaluation.commandId);
  expect(candidate.scope).toMatchObject({ projectId: f.projectId, branchId: f.branchId, target: 'artifact', artifactId: f.evaluation.artifactId });
  expect(candidate.origin).toMatchObject({ definitionRef: original.ref, taskId: original.taskId, generation: original.generation, runId: original.runId, planId: original.planId, inputDigest: original.inputDigest, sourceDigest: original.sourceDigest });
  expect(candidate.observed).toMatchObject({ score: f.evaluation.score, verdict: f.evaluation.verdict });
  expect(candidate.observed.knownArtifacts).toContain(f.evaluation.artifactId);
  expect(candidate.observed.readReceiptIds).toEqual(expect.arrayContaining(reads.map(row => row.readReceiptId)));
  for (const read of reads) expect(candidate.observed.sourceReferences).toEqual(expect.arrayContaining([expect.objectContaining({ kind: 'read', entryId: read.id, readReceiptId: read.readReceiptId })]));
  expect(candidate.gaps).toEqual(expect.arrayContaining(['input_reference_only', 'full_agent_adapter_missing', 'history_snapshot_unverified']));
  expect(candidate.revisionId).toMatch(/^[a-f0-9-]{36}$/); expect(candidate.digest).toMatch(/^[a-f0-9]{64}$/);
  expect(raw).not.toContain(f.evaluation.comment);
  for (const version of f.versions) expect(raw).not.toContain(version.promptMarker);
  const forbidden = new Set(['comment', 'professionalPrompt', 'prompt', 'body', 'approval', 'approveTextCalls', 'approveOutputTokensPerCall', 'csrfToken', 'cookie', 'session']);
  const inspect = (value: unknown) => {
    if (!value || typeof value !== 'object') return;
    for (const [key, child] of Object.entries(value)) { expect(forbidden.has(key), `private or approval key exported: ${key}`).toBe(false); inspect(child); }
  };
  inspect(candidate);
}
async function contained(page: Page, section: Locator) {
  await expect.poll(() => section.evaluate(element => {
    const box = element.getBoundingClientRect();
    return document.documentElement.scrollWidth <= innerWidth + 1 && box.left >= -1 && box.right <= innerWidth + 1;
  })).toBe(true);
}

test.beforeEach(async ({ context }, info) => { expect(info.project.use.baseURL).toBe(BASE); await context.addCookies([fixture().cookie]); });

test('real human evaluation becomes a persisted fixed candidate and consumes its original definition comparison without new Runs', async ({ page, context }) => {
  const f = fixture(), beforeRuns = await runIds(context.request, f), errors: string[] = [], writes: string[] = [];
  page.on('pageerror', error => errors.push(error.message));
  page.on('console', message => { if (message.type() === 'error') errors.push(message.text()); });
  page.on('request', request => { if (!['GET', 'HEAD', 'OPTIONS'].includes(request.method())) writes.push(`${request.method()} ${new URL(request.url()).pathname}`); });
  const people = await get(context.request, `${API}/evaluations?projectId=${f.projectId}&branchId=${f.branchId}`);
  expect(people.evaluations.some((row: { commandId: string; artifactId: string; runId: string }) => row.commandId === f.evaluation.commandId && row.artifactId === f.evaluation.artifactId && row.runId === f.versions[0].runId)).toBe(true);
  const originalTrace = await get(context.request, `${API}/traces/${f.versions[0].taskId}/generations/${f.versions[0].generation}?projectId=${f.projectId}&branchId=${f.branchId}&limit=30`);
  const reads = originalTrace.entries.filter((row: { kind: string; state?: string; readReceiptId?: string }) => row.kind === 'read' && row.state === 'succeeded' && row.readReceiptId).map((row: ReadRef) => ({ id: row.id, readReceiptId: row.readReceiptId })) as ReadRef[];
  expect(reads.length).toBeGreaterThan(0);
  await openOriginalEvaluation(page, f);
  await builder(page).getByRole('button', { name: '在本机保存候选修订', exact: true }).click();
  await expect(builder(page).getByRole('region', { name: '固定评测候选元数据', exact: true })).toBeVisible();
  const first = await exported(page); verifyExport(first.raw, first.candidate, f, reads);
  await page.reload(); await openOriginalEvaluation(page, f);
  await expect(builder(page).getByRole('region', { name: '固定评测候选元数据', exact: true })).toContainText(first.candidate.revisionId);
  const restored = await exported(page); expect(restored.candidate).toEqual(first.candidate);
  await builder(page).getByRole('checkbox', { name: '中断和原ID恢复', exact: true }).check();
  await expect(builder(page).getByRole('button', { name: '生成白名单导出 JSON', exact: true })).toBeDisabled();
  await builder(page).getByRole('button', { name: '另存新的候选修订', exact: true }).click();
  const second = await exported(page); verifyExport(second.raw, second.candidate, f, reads);
  expect(second.candidate.parentRevisionId).toBe(first.candidate.revisionId); expect(second.candidate.revisionId).not.toBe(first.candidate.revisionId);
  expect(second.candidate.rubric.criteria).toEqual(expect.arrayContaining(['grounding', 'recovery']));
  for (const width of [1440, 390, 320]) {
    await page.setViewportSize({ width, height: 900 }); await contained(page, builder(page));
    await page.screenshot({ path: test.info().outputPath(`fixed-candidate-${width}.png`), fullPage: true });
  }
  await builder(page).getByRole('button', { name: '带入原版本比较', exact: true }).click();
  const comparison = center(page).getByRole('region', { name: '配置版本比较', exact: true });
  await expect(comparison.getByRole('region', { name: '候选带入的比较范围', exact: true })).toContainText(`${f.personaId} v${f.versions[0].ref.revision}`);
  await expect(comparison.getByRole('textbox', { name: '原工程 ID', exact: true })).toHaveValue(f.projectId);
  await expect(comparison.getByRole('textbox', { name: '原分支 ID', exact: true })).toHaveValue(f.branchId);
  await expect(comparison.getByRole('combobox', { name: '左侧修订', exact: true })).toHaveValue(String(f.versions[0].ref.revision));
  await expect(comparison.getByRole('combobox', { name: '右侧修订', exact: true })).toHaveValue('');
  await expect(comparison.getByRole('button', { name: '比较两份固定修订', exact: true })).toBeDisabled();
  await comparison.getByRole('combobox', { name: '右侧修订', exact: true }).selectOption(String(f.versions[1].ref.revision));
  const response = page.waitForResponse(value => new URL(value.url()).pathname === `${API}/comparison` && value.request().method() === 'GET');
  await comparison.getByRole('button', { name: '比较两份固定修订', exact: true }).click();
  const actual = await response; expect(actual.ok()).toBe(true);
  const result = await actual.json(); expect(result.left.ref).toEqual(f.versions[0].ref); expect(result.right.ref).toEqual(f.versions[1].ref);
  expect(result.left.evaluations).toBeGreaterThanOrEqual(1); expect(result.left.observedGenerations).toBeGreaterThanOrEqual(1); expect(result.right.observedGenerations).toBeGreaterThanOrEqual(1);
  await expect(comparison).toContainText('不能作因果质量结论'); await expect(comparison.locator('.ct-comparison tbody tr')).toHaveCount(5);
  for (const width of [1440, 390, 320]) {
    await page.setViewportSize({ width, height: 900 }); await contained(page, comparison);
    await page.screenshot({ path: test.info().outputPath(`fixed-comparison-${width}.png`), fullPage: true });
  }
  expect(writes).toEqual([]); expect(await runIds(context.request, f)).toEqual(beforeRuns); expect(errors).toEqual([]);
  await test.info().attach('fixed-candidate-real-consumption.json', { body: JSON.stringify({ fixtureSchema: f.schema, fixtureInitialWireCount: f.wireCount, browserWrites: writes, originalRunIds: beforeRuns, originalReadReferences: reads, evaluationCommandId: f.evaluation.commandId, first: first.candidate, saved: second.candidate, comparison: { left: result.left.ref, right: result.right.ref, leftEvaluations: result.left.evaluations, sameObservedInputs: result.sameObservedInputs, causalComparisonAllowed: result.causalComparisonAllowed } }, null, 2), contentType: 'application/json' });
});
