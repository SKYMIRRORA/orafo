import { mkdir, writeFile } from 'node:fs/promises';
import { createHash } from 'node:crypto';
import { expect, test, type Locator, type Page } from '@playwright/test';
import { evidence, ids, prepare, recordLedger } from './help-test-fixtures';
import { snapshotToProject } from '../web/lib/orafo/mapping';
import { ProjectEditDraftJournal, projectEditFingerprint } from '../web/lib/orafo/project-edit-draft';

type Prepared = Awaited<ReturnType<typeof prepare>>;
type Actor = { page: Page; prepared: Prepared };
type FieldState = { value: string; start: number | null; end: number | null; direction: string | null; top: number; left: number };
const longIdea = Array.from({ length: 65 }, (_, index) => `第${index + 1}段：保留雨夜、来信和人物原来的决定。`).join('\n');

test.afterEach(recordLedger);

async function position(field: Locator, value?: string): Promise<FieldState> {
  if (value !== undefined) await field.fill(value);
  await expect(field).toHaveAttribute('data-draft-field', /\S+/);
  await field.focus();
  await field.evaluate(element => {
    const node = element as HTMLInputElement | HTMLTextAreaElement;
    node.setSelectionRange(Math.min(7, node.value.length), Math.min(19, node.value.length), 'forward');
    node.scrollTop = Math.min(180, Math.max(0, node.scrollHeight - node.clientHeight));
    node.dispatchEvent(new Event('select', { bubbles: true }));
    node.dispatchEvent(new Event('scroll'));
  });
  return state(field);
}

async function state(field: Locator): Promise<FieldState> {
  return field.evaluate(element => {
    const node = element as HTMLInputElement | HTMLTextAreaElement;
    return { value: node.value, start: node.selectionStart, end: node.selectionEnd, direction: node.selectionDirection, top: node.scrollTop, left: node.scrollLeft };
  });
}

async function expectRestored(field: Locator, before: FieldState, focused = true) {
  await expect(field).toHaveValue(before.value);
  await expect.poll(() => state(field)).toEqual(before);
  if (focused) await expect(field).toBeFocused();
}

async function expectSaved(scope: Page | Locator) {
  await expect(scope.locator('.editor-draft-status [role="status"]').filter({ hasText: /草稿已保存在本机|已恢复本机草稿/ }).first()).toBeVisible();
}

async function expectHomeDraftQuiet(page: Page, sample: string) {
  await expect.poll(() => page.evaluate(text => Object.keys(localStorage).some(key => key.startsWith('orafo:editor-draft:v1:') && (localStorage.getItem(key) ?? '').includes(text)), sample)).toBe(true);
  await expect(page.getByText('草稿已保存在本机')).toHaveCount(0);
  await expect(page.getByText('已恢复本机草稿')).toHaveCount(0);
  await expect(page.getByText(/另有 \d+ 份窗口草稿，均已保留/)).toHaveCount(0);
}

async function record(name: string, actors: Actor[], extra: Record<string, unknown> = {}, expectedWrites: string[] = []) {
  for (const { prepared } of actors) {
    expect(prepared.ledger.writes).toEqual(expectedWrites);
    expect(prepared.ledger.unhandled).toEqual([]);
    expect(prepared.ledger.pageErrors).toEqual([]);
    expect(prepared.ledger.externalNavigation).toEqual([]);
    expect(prepared.ledger.popups).toBe(0);
  }
  await mkdir(evidence, { recursive: true });
  await writeFile(`${evidence}/${name}.json`, JSON.stringify({
    name, ...extra, pages: actors.map(({ page, prepared }) => ({ closed: page.isClosed(), ...prepared.ledger })),
    scope: 'Actual app, isolated loopback origin and explicit fixtures. API mutations are rejected; any intentionally denied initial autosave is listed separately from the zero-mutation restore phase. Reload and new-page assertions use new DOM, never the help-only same-DOM oracle.',
  }, null, 2));
}

async function countWorkers(page: Page) {
  await page.addInitScript(() => {
    const holder = window as Window & { __durableDraftWorkerStarts: number };
    holder.__durableDraftWorkerStarts = 0;
    const NativeWorker = window.Worker;
    window.Worker = class extends NativeWorker {
      constructor(url: string | URL, options?: WorkerOptions) { super(url, options); holder.__durableDraftWorkerStarts++; }
    };
  });
}

async function pngFile(page: Page) {
  const encoded = await page.evaluate(() => {
    const canvas = document.createElement('canvas'); canvas.width = 64; canvas.height = 64;
    const context = canvas.getContext('2d'); if (!context) throw new Error('PNG fixture canvas is unavailable');
    context.fillStyle = '#34d399'; context.fillRect(0, 0, 64, 64);
    return canvas.toDataURL('image/png').split(',')[1];
  });
  return { name: 'draft-reference.png', mimeType: 'image/png', buffer: Buffer.from(encoded, 'base64') };
}

test('home creation text and editing position survive a real reload without submitting work', async ({ page }) => {
  const prepared = await prepare(page);
  const input = page.getByRole('textbox', { name: '你的创作想法', exact: true });
  const before = await position(input, longIdea);
  await expectHomeDraftQuiet(page, '第1段：保留雨夜');
  const originalIdentity = prepared.identity;
  await page.reload({ waitUntil: 'domcontentloaded' });
  await expectRestored(page.getByRole('textbox', { name: '你的创作想法', exact: true }), before);
  await expectHomeDraftQuiet(page, '第1段：保留雨夜');
  const reloadedIdentity = await page.evaluate(() => (window as Window & { __helpEntryPageIdentity: string }).__helpEntryPageIdentity);
  expect(reloadedIdentity).not.toBe(originalIdentity);
  await page.screenshot({ path: `${evidence}/durable-home-reloaded.png` });
  await record('durable-home-reload', [{ page, prepared }], { before, originalIdentity, reloadedIdentity });
});

test('closing a page and reopening the site restores the unsubmitted new-project form and its position', async ({ page }) => {
  const prepared = await prepare(page);
  await page.getByRole('button', { name: '新建创作', exact: true }).click();
  const form = page.getByRole('dialog', { name: '新建', exact: true });
  await form.getByRole('textbox', { name: '项目名称', exact: true }).fill('关闭后继续的未提交新建表单');
  const material = form.getByPlaceholder('画面里有谁？故事在哪里发生？你希望它带来什么感受？', { exact: true });
  const before = await position(material, longIdea);
  await expectSaved(form);
  const context = page.context();
  await page.close();
  const reopened = await context.newPage();
  const next = await prepare(reopened, { startPath: '/' });
  const restoredForm = reopened.getByRole('dialog', { name: '新建', exact: true });
  await expect(restoredForm).toBeVisible();
  await expect(restoredForm.getByRole('textbox', { name: '项目名称', exact: true })).toHaveValue('关闭后继续的未提交新建表单');
  await expectRestored(restoredForm.getByPlaceholder('画面里有谁？故事在哪里发生？你希望它带来什么感受？', { exact: true }), before);
  await reopened.screenshot({ path: `${evidence}/durable-new-form-reopened.png` });
  await record('durable-new-form-reopen', [{ page, prepared }, { page: reopened, prepared: next }], { before, originalPageClosed: page.isClosed(), newPageIdentity: next.identity });
  await recordLedger({ page: reopened }, test.info(), 'reopened');
});

test('tool preparation keeps the unsubmitted material, ratio and position across reload', async ({ page }) => {
  const prepared = await prepare(page, { startPath: '/#tools/script-to-animation' });
  const title = page.getByRole('textbox', { name: '作品名称', exact: true });
  await title.fill('未创建工程的制作材料');
  await page.getByRole('combobox', { name: '画面比例', exact: true }).selectOption('9:16');
  const material = page.getByRole('textbox', { name: /^创作要求/ });
  const before = await position(material, longIdea);
  await expectSaved(page);
  await page.reload({ waitUntil: 'domcontentloaded' });
  await expect(title).toHaveValue('未创建工程的制作材料');
  await expect(page.getByRole('combobox', { name: '画面比例', exact: true })).toHaveValue('9:16');
  await expectRestored(material, before);
  await page.screenshot({ path: `${evidence}/durable-tool-preparation-reloaded.png` });
  await record('durable-tool-preparation-reload', [{ page, prepared }], { before, unsubmitted: true });
});

test('the actual regex worker result and field position reopen without automatically running a new worker', async ({ page }) => {
  await countWorkers(page);
  const prepared = await prepare(page, { startPath: '/#tools/utility-regex-extract' });
  const input = page.getByRole('textbox', { name: '待匹配文本', exact: true });
  await input.fill('镜头 01：雨夜来信\n镜头 02：灯下等候');
  await page.getByRole('textbox', { name: '正则表达式', exact: true }).fill('镜头\\s*(\\d+)');
  await page.getByRole('textbox', { name: '匹配标志', exact: true }).fill('gmu');
  await page.getByRole('button', { name: '开始处理', exact: true }).click();
  const output = page.getByRole('textbox', { name: '结果文本', exact: true });
  await expect(output).toBeVisible();
  const result = await output.inputValue();
  expect(JSON.parse(result)).toEqual({ indexUnit: 'UTF-16', limitReached: false, matches: [{ match: '镜头 01', index: 0, groups: ['01'] }, { match: '镜头 02', index: 11, groups: ['02'] }] });
  expect(await page.evaluate(() => (window as Window & { __durableDraftWorkerStarts: number }).__durableDraftWorkerStarts)).toBe(1);
  const before = await position(output);
  await expectSaved(page);
  const context = page.context();
  await page.close();
  const reopened = await context.newPage();
  await countWorkers(reopened);
  const next = await prepare(reopened, { startPath: '/' });
  await expect(reopened).toHaveURL(/#tools\/utility-regex-extract$/);
  await expect(reopened.getByRole('textbox', { name: '待匹配文本', exact: true })).toHaveValue('镜头 01：雨夜来信\n镜头 02：灯下等候');
  await expect(reopened.getByRole('textbox', { name: '正则表达式', exact: true })).toHaveValue('镜头\\s*(\\d+)');
  await expect(reopened.getByRole('textbox', { name: '匹配标志', exact: true })).toHaveValue('gmu');
  await expectRestored(reopened.getByRole('textbox', { name: '结果文本', exact: true }), before);
  expect(await reopened.evaluate(() => (window as Window & { __durableDraftWorkerStarts: number }).__durableDraftWorkerStarts)).toBe(0);
  await reopened.screenshot({ path: `${evidence}/durable-regex-worker-reopened.png` });
  await record('durable-regex-worker-reopen', [{ page, prepared }, { page: reopened, prepared: next }], { before, completedResult: result, newWorkerStartsOnRestore: 0 });
  await recordLedger({ page: reopened }, test.info(), 'reopened');
});

test('two live windows retain distinct unsent drafts instead of replacing each other', async ({ page }) => {
  const prepared = await prepare(page);
  const right = await page.context().newPage();
  const next = await prepare(right);
  const leftInput = page.getByRole('textbox', { name: '你的创作想法', exact: true });
  const rightInput = right.getByRole('textbox', { name: '你的创作想法', exact: true });
  await leftInput.fill('窗口甲尚未发送，保留原来的雨声。');
  await rightInput.fill('窗口乙独立未发送，保留另一份结尾。');
  await expectHomeDraftQuiet(page, '窗口甲尚未发送');
  await expectHomeDraftQuiet(right, '窗口乙独立未发送');
  await expect(leftInput).toHaveValue('窗口甲尚未发送，保留原来的雨声。');
  await expect(rightInput).toHaveValue('窗口乙独立未发送，保留另一份结尾。');
  await record('durable-concurrent-windows', [{ page, prepared }, { page: right, prepared: next }]);
  await recordLedger({ page: right }, test.info(), 'second-window');
});

test('failed browser-local persistence keeps current text and exposes failure without claiming it was saved', async ({ page }) => {
  await page.addInitScript(() => {
    const native = Storage.prototype.setItem;
    Storage.prototype.setItem = function (key: string, value: string) {
      if (key.startsWith('orafo:editor-draft:v1:')) throw new DOMException('Isolated draft quota fixture', 'QuotaExceededError');
      return native.call(this, key, value);
    };
  });
  const prepared = await prepare(page);
  const input = page.getByRole('textbox', { name: '你的创作想法', exact: true });
  await input.fill('存储失败仍然保留这句文字，不能假报持久成功。');
  await expect(input).toHaveValue('存储失败仍然保留这句文字，不能假报持久成功。');
  await expect(page.getByRole('alert').filter({ hasText: /本机草稿尚未保存/ }).first()).toBeVisible();
  await expect(page.locator('.editor-draft-status [role="status"]').filter({ hasText: /草稿已保存在本机|已恢复本机草稿/ })).toHaveCount(0);
  await record('durable-local-storage-failure', [{ page, prepared }], { quotaFailureIsPrivateFixture: true, currentInputRetained: true });
});

test('an oversized utility option stays readable with an unsaved warning and leaves the last valid disk draft intact', async ({ page }) => {
  await countWorkers(page);
  const prepared = await prepare(page, { startPath: '/#tools/utility-regex-extract' });
  const input = page.getByRole('textbox', { name: '待匹配文本', exact: true });
  const option = page.getByRole('textbox', { name: '正则表达式', exact: true });
  await input.fill('保留原来的合法材料，稍后修正参数。');
  await option.fill('雨|灯');
  await expectSaved(page);
  const diskDrafts = () => page.evaluate(() => Object.keys(localStorage).filter(key => key.startsWith('orafo:editor-draft:v1:')).map(key => ({ key, raw: localStorage.getItem(key)! })).filter(row => { const value = JSON.parse(row.raw); return JSON.parse(value.scope)[2] === 'utility' && value.value?.options; }).sort((left, right) => left.key.localeCompare(right.key)));
  const originalDisk = await diskDrafts();
  expect(originalDisk.length).toBeGreaterThan(0);
  const oversized = '长'.repeat(4001);
  await option.fill(oversized);
  await expect(option).toHaveValue(oversized);
  await expect(page.getByRole('alert').filter({ hasText: '草稿内容暂时无法保存，原副本仍保留' })).toBeVisible();
  await expect(page.locator('.editor-draft-status [role="status"]').filter({ hasText: /草稿已保存在本机|已恢复本机草稿/ })).toHaveCount(0);
  expect(await diskDrafts()).toEqual(originalDisk);
  await option.fill('来信|雨夜');
  await expectSaved(page);
  await page.reload({ waitUntil: 'domcontentloaded' });
  await expect(input).toHaveValue('保留原来的合法材料，稍后修正参数。');
  await expect(option).toHaveValue('来信|雨夜');
  await expect(page.getByRole('alert').filter({ hasText: '草稿内容暂时无法保存' })).toHaveCount(0);
  expect(await page.evaluate(() => (window as Window & { __durableDraftWorkerStarts: number }).__durableDraftWorkerStarts)).toBe(0);
  await record('durable-invalid-option-retains-disk-and-ram', [{ page, prepared }], { rejectedOptionLength: oversized.length, invalidValueWasNotTruncated: true, previousValidDiskUnchanged: true, correctedDraftReloaded: true, workerStartsOnRestore: 0 });
});

test('the home and new-project reference restores actual local PNG bytes rather than just a filename', async ({ page }) => {
  const prepared = await prepare(page);
  await page.locator('input[type="file"][accept="image/jpeg,image/png,image/webp,image/avif"]').setInputFiles(await pngFile(page));
  const reference = page.getByRole('img', { name: '参考图片', exact: true });
  await expect(reference).toBeVisible();
  await expect(page.getByText('参考图片已保存到本机草稿；创建工程时再保存到工程', { exact: true })).toBeVisible();
  const image = await reference.getAttribute('src');
  expect(image).toMatch(/^data:image\/png;base64,/);
  await page.getByRole('button', { name: '新建创作', exact: true }).click();
  const form = page.getByRole('dialog', { name: '新建', exact: true });
  await form.getByRole('textbox', { name: '项目名称', exact: true }).fill('带本机图片但没有提交的草稿');
  await expectSaved(form);
  const editorRows = await page.evaluate(() => Object.keys(localStorage).filter(key => key.startsWith('orafo:editor-draft:v1:')).map(key => localStorage.getItem(key)));
  expect(JSON.stringify(editorRows)).not.toContain('data:image/');
  const context = page.context(); await page.close();
  const reopened = await context.newPage();
  const next = await prepare(reopened, { startPath: '/' });
  const restored = reopened.getByRole('dialog', { name: '新建', exact: true });
  await expect(restored.getByRole('textbox', { name: '项目名称', exact: true })).toHaveValue('带本机图片但没有提交的草稿');
  const recoveredImage = restored.getByRole('img', { name: '项目参考图', exact: true });
  await expect(recoveredImage).toHaveAttribute('src', image!);
  await expect.poll(() => recoveredImage.evaluate(element => ({ complete: (element as HTMLImageElement).complete, width: (element as HTMLImageElement).naturalWidth, height: (element as HTMLImageElement).naturalHeight }))).toEqual({ complete: true, width: 64, height: 64 });
  await reopened.screenshot({ path: `${evidence}/durable-new-form-reference-reopened.png` });
  await record('durable-home-new-image-bytes', [{ page, prepared }, { page: reopened, prepared: next }], { actualPngSize: { width: 64, height: 64 }, imageStoredOutsideTextRecords: true, noUploadRequested: true });
  await recordLedger({ page: reopened }, test.info(), 'reopened');
});

test('tool preparation restores its locally stored reference bytes without creating an engineering project', async ({ page }) => {
  const prepared = await prepare(page, { startPath: '/#tools/image-to-anime' });
  await page.getByRole('textbox', { name: '作品名称', exact: true }).fill('图片材料仍未提交');
  await page.getByRole('textbox', { name: /^创作要求/ }).fill('保留参考图中的颜色与构图，先保存材料。');
  await page.locator('.lt-reference input[type="file"]').setInputFiles(await pngFile(page));
  const image = page.getByRole('img', { name: '准备上传到工程的参考图', exact: true });
  await expect(image).toBeVisible();
  await expect(page.getByRole('button', { name: '准备工程并打开画布', exact: true })).toBeEnabled();
  await expectSaved(page);
  const originalSource = await image.getAttribute('src');
  expect(originalSource).toMatch(/^data:image\//);
  await page.reload({ waitUntil: 'domcontentloaded' });
  await expect(page.getByRole('textbox', { name: '作品名称', exact: true })).toHaveValue('图片材料仍未提交');
  await expect(image).toHaveAttribute('src', originalSource!);
  await expect.poll(() => image.evaluate(element => (element as HTMLImageElement).complete && (element as HTMLImageElement).naturalWidth > 0)).toBe(true);
  await expect(page.getByText('draft-reference.png', { exact: true })).toBeVisible();
  await page.screenshot({ path: `${evidence}/durable-tool-reference-reloaded.png` });
  await record('durable-tool-reference-bytes', [{ page, prepared }], { actualImageBytesRestored: true, projectNotCreated: true });
});

test('a missing local image reports that it must be selected again while retaining the text draft', async ({ page }) => {
  const prepared = await prepare(page);
  const input = page.getByRole('textbox', { name: '你的创作想法', exact: true });
  await input.fill('原图片缺失也必须保住这份未发送文字。');
  await page.locator('input[type="file"][accept="image/jpeg,image/png,image/webp,image/avif"]').setInputFiles(await pngFile(page));
  await expect(page.getByText('参考图片已保存到本机草稿；创建工程时再保存到工程', { exact: true })).toBeVisible();
  // Remove only this test's image record. The durable text/link is deliberately
  // left intact so the app must handle missing bytes instead of inventing them.
  const removedImageId = await page.evaluate(async () => {
    const row = Object.keys(localStorage).filter(key => key.startsWith('orafo:editor-draft:v1:')).map(key => JSON.parse(localStorage.getItem(key)!)).find(item => item.value?.reference?.image?.id);
    const id = row?.value.reference.image.id as string | undefined;
    if (!id) throw new Error('The image link was not durably written');
    await new Promise<void>((resolve, reject) => {
      const request = indexedDB.open('orafo-editor-media-v1', 1);
      request.onerror = () => reject(request.error);
      request.onsuccess = () => {
        const db = request.result, transaction = db.transaction('images', 'readwrite');
        transaction.objectStore('images').delete(id);
        transaction.oncomplete = () => { db.close(); resolve(); };
        transaction.onerror = () => { db.close(); reject(transaction.error); };
      };
    });
    return id;
  });
  await page.reload({ waitUntil: 'domcontentloaded' });
  await expect(input).toHaveValue('原图片缺失也必须保住这份未发送文字。');
  await expect(page.getByRole('alert').filter({ hasText: /参考图片暂时无法恢复.*重新选择原文件/ }).first()).toBeVisible();
  await expect(page.getByRole('img', { name: '参考图片', exact: true })).toHaveCount(0);
  await record('durable-missing-image-retains-text', [{ page, prepared }], { removedOnlyIsolatedFixtureImage: removedImageId, textRetained: true, missingImageNotPretendedRestored: true });
});

test('editing text while a real stored image is still reading does not erase its durable reference', async ({ page }) => {
  const prepared = await prepare(page);
  const input = page.getByRole('textbox', { name: '你的创作想法', exact: true });
  await input.fill('原参考图片仍在本机，只是尚未完成读取。');
  await page.locator('input[type="file"][accept="image/jpeg,image/png,image/webp,image/avif"]').setInputFiles(await pngFile(page));
  await expect(page.getByText('参考图片已保存到本机草稿；创建工程时再保存到工程', { exact: true })).toBeVisible();
  const image = page.getByRole('img', { name: '参考图片', exact: true });
  const originalBytes = await image.getAttribute('src');
  await page.evaluate(() => sessionStorage.setItem('durable-delay-image-read', 'once'));
  await page.addInitScript(() => {
    if (sessionStorage.getItem('durable-delay-image-read') !== 'once') return;
    const original = IDBObjectStore.prototype.get;
    const setter = Object.getOwnPropertyDescriptor(IDBRequest.prototype, 'onsuccess')?.set;
    if (!setter) throw new Error('The real IndexedDB request success hook is unavailable');
    IDBObjectStore.prototype.get = function (key) {
      const request = original.call(this, key);
      if (this.name !== 'images' || this.transaction.mode !== 'readonly' || sessionStorage.getItem('durable-delay-image-read') !== 'once') return request;
      sessionStorage.removeItem('durable-delay-image-read');
      Object.defineProperty(request, 'onsuccess', { configurable: true, set(callback: IDBRequest['onsuccess']) {
        setter.call(request, function () {
          // Keep the actual read result. Only delivery to this old document is
          // held, so the next real reload must still find the stored image.
          (window as Window & { __durableImageReadHeld: boolean }).__durableImageReadHeld = true;
          void callback;
        });
      } });
      return request;
    };
  });
  await page.reload({ waitUntil: 'domcontentloaded' });
  await expect.poll(() => page.evaluate(() => (window as Window & { __durableImageReadHeld?: boolean }).__durableImageReadHeld)).toBe(true);
  await input.fill('图片读取还没回来时，先继续修改这份文字。');
  await expectHomeDraftQuiet(page, '图片读取还没回来时');
  await page.reload({ waitUntil: 'domcontentloaded' });
  await expect(input).toHaveValue('图片读取还没回来时，先继续修改这份文字。');
  await expect(image).toHaveAttribute('src', originalBytes!);
  await expect.poll(() => image.evaluate(element => ({ width: (element as HTMLImageElement).naturalWidth, height: (element as HTMLImageElement).naturalHeight }))).toEqual({ width: 64, height: 64 });
  await record('durable-image-pending-read-retains-reference', [{ page, prepared }], { realStoredPng: true, previousDocumentReadDeliveryHeld: true, textEditedBeforeImageDelivery: true, imageRecoveredOnNextReload: true });
});

test('an existing project restores its unsent canvas conversation and input position after reload', async ({ page }) => {
  const prepared = await prepare(page, { project: true });
  const input = page.getByRole('textbox', { name: '给创作助手的要求', exact: true });
  const before = await position(input, longIdea);
  await page.reload({ waitUntil: 'domcontentloaded' });
  await expect(page.locator('.free-workspace:visible')).toBeVisible();
  await expectRestored(input, before);
  await page.screenshot({ path: `${evidence}/durable-project-conversation-reloaded.png` });
  await record('durable-project-conversation-reload', [{ page, prepared }], { before, originalProject: ids.project, noMessageSent: true });
});

test('the reopened script keeps its existing conversation reading position and unsent instruction', async ({ page }) => {
  const prepared = await prepare(page, { project: true });
  const thread = 'b757cc70-4482-49f5-8571-0e23d197db16';
  const createdAt = '2026-10-25T00:00:00.000Z';
  const head = { id: thread, workspaceId: 'be5a394e-780c-4c2a-b8c1-c96ddf2b9459', projectId: ids.project, branchId: ids.branch, targetObjectId: ids.story, targetTitle: '只读旧剧本', targetKind: 'script', title: '已经保存的剧本讨论', headOrder: '40', sourceAvailable: true, readOnly: false, coverage: 'complete', createdAt, updatedAt: createdAt };
  const turns = Array.from({ length: 40 }, (_, index) => ({
    id: `09a3c000-4482-49f5-8571-${String(index + 1).padStart(12, '0')}`, conversationId: thread, historyOrder: String(index + 1), kind: 'client_notice', instruction: '', createdAt,
    notice: { kind: 'general_prerequisite', text: `旧讨论第${index + 1}条。${'保持人物动机、原稿和雨夜来信的事实。'.repeat(7)}`, issues: [] },
  }));
  const historyReads: string[] = [];
  await page.route('**/api/v1/runtime/node-conversations**', route => {
    const request = route.request(), url = new URL(request.url());
    if (request.method() !== 'GET') return route.fallback();
    if (url.pathname === '/api/v1/runtime/node-conversations') { historyReads.push(url.pathname); return route.fulfill({ json: { conversations: [head], nextCursor: null } }); }
    if (url.pathname === `/api/v1/runtime/node-conversations/${thread}`) { historyReads.push(url.pathname); return route.fulfill({ json: { conversation: head, turns, olderCursor: null } }); }
    return route.fallback();
  });
  await page.reload({ waitUntil: 'domcontentloaded' });
  await page.getByRole('button', { name: '故事', exact: true }).click();
  const script = page.locator('.script-editor-dialog:visible');
  const input = script.getByRole('textbox', { name: '剧本创作指令', exact: true });
  await expect(script.locator('.script-chat-conversation')).toContainText('旧讨论第40条');
  const before = await position(input, '这里仍是未发送的续写要求，不能因恢复旧讨论而提交。');
  const log = script.locator('.script-chat-conversation');
  const scrollTop = await log.evaluate(element => {
    element.scrollTop = Math.min(320, element.scrollHeight - element.clientHeight);
    element.dispatchEvent(new Event('scroll'));
    return element.scrollTop;
  });
  expect(scrollTop).toBeGreaterThan(0);
  await page.reload({ waitUntil: 'domcontentloaded' });
  await expect(script).toBeVisible();
  await expect(script.locator('.script-chat-conversation')).toContainText('旧讨论第40条');
  await expectRestored(input, before);
  await expect.poll(() => log.evaluate(element => element.scrollTop)).toBe(scrollTop);
  await page.screenshot({ path: `${evidence}/durable-script-conversation-reloaded.png` });
  await record('durable-script-conversation-position', [{ page, prepared }], { before, historyReads, restoredThread: thread, restoredReadingTop: scrollTop, historySuppliedByExplicitGetFixture: true, noMessageSent: true });
});

test('the novel workspace reopens its unsaved pasted source and editing position without analyzing or saving it', async ({ page }) => {
  const prepared = await prepare(page, { project: true });
  await page.getByRole('button', { name: '故事', exact: true }).click();
  await page.locator('.script-editor-dialog:visible').getByRole('button', { name: '小说改编', exact: true }).click();
  const novel = page.getByRole('dialog', { name: '小说改编工作区', exact: true });
  await novel.getByPlaceholder('填写原著名称', { exact: true }).fill('尚未保存到工程的原著');
  const source = novel.getByPlaceholder('按原文粘贴，章节标题会参与识别。', { exact: true });
  const before = await position(source, `第一章 雨夜\n${longIdea}`);
  await expectSaved(novel);
  await page.reload({ waitUntil: 'domcontentloaded' });
  await expect(novel).toBeVisible();
  await expect(novel.getByPlaceholder('填写原著名称', { exact: true })).toHaveValue('尚未保存到工程的原著');
  await expectRestored(source, before);
  await page.screenshot({ path: `${evidence}/durable-novel-source-reloaded.png` });
  await record('durable-novel-source-reload', [{ page, prepared }], { before, sourceNotSavedOrAnalyzed: true });
});

test('a novel larger than the old text-storage limit restores real IndexedDB content and position', async ({ page }) => {
  const prepared = await prepare(page, { project: true });
  await page.getByRole('button', { name: '故事', exact: true }).click();
  await page.locator('.script-editor-dialog:visible').getByRole('button', { name: '小说改编', exact: true }).click();
  const novel = page.getByRole('dialog', { name: '小说改编工作区', exact: true });
  await novel.getByPlaceholder('填写原著名称', { exact: true }).fill('超过旧文字存储限制的本机原著');
  const material = `第一章 长篇本机原著\n${'😀'.repeat(800_000)}\n原著末尾保留标记`;
  const expectedSHA256 = createHash('sha256').update(material).digest('hex');
  const source = novel.getByPlaceholder('按原文粘贴，章节标题会参与识别。', { exact: true });
  const before = await position(source, material);
  await expectSaved(novel);
  const stored = await page.evaluate(async () => {
    const db = await new Promise<IDBDatabase>((resolve, reject) => {
      const request = indexedDB.open('orafo-large-editor-drafts-v1');
      request.onerror = () => reject(request.error); request.onsuccess = () => resolve(request.result);
    });
    try {
      const rows = await new Promise<{ scope: string; value: { inputText?: string } }[]>((resolve, reject) => {
        const request = db.transaction('drafts', 'readonly').objectStore('drafts').getAll();
        request.onerror = () => reject(request.error); request.onsuccess = () => resolve(request.result);
      });
      const row = rows.find(row => typeof row.value?.inputText === 'string' && row.value.inputText.length > 1_500_000);
      if (!row?.value.inputText) throw new Error('The actual large novel was not committed to IndexedDB');
      const digest = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(row.value.inputText));
      return { scope: row.scope, utf16Length: row.value.inputText.length, sha256: Array.from(new Uint8Array(digest), byte => byte.toString(16).padStart(2, '0')).join(''), localStorageContainsWholeSource: Object.keys(localStorage).some(key => localStorage.getItem(key)?.includes(row.value.inputText!)) };
    } finally { db.close(); }
  });
  expect(stored.utf16Length).toBe(material.length);
  expect(stored.sha256).toBe(expectedSHA256);
  expect(stored.localStorageContainsWholeSource).toBe(false);
  expect(String(stored.scope)).toContain(ids.project);
  await page.reload({ waitUntil: 'domcontentloaded' });
  await expect(novel).toBeVisible();
  await expectRestored(source, before);
  await page.screenshot({ path: `${evidence}/durable-large-novel-reloaded.png` });
  const { value: _material, ...positionWithoutManuscript } = before;
  await record('durable-large-novel-indexeddb-reload', [{ page, prepared }], { stored, expectedSHA256, position: positionWithoutManuscript, noPreviewAnalysisOrSave: true, manuscriptOmittedFromEvidence: true });
});

test('a failed initial novel read protects the stored draft until an explicit successful retry', async ({ page }) => {
  const prepared = await prepare(page, { project: true });
  await page.getByRole('button', { name: '故事', exact: true }).click();
  await page.locator('.script-editor-dialog:visible').getByRole('button', { name: '小说改编', exact: true }).click();
  const novel = page.getByRole('dialog', { name: '小说改编工作区', exact: true });
  const source = novel.getByPlaceholder('按原文粘贴，章节标题会参与识别。', { exact: true });
  await novel.getByPlaceholder('填写原著名称', { exact: true }).fill('读取失败时仍保留的本机原著');
  const before = await position(source, `第一章 断线前的原著\n${longIdea}`);
  await expectSaved(novel);
  const localRows = () => page.evaluate(async () => {
    const db = await new Promise<IDBDatabase>((resolve, reject) => {
      const request = indexedDB.open('orafo-large-editor-drafts-v1');
      request.onerror = () => reject(request.error); request.onsuccess = () => resolve(request.result);
    });
    try {
      return await new Promise<unknown[]>((resolve, reject) => {
        const request = db.transaction('drafts', 'readonly').objectStore('drafts').getAll();
        request.onerror = () => reject(request.error); request.onsuccess = () => resolve(request.result);
      });
    } finally { db.close(); }
  });
  const committed = await localRows();
  expect(committed.some(row => (row as { value?: { inputText?: string } }).value?.inputText === before.value)).toBe(true);
  let awaitingExplicitRetry = true;
  const reads: { method: string; path: string; status: number; phase: string }[] = [];
  await page.route(`**/api/v1/projects/${ids.project}?branchId=${ids.branch}`, async route => {
    const request = route.request(), url = new URL(request.url());
    if (request.method() !== 'GET') return route.fallback();
    prepared.ledger.reads.push(url.pathname + url.search);
    const status = awaitingExplicitRetry ? 503 : 200;
    reads.push({ method: request.method(), path: url.pathname + url.search, status, phase: awaitingExplicitRetry ? 'initial-read-unavailable' : 'after-explicit-retry' });
    return route.fulfill({ status, json: status === 503 ? { code: 'service_unavailable', message: '隔离夹具：小说记录暂不可读取' } : prepared.snapshot });
  });
  await page.reload({ waitUntil: 'domcontentloaded' });
  await expect(novel).toBeVisible();
  await expect(novel.getByRole('alert').filter({ hasText: '本机草稿尚未恢复' })).toBeVisible();
  await expect(novel).toContainText('隔离夹具：小说记录暂不可读取');
  await expect(source).toBeDisabled();
  await expect(novel.locator('.editor-draft-status [role="status"]').filter({ hasText: /草稿已保存在本机|已恢复本机草稿/ })).toHaveCount(0);
  expect(await localRows()).toEqual(committed);
  expect(reads.length).toBeGreaterThan(0);
  expect(reads.every(read => read.status === 503)).toBe(true);
  await page.screenshot({ path: `${evidence}/durable-novel-read-failed-protected.png` });
  awaitingExplicitRetry = false;
  await novel.getByRole('button', { name: '重新读取', exact: true }).click();
  await expect(source).toBeEnabled();
  await expect(novel.getByPlaceholder('填写原著名称', { exact: true })).toHaveValue('读取失败时仍保留的本机原著');
  await expectRestored(source, before);
  const after = await position(source, `${before.value}\n读取成功后继续填写的末尾。`);
  await expectSaved(novel);
  await page.reload({ waitUntil: 'domcontentloaded' });
  await expectRestored(source, after);
  await page.screenshot({ path: `${evidence}/durable-novel-explicit-read-recovered.png` });
  await record('durable-novel-read-failure-retry', [{ page, prepared }], { before, after, reads, initialReadFailures: reads.filter(read => read.status === 503).length, storedRowsUnchangedWhileReadFailed: true, recoveryRequiredExplicitRetry: true, resumedInputPersisted: true, noSourcePreviewAnalysisOrSave: true });
});

test('the creation-intent workspace reopens unsaved intent fields and position after checking the original identity', async ({ page }) => {
  const prepared = await prepare(page, { project: true });
  await page.getByRole('button', { name: '故事', exact: true }).click();
  await page.locator('.script-editor-dialog:visible').getByRole('button', { name: '创作意图', exact: true }).click();
  const emotion = page.locator('.emotion-workspace:visible');
  const audience = emotion.getByRole('textbox', { name: '目标受众', exact: true });
  await expect(audience).toBeEnabled();
  await emotion.getByRole('textbox', { name: '自定义感受', exact: true }).fill('还没有加入或保存的感受');
  const before = await position(audience, longIdea.slice(0, 780));
  await expectSaved(emotion);
  await page.reload({ waitUntil: 'domcontentloaded' });
  await expect(emotion).toBeVisible();
  await expectRestored(audience, before);
  await expect(emotion.getByRole('textbox', { name: '自定义感受', exact: true })).toHaveValue('还没有加入或保存的感受');
  await page.screenshot({ path: `${evidence}/durable-creation-intent-reloaded.png` });
  await record('durable-creation-intent-reload', [{ page, prepared }], { before, designNotSavedOrReviewed: true });
});

test('an existing timeline reopens unsubmitted subtitle fields and playhead without playing or saving', async ({ page }) => {
  const prepared = await prepare(page, { project: true });
  const captionId = 'a92d6645-442d-4d87-8bdb-e46e99ae4991';
  const originalCaption = '服务器已经保存的字幕';
  prepared.snapshot.captions = [{ id: captionId, revision: 1, startTick: 500, endTick: 4500, text: originalCaption, timebase: 1000 }];
  prepared.snapshot.clips = [{ id: ids.clip, entityId: ids.shot1, kind: 'placeholder', revision: 1, trackId: prepared.snapshot.tracks![0].id, startTick: 0, durationTick: 10_000, sourceInTick: 0, timebase: 1000, sourceTimebase: 1000, volume: 1 }];
  await page.getByRole('button', { name: '预览', exact: true }).click();
  const timeline = page.getByRole('region', { name: '时间线', exact: true });
  await expect(timeline).toBeVisible();
  await timeline.getByRole('button', { name: originalCaption, exact: true }).click();
  await timeline.getByRole('spinbutton', { name: '字幕开始', exact: true }).fill('0.6');
  await timeline.getByRole('spinbutton', { name: '字幕结束', exact: true }).fill('4.2');
  await timeline.getByRole('spinbutton', { name: '播放头秒数', exact: true }).fill('2.5');
  const caption = timeline.getByRole('textbox', { name: '字幕文字', exact: true });
  const before = await position(caption, `这份字幕修改尚未点击保存。\n${longIdea.slice(0, 800)}`);
  await expectSaved(timeline);
  await page.reload({ waitUntil: 'domcontentloaded' });
  await expect(timeline).toBeVisible();
  await expect(timeline.locator(`[data-timeline-usage="${captionId}"]`)).toHaveAttribute('aria-pressed', 'true');
  await expectRestored(caption, before);
  await expect(timeline.getByRole('spinbutton', { name: '字幕开始', exact: true })).toHaveValue('0.6');
  await expect(timeline.getByRole('spinbutton', { name: '字幕结束', exact: true })).toHaveValue('4.2');
  await expect(timeline.getByRole('spinbutton', { name: '播放头秒数', exact: true })).toHaveValue('2.5');
  await expect(timeline.getByRole('button', { name: '播放', exact: true })).toBeVisible();
  await expect(timeline.getByRole('button', { name: '暂停', exact: true })).toHaveCount(0);
  expect(prepared.snapshot.captions[0].text).toBe(originalCaption);
  await page.screenshot({ path: `${evidence}/durable-timeline-caption-reloaded.png` });
  await record('durable-timeline-caption-reload', [{ page, prepared }], { before, captionId, originalServerCaptionUnchanged: true, playbackNeverStarted: true, explicitSubtitleSaveNotClicked: true });
});

test('the text-rework panel reopens its unsent work type and instruction without preparing or executing a task', async ({ page }) => {
  const prepared = await prepare(page, { project: true });
  await page.addInitScript(() => {
    const holder = window as Window & { __durableReworkFocus: Record<string, unknown>[] };
    holder.__durableReworkFocus = [];
    for (const type of ['focusin', 'focusout']) document.addEventListener(type, event => {
      const node = event.target;
      if (!(node instanceof HTMLElement)) return;
      holder.__durableReworkFocus.push({ type, time: performance.now(), tag: node.tagName, id: node.id, field: node.dataset.draftField ?? '', aria: node.getAttribute('aria-label'), slot: node.dataset.slot, className: node.className, disabled: node.matches(':disabled') });
    }, true);
  });
  const fixtureReads: string[] = [];
  await page.route('**/api/v1/runtime/**', route => {
    const request = route.request(), url = new URL(request.url());
    if (request.method() !== 'GET' || !['/api/v1/runtime/plans', '/api/v1/runtime/drama-agents/v1/memories'].includes(url.pathname)) return route.fallback();
    if (url.searchParams.get('projectId') !== ids.project || url.searchParams.get('branchId') !== ids.branch) { prepared.ledger.unhandled.push(url.pathname + url.search); return route.abort('blockedbyclient'); }
    fixtureReads.push(url.pathname + url.search);
    return route.fulfill({ json: url.pathname.endsWith('/memories') ? { items: [], nextCursor: '', hasMore: false } : { plans: [] } });
  });
  await page.getByRole('button', { name: '故事', exact: true }).click();
  await page.locator('.script-editor-dialog:visible').getByRole('button', { name: '文字返工', exact: true }).click();
  const rework = page.getByRole('dialog', { name: '文字返工与审校', exact: true });
  await expect(rework).toBeVisible();
  const kind = rework.getByRole('combobox', { name: '文字工作类型', exact: true });
  await expect(kind).toBeEnabled();
  await kind.selectOption('script.audit');
  const instruction = rework.getByRole('textbox', { name: '文字返工要求', exact: true });
  const before = await position(instruction, `这份要求仍未准备执行范围。\n${longIdea.slice(0, 650)}`);
  await expectSaved(rework);
  await page.reload({ waitUntil: 'domcontentloaded' });
  await expect(rework).toBeVisible();
  await expect(kind).toHaveValue('script.audit');
  try { await expectRestored(instruction, before); }
  finally {
    const focus = await page.evaluate(() => {
      const node = document.activeElement as HTMLElement | null;
      return { events: (window as Window & { __durableReworkFocus?: Record<string, unknown>[] }).__durableReworkFocus ?? [], active: node ? { tag: node.tagName, id: node.id, field: node.dataset.draftField ?? '', aria: node.getAttribute('aria-label'), slot: node.dataset.slot, className: node.className, disabled: node.matches(':disabled') } : null };
    });
    await writeFile(`${evidence}/durable-text-rework-focus-diagnostic.json`, JSON.stringify(focus, null, 2));
  }
  await expect(rework.getByRole('button', { name: '准备并核对执行范围', exact: true })).toBeVisible();
  await expect(rework.getByRole('button', { name: '确认并执行文字任务', exact: true })).toHaveCount(0);
  await page.screenshot({ path: `${evidence}/durable-text-rework-reloaded.png` });
  await record('durable-text-rework-reload', [{ page, prepared }], { before, workType: 'script.audit', fixtureReads, taskNotPreparedExecutedOrApproved: true });
});

test('project edits from two real windows can be explicitly restored without replacing either version', async ({ page }) => {
  const prepared = await prepare(page, { project: true });
  const mapped = snapshotToProject(prepared.snapshot), slots = new Map<string, string>();
  const storage = { get length() { return slots.size; }, key: (index: number) => [...slots.keys()][index] ?? null, getItem: (key: string) => slots.get(key) ?? null, setItem: (key: string, value: string) => { slots.set(key, value); }, removeItem: (key: string) => { slots.delete(key); } };
  const journal = new ProjectEditDraftJournal({ workspaceId: 'be5a394e-780c-4c2a-b8c1-c96ddf2b9459', userId: 'fa417fb5-0d37-482d-851f-991adbf98511', projectId: ids.project, branchId: ids.branch }, storage, 'd084a874-4c39-4fa4-af63-2f644fe5bd34', () => Date.now() - 10_000);
  const historical = journal.write(mapped.project, projectEditFingerprint(mapped.index), { ...structuredClone(mapped.project), title: '夹具中的历史未确认工程稿' });
  expect(historical.error).toBeNull(); expect(historical.entry).not.toBeNull();
  // The sole precondition is an actual journal-encoded historical recovery
  // record in this isolated browser. Both window-specific edits below use the
  // real app while recovery is held; no autosave request is accepted or hidden.
  await page.evaluate(rows => { for (const [key, value] of rows) localStorage.setItem(key, value); }, [...slots]);
  await page.reload({ waitUntil: 'domcontentloaded' });
  const recovery = (actor: Page) => actor.getByRole('complementary', { name: '本机工程恢复稿', exact: true });
  await expect(recovery(page)).toBeVisible();
  const right = await page.context().newPage();
  const second = await prepare(right, { project: true });
  await expect(recovery(right)).toBeVisible();
  const leftTitle = '窗口甲未确认保存的工程', rightTitle = '窗口乙另一份工程编辑';
  await page.getByRole('textbox', { name: '项目名称', exact: true }).fill(leftTitle);
  await right.getByRole('textbox', { name: '项目名称', exact: true }).fill(rightTitle);
  await expect(page.getByRole('textbox', { name: '项目名称', exact: true })).toHaveValue(leftTitle);
  await expect(right.getByRole('textbox', { name: '项目名称', exact: true })).toHaveValue(rightTitle);
  await page.close(); await right.close();
  const reopened = await page.context().newPage();
  const third = await prepare(reopened, { project: true });
  const banner = recovery(reopened), name = reopened.getByRole('textbox', { name: '项目名称', exact: true });
  await expect(banner).toBeVisible();
  const choices = banner.getByRole('combobox', { name: '选择其他工程草稿', exact: true });
  await expect(choices).toBeVisible();
  const chooseTitle = async (title: string) => {
    if (await name.inputValue() === title) return;
    const values = await choices.locator('option').evaluateAll(options => options.map(option => (option as HTMLOptionElement).value));
    const revision = await reopened.evaluate(({ title, values }) => Object.keys(localStorage).filter(key => key.startsWith('orafo:project-edit-draft:v1:')).map(key => JSON.parse(localStorage.getItem(key)!)).filter(row => row.scope.projectId === '11111111-1111-4111-8111-111111111111' && row.draft?.title === title && values.includes(row.revision)).sort((left, right) => right.updatedAt - left.updatedAt)[0]?.revision as string | undefined, { title, values });
    if (!revision) throw new Error('The real alternate project draft is missing: ' + title);
    await choices.selectOption(revision);
    await expect(name).toHaveValue(title);
  };
  await chooseTitle(leftTitle); await chooseTitle(rightTitle);
  await banner.getByRole('button', { name: '查看服务器版本', exact: true }).click();
  await expect(name).toHaveValue(prepared.snapshot.project.name);
  await banner.getByRole('button', { name: '返回本机编辑', exact: true }).click();
  await expect(name).toHaveValue(rightTitle);
  const retainedTitles = await reopened.evaluate(() => Object.keys(localStorage).filter(key => key.startsWith('orafo:project-edit-draft:v1:')).map(key => JSON.parse(localStorage.getItem(key)!).draft?.title as string));
  expect(retainedTitles).toContain(leftTitle); expect(retainedTitles).toContain(rightTitle);
  await reopened.screenshot({ path: `${evidence}/durable-project-window-choices.png` });
  await record('durable-project-window-choices', [{ page, prepared }, { page: right, prepared: second }, { page: reopened, prepared: third }], { historicalPreconditionCreatedByActualJournal: true, bothWindowSpecificEditsCreatedByActualInputs: true, originalServerTitle: prepared.snapshot.project.name, retainedTitles, noDraftSubmitted: true });
  await recordLedger({ page: reopened }, test.info(), 'reopened');
});

test('unconfirmed project edits reopen for explicit review without retrying the denied autosave', async ({ page }) => {
  const prepared = await prepare(page, { project: true });
  const denied: { phase: 'initial-private-save-refused'; method: string; path: string; status: number; command: unknown }[] = [];
  const endpoint = `/api/v1/projects/${ids.project}/commands`;
  await page.route(`**${endpoint}`, route => {
    if (route.request().method() !== 'POST') return route.fallback();
    const request = route.request();
    prepared.ledger.writes.push(`POST ${endpoint}`);
    denied.push({ phase: 'initial-private-save-refused', method: request.method(), path: new URL(request.url()).pathname, status: 403, command: request.postDataJSON() });
    return route.fulfill({ status: 403, json: { code: 'save_refused', message: '隔离夹具明确拒绝本次保存，服务器工程保持原样。' } });
  });
  const name = page.getByRole('textbox', { name: '项目名称', exact: true });
  const changed = '上次未确认保存的工程名称';
  await name.fill(changed);
  await expect.poll(() => denied.length).toBe(1);
  expect(denied[0]).toMatchObject({ phase: 'initial-private-save-refused', status: 403, command: { type: 'project.update', projectId: ids.project, branchId: ids.branch, payload: { name: changed } } });
  await expect(page.getByText(/保存失败.*未保存的修改已保留/).first()).toBeVisible();
  const writesBeforeReload = [...prepared.ledger.writes];
  await page.reload({ waitUntil: 'domcontentloaded' });
  const recovery = page.getByRole('complementary', { name: '本机工程恢复稿', exact: true });
  await expect(recovery).toBeVisible();
  await expect(recovery.getByRole('status')).toContainText('已恢复本机未保存编辑');
  await expect(name).toHaveValue(changed);
  await expect(recovery.getByRole('button', { name: '继续保存恢复稿', exact: true })).toBeEnabled();
  const reloadWrites = prepared.ledger.writes.slice(writesBeforeReload.length);
  const serverPhaseStart = prepared.ledger.writes.length;
  await recovery.getByRole('button', { name: '查看服务器版本', exact: true }).click();
  await expect(name).toHaveValue(prepared.snapshot.project.name);
  await expect(recovery).toContainText('当前查看服务器版本，本机编辑仍已保留');
  const serverWrites = prepared.ledger.writes.slice(serverPhaseStart);
  const localPhaseStart = prepared.ledger.writes.length;
  await recovery.getByRole('button', { name: '返回本机编辑', exact: true }).click();
  await expect(name).toHaveValue(changed);
  await page.waitForTimeout(700); // Cross the ordinary autosave debounce without requesting a retry.
  expect(prepared.ledger.writes).toEqual(writesBeforeReload);
  const localWrites = prepared.ledger.writes.slice(localPhaseStart);
  expect(reloadWrites).toEqual([]); expect(serverWrites).toEqual([]); expect(localWrites).toEqual([]);
  await page.screenshot({ path: `${evidence}/durable-project-recovery-review.png` });
  await record('durable-project-recovery-review', [{ page, prepared }], {
    phase: 'initial-private-save-refused',
    allowedInitialDeniedWrites: [{ method: 'POST', path: endpoint, status: 403, count: 1, phase: 'initial-private-save-refused' }],
    phases: [{ phase: 'initial-private-save-refused', writes: denied }, { phase: 'reload', writes: reloadWrites }, { phase: 'server', writes: serverWrites }, { phase: 'local', writes: localWrites }],
    initialPrivateAutosaveDenied: denied, writesBeforeReload, restoreMutations: prepared.ledger.writes.slice(writesBeforeReload.length), serverVersionNotOverwritten: true, explicitSaveNotClicked: true,
  }, [`POST ${endpoint}`]);
});
