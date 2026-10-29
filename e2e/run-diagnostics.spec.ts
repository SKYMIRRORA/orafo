import { readFileSync } from 'node:fs';
import { expect, test, type Page } from '@playwright/test';
import { prepare, recordLedger, ids } from './help-test-fixtures';
import type { RunDiagnostics } from '../web/lib/orafo/run-diagnostics';

// Explicit synthetic current-Go DTO, never a claim of real Go/PG execution.
// The independent Go reflection/HTTP tests cover actual serialization and access.
const time = '2026-10-28T14:00:00Z';
const operation = `${ids.run}-step-0001`;
type Prepared = Awaited<ReturnType<typeof prepare>>;
const panel = (page: Page) => page.getByRole('region', { name: '原运行参数与费用明细', exact: true });
const preview = (page: Page) => page.getByRole('complementary', { name: '参数执行预览', exact: true });
const readButton = (page: Page) => panel(page).getByRole('button', { name: '读取原运行明细', exact: true });

function diagnostic(prepared: Prepared): RunDiagnostics {
  return {
    schemaVersion: 1,
    identity: { workspaceId: prepared.session.workspace.id, actorId: prepared.session.user.id, projectId: ids.project, branchId: ids.branch, runId: ids.run },
    run: { revision: 8, state: 'waiting_external', modality: 'image', createdAt: time }, updatedAt: time, sourceAvailable: true,
    parameters: [{ key: 'size', value: 'original-run-size', source: 'run_snapshot' }, { key: 'budget.maxSteps', value: '4', source: 'run_snapshot' }],
    attempts: [
      { operationId: operation, step: 1, status: 'unknown_outcome', createdAt: time, updatedAt: time, providerModel: 'original-provider-model', providerAdapter: 'original-adapter', dispatchState: 'submitted', failureCode: 'PROVIDER_OUTCOME_UNKNOWN', certainty: 'unknown', parameters: [{ key: 'size', value: 'frozen-attempt-size', source: 'attempt_request' }], fee: { priceVersion: 'original-price-v7', sku: 'original-image-sku', reservedCredits: '10', status: 'held', createdAt: time, updatedAt: time } },
      { operationId: `${ids.run}-step-0002`, step: 2, status: 'accepted_pending', createdAt: time, updatedAt: time, parameters: [], fee: { priceVersion: 'int64-original-v1', sku: 'int64-reservation', reservedCredits: '9007199254740993', status: 'held', createdAt: time, updatedAt: time } },
      { operationId: `${ids.run}-step-0003`, step: 3, status: 'prepared', createdAt: time, updatedAt: time, parameters: [] },
    ],
    events: [{ seq: 1, type: 'run.accepted', occurredAt: time }, { seq: 2, type: 'attempt.intent_saved', occurredAt: time, operationId: operation }, { seq: 3, type: 'attempt.unknown_outcome', occurredAt: time, operationId: operation }],
    omissions: ['HTTP逐次发送和响应跨度未独立采集。', '配置层级未分别记录，不从当前配置倒推。', '费用来自原operation账本，不代表供应商账单或用户批准。'],
  };
}

function keysFromGo(source: string, type: string) {
  const body = new RegExp(`type ${type} struct \\{([\\s\\S]*?)\\n\\}`).exec(source)?.[1];
  if (!body) throw new Error(`Current Go DTO ${type} missing`);
  return [...body.matchAll(/json:"([^",]+)(?:,omitempty)?"/g)].map(match => match[1]).sort();
}

test.beforeAll(() => {
  const go = readFileSync(new URL('../backend/internal/harness/run_diagnostics.go', import.meta.url), 'utf8');
  const openapi = readFileSync(new URL('../backend/internal/httpapi/run_diagnostics_openapi.go', import.meta.url), 'utf8');
  expect(openapi).toContain('reflect.TypeOf(harness.RunDiagnosticsV1{})');
  expect(keysFromGo(go, 'RunDiagnosticsV1')).toEqual(['attempts', 'events', 'identity', 'omissions', 'parameters', 'run', 'schemaVersion', 'sourceAvailable', 'updatedAt']);
  expect(keysFromGo(go, 'DiagnosticParameter')).toEqual(['key', 'source', 'value']);
  expect(keysFromGo(go, 'DiagnosticAttempt')).toEqual(['certainty', 'createdAt', 'dispatchState', 'failureCode', 'fee', 'operationId', 'parameters', 'providerAdapter', 'providerModel', 'status', 'step', 'updatedAt']);
  expect(keysFromGo(go, 'DiagnosticFee')).toEqual(['createdAt', 'priceVersion', 'releasedCredits', 'reservedCredits', 'settledCredits', 'sku', 'status', 'updatedAt']);
  expect(keysFromGo(go, 'DiagnosticEvent')).toEqual(['occurredAt', 'operationId', 'seq', 'type']);
});
test.afterEach(recordLedger);

async function setup(page: Page) {
  const prepared = await prepare(page, { developer: true, role: 'editor', listedProject: true });
  const value = diagnostic(prepared), original = JSON.stringify(value), calls: { method: string; path: string; workspace: string | undefined; actor: string | undefined }[] = [];
  let reply: unknown = structuredClone(value), refusal = 0, authDenied = false;
  let pending: { started: () => void; wait: Promise<void>; finish: () => void } | null = null;
  const rawRun = {
    id: ids.run, revision: 8, scope: { workspaceId: value.identity.workspaceId, actorId: value.identity.actorId, projectId: ids.project, branchId: ids.branch, objectIds: [ids.shot1] },
    modality: 'image', state: 'waiting_external', reason: 'PROVIDER_OUTCOME_UNKNOWN: PRIVATE_ERROR_BODY https://private.example.test/failure',
    size: 'original-run-size', budget: { maxSteps: 4, maxImages: 1, maxVideos: 0, maxAudio: 0, maxDurationSeconds: 600 },
    createdAt: time, updatedAt: time, goal: 'PRIVATE_PROMPT_DO_NOT_RENDER', result: { text: 'PRIVATE_RESULT_BODY', artifactRefs: [], endpoint: 'https://private.example.test/provider' },
  };
  await page.route('**/health/**', async route => {
    const request = route.request(), url = new URL(request.url());
    prepared.ledger.reads.push(url.pathname + url.search);
    if (request.method() !== 'GET' || url.search || !['/health/live', '/health/ready', '/health/version'].includes(url.pathname)) { prepared.ledger.unhandled.push(`${request.method()} ${url.pathname}${url.search}`); return route.abort(); }
    return route.fulfill({ json: url.pathname.endsWith('/live') ? { status: 'alive' } : url.pathname.endsWith('/ready') ? { status: 'ready', database: 'postgresql' } : {} });
  });
  await page.route('**/__orafo/frontend-delivery', route => { if (route.request().method() !== 'GET') { prepared.ledger.writes.push(route.request().method() + ' /__orafo/frontend-delivery'); return route.abort(); } prepared.ledger.reads.push('/__orafo/frontend-delivery'); return route.fulfill({ status: 503, json: { code: 'synthetic_receipt_unavailable', message: '本隔离用例不提供构建交付回执' } }); });
  await page.route('**/api/v1/**', async route => {
    const request = route.request(), url = new URL(request.url()), path = url.pathname;
    if (request.method() !== 'GET') { prepared.ledger.writes.push(`${request.method()} ${path}`); return route.abort(); }
    if(path === '/api/v1/auth/login-settings' && request.method() === 'GET' && !url.search) { prepared.ledger.reads.push(path); return route.fulfill({ json: { revision: 1, emailEnabled: false, phoneEnabled: false, updatedAt: time } }); }
    if (path === '/api/v1/auth/session' && authDenied) { prepared.ledger.reads.push(path); return route.fulfill({ status: 401, json: { code: 'unauthorized', message: 'synthetic signed-out browser' } }); }
    if (path === '/api/v1/runtime/runs' && request.method() === 'GET') {
      const keys = [...url.searchParams.keys()];
      prepared.ledger.reads.push(path + url.search);
      if (keys.length !== 2 || url.searchParams.get('projectId') !== ids.project || url.searchParams.get('branchId') !== ids.branch) { prepared.ledger.unhandled.push(path + url.search); return route.abort(); }
      return route.fulfill({ json: { runs: [rawRun] } });
    }
    if (path !== `/api/v1/runtime/runs/${ids.run}/diagnostics`) return route.fallback();
    const headers = request.headers(), record = { method: request.method(), path: path + url.search, workspace: headers['x-orafo-workspace-id'], actor: headers['x-orafo-actor-id'] };
    calls.push(record); prepared.ledger.reads.push(record.path);
    if (record.method !== 'GET' || request.postData() || record.workspace !== value.identity.workspaceId || record.actor !== value.identity.actorId || headers['cache-control'] !== 'no-store' || [...url.searchParams.keys()].length !== 2 || url.searchParams.get('projectId') !== ids.project || url.searchParams.get('branchId') !== ids.branch) { prepared.ledger.unhandled.push(JSON.stringify(record)); return route.abort(); }
    const held = pending; pending = null;
    const frozen = structuredClone(reply), status = refusal;
    if (held) { held.started(); await held.wait; }
    try { await route.fulfill({ status: status || 200, headers: { 'Cache-Control': 'private, no-store' }, json: status ? { code: status === 401 ? 'unauthorized' : 'forbidden', message: 'PRIVATE_ERROR_BODY https://private.example.test/denied' } : frozen }); }
    catch (error) { if (!held) throw error; /* Closed reader may abort its pending native GET. */ }
    finally { held?.finish(); }
  });
  await page.evaluate(() => { location.hash = '#developer/console'; });
  await expect(page.getByRole('tablist', { name: '参数台分区', exact: true })).toBeVisible();
  await page.getByRole('tab', { name: '监控', exact: true }).click();
  await page.locator('.platform-ledger').getByRole('button').filter({ hasText: prepared.snapshot.project.name }).click();
  await page.getByRole('radiogroup', { name: '查看深度', exact: true }).getByRole('button', { name: '开发人员', exact: true }).click();
  await expect(readButton(page)).toBeEnabled();
  return { prepared, value, rawRun, calls, original, reply(next: unknown) { reply = next; }, refuse(status: number) { refusal = status; }, denyAuth() { authDenied = true; }, hold() {
    let started!: () => void, release!: () => void, finish!: () => void;
    const received = new Promise<void>(resolve => { started = resolve; }), wait = new Promise<void>(resolve => { release = resolve; }), finished = new Promise<void>(resolve => { finish = resolve; });
    pending = { started, wait, finish }; return { received, release, finished };
  } };
}

function assertLedger(prepared: Prepared) {
  expect(prepared.ledger.writes).toEqual([]); expect(prepared.ledger.unhandled).toEqual([]); expect(prepared.ledger.pageErrors).toEqual([]); expect(prepared.ledger.externalNavigation).toEqual([]); expect(prepared.ledger.popups).toBe(0);
}
async function privateBodiesHidden(page: Page) {
  const text = await page.locator('body').innerText();
  for (const forbidden of ['PRIVATE_PROMPT_DO_NOT_RENDER', 'PRIVATE_ERROR_BODY', 'PRIVATE_RESULT_BODY', 'https://private.example.test']) expect(text).not.toContain(forbidden);
}

test('explicit original diagnostics preserve snapshots, unknown hold and int64 precision at 1280/390/320 without writes', async ({ page }) => {
  const fixture = await setup(page); expect(fixture.calls).toHaveLength(0);
  await readButton(page).click(); await expect(panel(page)).toContainText('original-run-size · 原 Run 快照'); await expect(panel(page)).toContainText('frozen-attempt-size · 原尝试冻结请求');
  await expect(panel(page)).toContainText('10 点 · original-price-v7 · original-image-sku'); await expect(panel(page)).toContainText('冻结保留，结算未确定；结算 未记录；释放 未记录');
  await expect(panel(page)).toContainText('9007199254740993 点'); await expect(panel(page)).not.toContainText('9007199254740992'); await expect(panel(page)).toContainText('原账本未记录，不按当前价格估算。');
  expect(fixture.calls).toHaveLength(1); expect(JSON.stringify(fixture.value)).toBe(fixture.original);
  for (const width of [1280, 390, 320]) {
    await page.setViewportSize({ width, height: 900 }); await panel(page).scrollIntoViewIfNeeded();
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(1);
    expect(await panel(page).evaluate(element => element.scrollWidth - element.clientWidth)).toBeLessThanOrEqual(1);
    await privateBodiesHidden(page);
  }
  expect(new URL(page.url()).hash).toBe('#developer/console'); assertLedger(fixture.prepared);
});

test('same original Run is explicitly refreshed to recorded settlement without inventing zero or changing its source', async ({ page }) => {
  const fixture = await setup(page); await readButton(page).click(); await expect(panel(page)).toContainText('冻结保留');
  const settled = structuredClone(fixture.value); Object.assign(settled.attempts[0].fee!, { status: 'settled', settledCredits: '3', releasedCredits: '7' }); settled.run.revision = 9;
  fixture.reply(settled); await readButton(page).click(); await expect(panel(page)).toContainText('已结算；结算 3 点；释放 7 点');
  await expect(panel(page)).toContainText('original-price-v7 · original-image-sku'); await expect(panel(page)).toContainText('原账本未记录，不按当前价格估算。');
  expect(fixture.calls).toHaveLength(2); expect(new Set(fixture.calls.map(call => call.path)).size).toBe(1); expect(fixture.rawRun.scope.objectIds).toEqual([ids.shot1]); expect(new URL(page.url()).hash).toBe('#developer/console'); await privateBodiesHidden(page); assertLedger(fixture.prepared);
});

test('closing a pending reader retires late metadata; explicit 403 and 401 reads hide old values without replay', async ({ page }) => {
  const fixture = await setup(page), held = fixture.hold(); await readButton(page).click(); await held.received;
  await page.getByRole('radiogroup', { name: '查看深度', exact: true }).getByRole('button', { name: '管理员', exact: true }).click(); await expect(panel(page)).toHaveCount(0); held.release(); await held.finished;
  await page.getByRole('radiogroup', { name: '查看深度', exact: true }).getByRole('button', { name: '开发人员', exact: true }).click(); await expect(readButton(page)).toBeEnabled(); await expect(panel(page)).not.toContainText('original-price-v7'); expect(fixture.calls).toHaveLength(1);
  await readButton(page).click(); await expect(panel(page)).toContainText('original-price-v7'); fixture.refuse(403); await readButton(page).click(); await expect(panel(page).getByRole('status')).toContainText('已收起明细'); await expect(panel(page)).not.toContainText('original-price-v7');
  fixture.refuse(0); await readButton(page).click(); await expect(panel(page)).toContainText('original-price-v7'); fixture.refuse(401); fixture.denyAuth(); await readButton(page).click();
  await expect(page.getByText('original-price-v7', { exact: false })).toHaveCount(0); expect(fixture.calls).toHaveLength(5); await privateBodiesHidden(page); assertLedger(fixture.prepared);
});

test('private extra fields, foreign identity and duplicate operations are rejected while original console parameters stay usable', async ({ page }) => {
  const fixture = await setup(page);
  const foreign = structuredClone(fixture.value); foreign.identity.actorId = 'fa417fb5-0d37-482d-851f-991adbf98512';
  const repeated = structuredClone(fixture.value); repeated.attempts.push(structuredClone(repeated.attempts[0]));
  for (const invalid of [{ ...fixture.value, prompt: 'PRIVATE_PROMPT_DO_NOT_RENDER', endpoint: 'https://private.example.test/provider' }, foreign, repeated]) {
    fixture.reply(invalid); await readButton(page).click(); await expect(panel(page).getByRole('status')).toContainText('原记录暂未核对'); await expect(panel(page)).not.toContainText('original-price-v7');
    await expect(preview(page).getByRole('button', { name: '查询原任务', exact: true })).toBeEnabled(); await expect(page.getByRole('textbox', { name: '按项目名或运行号筛选', exact: true })).toBeEnabled();
    await expect(preview(page)).toContainText('original-run-size'); await privateBodiesHidden(page);
  }
  expect(fixture.calls).toHaveLength(3); assertLedger(fixture.prepared);
});
