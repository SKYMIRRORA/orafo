import { expect, type Page } from '@playwright/test';
import { createHash } from 'node:crypto';
import { ids, prepare } from './help-test-fixtures';
import { canonicalImageBatchJSON, type ImageBatchRequest, type ImageBatchReceipt } from '../web/lib/orafo/runtime-image-batch';
import type { RunRow } from '../web/lib/orafo/runtime';
import type { CacheScope } from '../web/lib/orafo/cache/scope';
import { BROWSER_OPERATION_SLOTS_DATABASE } from '../web/lib/orafo/browser-operation-slots';

export async function primaryBatchRecords(page: Page) {
  return page.evaluate(database => new Promise<Record<string, string>>((resolve, reject) => {
    const opening = indexedDB.open(database, 1); opening.onerror = () => reject(opening.error);
    opening.onsuccess = () => {
      const db = opening.result, tx = db.transaction('slots', 'readonly'), store = tx.objectStore('slots'), keys = store.getAllKeys(), rows = store.getAll();
      tx.oncomplete = () => { const result: Record<string, string> = {}; keys.result.forEach((key, i) => { if (String(key).startsWith('orafo:image-batch:v1:') && typeof rows.result[i]?.raw === 'string') result[String(key)] = rows.result[i].raw; }); db.close(); resolve(result); };
      tx.onerror = tx.onabort = () => { db.close(); reject(tx.error); };
    };
  }), BROWSER_OPERATION_SLOTS_DATABASE);
}
export async function seedPrimaryBatch(page: Page, key: string, raw: string) {
  key = key.replace(/:idb-projection:v1$/, '');
  await page.evaluate(({ database, key, raw }) => new Promise<void>((resolve, reject) => {
    const opening = indexedDB.open(database, 1); opening.onerror = () => reject(opening.error);
    opening.onsuccess = () => { const db = opening.result, tx = db.transaction('slots', 'readwrite'); tx.objectStore('slots').put({ version: 1, raw }, key); tx.oncomplete = () => { db.close(); resolve(); }; tx.onerror = tx.onabort = () => { db.close(); reject(tx.error); }; };
  }), { database: BROWSER_OPERATION_SLOTS_DATABASE, key, raw });
}

type Gate = { started: Promise<void>; signal: () => void; wait: Promise<void>; release: () => void };
const held = (): Gate => { let signal!: () => void, release!: () => void; return { started: new Promise<void>(resolve => { signal = resolve; }), get signal() { return signal; }, wait: new Promise<void>(resolve => { release = resolve; }), get release() { return release; } }; };
export type ImageBatchServer = { batches: ImageBatchRequest[]; singles: unknown[]; runs: RunRow[]; receipts: Map<string, ImageBatchReceipt>; owners: Map<string, string>; reads: string[]; loseACK: boolean; reject: boolean; receiptStatus: number; hold: Gate | null; postHold: Gate | null };
export const batchServer = (): ImageBatchServer => ({ batches: [], singles: [], runs: [], receipts: new Map(), owners: new Map(), reads: [], loseACK: false, reject: false, receiptStatus: 200, hold: null, postHold: null });
export const savedImageInput = '批次核对后继续原来的未发送创作要求。';
export async function imageBatchFixture(page: Page, server = batchServer(), count = 2) {
  await page.addInitScript(count => localStorage.setItem('orafo:count', String(count)), count);
  const f = await prepare(page, { project: true, savedDraft: savedImageInput });
  let realm = 'original', currentSession = f.session;
  let cacheOverrides: Partial<CacheScope> = {};
  const quote = (calls: number) => ({ version: 'api-cost-2026-10-19', credits: calls * 25, estimate: false, lines: [{ sku: 'image.01', model: 'image-01', calls, perCall: 25, credits: calls * 25 }] });
  const row = (item: ImageBatchRequest['items'][number]): RunRow => ({ id: item.id, state: 'queued', planRevision: 1, goal: item.goal, modality: 'image', size: item.size, scope: { projectId: item.projectId, branchId: item.branchId, objectIds: [item.targetObjectId] }, referenceAssetIds: item.referenceAssetIds ?? [], ...(item.referenceFence ? { referenceFence: item.referenceFence } : {}), ...(item.imageCapabilityId ? { imageCapabilityId: item.imageCapabilityId } : {}), ...(item.imageProvider ? { imageProvider: item.imageProvider } : {}), result: null, createdAt: '2026-10-25T00:00:00Z', updatedAt: '2026-10-25T00:00:00Z' });
  await page.route('**/api/v1/cache/**', route => {
    const req = route.request(), url = new URL(req.url());
    if (req.method() !== 'GET') { f.ledger.unhandled.push(req.method() + ' ' + url.pathname); return route.abort('blockedbyclient'); }
    const scope = { schemaVersion: 1, authorityId: 'df417fb5-0d37-482d-851f-991adbf98511', dataEpoch: '1', accessEpoch: '1', workspaceId: currentSession.workspace.id, actorId: currentSession.user.id, serverTime: '2026-10-25T00:00:00Z', ...cacheOverrides };
    f.ledger.reads.push(url.pathname);
    if (url.pathname === '/api/v1/cache/bootstrap') return route.fulfill({ json: scope });
    if (url.pathname !== '/api/v1/cache/drafts') { f.ledger.unhandled.push(req.method() + ' ' + url.pathname); return route.abort('blockedbyclient'); }
    const target = Object.fromEntries(['kind', 'projectId', 'branchId', 'targetObjectId', 'threadId'].flatMap(key => url.searchParams.has(key) ? [[key, url.searchParams.get(key)]] : []));
    return route.fulfill({ json: { draft: { ...scope, id: 'cf417fb5-0d37-482d-851f-991adbf98511', deviceId: 'af417fb5-0d37-482d-851f-991adbf98511', revision: '1', scope: target, text: savedImageInput, classification: 'user_input', sourceRefs: [], updatedAt: scope.serverTime } } });
  });
  await page.route('**/api/v1/runtime/capabilities', route => route.fulfill({ json: { capabilities: [{ id: 'image.generate', modality: 'image', model: 'image-01', available: true }, { id: 'image.multireference', modality: 'image', model: 'image-01-live', available: true }] } }));
  await page.route('**/api/v1/billing/quote', route => { const body = route.request().postDataJSON(); return route.fulfill({ json: quote(body.items.reduce((sum: number, item: { calls: number }) => sum + item.calls, 0)) }); });
  await page.route('**/api/v1/runtime/runs**', route => {
    const req = route.request(), url = new URL(req.url());
    const owner = `${realm}:${req.headers()['x-orafo-actor-id']}`;
    if (req.method() === 'GET') {
      f.ledger.reads.push(url.pathname);
      const runId = /^\/api\/v1\/runtime\/runs\/([^/]+)$/.exec(url.pathname)?.[1];
      if (runId) { const item = server.runs.find(run => run.id === runId && server.owners.get(run.id) === owner); return route.fulfill({ status: item ? 200 : 404, json: item ?? { code: 'not_found', message: 'No original child' } }); }
      return route.fulfill({ json: { runs: server.runs.filter(run => server.owners.get(run.id) === owner) } });
    }
    if (url.pathname !== '/api/v1/runtime/runs' || req.method() !== 'POST') { f.ledger.unhandled.push(req.method() + ' ' + url.pathname); return route.abort('blockedbyclient'); }
    const body = req.postDataJSON(); server.singles.push(body); f.ledger.writes.push('POST /api/v1/runtime/runs'); const created = row(body); server.runs.push(created); server.owners.set(created.id, owner); return route.fulfill({ status: 201, json: created });
  });
  await page.route('**/api/v1/runtime/image-batches**', async route => {
    const req = route.request(), url = new URL(req.url());
    const owner = `${realm}:${req.headers()['x-orafo-actor-id']}`;
    if (req.method() === 'GET') {
      const batchId = url.pathname.split('/').at(-1)!; expect(url.searchParams.get('projectId')).toBe(ids.project); expect(url.searchParams.get('branchId')).toBe(ids.branch); server.reads.push(batchId); f.ledger.reads.push(url.pathname);
      const original = server.owners.get(batchId) === owner ? server.receipts.get(batchId) : undefined, held = server.hold; server.hold = null;
      if (held) { held.signal(); await held.wait; }
      return route.fulfill({ status: original ? server.receiptStatus : 404, json: original && server.receiptStatus === 200 ? original : { code: 'unavailable', message: 'Original batch not observable' } });
    }
    expect(req.method()).toBe('POST'); expect(url.pathname).toBe('/api/v1/runtime/image-batches');
    const body: ImageBatchRequest = req.postDataJSON(); server.batches.push(body); f.ledger.writes.push('POST /api/v1/runtime/image-batches');
    expect(body.items.length).toBeGreaterThanOrEqual(2); expect(body.items.length).toBeLessThanOrEqual(4); expect(body.expectedQuote).toEqual(quote(body.items.length));
    const receipt: ImageBatchReceipt = { schemaVersion: 1, batchId: body.batchId, requestDigest: createHash('sha256').update(canonicalImageBatchJSON(body)).digest('hex'), state: server.reject ? 'rejected' : 'accepted', request: body, quote: body.expectedQuote, children: server.reject ? [] : body.items.map((item, ordinal) => ({ ordinal, runId: item.id, operationId: `${item.id}-step-0001` })), ...(server.reject ? { code: 'insufficient_credits', message: '整批余额不足' } : {}) };
    server.receipts.set(body.batchId, receipt); server.owners.set(body.batchId, owner); if (!server.reject) { server.runs.push(...body.items.map(row)); body.items.forEach(item => server.owners.set(item.id, owner)); }
    const held = server.postHold; server.postHold = null; if (held) { held.signal(); await held.wait; }
    if (server.loseACK) { server.loseACK = false; return route.abort('failed'); }
    return route.fulfill({ status: 202, json: receipt });
  });
  await page.reload();
  await expect(page.getByRole('textbox', { name: '给创作助手的要求', exact: true })).toHaveValue(savedImageInput);
  return { ...f, server, setSession(next: typeof currentSession) { currentSession = next; f.setSession(next); }, setRealm(next: string, overrides: Partial<CacheScope> = {}) { realm = next; cacheOverrides = overrides; }, holdReceipt() { const gate = held(); server.hold = gate; return gate; }, holdPostReceipt() { const gate = held(); server.postHold = gate; return gate; } };
}
export async function generateOriginalCard(page: Page, title: string, server?: ImageBatchServer) {
  await page.getByRole('tab', { name: '工作流', exact: true }).click();
  await page.keyboard.press('Control+f'); const finder = page.getByRole('dialog', { name: '查找画布节点', exact: true }); await finder.getByRole('textbox', { name: '节点名称或描述', exact: true }).fill(title); await finder.getByRole('option').first().click();
  await page.locator(`[data-node="${ids.char1}"]`).focus(); await page.keyboard.press('Shift+F10'); await page.getByRole('menuitem', { name: '生成', exact: true }).click();
  const confirm = page.getByRole('alertdialog', { name: '确认生成数量', exact: true });
  await expect.poll(async () => await confirm.isVisible() || !!server && server.batches.length + server.singles.length > 0 || await page.getByRole('complementary', { name: '原图片批次', exact: true }).isVisible() || await page.getByText(/无法安全协调多个标签页|原图片批次未能安全保存|普通单卡整批准入只支持|当前账号、数据服务或页面已变化|当前浏览器无法持久核对原操作|本节点有原图片任务待核对/).count() > 0 || await page.evaluate(() => Boolean((window as unknown as { __imageBatchDigestWaiting?: boolean }).__imageBatchDigestWaiting))).toBe(true);
  if (await confirm.isVisible()) { await expect(confirm.getByRole('button', { name: '开始生成', exact: true })).toBeEnabled(); await confirm.getByRole('button', { name: '开始生成', exact: true }).click(); }
}
