import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { expect, test, type APIRequestContext, type Page } from '@playwright/test';

// Real isolated PG/HTTP, original Production/Runtime and deterministic supplier.
// This suite never starts/stops services, changes SQL or dispatches a model Run.
const BASE = 'http://127.0.0.1:5287', API = '/api/v1/developer/creative-team';
type Ref = { kind: string; id: string; revision: number; digest: string };
type Fixture = { api: string; isolatedSchema: boolean; schema: string; projectId: string; branchId: string; personaId: string; cookie: { name: string; value: string; domain: string; path: string; httpOnly: boolean; sameSite: 'Lax' }; versions: { ref: Ref; taskId: string; generation: number; runId: string; planId: string; artifactId: string; sourceDigest: string; inputDigest: string; promptMarker: string }[] };
function fixture(): Fixture { const value = JSON.parse(readFileSync(resolve('.local/creative-team-verification/browser/fixture.json'), 'utf8')) as Fixture; expect(value.api).toBe('http://127.0.0.1:8886'); expect(value.isolatedSchema).toBe(true); expect(value.projectId).toMatch(/^[a-f0-9-]{36}$/); expect(value.versions.length).toBeGreaterThanOrEqual(2); return value; }
const center = (page: Page) => page.getByRole('region', { name: '创作团队中心', exact: true });
async function get(api: APIRequestContext, path: string) { const response = await api.get(`/api/v1${path}`); expect(response.ok(), `${path}: ${response.status()}`).toBe(true); return response.json(); }
async function definitionView(api: APIRequestContext, persona: string) { return get(api, `/developer/creative-team/documents?kind=definition&key=${encodeURIComponent(persona)}`); }
async function runIds(api: APIRequestContext, f: Fixture) { const value = await get(api, `/runtime/runs?projectId=${f.projectId}&branchId=${f.branchId}`); return value.runs.map((row: { id: string }) => row.id).sort(); }
async function open(page: Page) { await page.goto('/#developer/creative-team'); await expect(center(page).getByRole('heading', { name: '创作团队', exact: true })).toBeVisible(); await expect(center(page).getByRole('button', { name: '保存新修订', exact: true })).toBeEnabled(); }
async function idle(page: Page) { await expect(center(page).getByRole('button', { name: '读取版本', exact: true })).toBeEnabled(); }
async function selectVersion(page: Page, revision: number) { await center(page).locator('.ct-version-list').getByRole('button', { name: new RegExp(`^v${revision}\\b`) }).click(); }
async function ensureContained(page: Page) {
  await expect.poll(() => center(page).evaluate(el => {
    const box = el.getBoundingClientRect();
    const input = el.querySelector<HTMLTextAreaElement>('textarea[aria-label="专业系统提示词"]');
    return { document: document.documentElement.scrollWidth <= innerWidth + 1, section: box.left >= -1 && box.right <= innerWidth + 1, prompt: !input || input.getBoundingClientRect().right <= innerWidth + 1 };
  })).toEqual({ document: true, section: true, prompt: true });
}
test.beforeEach(async ({ context }, info) => { expect(info.project.use.baseURL).toBe(BASE); const f = fixture(); await context.addCookies([f.cookie]); });

test('real directory, persisted draft, original command recovery and immutable activation/rollback', async ({ page, context }) => {
  const f = fixture(), baselineRuns = await runIds(context.request, f);
  const errors: string[] = [], writes: { path: string; body: Record<string, unknown> | null }[] = [];
  page.on('pageerror', error => errors.push(error.message));
  page.on('console', message => { if (message.type() === 'error') errors.push(message.text()); });
  page.on('request', request => { if (request.method() === 'POST' && new URL(request.url()).pathname.startsWith('/api/v1/')) writes.push({ path: new URL(request.url()).pathname, body: request.postDataJSON() as Record<string, unknown> | null }); });
  await open(page);
  await expect(center(page).getByRole('button', { name: '岗位 36', exact: true })).toBeVisible();
  await expect(center(page).locator('.ct-directory-table tbody tr')).toHaveCount(36);
  await center(page).locator('.ct-directory-table tr').filter({ hasText: f.personaId }).getByRole('button').click(); await idle(page);
  expect(writes).toEqual([]);
  const before = await definitionView(context.request, f.personaId);
  const prompt = center(page).getByRole('textbox', { name: '专业系统提示词', exact: true });
  const fullPrompt = `${await prompt.inputValue()}\n\n浏览器明确修改的专业标准。保留原合同、独立检查与原ID。\n${'长段专业草稿应原样保存并可回到末尾。'.repeat(80)}`;
  await prompt.fill(fullPrompt); await page.reload(); await expect(center(page).getByRole('textbox', { name: '专业系统提示词', exact: true })).toHaveValue(fullPrompt); await idle(page);
  expect(writes).toEqual([]);
  await center(page).getByRole('button', { name: '预览草稿装配', exact: true }).click();
  await expect(center(page).getByRole('region', { name: '零模型上下文预览' })).toContainText('本次未调用模型');
  await expect(center(page).getByRole('region', { name: '零模型上下文预览' })).toContainText('浏览器明确修改的专业标准');
  expect(writes.map(row => row.path)).toEqual([`${API}/preview`]);
  // Commit through the real server, then lose only the acknowledgement body.
  // Empty JSON body triggers unknown without a synthetic console/network error.
  let lostCommand = '', saves = 0;
  await page.route(`**${API}/documents`, async route => {
    if (route.request().method() !== 'POST') return route.continue();
    saves++; const body = route.request().postDataJSON(); lostCommand = body.commandId;
    const result = await route.fetch(); expect(result.ok()).toBe(true);
    await route.fulfill({ response: result, body: '' });
  });
  await center(page).getByRole('button', { name: '保存新修订', exact: true }).click();
  await expect(center(page).getByRole('alert')).toBeVisible();
  await expect(center(page).getByRole('button', { name: '保存新修订', exact: true })).toBeDisabled();
  const committed = await definitionView(context.request, f.personaId); expect(committed.headRevision).toBe(before.headRevision + 1);
  expect(committed.versions[0].document.professionalPrompt).toBe(fullPrompt);
  expect((await get(context.request, `/developer/creative-team/commands/${lostCommand}`)).commandId).toBe(lostCommand);
  const countBeforeReload = writes.length;
  await page.reload(); await idle(page);
  await expect(center(page).getByRole('textbox', { name: '专业系统提示词', exact: true })).toHaveValue(fullPrompt);
  expect(writes).toHaveLength(countBeforeReload);
  await center(page).locator('.ct-command-list').getByRole('button', { name: '查询原操作', exact: true }).first().click(); await idle(page);
  await expect(center(page).getByRole('region', { name: '原维护回执' })).toContainText(lostCommand); expect(saves).toBe(1);
  await page.unroute(`**${API}/documents`);
  const revision = committed.headRevision; await selectVersion(page, revision);
  await center(page).getByRole('button', { name: '校验合同', exact: true }).click(); await idle(page);
  await expect(center(page).getByRole('region', { name: '原维护回执' })).toContainText('合同校验通过');
  await center(page).getByRole('button', { name: '零模型试装配', exact: true }).click(); await idle(page);
  await expect(center(page).getByRole('region', { name: '原维护回执' })).toContainText('满足当前装配条件');
  await center(page).getByRole('checkbox', { name: '已核对此修订与生效范围', exact: true }).check();
  await center(page).getByRole('button', { name: '启用此修订', exact: true }).click(); await idle(page);
  const active = await definitionView(context.request, f.personaId); expect(active.enabled).toBe(true); expect(active.activeRef.revision).toBe(revision); expect(active.activationRevision).toBeGreaterThan(before.activationRevision);
  await selectVersion(page, f.versions[1].ref.revision); await center(page).getByRole('checkbox', { name: '已核对此修订与生效范围', exact: true }).check();
  await center(page).getByRole('button', { name: '回滚到此修订', exact: true }).click(); await idle(page);
  const rolled = await definitionView(context.request, f.personaId); expect(rolled.activeRef.revision).toBe(f.versions[1].ref.revision); expect(rolled.activationRevision).toBeGreaterThan(active.activationRevision);
  expect((await definitionView(context.request, f.personaId)).versions.find((row: { revision: number }) => row.revision === revision).document.professionalPrompt).toBe(fullPrompt);
  await selectVersion(page, revision); await center(page).getByRole('checkbox', { name: '已核对此修订与生效范围', exact: true }).check(); await center(page).getByRole('button', { name: '启用此修订', exact: true }).click(); await idle(page);
  await center(page).getByRole('checkbox', { name: '已核对此修订与生效范围', exact: true }).check(); await center(page).getByRole('button', { name: '停止新派发', exact: true }).click(); await idle(page); expect((await definitionView(context.request, f.personaId)).enabled).toBe(false);
  await center(page).getByRole('checkbox', { name: '已核对此修订与生效范围', exact: true }).check(); await center(page).getByRole('button', { name: '启用此修订', exact: true }).click(); await idle(page);
  for (const width of [1440, 390, 320]) { await page.setViewportSize({ width, height: 850 }); await ensureContained(page); await prompt.focus(); await expect(prompt).toBeFocused(); await prompt.press('Control+End'); await page.screenshot({ path: test.info().outputPath(`team-editor-${width}.png`), fullPage: true }); }
  expect(writes.filter(row => row.path.includes('/runtime/'))).toEqual([]); expect(await runIds(context.request, f)).toEqual(baselineRuns); expect(errors).toEqual([]);
  await test.info().attach('original-maintenance-identities.json', { body: JSON.stringify({ personaId: f.personaId, commandId: lostCommand, revision, savedOnce: saves, originalRunCount: baselineRuns.length, explicitWrites: writes.map(row => row.path) }), contentType: 'application/json' });
});

test('original task trace, explicit human evaluation and honest version comparison are zero-Run', async ({ page, context }) => {
  const f = fixture(), baselineRuns = await runIds(context.request, f), errors: string[] = [], writes: string[] = [];
  page.on('pageerror', error => errors.push(error.message)); page.on('console', message => { if (message.type() === 'error') errors.push(message.text()); });
  page.on('request', request => { if (request.method() === 'POST') writes.push(new URL(request.url()).pathname); });
  await open(page); await center(page).getByRole('button', { name: '运行与评价', exact: true }).click();
  await center(page).getByRole('textbox', { name: '原工程 ID', exact: true }).fill(f.projectId); await center(page).getByRole('textbox', { name: '原分支 ID', exact: true }).fill(f.branchId);
  await center(page).getByRole('button', { name: '读取原任务', exact: true }).click(); await expect(center(page).locator('.ct-trace-table tbody tr')).toHaveCount(f.versions.length);
  await center(page).locator('.ct-trace-table tbody tr').filter({ hasText: `配置 v${f.versions[0].ref.revision}` }).getByRole('button').click();
  const detail = center(page).locator('.ct-trace-detail'); await expect(detail).toContainText(f.versions[0].runId); await expect(detail).toContainText(f.versions[0].sourceDigest); await expect(detail).toContainText('Gateway配置ID');
  expect(writes).toEqual([]);
  const comment = `真实页面人评 ${Date.now()}。依据此原代次工具读取和实际产物记录，尚未据此采用或发布。`;
  await detail.getByRole('combobox', { name: '人工评价评分', exact: true }).selectOption('4'); await detail.getByRole('textbox', { name: '人工评价依据', exact: true }).fill(comment); await detail.getByRole('button', { name: '保存人工评价', exact: true }).click();
  await expect(detail.locator('.ct-human-review').filter({ hasText: comment })).toBeVisible(); expect(writes).toEqual([`${API}/evaluations`]);
  const evaluations = await get(context.request, `/developer/creative-team/evaluations?projectId=${f.projectId}&branchId=${f.branchId}`); expect(evaluations.evaluations.some((row: { comment: string; runId: string }) => row.comment === comment && row.runId === f.versions[0].runId)).toBe(true);
  await center(page).getByRole('button', { name: '版本比较', exact: true }).click(); await center(page).getByRole('textbox', { name: '原工程 ID', exact: true }).fill(f.projectId); await center(page).getByRole('textbox', { name: '原分支 ID', exact: true }).fill(f.branchId);
  await center(page).getByRole('combobox', { name: '左侧修订', exact: true }).selectOption(String(f.versions[0].ref.revision)); await center(page).getByRole('combobox', { name: '右侧修订', exact: true }).selectOption(String(f.versions[1].ref.revision)); await center(page).getByRole('button', { name: '比较两份固定修订', exact: true }).click();
  await expect(center(page).getByRole('region', { name: '配置版本比较' })).toContainText('不能作因果质量结论'); await expect(center(page).locator('.ct-difference')).not.toHaveCount(0);
  await expect(center(page).getByRole('region', { name: '配置版本比较' })).toContainText(f.versions[0].promptMarker); await expect(center(page).getByRole('region', { name: '配置版本比较' })).toContainText(f.versions[1].promptMarker);
  for (const width of [390, 320]) { await page.setViewportSize({ width, height: 850 }); await ensureContained(page); await page.screenshot({ path: test.info().outputPath(`team-comparison-${width}.png`), fullPage: true }); }
  expect(writes).toEqual([`${API}/evaluations`]); expect(await runIds(context.request, f)).toEqual(baselineRuns); expect(errors).toEqual([]);
});
