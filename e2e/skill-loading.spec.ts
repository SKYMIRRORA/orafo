import { expect, test, type Page } from '@playwright/test';
import { prepare, recordLedger } from './help-test-fixtures';
import { skills } from '../web/lib/studio';
import { cacheScopeKey, cacheScopeNamespace, type CacheScope } from '../web/lib/orafo/cache/scope';
import { manualSkillInput } from '../web/lib/orafo/skill-manual-project';

const skill = skills.find(value => value.id === 'story-short')!;
const originalIdea = '本机原创建的私人要求，读完之前不可丢失。🎬';
const operationId = 'd1417fb5-0d37-482d-851f-991adbf98511';
const loading = (page: Page) => page.getByRole('region', { name: `${skill.name}详情加载`, exact: true });
const detail = (page: Page) => page.locator('.skill-detail:not(.skill-detail-loading)');

type NativeGate = { reads: number; pumped: number; release: (abortReads?: boolean) => Promise<void> };
declare global { interface Window { __skillLoadingGate?: NativeGate } }

function journal(f: Awaited<ReturnType<typeof prepare>>) {
  const scope: CacheScope = { schemaVersion: 1, authorityId: 'df417fb5-0d37-482d-851f-991adbf98511', dataEpoch: '1', accessEpoch: '1', workspaceId: f.session.workspace.id, actorId: f.session.user.id, serverTime: '2026-10-25T00:00:00Z' };
  const namespace = cacheScopeNamespace(scope), input = manualSkillInput(skill, originalIdea);
  const raw = JSON.stringify({ version: 2, namespace, cacheKey: cacheScopeKey(scope), operationId, actorId: f.session.user.id, workspaceId: f.session.workspace.id, skillId: skill.id, idea: originalIdea, request: { name: input.title.trim(), kind: 'narrative', description: input.prompt.trim() }, preparation: { style: input.style, ratio: input.ratio, remake: !!input.remake } });
  return { key: `orafo:skill-manual-project:v2:${namespace}`, raw };
}

/** A native readwrite transaction keeps the real app readonly request queued.
 * Only observe get calls; never replace an IDB result or an app HTTP response. */
async function holdNativeRead(page: Page, key: string, raw: string | null) {
  await page.evaluate(async ({ key, raw }) => {
    const name = 'orafo:browser-operation-slots:v1';
    const db = await new Promise<IDBDatabase>((resolve, reject) => {
      const request = indexedDB.open(name, 1);
      request.onupgradeneeded = () => { if (!request.result.objectStoreNames.contains('slots')) request.result.createObjectStore('slots'); };
      request.onsuccess = () => resolve(request.result); request.onerror = () => reject(request.error);
    });
    await new Promise<void>((resolve, reject) => {
      const seed = db.transaction('slots', 'readwrite'); seed.objectStore('slots').put({ version: 1, raw }, key);
      seed.oncomplete = () => resolve(); seed.onabort = () => reject(seed.error);
    });
    const queued = new Set<IDBTransaction>(), originalGet = IDBObjectStore.prototype.get;
    let released = false, finished!: () => void;
    const completed = new Promise<void>(resolve => { finished = resolve; });
    const gate: NativeGate = { reads: 0, pumped: 0, release: async abortReads => {
      released = true; IDBObjectStore.prototype.get = originalGet;
      if (abortReads) for (const tx of queued) { try { tx.abort(); } catch { /* Already retired. */ } }
      await completed;
    } };
    IDBObjectStore.prototype.get = function (target: IDBValidKey | IDBKeyRange) {
      const request = originalGet.call(this, target);
      if (this.transaction.db.name === name && this.name === 'slots' && this.transaction.mode === 'readonly' && typeof target === 'string' && target.startsWith('orafo:skill-manual-project:v2:')) { gate.reads++; queued.add(this.transaction); }
      return request;
    };
    window.__skillLoadingGate = gate;
    const held = db.transaction('slots', 'readwrite'), store = held.objectStore('slots');
    held.oncomplete = () => { db.close(); finished(); }; held.onabort = () => { db.close(); finished(); };
    const pump = () => { const request = originalGet.call(store, '__owned-skill-read-barrier__'); request.onsuccess = () => { gate.pumped++; if (!released) pump(); }; };
    pump();
  }, { key, raw });
}
async function release(page: Page, abortReads = false) { await page.evaluate(abort => window.__skillLoadingGate?.release(abort), abortReads); }
async function retained(page: Page, key: string) {
  return page.evaluate(async key => {
    const request = indexedDB.open('orafo:browser-operation-slots:v1', 1);
    const db = await new Promise<IDBDatabase>((resolve, reject) => { request.onsuccess = () => resolve(request.result); request.onerror = () => reject(request.error); });
    try { const tx = db.transaction('slots', 'readonly'), read = tx.objectStore('slots').get(key); return await new Promise<string | null>((resolve, reject) => { read.onsuccess = () => resolve(read.result.raw); read.onerror = () => reject(read.error); }); }
    finally { db.close(); }
  }, key);
}
async function enterHeld(page: Page, key: string, raw: string | null) {
  await page.evaluate(async () => { await document.fonts.ready; });
  await holdNativeRead(page, key, raw);
  await page.evaluate(id => { location.hash = `skill/${id}`; }, skill.id);
  await expect.poll(() => page.evaluate(() => window.__skillLoadingGate?.reads ?? 0), { timeout: 2000 }).toBeGreaterThan(0);
  expect(await page.evaluate(() => window.__skillLoadingGate!.pumped)).toBeGreaterThan(0);
}
function noBusinessWrites(f: Awaited<ReturnType<typeof prepare>>) {
  expect(f.ledger.writes).toEqual([]); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]); expect(f.ledger.popups).toBe(0); expect(f.ledger.externalNavigation).toEqual([]);
}
test.afterEach(recordLedger);

for (const width of [1280, 390, 320]) test(`skill loading offers its real title and keyboard return at ${width}`, async ({ page }, info) => {
  await page.setViewportSize({ width, height: 720 });
  const f = await prepare(page, { savedDraft: '' }), original = journal(f);
  await enterHeld(page, original.key, null);
  try {
    // Retain a screenshot of the old empty state too when this regression fails.
    await page.screenshot({ path: info.outputPath(`held-native-read-${width}.png`) });
    await expect(loading(page)).toBeVisible({ timeout: 1000 });
    await expect(loading(page).getByRole('heading', { level: 1, name: skill.name, exact: true })).toBeVisible();
    await expect(loading(page).getByRole('status')).toContainText('正在核对本机原创建记录');
    await expect(loading(page).getByRole('region', { name: '技能内容', exact: true })).toHaveAttribute('aria-busy', 'true');
    await expect(detail(page)).toHaveCount(0); await expect(loading(page).getByRole('button')).toHaveCount(1);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
    const back = loading(page).getByRole('button', { name: '全部技能', exact: true });
    await back.focus(); await expect(back).toBeFocused(); await page.keyboard.press('Enter');
    await expect(page).toHaveURL(/#skills$/);
  } finally { await release(page); }
  await expect(page).toHaveURL(/#skills$/); await expect(detail(page)).toHaveCount(0); noBusinessWrites(f);
});

test('a completed native read mounts the detail with the original pending draft and command intact', async ({ page }) => {
  const f = await prepare(page, { savedDraft: '' }), original = journal(f);
  await enterHeld(page, original.key, original.raw);
  try { await expect(loading(page)).toBeVisible({ timeout: 1000 }); await expect(detail(page)).toHaveCount(0); await expect(page.getByText(originalIdea, { exact: true })).toHaveCount(0); }
  finally { await release(page); }
  await expect(loading(page)).toHaveCount(0);
  await detail(page).getByRole('button', { name: '使用此 Skill', exact: true }).click();
  const form = page.getByRole('dialog', { name: '用于你的创作', exact: true });
  await expect(form.locator('#skill-idea')).toHaveValue(originalIdea);
  await expect(form.getByRole('button', { name: '查询原创建并打开', exact: true })).toBeVisible();
  expect(await retained(page, original.key)).toBe(original.raw); noBusinessWrites(f);
});

test('a real aborted native read keeps the original private draft hidden and creation blocked', async ({ page }) => {
  const f = await prepare(page, { savedDraft: '' }), original = journal(f);
  await enterHeld(page, original.key, original.raw);
  try { await expect(loading(page)).toBeVisible({ timeout: 1000 }); }
  finally { await release(page, true); }
  await expect(detail(page)).toBeVisible(); await expect(detail(page).getByRole('button', { name: '使用此 Skill', exact: true })).toBeDisabled();
  await expect(detail(page).getByRole('status')).toBeVisible(); await expect(page.getByText(originalIdea, { exact: true })).toHaveCount(0);
  expect(await retained(page, original.key)).toBe(original.raw); noBusinessWrites(f);
});

test('an account change during a native read cannot restore the prior actor private draft', async ({ page }) => {
  const f = await prepare(page, { savedDraft: '' }), original = journal(f);
  await enterHeld(page, original.key, original.raw);
  try {
    await expect(loading(page)).toBeVisible({ timeout: 1000 });
    f.setSession({ ...f.session, user: { ...f.session.user, id: 'bb417fb5-0d37-482d-851f-991adbf98511', name: '技能加载B' }, workspace: { ...f.session.workspace, id: 'bc5a394e-780c-4c2a-b8c1-c96ddf2b9459', name: '技能加载B工作室' }, csrfToken: 'owned-skill-B-fixture' });
    await page.evaluate(() => window.dispatchEvent(new StorageEvent('storage', { key: 'orafo:session-change:v1', newValue: JSON.stringify({ version: 1, source: 'owned-skill-loading-actor-change', nonce: crypto.randomUUID() }) })));
    await expect(page.getByRole('button', { name: '设置', exact: true })).toContainText('技能加载B工作室');
  } finally { await release(page); }
  await expect(loading(page)).toHaveCount(0); await detail(page).getByRole('button', { name: '使用此 Skill', exact: true }).click();
  await expect(page.getByRole('dialog', { name: '用于你的创作', exact: true }).locator('#skill-idea')).toHaveValue('');
  expect(await retained(page, original.key)).toBe(original.raw); noBusinessWrites(f);
});
