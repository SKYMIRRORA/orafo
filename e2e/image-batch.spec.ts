import { expect, test } from '@playwright/test';
import { ids, recordLedger } from './help-test-fixtures';
import { imageBatchFixture, generateOriginalCard, savedImageInput, batchServer, primaryBatchRecords, seedPrimaryBatch } from './image-batch-fixture';
import { canonicalImageBatchJSON, type ImageBatchReceipt } from '../web/lib/orafo/runtime-image-batch';
import { createHash } from 'node:crypto';
import { readFile } from 'node:fs/promises';
import { buildImageGenerationRequest } from '../web/lib/orafo/runtime';
import { imageRequestJournalKey, type ImageRequestRecord } from '../web/lib/orafo/image-request-journal';
test.afterEach(recordLedger);
const originalBatch = (page: import('@playwright/test').Page) => page.getByRole('complementary', { name: '原图片批次', exact: true });
const records = (page: import('@playwright/test').Page) => page.evaluate(() => Object.fromEntries(Object.keys(localStorage).filter(key => key.startsWith('orafo:image-batch:v1:')).map(key => [key, localStorage.getItem(key)])));

test('single card two images use one whole-batch admission and never child POSTs', async ({ page }) => {
  const f = await imageBatchFixture(page), title = f.snapshot.entities.find(entity => entity.id === ids.char1)!.title;
  await generateOriginalCard(page, title, f.server);
  await expect.poll(() => f.server.batches.length + f.server.singles.length).toBeGreaterThan(0);
  expect(f.server.singles).toHaveLength(0); expect(f.server.batches).toHaveLength(1); expect(f.server.runs).toHaveLength(2);
  await expect(page.getByRole('textbox', { name: '给创作助手的要求', exact: true })).toHaveValue(savedImageInput);
  expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

test('an original single-image unknown blocks a fresh two-image quote without changing its retained pointer', async ({ page }) => {
  const f = await imageBatchFixture(page), owner = { userId: f.session.user.id, workspaceId: f.session.workspace.id, projectId: ids.project, branchId: ids.branch }, originalId = 'a2315298-e069-4abd-bd9b-cb23d52d2c12';
  const body = buildImageGenerationRequest({ id: originalId, projectId: ids.project, branchId: ids.branch, targetObjectId: ids.char1, goal: '原单项图片结果尚未核对，保留这份冻结请求。', size: '864x1152', referenceAssetIds: [], imageCapabilityId: 'image.generate' });
  const record: ImageRequestRecord = { id: originalId, state: 'waiting_external', reason: 'PROVIDER_OUTCOME_UNKNOWN', planRevision: 0, modality: 'image', goal: body.goal, size: body.size, referenceAssetIds: [], imageCapabilityId: body.imageCapabilityId, scope: { projectId: ids.project, branchId: ids.branch, objectIds: [ids.char1] }, imageSubmissionState: 'unknown', imageRequest: body, imageJournalScope: owner, createdAt: '2026-10-25T00:00:00Z', updatedAt: '2026-10-25T00:00:00Z' };
  const key = imageRequestJournalKey(owner), raw = JSON.stringify([record]); await page.evaluate(({ key, raw }) => localStorage.setItem(key, raw), { key, raw }); await page.reload();
  await expect(page.getByRole('textbox', { name: '给创作助手的要求', exact: true })).toHaveValue(savedImageInput);
  await generateOriginalCard(page, f.snapshot.entities.find(entity => entity.id === ids.char1)!.title, f.server);
  expect(f.server.batches).toEqual([]); expect(f.server.singles).toEqual([]); await expect(page.getByText(/本节点有原图片任务待核对/).first()).toBeVisible();
  expect(await page.evaluate(key => localStorage.getItem(key), key)).toBe(raw); expect(await primaryBatchRecords(page)).toEqual({}); await expect(page.getByRole('textbox', { name: '给创作助手的要求', exact: true })).toHaveValue(savedImageInput); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

for (const [width, count] of [[1280, 2], [390, 3], [320, 4]]) test(`whole ${count}-image admission retains exact all-N quote and input at ${width}`, async ({ page }) => {
  await page.setViewportSize({ width, height: 840 }); const f = await imageBatchFixture(page, batchServer(), count);
  await generateOriginalCard(page, f.snapshot.entities.find(entity => entity.id === ids.char1)!.title, f.server);
  await expect.poll(() => f.server.batches.length).toBe(1); await expect.poll(async () => Object.values(await records(page)).some(raw => JSON.parse(raw!).tracked.length === 1)).toBe(true);
  expect(f.server.singles).toEqual([]); expect(f.server.runs).toHaveLength(count); const body = f.server.batches[0]; expect(body.items).toHaveLength(count); expect(body.expectedQuote.lines[0].calls).toBe(count); expect(body.expectedQuote.credits).toBe(count * 25);
  await expect(page.getByRole('textbox', { name: '给创作助手的要求', exact: true })).toHaveValue(savedImageInput);
  expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

test('insufficient whole-batch receipt creates zero runs and preserves the original input', async ({ page }) => {
  const server = batchServer(); server.reject = true; const f = await imageBatchFixture(page, server);
  await generateOriginalCard(page, f.snapshot.entities.find(entity => entity.id === ids.char1)!.title, server);
  await expect(originalBatch(page)).toContainText('本批未提交任何图片任务'); expect(server.batches).toHaveLength(1); expect(server.singles).toHaveLength(0); expect(server.runs).toEqual([]);
  expect(server.receipts.values().next().value?.children).toEqual([]); await expect(page.getByRole('textbox', { name: '给创作助手的要求', exact: true })).toHaveValue(savedImageInput);
  expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

for (const width of [1280, 390, 320]) test(`lost ACK closes and refreshes into original batch GET only at ${width}`, async ({ page }) => {
  await page.setViewportSize({ width, height: 840 }); const server = batchServer(); server.loseACK = true; const f = await imageBatchFixture(page, server);
  await generateOriginalCard(page, f.snapshot.entities.find(entity => entity.id === ids.char1)!.title, server); await expect(originalBatch(page)).toBeVisible(); const batchId = server.batches[0].batchId, children = server.batches[0].items.map(item => item.id);
  const bounds = await originalBatch(page).boundingBox(); expect(bounds!.x).toBeGreaterThanOrEqual(0); expect(bounds!.x + bounds!.width).toBeLessThanOrEqual(width); await page.screenshot({ path: test.info().outputPath(`original-batch-${width}.png`) });
  await page.reload(); await expect(originalBatch(page)).toContainText(batchId); await originalBatch(page).getByRole('button', { name: '查询原批次', exact: true }).click();
  await expect(originalBatch(page)).toHaveCount(0); expect(server.batches).toHaveLength(1); expect(server.singles).toHaveLength(0); expect(server.reads.every(value => value === batchId)).toBe(true);
  const slot = Object.values(await records(page)).map(raw => JSON.parse(raw!))[0]; expect(slot.pending).toBeNull(); expect(slot.tracked[0].children.map((child: { runId: string }) => child.runId)).toEqual(children);
  await expect(page.getByRole('textbox', { name: '给创作助手的要求', exact: true })).toHaveValue(savedImageInput); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

for (const status of [404, 503]) test(`GET${status} preserves exact original pointer and creates no replacement`, async ({ page }) => {
  const server = batchServer(); server.loseACK = true; const f = await imageBatchFixture(page, server);
  await generateOriginalCard(page, f.snapshot.entities.find(entity => entity.id === ids.char1)!.title, server); await expect(originalBatch(page)).toBeVisible(); const original = await records(page); server.receiptStatus = status;
  await originalBatch(page).getByRole('button', { name: '查询原批次', exact: true }).click(); await expect(originalBatch(page).getByRole('button', { name: '查询原批次', exact: true })).toBeEnabled(); expect(await records(page)).toEqual(original);
  await page.reload(); await expect(originalBatch(page)).toContainText(server.batches[0].batchId); expect(server.batches).toHaveLength(1); expect(server.singles).toEqual([]); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

for (const gate of ['IDB-tx-abort', 'no-native-lock', 'no-idb'] as const) test(`${gate} prevents every generation POST and preserves input`, async ({ page }) => {
  const f = await imageBatchFixture(page);
  await page.evaluate(gate => {
    if (gate === 'IDB-tx-abort') { const put = IDBObjectStore.prototype.put; IDBObjectStore.prototype.put = function(value, key) { if (this.transaction.db.name === 'orafo:browser-operation-slots:v1' && String(key).startsWith('orafo:image-batch:v1:')) { this.transaction.abort(); throw new DOMException('quota', 'QuotaExceededError'); } return put.call(this, value, key); }; }
    else if (gate === 'no-idb') { const transaction = IDBDatabase.prototype.transaction; IDBDatabase.prototype.transaction = function(...args: Parameters<IDBDatabase['transaction']>) { if (this.name === 'orafo:browser-operation-slots:v1') throw new DOMException('blocked', 'SecurityError'); return transaction.apply(this, args); }; }
    else Object.defineProperty(navigator, 'locks', { configurable: true, value: undefined });
  }, gate);
  await generateOriginalCard(page, f.snapshot.entities.find(entity => entity.id === ids.char1)!.title, f.server);
  await expect(page.getByText(gate === 'no-native-lock' ? /无法安全协调多个标签页/ : /当前浏览器无法持久核对原操作/).first()).toBeVisible(); expect(f.server.batches).toEqual([]); expect(f.server.singles).toEqual([]); expect(f.server.runs).toEqual([]);
  await expect(page.getByRole('textbox', { name: '给创作助手的要求', exact: true })).toHaveValue(savedImageInput); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});
test('failed localStorage projection still restores complete accepted original IDs from authoritative IDB', async ({ page }) => {
  const f = await imageBatchFixture(page);
  await page.addInitScript(() => { const set = Storage.prototype.setItem; Storage.prototype.setItem = function(key, value) { if (key.startsWith('orafo:image-batch:v1:')) throw new DOMException('projection quota', 'QuotaExceededError'); return set.call(this, key, value); }; });
  await page.reload(); await generateOriginalCard(page, f.snapshot.entities.find(entity => entity.id === ids.char1)!.title, f.server);
  await expect.poll(async () => Object.values(await primaryBatchRecords(page)).some(raw => JSON.parse(raw).tracked.length === 1)).toBe(true);
  const primary = await primaryBatchRecords(page); expect(await records(page)).toEqual({}); await page.reload(); expect(await primaryBatchRecords(page)).toEqual(primary);
  expect(f.server.batches).toHaveLength(1); expect(f.server.singles).toEqual([]); await expect(page.getByRole('textbox', { name: '给创作助手的要求', exact: true })).toHaveValue(savedImageInput); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

test('original GET works without a native gate while its complete pending pointer remains', async ({ page }) => {
  const server = batchServer(); server.loseACK = true; const f = await imageBatchFixture(page, server);
  await generateOriginalCard(page, f.snapshot.entities.find(entity => entity.id === ids.char1)!.title, server); await expect(originalBatch(page)).toBeVisible(); const original = await records(page);
  await page.evaluate(() => Object.defineProperty(navigator, 'locks', { configurable: true, value: undefined })); await originalBatch(page).getByRole('button', { name: '查询原批次', exact: true }).click();
  await expect(originalBatch(page)).toContainText('整批已接受'); expect(await records(page)).toEqual(original); expect(server.batches).toHaveLength(1); expect(server.singles).toEqual([]); expect(server.reads).toContain(server.batches[0].batchId); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

test('count1 retains the original single-image endpoint without creating a batch', async ({ page }) => {
  const f = await imageBatchFixture(page, batchServer(), 1);
  await generateOriginalCard(page, f.snapshot.entities.find(entity => entity.id === ids.char1)!.title, f.server);
  expect(f.server.batches).toEqual([]); expect(f.server.singles).toHaveLength(1); expect(f.server.runs).toHaveLength(1); await expect(page.getByRole('textbox', { name: '给创作助手的要求', exact: true })).toHaveValue(savedImageInput); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

test('two real tabs racing after digest preparation preserve one original whole-batch pointer', async ({ page, context }) => {
  const server = batchServer(); server.loseACK = true; const a = await imageBatchFixture(page, server), second = await context.newPage(), b = await imageBatchFixture(second, server);
  for (const tab of [page, second]) await tab.evaluate(() => {
    const original = crypto.subtle.digest.bind(crypto.subtle); let release!: () => void; const gate = new Promise<void>(resolve => { release = resolve; });
    Object.assign(window, { __releaseImageBatchDigest: release });
    Object.defineProperty(crypto.subtle, 'digest', { configurable: true, value: async (...args: Parameters<SubtleCrypto['digest']>) => {
      const text = new TextDecoder().decode(args[1] as ArrayBuffer), batch = text.includes('"batchId"') && text.includes('"expectedQuote"'); if (batch) { Object.assign(window, { __imageBatchDigestWaiting: true }); await gate; }
      const digest = await original(...args); if (batch) Object.assign(window, { __imageBatchDigestFinished: true }); return digest;
    } });
  });
  // Drive native keyboard menus on one foreground page at a time; both
  // candidates still stop before the same native prepare lock is acquired.
  await page.bringToFront(); await generateOriginalCard(page, a.snapshot.entities.find(entity => entity.id === ids.char1)!.title, server);
  await second.bringToFront(); await generateOriginalCard(second, b.snapshot.entities.find(entity => entity.id === ids.char1)!.title, server);
  for (const tab of [page, second]) await tab.waitForFunction(() => Boolean((window as unknown as { __imageBatchDigestWaiting?: boolean }).__imageBatchDigestWaiting));
  await Promise.all([page, second].map(tab => tab.evaluate(() => (window as unknown as { __releaseImageBatchDigest: () => void }).__releaseImageBatchDigest())));
  try {
    await expect.poll(async () => (await Promise.all([page, second].map(tab => tab.evaluate(() => Boolean((window as unknown as { __imageBatchDigestFinished?: boolean }).__imageBatchDigestFinished))))).every(Boolean)).toBe(true);
    await expect.poll(() => server.batches.length).toBe(1); await expect(originalBatch(page)).toBeVisible(); await expect(originalBatch(second)).toBeVisible();
    await expect.poll(() => page.evaluate(async () => { const state = await navigator.locks.query(); return [...state.held ?? [], ...state.pending ?? []].filter(lock => lock.name?.startsWith('orafo:image-batch:v1:')).length; })).toBe(0);
    expect(server.batches).toHaveLength(1);
  } finally {
    await test.info().attach('real-tab-authoritative-slots', { contentType: 'application/json', body: JSON.stringify({ aPrimary: await primaryBatchRecords(page), bPrimary: await primaryBatchRecords(second), aRecords: await records(page), bRecords: await records(second), requests: server.batches }, null, 2) });
    await recordLedger({ page: second }, test.info(), 'second-tab');
  }
  expect(server.singles).toEqual([]); expect(server.runs).toHaveLength(2); expect(await records(page)).toEqual(await records(second)); const slot = Object.values(await records(page)).map(raw => JSON.parse(raw!))[0]; expect(slot.pending.request.batchId).toBe(server.batches[0].batchId);
  expect(a.ledger.unhandled).toEqual([]); expect(b.ledger.unhandled).toEqual([]); expect(a.ledger.pageErrors).toEqual([]); expect(b.ledger.pageErrors).toEqual([]); await second.close();
});

test('late account A batch GET cannot clear account B or the original A pointer', async ({ page }) => {
  const server = batchServer(); server.loseACK = true; const f = await imageBatchFixture(page, server);
  await generateOriginalCard(page, f.snapshot.entities.find(entity => entity.id === ids.char1)!.title, server); await expect(originalBatch(page)).toBeVisible(); const original = await records(page), batchId = server.batches[0].batchId, gate = f.holdReceipt();
  await originalBatch(page).getByRole('button', { name: '查询原批次', exact: true }).click(); await gate.started;
  const b = { ...f.session, csrfToken: 'B-batch', user: { ...f.session.user, id: 'fa417fb5-0d37-482d-851f-991adbf98512', name: 'B' } }; f.setSession(b);
  await page.evaluate(() => window.dispatchEvent(new StorageEvent('storage', { key: 'orafo:session-change:v1', newValue: JSON.stringify({ version: 1, source: 'batch-account-switch', nonce: crypto.randomUUID() }) })));
  await expect(originalBatch(page)).toHaveCount(0); gate.release(); await expect(page.getByRole('textbox', { name: '给创作助手的要求', exact: true })).toHaveValue(savedImageInput);
  expect(await records(page)).toEqual(original); expect(server.batches).toHaveLength(1); expect(server.singles).toEqual([]); await expect(page.locator('main.free-workspace')).not.toContainText(batchId); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

test('late accepted POST cannot clear the original A pointer after the account changes', async ({ page }) => {
  const f = await imageBatchFixture(page), gate = f.holdPostReceipt();
  await generateOriginalCard(page, f.snapshot.entities.find(entity => entity.id === ids.char1)!.title, f.server); await gate.started;
  const original = await records(page), batchId = f.server.batches[0].batchId;
  f.setSession({ ...f.session, csrfToken: 'B-post', user: { ...f.session.user, id: 'fa417fb5-0d37-482d-851f-991adbf98512', name: 'B' } });
  await page.evaluate(() => window.dispatchEvent(new StorageEvent('storage', { key: 'orafo:session-change:v1', newValue: JSON.stringify({ version: 1, source: 'batch-account-switch-post', nonce: crypto.randomUUID() }) })));
  await expect(originalBatch(page)).toHaveCount(0); gate.release();
  await expect(page.getByRole('textbox', { name: '给创作助手的要求', exact: true })).toHaveValue(savedImageInput); await expect(page.locator('main.free-workspace')).not.toContainText(batchId);
  expect(await records(page)).toEqual(original); expect(f.server.batches).toHaveLength(1); expect(f.server.singles).toEqual([]); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

test('leaving the original project before its POST ACK preserves the complete original batch for GET-only reopen', async ({ page }) => {
  const f = await imageBatchFixture(page), gate = f.holdPostReceipt();
  await generateOriginalCard(page, f.snapshot.entities.find(entity => entity.id === ids.char1)!.title, f.server); await gate.started;
  const original = await primaryBatchRecords(page), batchId = f.server.batches[0].batchId;
  await page.evaluate(() => { location.hash = '#projects'; }); await expect(page.locator('main.free-workspace:visible')).toHaveCount(0); gate.release();
  expect(await primaryBatchRecords(page)).toEqual(original); expect(f.server.batches).toHaveLength(1); expect(f.server.singles).toEqual([]);
  await page.goto(`/#editor/${ids.project}`); await expect(originalBatch(page)).toContainText(batchId); await originalBatch(page).getByRole('button', { name: '查询原批次', exact: true }).click(); await expect(originalBatch(page)).toHaveCount(0);
  expect(f.server.batches).toHaveLength(1); expect(f.server.singles).toEqual([]); await expect(page.getByRole('textbox', { name: '给创作助手的要求', exact: true })).toHaveValue(savedImageInput); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

for (const change of ['authority', 'data', 'access'] as const) test(`verified ${change} change retains but never imports the original realm's frozen body`, async ({ page }) => {
  const server = batchServer(); server.loseACK = true; const f = await imageBatchFixture(page, server);
  await generateOriginalCard(page, f.snapshot.entities.find(entity => entity.id === ids.char1)!.title, server); await expect(originalBatch(page)).toBeVisible(); const original = await records(page), batchId = server.batches[0].batchId;
  f.setRealm(change, change === 'authority' ? { authorityId: 'df417fb5-0d37-482d-851f-991adbf98512' } : change === 'data' ? { dataEpoch: '2' } : { accessEpoch: '2' });
  await page.reload(); await expect(page.getByRole('textbox', { name: '给创作助手的要求', exact: true })).toHaveValue(savedImageInput);
  if (change === 'access') await expect(originalBatch(page)).toContainText('本卡有原图片批次待核对');
  else await expect(originalBatch(page)).toHaveCount(0);
  await expect(page.locator('main.free-workspace')).not.toContainText(batchId); expect(await records(page)).toEqual(original); expect(server.reads).toEqual([]); expect(server.batches).toHaveLength(1); expect(server.singles).toEqual([]); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

test('unverified cache bootstrap prevents all image generation POSTs', async ({ page }) => {
  const f = await imageBatchFixture(page);
  await page.route('**/api/v1/cache/bootstrap', route => route.fulfill({ status: 503, json: { code: 'unavailable', message: '尚未核对数据服务' } }));
  await page.reload(); await expect(page.getByRole('button', { name: '重新核对存档服务', exact: true })).toBeVisible();
  await generateOriginalCard(page, f.snapshot.entities.find(entity => entity.id === ids.char1)!.title, f.server);
  await expect(page.getByText(/当前账号、数据服务或页面已变化/)).toBeVisible(); expect(f.server.batches).toEqual([]); expect(f.server.singles).toEqual([]); expect(await records(page)).toEqual({}); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

for (const width of [1280, 390, 320]) test(`a full confirmed-rejection history exports before explicit safe local retirement and a new batch at ${width}`, async ({ page }) => {
  await page.setViewportSize({ width, height: 840 });
  const server = batchServer(); server.reject = true; const f = await imageBatchFixture(page, server);
  await generateOriginalCard(page, f.snapshot.entities.find(entity => entity.id === ids.char1)!.title, server); await expect(originalBatch(page)).toContainText('本批未提交任何图片任务');
  const source = (server.receipts.values().next().value as ImageBatchReceipt), [key, raw] = Object.entries(await records(page))[0], slot = JSON.parse(raw!);
  slot.tracked = Array.from({ length: 200 }, () => {
    const body = structuredClone(source.request); body.batchId = crypto.randomUUID(); body.items.forEach(item => { item.id = crypto.randomUUID(); });
    const receipt = { ...source, batchId: body.batchId, request: body, requestDigest: createHash('sha256').update(canonicalImageBatchJSON(body)).digest('hex') };
    server.receipts.set(body.batchId, receipt); server.owners.set(body.batchId, server.owners.get(source.batchId)!); return receipt;
  });
  await page.evaluate(({ key, raw }) => localStorage.setItem(key, raw), { key, raw: JSON.stringify(slot) }); await seedPrimaryBatch(page, key, JSON.stringify(slot)); await page.reload();
  await expect(originalBatch(page)).toContainText('本卡已保留200批记录'); const download = page.waitForEvent('download');
  await originalBatch(page).getByRole('button', { name: '下载批次记录（200）', exact: true }).click(); const file = await download, path = await file.path(); expect(path).toBeTruthy();
  const exported = JSON.parse(await readFile(path!, 'utf8')); expect(exported.slot.tracked).toEqual(slot.tracked); expect(exported.slot.pending).toBeNull();
  const clear = originalBatch(page).getByRole('button', { name: '核对并清理已完成的本机跟踪', exact: true }); await expect(clear).toBeDisabled(); await originalBatch(page).getByRole('checkbox', { name: '已保存下载的批次记录', exact: true }).check(); await clear.click();
  await expect(originalBatch(page)).toHaveCount(0); expect(JSON.parse((await records(page))[key]!).tracked).toEqual([]); expect(server.batches).toHaveLength(1); expect(server.singles).toEqual([]); expect(server.reads).toEqual(slot.tracked.map((receipt: ImageBatchReceipt) => receipt.batchId)); expect(server.runs).toEqual([]);
  server.reject = false; await generateOriginalCard(page, f.snapshot.entities.find(entity => entity.id === ids.char1)!.title, server); await expect.poll(() => server.batches.length).toBe(2); expect(server.singles).toEqual([]); expect(server.runs).toHaveLength(2);
  await expect(page.getByRole('textbox', { name: '给创作助手的要求', exact: true })).toHaveValue(savedImageInput); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});
