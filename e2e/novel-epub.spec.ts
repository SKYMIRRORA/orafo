import { mkdir, writeFile } from 'node:fs/promises';
import { expect, test, type Page } from '@playwright/test';
import { evidence, recordLedger } from './help-test-fixtures';
import { epubBinary, epubText, novelEPUBFixture } from './novel-epub-fixture';
import { docxBinary } from './novel-docx-fixture';

const finalWriteChecks = new WeakMap<Page, () => void>();
test.afterEach(async ({ page }, testInfo) => {
  try { finalWriteChecks.get(page)?.(); } finally { await recordLedger({ page }, testInfo); }
});
const novel = (page: Page) => page.getByRole('dialog', { name: '小说改编工作区', exact: true });
const upload = (page: Page, name = '雨夜.epub') => novel(page).getByLabel('选择小说原著', { exact: true }).setInputFiles({ name, mimeType: 'application/epub+zip', buffer: epubBinary });
async function holdSourceHash(page: Page) {
  await page.evaluate(text => {
    const state = { armed: true, started: false, finished: false, release: () => {} };
    Object.assign(window, { __novelSourceHash: state }); const original = SubtleCrypto.prototype.digest;
    SubtleCrypto.prototype.digest = async function(algorithm, bytes) {
      const raw = ArrayBuffer.isView(bytes) ? new Uint8Array(bytes.buffer, bytes.byteOffset, bytes.byteLength) : new Uint8Array(bytes);
      let held = false;
      if (state.armed && new TextDecoder().decode(raw) === text) { held = true; state.armed = false; state.started = true; await new Promise<void>(resolve => { state.release = resolve; }); }
      const result = await original.call(this, algorithm, bytes); if (held) state.finished = true; return result;
    };
  }, epubText);
  return {
    started: () => expect.poll(() => page.evaluate(() => (window as unknown as { __novelSourceHash: { started: boolean } }).__novelSourceHash.started)).toBe(true),
    release: () => page.evaluate(() => (window as unknown as { __novelSourceHash: { release: () => void } }).__novelSourceHash.release()),
    finished: () => expect.poll(() => page.evaluate(() => (window as unknown as { __novelSourceHash: { finished: boolean } }).__novelSourceHash.finished)).toBe(true),
  };
}
function clean(f: Awaited<ReturnType<typeof novelEPUBFixture>>) {
  expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]); expect(f.ledger.externalNavigation).toEqual([]); expect(f.ledger.popups).toBe(0);
  expect(f.ledger.writes.every(write => write === 'POST /novel-source-preview' || write === 'POST /commands entity.create' || write === 'POST /commands entity.update' || write === 'POST /commands board.item.delete')).toBe(true);
}

for (const width of [1280, 390, 320]) test(`EPUB complete spine preview, explicit save and origin reload at ${width}`, async ({ page }) => {
  await page.setViewportSize({ width, height: 900 }); const f = await novelEPUBFixture(page); await f.open(); const n = novel(page);
  await expect(n).toContainText('无 CSS 依赖'); await expect(n).toContainText('EPUB原文件同样不会入库');
  await upload(page); await expect(n.locator('.novel-source-meta')).toContainText('雨夜.epub');
  await expect(n.getByText('本机预览，尚未保存', { exact: true })).toBeVisible(); expect(f.commands).toEqual([]);
  await n.getByText('原文件与处理范围', { exact: true }).click();
  await expect(n).toContainText('完整 spine 共 2 项'); await expect(n).toContainText('包含 1 个非线性项');
  await expect(n).toContainText('EPUB/正文 一.xhtml'); await expect(n).toContainText('EPUB/a-second.xhtml'); await expect(n).toContainText('导航非小说正文，未提取：EPUB/nav.xhtml');
  await expect(n).toContainText('不是通用 EPUB 阅读器'); await expect(n.getByText(/EPUB 二进制 SHA-256/)).toContainText(f.previews[0].hash);
  await n.locator('.novel-chapters button').filter({ hasText: '第二章 来信' }).click(); await expect(n.locator('.novel-original')).toContainText('她收起信件。');
  await n.getByRole('button', { name: '保存原著与章节', exact: true }).click(); await expect(n.getByText('当前工程中的原著', { exact: true })).toBeVisible();
  expect(f.commands).toEqual(['entity.create', 'board.item.delete', 'entity.create', 'board.item.delete']);
  const notes = f.snapshot.entities.filter(entity => entity.type === 'note' && entity.properties?.tags?.includes('orafo:novel:v1')).map(entity => JSON.parse(entity.content ?? ''));
  expect(notes).toHaveLength(2); const source = JSON.parse(notes.find(note => note.kind === 'blob-part').value.text);
  const noteRows = f.snapshot.entities.filter(entity => entity.properties?.tags?.includes('orafo:novel:v1'));
  expect(noteRows.every(note => note.revision === 1)).toBe(true); expect(f.snapshot.boardItems.filter(item => noteRows.some(note => note.id === item.entityId))).toEqual([]);
  expect(source.rawText).toBe(epubText); expect(source.importOrigin.format).toBe('epub_spine_text'); expect(source.importOrigin.originalStored).toBe(false);
  expect(source.importOrigin.spine).toHaveLength(2); expect(source.importOrigin.spine[1].linear).toBe(false); expect(source.importOrigin.binarySHA256).toBe(f.previews[0].hash); expect(source.rawHash).toBe(source.importOrigin.textSHA256);
  expect(JSON.stringify(notes)).not.toMatch(/base64|storageKey|rawXML|application\/epub\+zip/);
  await page.reload({ waitUntil: 'domcontentloaded' }); await expect(n).toBeVisible(); await expect(n.locator('.novel-source-meta')).toContainText('雨夜.epub');
  await expect(n.getByText('当前工程中的原著', { exact: true })).toBeVisible(); expect(f.previews).toHaveLength(1);
  await n.getByText('原文件与处理范围', { exact: true }).click(); await expect(n).toContainText('完整 spine 共 2 项'); await expect(n.getByText(/EPUB 二进制 SHA-256/)).toContainText(f.previews[0].hash);
  const geometry = await n.locator('.novel-main').evaluate(element => ({ scrollWidth: element.scrollWidth, clientWidth: element.clientWidth, pageOverflow: document.documentElement.scrollWidth - innerWidth }));
  expect(geometry.scrollWidth).toBeLessThanOrEqual(geometry.clientWidth + 1); expect(geometry.pageOverflow).toBeLessThanOrEqual(1);
  await mkdir(evidence, { recursive: true }); await page.screenshot({ path: `${evidence}/epub-${width}.png` });
  await writeFile(`${evidence}/epub-${width}.json`, JSON.stringify({ geometry, previews: f.previews, commands: f.commands, source: { rawHash: source.rawHash, origin: source.importOrigin }, ledger: f.ledger }, null, 2)); clean(f);
});

test('unsupported EPUB preserves the old preview and separate unsaved pasted input', async ({ page }) => {
  const f = await novelEPUBFixture(page); await f.open(); const n = novel(page); await upload(page); await expect(n.locator('.novel-source-meta')).toContainText('雨夜.epub');
  await n.getByRole('button', { name: '粘贴原著', exact: true }).click();
  await n.getByPlaceholder('填写原著名称', { exact: true }).fill('未保存名称'); await n.getByPlaceholder('按原文粘贴，章节标题会参与识别。', { exact: true }).fill('未保存材料，不能丢。');
  await upload(page, '拒绝.epub'); await expect(n.getByRole('alert').filter({ hasText: '整本未导入' })).toBeVisible();
  await expect(n.locator('.novel-source-meta')).toContainText('雨夜.epub'); await expect(n.getByPlaceholder('填写原著名称', { exact: true })).toHaveValue('未保存名称');
  await expect(n.getByPlaceholder('按原文粘贴，章节标题会参与识别。', { exact: true })).toHaveValue('未保存材料，不能丢。'); expect(f.commands).toEqual([]); clean(f);
});

test('a partial spine receipt cannot replace an existing EPUB preview', async ({ page }) => {
  const f = await novelEPUBFixture(page); await f.open(); await upload(page); const n = novel(page);
  await expect(n.locator('.novel-source-meta')).toContainText('雨夜.epub'); f.changeNextReply(packet => { packet.origin.spine.pop(); });
  await upload(page, '缺失回执.epub'); await expect(n.getByRole('alert').filter({ hasText: 'spine' })).toBeVisible();
  await expect(n.locator('.novel-source-meta')).toContainText('雨夜.epub'); await expect(n.locator('.novel-source-meta')).not.toContainText('缺失回执.epub'); expect(f.commands).toEqual([]); clean(f);
});

test('cancelled EPUB cannot overwrite a subsequently chosen local TXT source', async ({ page }) => {
  const f = await novelEPUBFixture(page); await f.open(); const n = novel(page);
  await n.getByPlaceholder('填写原著名称', { exact: true }).fill('原未保存稿'); await n.getByPlaceholder('按原文粘贴，章节标题会参与识别。', { exact: true }).fill('原材料🎬');
  const arrived = f.pause(); await upload(page); await arrived; await n.getByRole('button', { name: '停止等待', exact: true }).click();
  await expect(n.getByRole('status').filter({ hasText: '文件读取已取消' })).toBeVisible();
  await expect(n.getByPlaceholder('按原文粘贴，章节标题会参与识别。', { exact: true })).toHaveValue('原材料🎬');
  await n.getByLabel('选择小说原著', { exact: true }).setInputFiles({ name: '新文本.txt', mimeType: 'text/plain', buffer: Buffer.from('第一章 本地\r\n🎬新原文保持。') });
  await expect(n.locator('.novel-source-meta')).toContainText('新文本.txt'); f.release();
  await expect(n.locator('.novel-source-meta')).toContainText('新文本.txt'); await expect(n.locator('.novel-source-meta')).not.toContainText('雨夜.epub');
  expect(f.previews).toHaveLength(1); expect(f.commands).toEqual([]); clean(f);
});

test('closing pending EPUB retains only the original draft when reopened', async ({ page }) => {
  const f = await novelEPUBFixture(page); await f.open(); const n = novel(page);
  await n.getByPlaceholder('填写原著名称', { exact: true }).fill('关闭前草稿'); await n.getByPlaceholder('按原文粘贴，章节标题会参与识别。', { exact: true }).fill('关闭前未保存原文');
  await expect(n.locator('.editor-draft-status [role="status"]').first()).toContainText(/草稿已保存在本机|已恢复本机草稿/);
  const arrived = f.pause(); await upload(page); await arrived; await n.getByRole('button', { name: '返回画布', exact: true }).click(); await expect(n).toBeHidden(); f.release();
  await f.open(); await expect(n.getByPlaceholder('填写原著名称', { exact: true })).toHaveValue('关闭前草稿'); await expect(n.getByPlaceholder('按原文粘贴，章节标题会参与识别。', { exact: true })).toHaveValue('关闭前未保存原文');
  await expect(n.locator('.novel-source-meta')).toHaveCount(0); expect(f.commands).toEqual([]); clean(f);
});

test('late EPUB from account A does not appear in B or resurrect after switching back to A', async ({ page }) => {
  const f = await novelEPUBFixture(page); await f.open(); const n = novel(page);
  await n.getByPlaceholder('填写原著名称', { exact: true }).fill('账号A原稿'); await n.getByPlaceholder('按原文粘贴，章节标题会参与识别。', { exact: true }).fill('账号A未保存材料');
  await expect(n.locator('.editor-draft-status [role="status"]').first()).toContainText(/草稿已保存在本机|已恢复本机草稿/);
  const arrived = f.pause(); await upload(page); await arrived;
  f.setSession({ ...f.session, user: { ...f.session.user, id: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa', name: '账号B' }, csrfToken: 'epub-b' });
  const read = page.waitForResponse(async response => new URL(response.url()).pathname === '/api/v1/auth/session' && (await response.json()).user?.id === 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa');
  await page.evaluate(() => window.dispatchEvent(new StorageEvent('storage', { key: 'orafo:session-change:v1', newValue: JSON.stringify({ version: 1, source: 'epub-switch-B', nonce: crypto.randomUUID() }) })));
  expect((await (await read).json()).user.id).toBe('aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'); f.release(); await expect(n).toBeHidden(); await f.open();
  await expect(n.locator('.novel-source-meta')).toHaveCount(0); await expect(n.getByPlaceholder('填写原著名称', { exact: true })).toHaveValue('');
  f.setSession(f.session); const back = page.waitForResponse(async response => new URL(response.url()).pathname === '/api/v1/auth/session' && (await response.json()).user?.id === f.session.user.id);
  await page.evaluate(() => window.dispatchEvent(new StorageEvent('storage', { key: 'orafo:session-change:v1', newValue: JSON.stringify({ version: 1, source: 'epub-switch-A', nonce: crypto.randomUUID() }) })));
  expect((await (await back).json()).user.id).toBe(f.session.user.id);
  // Returning to A may restore its already-open original workspace frame.
  // Verify that frame's content, without requiring an artificial close/reopen.
  if (!await n.isVisible()) await f.open();
  await expect(n).toBeVisible();
  await expect(n.locator('.novel-source-meta')).toHaveCount(0); await expect(n.getByPlaceholder('填写原著名称', { exact: true })).toHaveValue('账号A原稿');
  expect(f.commands).toEqual([]); expect(f.previews).toHaveLength(1); clean(f);
});

test('an unsaved EPUB preview restores full text and spine without upload or save', async ({ page }) => {
  const f = await novelEPUBFixture(page); await f.open(); const n = novel(page); await upload(page);
  await expect(n.locator('.novel-source-meta')).toContainText('雨夜.epub'); await expect(n.locator('.editor-draft-status [role="status"]').first()).toContainText(/草稿已保存在本机|已恢复本机草稿/);
  await page.reload({ waitUntil: 'domcontentloaded' }); await expect(n.locator('.novel-source-meta')).toContainText('雨夜.epub'); await expect(n.getByText('本机预览，尚未保存', { exact: true })).toBeVisible();
  await n.getByText('原文件与处理范围', { exact: true }).click(); await expect(n).toContainText('完整 spine 共 2 项');
  expect(f.previews).toHaveLength(1); expect(f.commands).toEqual([]); clean(f);
});

test('a long EPUB filename and ordered evidence stay inside the 320px reader', async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 900 }); const f = await novelEPUBFixture(page); await f.open(); const n = novel(page);
  const name = 'OriginalEPUBName'.repeat(11) + '.epub'; await upload(page, name); await expect(n.locator('.novel-source-meta')).toContainText(name); await n.getByText('原文件与处理范围', { exact: true }).click();
  expect(await n.locator('.novel-main').evaluate(element => element.scrollWidth <= element.clientWidth + 1)).toBe(true);
  expect(f.commands).toEqual([]); clean(f);
});

test('switching EPUB to DOCX retains the independent Word profile', async ({ page }) => {
  const f = await novelEPUBFixture(page); await f.open(); const n = novel(page); await upload(page); await expect(n.locator('.novel-source-meta')).toContainText('EPUB 提取文本');
  await n.getByLabel('选择小说原著', { exact: true }).setInputFiles({ name: '原Word.docx', mimeType: 'application/vnd.openxmlformats-officedocument.wordprocessingml.document', buffer: docxBinary });
  await expect(n.locator('.novel-source-meta')).toContainText('原Word.docx'); await expect(n.locator('.novel-source-meta')).toContainText('Word 提取文本');
  await n.getByText('原文件与处理范围', { exact: true }).click(); await expect(n).toContainText('word/document.xml'); await expect(n).not.toContainText('完整 spine 共');
  expect(f.docxPreviews).toHaveLength(1); expect(f.previews).toHaveLength(1); expect(f.commands).toEqual([]); clean(f);
});

test('cancelling the EPUB preview preserves separately typed pasted input through refresh', async ({ page }) => {
  const f = await novelEPUBFixture(page); await f.open(); const n = novel(page); await upload(page); await expect(n.locator('.novel-source-meta')).toContainText('雨夜.epub');
  await n.getByRole('button', { name: '粘贴原著', exact: true }).click();
  const input = n.getByPlaceholder('按原文粘贴，章节标题会参与识别。', { exact: true });
  await n.getByPlaceholder('填写原著名称', { exact: true }).fill('另一份尚未保存的手写稿'); await input.fill('我另外输入的原著材料🎬，取消文件预览不能清除它。');
  const handle = await input.elementHandle(); await input.evaluate(element => (element as HTMLTextAreaElement).setSelectionRange(2, 8));
  await n.getByRole('button', { name: '取消预览', exact: true }).click(); await expect(n.locator('.novel-source-meta')).toHaveCount(0);
  await expect(input).toHaveValue('我另外输入的原著材料🎬，取消文件预览不能清除它。');
  expect(await handle!.evaluate(element => element.isConnected && (element as HTMLTextAreaElement).selectionStart === 2 && (element as HTMLTextAreaElement).selectionEnd === 8)).toBe(true);
  await expect(n.locator('.editor-draft-status [role="status"]').first()).toContainText(/草稿已保存在本机|已恢复本机草稿/);
  await page.reload({ waitUntil: 'domcontentloaded' }); await expect(input).toHaveValue('我另外输入的原著材料🎬，取消文件预览不能清除它。');
  await expect(n.getByPlaceholder('填写原著名称', { exact: true })).toHaveValue('另一份尚未保存的手写稿'); await expect(n.locator('.novel-source-meta')).toHaveCount(0);
  expect(f.previews).toHaveLength(1); expect(f.commands).toEqual([]); clean(f);
});

for (const edit of ['new-B', 'A-B-A']) test(`a late EPUB success preserves the newer source input ownership (${edit})`, async ({ page }) => {
  const f = await novelEPUBFixture(page); await f.open(); const n = novel(page);
  const title = n.getByPlaceholder('填写原著名称', { exact: true }), input = n.getByPlaceholder('按原文粘贴，章节标题会参与识别。', { exact: true });
  await title.fill('手稿A'); await input.fill('原材料A🎬'); const handle = await input.elementHandle();
  const arrived = f.pause(); await upload(page); await arrived;
  await title.fill('后来的手稿B'); await input.fill('等待期间后来输入的材料B🎬');
  if (edit === 'A-B-A') { await title.fill('手稿A'); await input.fill('原材料A🎬'); }
  const expectedTitle = await title.inputValue(), expectedText = await input.inputValue();
  await input.evaluate(element => (element as HTMLTextAreaElement).setSelectionRange(1, 5)); f.release();
  await expect(n.getByRole('button', { name: '选择原著文件', exact: true })).toBeEnabled();
  await expect(title).toHaveValue(expectedTitle); await expect(input).toHaveValue(expectedText);
  expect(await handle!.evaluate(element => element.isConnected && (element as HTMLTextAreaElement).selectionStart === 1 && (element as HTMLTextAreaElement).selectionEnd === 5)).toBe(true);
  await expect(n.locator('.novel-source-meta')).toHaveCount(0); expect(f.commands).toEqual([]); clean(f);
});

test('a source save ACK updates saved A but retains the later unsaved pasted B', async ({ page }) => {
  const f = await novelEPUBFixture(page); await f.open(); const n = novel(page); await upload(page); await expect(n.locator('.novel-source-meta')).toContainText('雨夜.epub');
  await n.getByRole('button', { name: '粘贴原著', exact: true }).click();
  const title = n.getByPlaceholder('填写原著名称', { exact: true }), input = n.getByPlaceholder('按原文粘贴，章节标题会参与识别。', { exact: true });
  await title.fill('另份手稿A'); await input.fill('原材料A'); const handle = await input.elementHandle();
  const received = f.pauseCommandACK(); await n.getByRole('button', { name: '保存原著与章节', exact: true }).click(); await received;
  await title.fill('后来还没保存的B'); await input.fill('保存A时继续输入的材料B🎬'); await input.evaluate(element => (element as HTMLTextAreaElement).setSelectionRange(2, 8)); f.releaseCommandACK();
  await expect.poll(() => f.commands.length).toBe(4); await page.waitForLoadState('networkidle');
  await expect(title).toHaveValue('后来还没保存的B'); await expect(input).toHaveValue('保存A时继续输入的材料B🎬');
  await expect(n.getByRole('status').filter({ hasText: '原著与章节已保存' })).toBeVisible();
  expect(await handle!.evaluate(element => element.isConnected && (element as HTMLTextAreaElement).selectionStart === 2 && (element as HTMLTextAreaElement).selectionEnd === 8)).toBe(true);
  const notes = f.snapshot.entities.filter(entity => entity.type === 'note' && entity.properties?.tags?.includes('orafo:novel:v1')).map(entity => JSON.parse(entity.content ?? ''));
  const saved = JSON.parse(notes.find(note => note.kind === 'blob-part').value.text); expect(saved.rawText).toBe(epubText); expect(saved.rawText).not.toContain('材料B');
  await expect(n.locator('.editor-draft-status [role="status"]').first()).toContainText(/草稿已保存在本机|已恢复本机草稿/);
  await page.reload({ waitUntil: 'domcontentloaded' }); await expect(input).toHaveValue('保存A时继续输入的材料B🎬');
  expect(f.commands).toEqual(['entity.create', 'board.item.delete', 'entity.create', 'board.item.delete']); clean(f);
});

test('stopping source save during preparation hash emits no new command', async ({ page }) => {
  const f = await novelEPUBFixture(page); await f.open(); const n = novel(page); await upload(page); await expect(n.locator('.novel-source-meta')).toContainText('雨夜.epub');
  const hash = await holdSourceHash(page); await n.getByRole('button', { name: '保存原著与章节', exact: true }).click(); await hash.started();
  await n.getByRole('button', { name: '停止等待', exact: true }).click(); await hash.release(); await hash.finished();
  await expect(n.getByRole('status').filter({ hasText: /原著与章节已保存|已停止后续保存准备/ })).toBeVisible();
  expect(f.commandRequests).toEqual([]); expect(f.commands).toEqual([]); await expect(n.locator('.novel-source-meta')).toContainText('雨夜.epub'); clean(f);
});

test('source save hash prepared by A cannot send a new command after account B becomes current', async ({ page }) => {
  const f = await novelEPUBFixture(page); await f.open(); const n = novel(page); await upload(page); await expect(n.locator('.novel-source-meta')).toContainText('雨夜.epub');
  const hash = await holdSourceHash(page); await n.getByRole('button', { name: '保存原著与章节', exact: true }).click(); await hash.started();
  f.setSession({ ...f.session, user: { ...f.session.user, id: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa', name: '账号B' }, csrfToken: 'source-save-B' });
  const read = page.waitForResponse(async response => new URL(response.url()).pathname === '/api/v1/auth/session' && (await response.json()).user?.id === 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa');
  await page.evaluate(() => window.dispatchEvent(new StorageEvent('storage', { key: 'orafo:session-change:v1', newValue: JSON.stringify({ version: 1, source: 'source-hash-switch-B', nonce: crypto.randomUUID() }) })));
  await read; await expect(n).toBeHidden(); await f.open(); await hash.release(); await hash.finished();
  // This isolated fixture has no real service or outstanding source request;
  // settle its response work before checking the recorded command boundary.
  await page.waitForLoadState('networkidle');
  expect(f.commandRequests).toEqual([]); expect(f.commands).toEqual([]); await expect(n.locator('.novel-source-meta')).toHaveCount(0); clean(f);
});

for (const outcome of ['stop', 'account-B']) test(`an accepted original source write retains its ID and stops subsequent writes (${outcome})`, async ({ page }) => {
  const f = await novelEPUBFixture(page); await f.open(); const n = novel(page); await upload(page); await expect(n.locator('.novel-source-meta')).toContainText('雨夜.epub');
  const accepted = f.pauseCommandACK(); await n.getByRole('button', { name: '保存原著与章节', exact: true }).click(); await accepted;
  const original = structuredClone(f.commandRequests[0]); expect(f.commands).toHaveLength(1);
  if (outcome === 'stop') await n.getByRole('button', { name: '停止等待', exact: true }).click();
  else {
    f.setSession({ ...f.session, user: { ...f.session.user, id: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa', name: '账号B' }, csrfToken: 'source-ACK-B' });
    const read = page.waitForResponse(async response => new URL(response.url()).pathname === '/api/v1/auth/session' && (await response.json()).user?.id === 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa');
    await page.evaluate(() => window.dispatchEvent(new StorageEvent('storage', { key: 'orafo:session-change:v1', newValue: JSON.stringify({ version: 1, source: 'source-ACK-switch-B', nonce: crypto.randomUUID() }) })));
    await read; await expect(n).toBeHidden(); await f.open();
    await n.getByPlaceholder('填写原著名称', { exact: true }).fill('B自己的未保存手稿'); await n.getByPlaceholder('按原文粘贴，章节标题会参与识别。', { exact: true }).fill('B的输入与A原写入无关🎬');
  }
  f.releaseCommandACK(); await page.waitForLoadState('networkidle');
  expect(f.commandRequests).toEqual([original]); expect(f.commands).toHaveLength(1);
  const notes = f.snapshot.entities.filter(entity => entity.type === 'note' && entity.properties?.tags?.includes('orafo:novel:v1')).map(entity => JSON.parse(entity.content ?? ''));
  expect(notes).toHaveLength(1); expect(notes[0].kind).toBe('blob-part'); expect(JSON.parse(notes[0].value.text).rawText).toBe(epubText);
  if (outcome === 'account-B') await expect(n.getByPlaceholder('按原文粘贴，章节标题会参与识别。', { exact: true })).toHaveValue('B的输入与A原写入无关🎬');
  else await expect(n.getByRole('status').filter({ hasText: '没有回滚原写入' })).toBeVisible();
  clean(f);
});

test('explicit same-value save after an accepted source stop cleans the original projection without rewriting its note', async ({ page }) => {
  const f = await novelEPUBFixture(page); await f.open(); const n = novel(page); await upload(page);
  await expect(n.locator('.novel-source-meta')).toContainText('雨夜.epub');
  const accepted = f.pauseCommandACK(); await n.getByRole('button', { name: '保存原著与章节', exact: true }).click(); await accepted;
  const originalCommand = structuredClone(f.commandRequests[0]);
  const originalPart = structuredClone(f.snapshot.entities.find(entity => entity.properties?.tags?.includes('orafo:novel:v1'))!);
  expect(JSON.parse(originalPart.content ?? '').kind).toBe('blob-part');
  expect(f.snapshot.boardItems.some(item => item.entityId === originalPart.id)).toBe(true);
  await n.getByRole('button', { name: '停止等待', exact: true }).click(); f.releaseCommandACK();
  await expect(n.getByRole('status').filter({ hasText: '没有回滚原写入' })).toBeVisible();
  expect(f.commandRequests).toEqual([originalCommand]); expect(f.commands).toEqual(['entity.create']);
  const save = n.getByRole('button', { name: '保存原著与章节', exact: true }); await expect(save).toBeEnabled(); await save.click();
  await expect(n.getByText('当前工程中的原著', { exact: true })).toBeVisible();
  expect(f.snapshot.entities.find(entity => entity.id === originalPart.id)).toEqual(originalPart);
  const notes = f.snapshot.entities.filter(entity => entity.properties?.tags?.includes('orafo:novel:v1'));
  expect(notes).toHaveLength(2); expect(notes.every(note => note.revision === 1)).toBe(true);
  expect(f.snapshot.boardItems.filter(item => notes.some(note => note.id === item.entityId))).toEqual([]);
  expect(f.commands).toEqual(['entity.create', 'board.item.delete', 'entity.create', 'board.item.delete']);
  expect(f.commandRequests.filter(command => command.commandId === originalCommand.commandId)).toEqual([originalCommand]); clean(f);
});

test('a local pasted preview hash cannot replace newer text typed during preparation', async ({ page }) => {
  const f = await novelEPUBFixture(page); await f.open(); const n = novel(page);
  const title = n.getByPlaceholder('填写原著名称', { exact: true }), input = n.getByPlaceholder('按原文粘贴，章节标题会参与识别。', { exact: true });
  await title.fill('本地原稿A'); await input.fill(epubText); const hash = await holdSourceHash(page);
  await n.getByRole('button', { name: '预览章节', exact: true }).click(); await hash.started();
  await title.fill('后来本地稿B'); await input.fill('后来输入的完整B🎬'); await hash.release(); await hash.finished();
  await expect(n.getByRole('button', { name: '预览章节', exact: true })).toBeEnabled();
  await expect(title).toHaveValue('后来本地稿B'); await expect(input).toHaveValue('后来输入的完整B🎬');
  await expect(n.locator('.novel-source-meta')).toHaveCount(0); expect(f.previews).toEqual([]); expect(f.commandRequests).toEqual([]); clean(f);
});

for (const operation of ['preview-save', 'saved-chapter']) test(`saving A preserves independent pasted B already present before the action (${operation})`, async ({ page }) => {
  const f = await novelEPUBFixture(page); await f.open(); const n = novel(page); await upload(page); await expect(n.locator('.novel-source-meta')).toContainText('雨夜.epub');
  if (operation === 'saved-chapter') {
    await n.getByRole('button', { name: '保存原著与章节', exact: true }).click(); await expect(n.getByText('当前工程中的原著', { exact: true })).toBeVisible();
  }
  const previousNotes = structuredClone(f.snapshot.entities.filter(entity => entity.properties?.tags?.includes('orafo:novel:v1')));
  await n.getByRole('button', { name: '粘贴原著', exact: true }).click();
  const title = n.getByPlaceholder('填写原著名称', { exact: true }), input = n.getByPlaceholder('按原文粘贴，章节标题会参与识别。', { exact: true });
  await title.fill('保存A之前已经另写的B'); await input.fill('B是单独未预览的原著手稿🎬，不能归属旧预览或已存章节。');
  const handle = await input.elementHandle(); await input.evaluate(element => (element as HTMLTextAreaElement).setSelectionRange(2, 8));
  if (operation === 'preview-save') await n.getByRole('button', { name: '保存原著与章节', exact: true }).click();
  else { await n.getByLabel('章节名', { exact: true }).fill('原著A修改后的章名'); await n.getByRole('button', { name: '保存章名', exact: true }).click(); }
  const expectedCommands = operation === 'preview-save'
    ? ['entity.create', 'board.item.delete', 'entity.create', 'board.item.delete']
    : ['entity.create', 'board.item.delete', 'entity.create', 'board.item.delete', 'entity.create', 'board.item.delete', 'entity.update'];
  const expectedWrites = ['POST /novel-source-preview', ...expectedCommands.map(command => `POST /commands ${command}`)];
  finalWriteChecks.set(page, () => { expect(f.commands).toEqual(expectedCommands); expect(f.ledger.writes).toEqual(expectedWrites); });
  await expect(n.getByRole('status').filter({ hasText: operation === 'preview-save' ? '原著与章节已保存' : '章界已更新，原著字句保留。相关分析按新版本核对。' })).toBeVisible();
  await expect(n.getByRole('button', { name: '停止等待', exact: true })).toHaveCount(0);
  await page.waitForLoadState('networkidle');
  expect(f.commands).toEqual(expectedCommands);
  const savedNotes = structuredClone(f.snapshot.entities.filter(entity => entity.properties?.tags?.includes('orafo:novel:v1')));
  expect(savedNotes).toHaveLength(operation === 'preview-save' ? 2 : 3);
  expect(f.snapshot.boardItems.filter(item => savedNotes.some(note => note.id === item.entityId))).toEqual([]);
  if (operation === 'preview-save') expect(savedNotes.every(note => note.revision === 1)).toBe(true);
  else {
    const originalPart = previousNotes.find(note => JSON.parse(note.content ?? '').kind === 'blob-part')!;
    const originalManifest = previousNotes.find(note => JSON.parse(note.content ?? '').kind === 'source')!;
    expect(savedNotes.find(note => note.id === originalPart.id)).toEqual(originalPart);
    expect(savedNotes.find(note => note.id === originalManifest.id)?.revision).toBe(originalManifest.revision + 1);
  }
  await expect(title).toHaveValue('保存A之前已经另写的B'); await expect(input).toHaveValue('B是单独未预览的原著手稿🎬，不能归属旧预览或已存章节。');
  expect(await handle!.evaluate(element => element.isConnected && (element as HTMLTextAreaElement).selectionStart === 2 && (element as HTMLTextAreaElement).selectionEnd === 8)).toBe(true);
  if (operation === 'saved-chapter') await expect(n.locator('.novel-chapters button').first()).toContainText('原著A修改后的章名');
  await expect(n.locator('.editor-draft-status [role="status"]').first()).toContainText(/草稿已保存在本机|已恢复本机草稿/);
  await page.reload({ waitUntil: 'domcontentloaded' }); await expect(title).toHaveValue('保存A之前已经另写的B'); await expect(input).toHaveValue('B是单独未预览的原著手稿🎬，不能归属旧预览或已存章节。');
  expect(f.snapshot.entities.filter(entity => entity.properties?.tags?.includes('orafo:novel:v1'))).toEqual(savedNotes); expect(f.commands).toEqual(expectedCommands);
  expect(f.previews).toHaveLength(1); clean(f);
});

test('a pasted preview keeps its own input binding through chapter edits and clears only that submitted input', async ({ page }) => {
  const f = await novelEPUBFixture(page); await f.open(); const n = novel(page);
  await n.getByPlaceholder('填写原著名称', { exact: true }).fill('自己的手稿A'); await n.getByPlaceholder('按原文粘贴，章节标题会参与识别。', { exact: true }).fill(epubText);
  await n.getByRole('button', { name: '预览章节', exact: true }).click(); await expect(n.getByText('本机预览，尚未保存', { exact: true })).toBeVisible();
  await n.getByLabel('章节名', { exact: true }).fill('A核对后的第一章'); await n.getByRole('button', { name: '保存章名', exact: true }).click();
  await expect(n.locator('.novel-chapters button').first()).toContainText('A核对后的第一章'); expect(f.commands).toEqual([]);
  await n.getByRole('button', { name: '保存原著与章节', exact: true }).click(); await expect(n.getByText('当前工程中的原著', { exact: true })).toBeVisible();
  await n.getByRole('button', { name: '粘贴原著', exact: true }).click(); await expect(n.getByPlaceholder('填写原著名称', { exact: true })).toHaveValue(''); await expect(n.getByPlaceholder('按原文粘贴，章节标题会参与识别。', { exact: true })).toHaveValue('');
  expect(f.commands).toEqual(['entity.create', 'board.item.delete', 'entity.create', 'board.item.delete']); expect(f.previews).toEqual([]); clean(f);
});
