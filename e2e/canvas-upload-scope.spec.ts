import { expect, test, type Page } from '@playwright/test';
import { writeFile } from 'node:fs/promises';
import { evidence, ids, prepare, recordLedger } from './help-test-fixtures';
import type { Snapshot } from '../web/lib/orafo/types';

type Prepared = Awaited<ReturnType<typeof prepare>>;
type ReadWindow = Window & { canvasReadHeld?: boolean; releaseCanvasRead?: () => void; canvasReadReleased?: boolean };
const projectPath = `/api/v1/projects/${ids.project}`;
const videoAsset = '77777777-7777-4777-8777-7777777777a1';
const videoTake = '66666666-6666-4666-8666-6666666666a1';
const ownedLedgers = new WeakMap<Page, Record<string, unknown>>();
test.afterEach(async ({ page }, info) => {
  await recordLedger({ page }, info);
  const ledger = ownedLedgers.get(page);
  if (ledger) await writeFile(`${evidence}/canvas-owned-${info.testId.replace(/[^a-zA-Z0-9_-]/g, '-')}.json`, JSON.stringify({ title: info.title, status: info.status, boundary: 'Actual production App with exact synthetic HTTP. Accepted project commands/uploads below are separate from the original strict helper zero-write ledger; no backend/provider/fee acceptance.', ...ledger }, null, 2));
});

async function picker(page: Page, file: { name: string; mimeType: string; buffer: Buffer }) {
  await page.getByRole('button', { name: '添加节点', exact: true }).click();
  const selected = page.waitForEvent('filechooser');
  await page.getByRole('menuitem', { name: '上传', exact: true }).click();
  await (await selected).setFiles(file);
}
async function workflow(page: Page) {
  await page.getByRole('tab', { name: '工作流', exact: true }).click();
  await expect(page.getByRole('button', { name: '添加节点', exact: true })).toBeVisible();
}
function clean(f: Prepared) {
  expect(f.ledger.writes).toEqual([]); expect(f.ledger.unhandled).toEqual([]);
  expect(f.ledger.pageErrors).toEqual([]); expect(f.ledger.popups).toBe(0); expect(f.ledger.externalNavigation).toEqual([]);
}
async function heldText(page: Page) {
  await page.evaluate(() => {
    const original = File.prototype.text;
    File.prototype.text = function () {
      const read = original.call(this);
      if (this.name !== 'held-original.txt') return read;
      (window as ReadWindow).canvasReadHeld = true;
      return read.then(text => new Promise<string>(resolve => { (window as ReadWindow).releaseCanvasRead = () => { resolve(text); (window as ReadWindow).canvasReadReleased = true; }; }));
    };
  });
  await picker(page, { name: 'held-original.txt', mimeType: 'text/plain', buffer: Buffer.from('原工程的本机文字，不能写进新范围。') });
  await expect.poll(() => page.evaluate(() => !!(window as ReadWindow).canvasReadHeld)).toBe(true);
}
async function releaseText(page: Page) {
  await page.evaluate(() => { const release = (window as ReadWindow).releaseCanvasRead; if (!release) throw new Error('The native file read is not held'); release(); });
  await expect.poll(() => page.evaluate(() => !!(window as ReadWindow).canvasReadReleased)).toBe(true);
  // Cross a task and a paint after resolving the actual File.text promise.
  await page.evaluate(() => new Promise<void>(resolve => requestAnimationFrame(() => setTimeout(resolve, 0))));
}
async function switchActor(page: Page, f: Prepared) {
  const original = await page.locator('.free-workspace:visible').elementHandle();
  if (!original) throw new Error('The original real Workbench is missing');
  const restoredSession = page.waitForResponse(response => new URL(response.url()).pathname === '/api/v1/auth/session' && response.request().method() === 'GET');
  f.setSession({ ...f.session, user: { ...f.session.user, id: 'bb417fb5-0d37-482d-851f-991adbf98511', name: '上传隔离B' }, csrfToken: 'canvas-upload-B-synthetic-only' });
  await page.evaluate(() => window.dispatchEvent(new StorageEvent('storage', { key: 'orafo:session-change:v1', newValue: JSON.stringify({ version: 1, source: 'owned-canvas-upload-actor-change', nonce: crypto.randomUUID() }) })));
  expect((await (await restoredSession).json()).user.id).toBe('bb417fb5-0d37-482d-851f-991adbf98511');
  await expect.poll(() => original.evaluate(element => element.isConnected)).toBe(false);
  await expect(page.locator('.free-workspace:visible')).toBeVisible();
}

for (const retirement of ['node-ABA', 'project', 'actor'] as const) {
  test(`a held native text read cannot create or save a node after ${retirement} retirement`, async ({ page }) => {
    const f = await prepare(page, { project: true, twoProjects: true });
    await workflow(page); await heldText(page);
    if (retirement === 'node-ABA') {
      const original = await page.locator('[data-node][aria-selected="true"]').first().getAttribute('data-node');
      // These are real canvas selection events, including return to the first node.
      const other = original === ids.story ? ids.shot1 : ids.story;
      await page.locator(`[data-node="${other}"]`).dispatchEvent('pointerdown', { button: 0, pointerId: 1, pointerType: 'mouse', clientX: 600, clientY: 400 });
      await page.locator(`[data-node="${other}"]`).dispatchEvent('pointerup', { button: 0, pointerId: 1, pointerType: 'mouse', clientX: 600, clientY: 400 });
      if (original) {
        await page.locator(`[data-node="${original}"]`).dispatchEvent('pointerdown', { button: 0, pointerId: 1, pointerType: 'mouse', clientX: 600, clientY: 400 });
        await page.locator(`[data-node="${original}"]`).dispatchEvent('pointerup', { button: 0, pointerId: 1, pointerType: 'mouse', clientX: 600, clientY: 400 });
      }
    } else if (retirement === 'project') {
      await page.evaluate(() => { location.hash = '#editor/11111111-1111-4111-8111-111111111112'; });
      await expect(page.locator('.free-workspace:visible')).toBeVisible();
      await expect(page.locator('.free-workspace:visible')).toContainText('另一个只读工程');
    } else await switchActor(page, f);
    await releaseText(page);
    await expect(page.locator('.node-plain').filter({ hasText: '原工程的本机文字' })).toHaveCount(0);
    clean(f);
  });
}

/** A narrow in-memory HTTP server at the original App boundary. Every accepted
 * mutation is listed separately; the shared strict helper continues rejecting
 * all other writes/reads. This is no database/provider or user-data acceptance. */
async function canvasServer(page: Page, f: Prepared, options: { holdReadback?: boolean; holdUpload?: boolean; media?: Buffer; audio?: boolean } = {}) {
  const server: Snapshot = structuredClone(f.snapshot);
  const commands: { type: string; payload: Record<string, unknown> }[] = [], uploads: { target: string; key: string }[] = [], unknown: string[] = [];
  ownedLedgers.set(page, { commands, uploads, unknown, server });
  const created = new Set<string>();
  let release!: () => void, started!: () => void;
  const held = new Promise<void>(resolve => { started = resolve; });
  const gate = new Promise<void>(resolve => { release = resolve; });
  let didHold = false;
  await page.route('**/api/v1/**', async route => {
    const request = route.request(), url = new URL(request.url()), method = request.method(), path = url.pathname;
    const reject = () => { unknown.push(`${method} ${path}${url.search}`); return route.abort('blockedbyclient'); };
    if (path === projectPath && method === 'GET' && !url.search) {
      if (options.holdReadback && created.size && !didHold) { didHold = true; started(); await gate; }
      return route.fulfill({ json: server });
    }
    if (path === `${projectPath}/commands` && method === 'POST' && !url.search) {
      const body = request.postDataJSON() as { type: string; payload: Record<string, unknown>; commandId: string; projectId: string; branchId: string; actor: { id: string } };
      expect(body).toMatchObject({ projectId: ids.project, branchId: ids.branch, actor: { id: f.session.user.id } });
      const { type, payload } = body; commands.push({ type, payload });
      const id = String(payload.id ?? '');
      if (type === 'entity.create' && typeof payload.type === 'string' && !server.entities.some(entity => entity.id === id)) {
        created.add(id);
        server.entities.push({ id, type: payload.type, title: String(payload.title), content: payload.content, properties: payload.properties as Record<string, unknown>, revision: 1 });
        server.boardItems.push({ id: `board-${id}`, entityId: id, x: Number(payload.x), y: Number(payload.y), revision: 1 });
      } else if (type === 'entity.update' && created.has(id)) {
        const entity = server.entities.find(item => item.id === id)!;
        Object.assign(entity, payload); entity.revision++;
      } else if (type === 'relation.create' && created.has(String(payload.targetId)) && server.entities.some(entity => entity.id === payload.sourceId) && ['character_in_shot', 'location_in_shot'].includes(String(payload.type))) {
        const relationId = `relation-${commands.length}`;
        server.relations.push({ id: relationId, sourceId: String(payload.sourceId), targetId: String(payload.targetId), type: String(payload.type), revision: 1 });
        server.project.revision++;
        return route.fulfill({ json: { commandId: body.commandId, projectRevision: server.project.revision, revisions: { [relationId]: 1 } } });
      } else return reject();
      server.project.revision++;
      return route.fulfill({ json: { commandId: body.commandId, projectRevision: server.project.revision, revisions: { [id]: server.entities.find(entity => entity.id === id)!.revision } } });
    }
    if (path === `${projectPath}/assets` && method === 'POST' && !url.search) {
      const raw = request.postDataBuffer()?.toString('utf8') ?? '';
      const target = [...created].find(id => raw.includes(id));
      expect(target).toBeTruthy(); expect(raw).toContain(ids.branch); expect(raw).toContain('name="file"');
      expect(request.headers()['idempotency-key']).toMatch(/^[0-9a-f-]{36}$/);
      uploads.push({ target: target!, key: request.headers()['idempotency-key'] });
      if (options.holdUpload && !didHold) { didHold = true; started(); await gate; }
      const asset = { id: videoAsset, mimeType: options.audio ? 'audio/wav' : 'video/webm', name: options.audio ? 'synthetic.wav' : 'synthetic.webm' };
      const take = { id: videoTake, entityId: target!, assetId: videoAsset, selected: false, revision: 1, createdAt: '2026-10-28T00:00:00Z', provenance: { uploadSessionId: 'synthetic-accepted-upload' } };
      server.assets.push(asset); server.takes.push(take); server.project.revision++;
      return route.fulfill({ json: { asset, take, entityId: target } });
    }
    if (path === `/api/v1/assets/${videoAsset}/file` && method === 'GET' && !url.search && options.media) return route.fulfill({ contentType: options.audio ? 'audio/wav' : 'video/webm', body: options.media });
    if (path === '/api/v1/cache/drafts' && method === 'GET') {
      const target = url.searchParams.get('targetObjectId') ?? '';
      // A real local text node requests its private draft before the 500ms
      // ordinary entity autosave. Permit that exact currently rendered node,
      // never an arbitrary UUID or another actor/project's cache read.
      const local = /^[a-f0-9-]{36}$/.test(target) && !f.snapshot.entities.some(entity => entity.id === target) && await page.locator(`[data-node="${target}"]`).count() === 1;
      if (created.has(target) || local) {
        expect([...url.searchParams.keys()].sort()).toEqual(['authorityId', 'dataEpoch', 'kind', 'projectId', 'branchId', 'targetObjectId'].sort());
        expect(Object.fromEntries(url.searchParams)).toEqual({ authorityId: 'df417fb5-0d37-482d-851f-991adbf98511', dataEpoch: '1', kind: 'node', projectId: ids.project, branchId: ids.branch, targetObjectId: target });
        return route.fulfill({ json: { draft: null } });
      }
    }
    return route.fallback();
  });
  return { server, commands, uploads, unknown, created, held, release: () => release() };
}
async function videoFixture(page: Page) {
  const bytes = await page.evaluate(async () => {
    const canvas = document.createElement('canvas'); canvas.width = 32; canvas.height = 32;
    const context = canvas.getContext('2d')!; context.fillStyle = '#4c8075'; context.fillRect(0, 0, 32, 32);
    const stream = canvas.captureStream(10), parts: BlobPart[] = [];
    const recorder = new MediaRecorder(stream, { mimeType: 'video/webm;codecs=vp8' });
    const stopped = new Promise<void>(resolve => { recorder.onstop = () => resolve(); });
    const started = new Promise<void>(resolve => { recorder.onstart = () => resolve(); });
    recorder.ondataavailable = event => parts.push(event.data); recorder.start(); await started;
    let frame = 0;
    const paint = setInterval(() => { context.fillStyle = frame++ % 2 ? '#4c8075' : '#8db5a2'; context.fillRect(0, 0, 32, 32); }, 40);
    await new Promise(resolve => setTimeout(resolve, 400)); clearInterval(paint); recorder.stop(); await stopped;
    stream.getTracks().forEach(track => track.stop());
    const blob = new Blob(parts, { type: 'video/webm' });
    const check = document.createElement('video'), url = URL.createObjectURL(blob);
    try {
      const decoded = new Promise<void>((resolve, reject) => { check.onloadedmetadata = () => resolve(); check.onerror = () => reject(new Error(`Synthetic video fixture cannot decode: ${check.error?.message}`)); });
      check.preload = 'metadata'; check.src = url; await decoded;
      if (check.videoWidth !== 32) throw new Error('Synthetic video fixture has no actual 32px frame');
      return Array.from(new Uint8Array(await blob.arrayBuffer()));
    } finally { check.removeAttribute('src'); check.load(); URL.revokeObjectURL(url); }
  });
  return Buffer.from(bytes);
}

test('an uploaded video has a playable candidate preview and never auto-selects its Take', async ({ page }) => {
  const f = await prepare(page, { project: true }); await workflow(page);
  const video = await videoFixture(page), http = await canvasServer(page, f, { media: video });
  await picker(page, { name: 'synthetic.webm', mimeType: 'video/webm', buffer: video });
  const preview = page.getByRole('dialog', { name: '候选', exact: true });
  await expect(preview).toBeVisible();
  const media = preview.getByLabel('视频候选', { exact: true });
  await expect.poll(() => media.evaluate(element => ({ ready: (element as HTMLVideoElement).readyState, width: (element as HTMLVideoElement).videoWidth }))).toMatchObject({ width: 32 });
  await expect(preview.getByRole('button', { name: '采用', exact: true })).toBeEnabled();
  expect(http.uploads).toHaveLength(1); expect(http.server.takes.find(take => take.id === videoTake)?.selected).toBe(false);
  expect(http.commands.filter(command => command.type === 'entity.create')).toHaveLength(1);
  expect(http.commands.every(command => ['entity.create', 'relation.create'].includes(command.type))).toBe(true);
  expect(http.commands.filter(command => command.type === 'take.select')).toHaveLength(0);
  expect(http.unknown).toEqual([]); clean(f);
  await writeFile(`${evidence}/canvas-video-candidate.json`, JSON.stringify({ commands: http.commands, uploads: http.uploads, takes: http.server.takes, syntheticPlayableVideo: true, takeSelect: 0, modelRequests: 0 }, null, 2));
});

test('an uploaded audio file creates its own audio node and remains an unselected candidate', async ({ page }) => {
  const f = await prepare(page, { project: true }); await workflow(page);
  const wav = Buffer.alloc(44 + 1600);
  wav.write('RIFF', 0); wav.writeUInt32LE(wav.length - 8, 4); wav.write('WAVEfmt ', 8); wav.writeUInt32LE(16, 16); wav.writeUInt16LE(1, 20); wav.writeUInt16LE(1, 22); wav.writeUInt32LE(8000, 24); wav.writeUInt32LE(16000, 28); wav.writeUInt16LE(2, 32); wav.writeUInt16LE(16, 34); wav.write('data', 36); wav.writeUInt32LE(1600, 40);
  const http = await canvasServer(page, f, { audio: true, media: wav });
  await picker(page, { name: 'synthetic.wav', mimeType: 'audio/wav', buffer: wav });
  await expect(page.getByText('音频已加入候选，尚未采用', { exact: true })).toBeVisible();
  await expect(page.locator('[data-node][aria-label*="音频节点"]')).toHaveCount(1);
  expect(http.uploads).toHaveLength(1); expect(http.server.takes.find(take => take.id === videoTake)?.selected).toBe(false);
  expect(http.commands.map(command => command.type)).toEqual(['entity.create']);
  expect(http.server.assets.find(asset => asset.id === videoAsset)?.mimeType).toBe('audio/wav');
  expect(http.unknown).toEqual([]); clean(f);
});

test('a real text upload writes exactly the first 8000 Unicode characters without uploading a media Take', async ({ page }) => {
  const f = await prepare(page, { project: true }); await workflow(page);
  const http = await canvasServer(page, f), raw = '\uFEFF' + '文'.repeat(7999) + '🌧️后文';
  const wanted = Array.from(raw.slice(1)).slice(0, 8000).join('');
  await picker(page, { name: 'original.md', mimeType: 'text/plain', buffer: Buffer.from(raw) });
  await expect(page.locator('.node-plain').filter({ hasText: wanted })).toHaveText(wanted);
  await expect.poll(() => http.server.entities.some(entity => entity.content === wanted)).toBe(true);
  expect(http.uploads).toEqual([]); expect(http.commands.map(command => command.type)).toEqual(['entity.create']);
  expect(http.unknown).toEqual([]); clean(f);
});

for (const phase of ['ensure-readback', 'upload-response'] as const) {
  test(`a ${phase} arriving after node retirement cannot dispatch an upload or adopt a candidate`, async ({ page }) => {
    const f = await prepare(page, { project: true }); await workflow(page);
    const http = await canvasServer(page, f, { holdReadback: phase === 'ensure-readback', holdUpload: phase === 'upload-response' });
    await picker(page, { name: 'synthetic.webm', mimeType: 'video/webm', buffer: Buffer.from('held synthetic media; never decoded') });
    await http.held;
    const originalCommands = structuredClone(http.commands);
    await page.locator(`[data-node="${ids.story}"]`).dispatchEvent('pointerdown', { button: 0, pointerId: 1, pointerType: 'mouse', clientX: 500, clientY: 400 });
    await page.locator(`[data-node="${ids.story}"]`).dispatchEvent('pointerup', { button: 0, pointerId: 1, pointerType: 'mouse', clientX: 500, clientY: 400 });
    http.release();
    await expect(page.locator('.node-name-status').filter({ hasText: '上传中' })).toHaveCount(0);
    await page.evaluate(() => new Promise<void>(resolve => requestAnimationFrame(() => setTimeout(resolve, 0))));
    expect(http.uploads).toHaveLength(phase === 'ensure-readback' ? 0 : 1);
    expect(http.commands).toEqual(originalCommands);
    expect(http.commands.filter(command => command.type === 'take.select')).toHaveLength(0);
    await expect(page.getByRole('dialog', { name: '候选', exact: true })).toHaveCount(0);
    expect(http.unknown).toEqual([]); clean(f);
  });
}

test('home keeps a persistent draft quiet across reload while the new-project Dialog retains full status', async ({ page }) => {
  const f = await prepare(page), input = page.getByRole('textbox', { name: '你的创作想法', exact: true });
  const text = '首页持续保存原构想，但不显示成功状态。'; await input.fill(text);
  await expect.poll(() => page.evaluate(value => Object.keys(localStorage).some(key => key.startsWith('orafo:editor-draft:v1:') && localStorage.getItem(key)?.includes(value)), text)).toBe(true);
  await expect(page.locator('.editor-draft-status')).toHaveCount(0);
  await page.reload({ waitUntil: 'domcontentloaded' }); await expect(input).toHaveValue(text);
  await expect(page.locator('.editor-draft-status')).toHaveCount(0);
  await page.getByRole('button', { name: '新建创作', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: '新建', exact: true });
  await expect(dialog.locator('.editor-draft-status [role="status"]')).toContainText(/已恢复本机草稿|草稿已保存在本机/);
  clean(f);
});

test('home local persistence failure preserves text and keeps its visible failure message', async ({ page }) => {
  const f = await prepare(page);
  await page.evaluate(() => { const original = Storage.prototype.setItem; Storage.prototype.setItem = function (key, value) { if (key.startsWith('orafo:editor-draft:v1:')) throw new DOMException('Owned isolated quota fixture', 'QuotaExceededError'); return original.call(this, key, value); }; });
  const input = page.getByRole('textbox', { name: '你的创作想法', exact: true });
  await input.fill('保存失败也要保留本次未提交的原文。');
  await expect(page.getByRole('alert').filter({ hasText: /本机草稿尚未保存/ }).first()).toBeVisible();
  await expect(input).toHaveValue('保存失败也要保留本次未提交的原文。');
  await expect(page.getByText('草稿已保存在本机')).toHaveCount(0); clean(f);
});
