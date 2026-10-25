import { expect, test, type Page, type Route } from '@playwright/test';
import { prepare, recordLedger } from './help-test-fixtures';
import type { AssetVerificationObservation, ConsoleObservationData } from '../web/lib/orafo/console-observations';

const consolePage = (page: Page) => page.locator('.platform-console');
const observations = (page: Page) => page.getByRole('region', { name: '持久运行观测', exact: true });
const sampleTime = '2026-10-25T12:00:00.000Z';
const longOperation = `original-operation-${'abcdef0123456789'.repeat(12)}-step-0001`;
function data(actor = 'A', ageSeconds = 10): ConsoleObservationData {
  const at = new Date(Date.parse(sampleTime) - ageSeconds * 1000).toISOString();
  return {
    coverage: 'bounded_sample', serverObservedAt: sampleTime, heartbeatStaleSeconds: 60, runLimit: 100, attemptLimit: 1000, backupStatus: 'uncollected',
    runs: [{ runId: `original-run-${actor}`, state: 'waiting_external', createdAt: '2026-10-25T11:59:00Z', firstRunningAt: '2026-10-25T11:59:05Z', queueWaitMillis: 5000, queueKind: 'first_running_event', attempts: [{ operationId: `${actor}-${longOperation}`, step: 1, status: 'unknown_outcome', recordedAt: '2026-10-25T11:59:05Z', updatedAt: '2026-10-25T11:59:06Z', feeStatus: 'held', reservedCredits: '9007199254740993', settledCredits: null, priceVersion: 'frozen-20261025', sku: 'original-sku' }] }, { runId: `old-no-event-${actor}`, state: 'running', createdAt: '2026-10-25T11:58:00Z', firstRunningAt: null, queueWaitMillis: null, queueKind: 'unknown', attempts: [] }],
    workers: [
      { instanceId: `fresh-boot-${actor}`, kind: 'general', queues: ['orafo-creative'], state: 'ready', startedAt: '2026-10-25T11:00:00Z', lastObservedAt: at, freshness: 'fresh' },
      { instanceId: `stale-boot-${actor}`, kind: 'general', queues: ['orafo-creative'], state: 'ready', startedAt: '2026-10-25T11:00:00Z', lastObservedAt: '2026-10-25T11:58:00Z', freshness: 'stale' },
      { instanceId: `future-boot-${actor}`, kind: 'general', queues: ['orafo-creative'], state: 'ready', startedAt: '2026-10-25T11:00:00Z', lastObservedAt: '2026-10-25T12:05:00Z', freshness: 'unknown' },
    ],
  };
}

async function fixture(page: Page) {
  const f = await prepare(page, { developer: true, savedDraft: '' });
  await page.route('**/health/*', async route => {
    const req = route.request(), path = new URL(req.url()).pathname;
    if (req.method() !== 'GET') { f.ledger.writes.push(`${req.method()} ${path}`); return route.abort('blockedbyclient'); }
    f.ledger.reads.push(path);
    const replies: Record<string, unknown> = { '/health/live': { status: 'alive' }, '/health/ready': { status: 'ready', database: 'postgresql' }, '/health/version': { release: '0.4.0', commit: '123456789abc', dirty: true, migrationHead: '133_console_observations.sql', migration: 'available', commandSchema: 1, apiPrefix: '/api/v1', priceCatalog: 'fixture-only', display: '0.4.0.fixture' } };
    if (!Object.hasOwn(replies, path)) { f.ledger.unhandled.push(path); return route.abort('blockedbyclient'); }
    return route.fulfill({ json: replies[path] });
  });
  let reply: (route: Route) => Promise<void> = route => route.fulfill({ json: data() });
  const observationReads: { actor: string | undefined }[] = [];
  await page.route('**/api/v1/developer/console/observations', async route => {
    expect(route.request().method()).toBe('GET');
    f.ledger.reads.push('/api/v1/developer/console/observations');
    observationReads.push({ actor: route.request().headers()['x-orafo-actor-id'] });
    await reply(route);
  });
  return { ...f, observationReads, setReply(next: typeof reply) { reply = next; }, async open() { await page.evaluate(() => { location.hash = '#developer/console'; }); await expect(consolePage(page).getByRole('heading', { name: '参数台', exact: true })).toBeVisible(); } };
}

test.afterEach(recordLedger);

function assetReceipt(workspaceId: string, state: AssetVerificationObservation['state'] = 'verified', id = 'aa417fb5-0d37-482d-851f-991adbf98511'): AssetVerificationObservation {
  return { receiptId: id, authorityId: 'df417fb5-0d37-482d-851f-991adbf98511', dataEpoch: '1', workspaceId, kind: 'provided_index_local_bytes', coverage: 'provided_index', state, recordCount: 2, objectCount: 1, totalBytes: '25', startedAt: '2026-10-25T11:00:00Z', finishedAt: state === 'pending' ? null : '2026-10-25T11:00:01Z', errorCode: state === 'failed' ? 'HASH_MISMATCH' : null };
}

test('ordinary App renders only scoped provided-index evidence at three widths and keeps full backup unknown', async ({ page }, info) => {
  const f = await fixture(page);
  f.setReply(route => route.fulfill({ json: { ...data(), assetVerifications: [assetReceipt(f.session.workspace.id), assetReceipt(f.session.workspace.id, 'pending', 'bb417fb5-0d37-482d-851f-991adbf98511'), { ...assetReceipt(f.session.workspace.id, 'failed', 'cc417fb5-0d37-482d-851f-991adbf98511'), path: 'PRIVATE_LOCAL_PATH', name: 'PRIVATE_FILENAME' }] } }));
  await f.open();
  await expect(observations(page)).toContainText('已核验所提供清单的本地素材字节');
  await expect(observations(page)).toContainText('原核验未结束，结果未知');
  await expect(observations(page)).toContainText('字节摘要不符');
  await expect(observations(page)).toContainText('不证明全库、全资产覆盖或可恢复');
  await expect(observations(page)).toContainText('备份时点未知');
  await expect(observations(page)).not.toContainText('PRIVATE_');
  await expect(observations(page).getByRole('button', { name: /备份|恢复|核验/ })).toHaveCount(0);
  for (const width of [1280, 390, 320]) { await page.setViewportSize({ width, height: 720 }); await observations(page).getByRole('heading', { name: '素材清单核验', exact: true }).scrollIntoViewIfNeeded(); await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true); await page.screenshot({ path: info.outputPath(`asset-verification-${width}.png`) }); }
  f.setReply(route => route.fulfill({ json: { ...data(), assetVerifications: [{ ...assetReceipt(f.session.workspace.id), dataEpoch: '2' }] } }));
  await consolePage(page).getByRole('button', { name: '刷新', exact: true }).click();
  await expect(consolePage(page)).toContainText('观测尚不可读');
  await expect(consolePage(page)).not.toContainText('aa417fb5-0d37-482d-851f-991adbf98511');
  expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.writes).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

test('late A receipt never becomes B evidence after an ordinary App account switch', async ({ page }) => {
  const f = await fixture(page); let started!: () => void, release!: () => void;
  const received = new Promise<void>(resolve => { started = resolve; }); const held = new Promise<void>(resolve => { release = resolve; }); let delayed = false;
  const b = { ...f.session, user: { ...f.session.user, id: 'db417fb5-0d37-482d-851f-991adbf98511' }, workspace: { ...f.session.workspace, id: 'dc5a394e-780c-4c2a-b8c1-c96ddf2b9459', name: 'B回执工作室' }, csrfToken: 'B-receipt-fixture-only' };
  f.setReply(async route => {
    if (route.request().headers()['x-orafo-actor-id'] === f.session.user.id && !delayed) { delayed = true; started(); await held; await route.fulfill({ json: { ...data('A-LATE'), assetVerifications: [assetReceipt(f.session.workspace.id)] } }); return; }
    await route.fulfill({ json: { ...data('B'), assetVerifications: [assetReceipt(b.workspace.id, 'verified', 'dd417fb5-0d37-482d-851f-991adbf98511')] } });
  });
  await f.open(); await received; f.setSession(b);
  await page.evaluate(() => window.dispatchEvent(new StorageEvent('storage', { key: 'orafo:session-change:v1', newValue: JSON.stringify({ version: 1, source: 'receipt-other-tab', nonce: crypto.randomUUID() }) })));
  await expect(page.getByRole('button', { name: '设置', exact: true })).toContainText('B回执工作室'); await f.open();
  await expect(observations(page)).toContainText('dd417fb5-0d37-482d-851f-991adbf98511'); release(); await page.waitForLoadState('networkidle');
  await expect(observations(page)).not.toContainText('aa417fb5-0d37-482d-851f-991adbf98511'); await expect(observations(page)).not.toContainText('A-LATE');
  expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.writes).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

test('ordinary developer console shows original observations across 1280 390 and 320 without overflow', async ({ page }, info) => {
  const f = await fixture(page); await f.open();
  await expect(observations(page)).toContainText('服务器采样：2026-10-25T12:00:00.000Z');
  const first = observations(page).locator('details').first();
  await first.locator('summary').click();
  await expect(first).toContainText('9007199254740993');
  await expect(first).toContainText(`A-${longOperation}`);
  await expect(first).toContainText('unknown_outcome');
  await expect(first).toContainText('保留冻结');
  await expect(first).toContainText('原结算 未记录');
  await expect(observations(page)).toContainText('首次运行事件前等待 5.0 秒');
  await expect(observations(page)).toContainText('首次排队等待未知');
  await expect(observations(page)).toContainText('采样已过期，当前状态未知');
  await expect(observations(page)).toContainText('采样时间未知');
  await expect(observations(page)).toContainText('不代表全量记录或费用总额');
  for (const width of [1280, 390, 320]) {
    await page.setViewportSize({ width, height: width === 1280 ? 900 : 568 });
    await first.scrollIntoViewIfNeeded();
    await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
    await expect.poll(() => first.evaluate(element => element.scrollWidth <= element.clientWidth + 1)).toBe(true);
    await page.screenshot({ path: info.outputPath(`observations-${width}.png`) });
  }
  expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.writes).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

test('failed refresh replaces previous successful observations with unknown after the explicit GET retry', async ({ page }) => {
  const f = await fixture(page); await f.open();
  await expect(observations(page)).toContainText('original-run-A');
  const before = f.observationReads.length;
  f.setReply(route => route.fulfill({ status: 503, json: { code: 'dependency_unavailable', message: 'fixture observation source unavailable' } }));
  await consolePage(page).getByRole('button', { name: '刷新', exact: true }).click();
  await expect(consolePage(page)).toContainText('观测尚不可读');
  await expect(consolePage(page)).not.toContainText('original-run-A');
  expect(f.observationReads.length - before).toBe(2);
  expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.writes).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

test('refreshing an old successful frame cannot renew its heartbeat freshness', async ({ page }) => {
  await page.clock.install({ time: new Date(sampleTime) });
  const f = await fixture(page); f.setReply(route => route.fulfill({ json: data('A', 55) })); await f.open();
  const fresh = () => observations(page).locator('li').filter({ has: page.locator('code', { hasText: 'fresh-boot-A' }) });
  await expect(fresh()).toContainText('有效窗内');
  await page.clock.fastForward(10_000);
  await expect(fresh()).toContainText('采样已过期');
  await consolePage(page).getByRole('button', { name: '刷新', exact: true }).click();
  await page.waitForLoadState('networkidle');
  await expect(observations(page)).toContainText('original-run-A');
  // Do not accidentally wait until a wrongly renewed fresh window expires.
  await expect(fresh()).toContainText('采样已过期', { timeout: 750 });
  expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.writes).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

test('a late A observation response cannot enter B after a real session notice and fresh account read', async ({ page }) => {
  const f = await fixture(page);
  let release!: () => void, started!: () => void, delivered!: () => void;
  const held = new Promise<void>(resolve => { release = resolve; });
  const received = new Promise<void>(resolve => { started = resolve; });
  const completed = new Promise<void>(resolve => { delivered = resolve; });
  let delayed = false;
  const b = { ...f.session, user: { ...f.session.user, id: 'bb417fb5-0d37-482d-851f-991adbf98511', name: 'B参数台隔离账号' }, workspace: { ...f.session.workspace, id: 'bc5a394e-780c-4c2a-b8c1-c96ddf2b9459', name: 'B独立工作室' }, csrfToken: 'console-B-fixture-only' };
  f.setReply(async route => {
    const actor = route.request().headers()['x-orafo-actor-id'];
    if (actor === f.session.user.id && !delayed) { delayed = true; started(); await held; try { await route.fulfill({ json: data('A-LATE') }); } finally { delivered(); } return; }
    expect(actor).toBe(b.user.id); return route.fulfill({ json: data('B') });
  });
  await f.open(); await received;
  f.setSession(b);
  await page.evaluate(() => window.dispatchEvent(new StorageEvent('storage', { key: 'orafo:session-change:v1', newValue: JSON.stringify({ version: 1, source: 'separate-account-test-tab', nonce: crypto.randomUUID() }) })));
  await expect(page.getByRole('button', { name: '设置', exact: true })).toContainText('B独立工作室');
  await f.open(); // Account switches intentionally return home; reopen without reloading the document.
  await expect(observations(page)).toContainText('original-run-B');
  release();
  await completed;
  await page.waitForLoadState('networkidle');
  await expect.poll(() => f.observationReads.some(read => read.actor === b.user.id)).toBe(true);
  await expect(observations(page)).not.toContainText('A-LATE');
  await expect(observations(page)).toContainText('original-run-B');
  expect(await page.evaluate(() => (window as Window & { __helpEntryPageIdentity: string }).__helpEntryPageIdentity)).toBe(f.identity);
  expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.writes).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

test('a completed A observation cannot resume the aggregate loader with new B account reads', async ({ page }) => {
  const f = await fixture(page);
  let release!: () => void, started!: () => void, observed!: () => void, delivered!: () => void;
  const held = new Promise<void>(resolve => { release = resolve; });
  const received = new Promise<void>(resolve => { started = resolve; });
  const observationDone = new Promise<void>(resolve => { observed = resolve; });
  const released = new Promise<void>(resolve => { delivered = resolve; });
  const audits: string[] = [];
  let delayed = false;
  const b = { ...f.session, user: { ...f.session.user, id: 'cb417fb5-0d37-482d-851f-991adbf98511', name: 'B已验证账号' }, workspace: { ...f.session.workspace, id: 'cc5a394e-780c-4c2a-b8c1-c96ddf2b9459', name: 'B聚合隔离工作室' }, csrfToken: 'console-B-completed-fixture' };
  f.setReply(async route => {
    const actor = route.request().headers()['x-orafo-actor-id'];
    await route.fulfill({ json: data(actor === f.session.user.id ? 'A-COMPLETED' : 'B') });
    if (actor === f.session.user.id) observed();
  });
  await page.route('**/health/version', async route => {
    if (!delayed) { delayed = true; started(); await held; try { await route.fallback(); } finally { delivered(); } return; }
    await route.fallback();
  });
  await page.route('**/api/v1/workspace/audit', async route => { audits.push(route.request().headers()['x-orafo-actor-id']); await route.fallback(); });
  await f.open(); await received; await observationDone;
  f.setSession(b);
  await page.evaluate(() => window.dispatchEvent(new StorageEvent('storage', { key: 'orafo:session-change:v1', newValue: JSON.stringify({ version: 1, source: 'separate-verified-account', nonce: crypto.randomUUID() }) })));
  await expect(page.getByRole('button', { name: '设置', exact: true })).toContainText('B聚合隔离工作室');
  await f.open(); await expect(observations(page)).toContainText('original-run-B');
  expect(audits).toEqual([b.user.id]);
  release(); await released; await page.waitForLoadState('networkidle');
  // The old A load must stop at its original epoch; it cannot begin B reads
  // merely because all its earlier individual HTTP requests already completed.
  expect(audits).toEqual([b.user.id]);
  await expect(observations(page)).not.toContainText('A-COMPLETED');
  expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.writes).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});
