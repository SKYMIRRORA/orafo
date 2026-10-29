import { writeFile } from 'node:fs/promises';
import { expect, test, type Locator } from '@playwright/test';
import { evidence, ids, prepare, recordLedger } from './help-test-fixtures';

const topic = 'df771621-2095-423a-a101-014c96b71a01';
const target = ids.story;
const original = Array.from({ length: 24 }, (_, n) => `第${n + 1}行：原话题尚未发送的要求，保留人物、来信和原来的决定🙂。`).join('\n');
const wrongScope = '错误的新话题哨兵稿：列表搜索不应切到这里。';
const fieldKey = `script-instruction-legacy:${topic}`;

test.afterEach(recordLedger);

async function state(field: Locator) {
 return field.evaluate(element => {
  const node = element as HTMLTextAreaElement;
  return { field: node.dataset.draftField, value: node.value, start: node.selectionStart, end: node.selectionEnd, direction: node.selectionDirection, top: node.scrollTop, left: node.scrollLeft };
 });
}

test('ordinary editor history search preserves the default legacy conversation and unsent draft', async ({ page }) => {
 const consoleErrors: string[] = [];
 page.on('console', message => { if (message.type() === 'error') consoleErrors.push(message.text()); });
 const prepared = await prepare(page, {
  project: true,
  mutateSnapshot(snapshot) {
   const story = snapshot.entities.find(entity => entity.id === ids.story)!;
   story.content = JSON.stringify({
    format: 'orafo-script-v1', text: '一封来自未来的信',
    messages: [{ role: 'user', text: '原话题里的用户原文' }, { role: 'agent', text: '原话题已经保存的旧回复' }],
    studio: { mode: 'general', section: 'outline', issues: [], conversationHeads: { [target]: { id: topic, updatedAt: 1792886400000 } }, canvasStarted: true, onCanvas: true },
   });
   story.revision++; snapshot.project.revision++;
  },
  // Legacy topics remain read-only; the ordinary script's existing unsent
  // instruction uses its original new-thread draft, without inventing a server
  // draft identity for an unimported legacy topic.
  savedDraft: scope => scope.targetObjectId === target && !scope.threadId ? original : wrongScope,
 });
 await page.getByRole('button', { name: '故事', exact: true }).click();
 const script = page.locator('.script-editor-dialog:visible');
 const input = script.getByRole('textbox', { name: '剧本创作指令', exact: true });
 await expect(input).toHaveAttribute('data-draft-field', fieldKey);
 await expect(input).toHaveValue(original);
 await input.focus();
 await input.evaluate(element => {
  const node = element as HTMLTextAreaElement;
  node.setSelectionRange(7, 19, 'forward'); node.scrollTop = 120;
  node.dispatchEvent(new Event('select', { bubbles: true })); node.dispatchEvent(new Event('scroll'));
 });
 const before = await state(input), handle = await input.elementHandle();
 expect(handle).toBeTruthy();
 await input.evaluate(element => {
  const holder = window as Window & { __historyFieldChanges?: unknown[] };
  holder.__historyFieldChanges = [];
  new MutationObserver(records => holder.__historyFieldChanges!.push(...records.map(record => ({ old: record.oldValue, current: element.getAttribute('data-draft-field') })))).observe(element, { attributes: true, attributeOldValue: true, attributeFilter: ['data-draft-field'] });
 });
 let start!: () => void, release!: () => void, finish!: () => void;
 const started = new Promise<void>(resolve => { start = resolve; });
 const gate = new Promise<void>(resolve => { release = resolve; });
 const finished = new Promise<void>(resolve => { finish = resolve; });
 await page.route('**/api/v1/runtime/node-conversations?*', async route => {
  const request = route.request(), url = new URL(request.url());
  if (request.method() !== 'GET' || url.pathname !== '/api/v1/runtime/node-conversations') return route.fallback();
  prepared.ledger.reads.push(url.pathname + url.search);
  const q = url.searchParams.get('q') ?? '';
  expect(url.searchParams.get('projectId')).toBe(ids.project);
  expect(url.searchParams.get('branchId')).toBe(ids.branch);
  if (q === '较慢关键词') {
   start(); await gate;
   try { await route.fulfill({ json: { q, conversations: [{ id: 'df771621-2095-423a-a101-014c96b71a02', workspaceId: 'be5a394e-780c-4c2a-b8c1-c96ddf2b9459', projectId: ids.project, branchId: ids.branch, targetObjectId: target, targetKind: 'script', targetTitle: '故事', title: '迟回旧命中', headOrder: '1', sourceAvailable: true, readOnly: false, coverage: 'complete', revision: 1, createdAt: '2026-10-25T00:00:00Z', updatedAt: '2026-10-25T00:00:00Z' }], nextCursor: null } }); }
   finally { finish(); }
  } else {
   expect(['', '没有匹配的关键词']).toContain(q);
   await route.fulfill({ json: { q, conversations: [], nextCursor: null } });
  }
 });
 const assertUnchanged = async () => {
  expect(await handle!.evaluate(element => element.isConnected)).toBe(true);
  expect(await input.evaluate((element, previous) => element === previous, handle)).toBe(true);
  await expect.poll(() => state(input)).toEqual(before);
  expect(await page.evaluate(() => (window as Window & { __historyFieldChanges?: unknown[] }).__historyFieldChanges)).toEqual([]);
 };
 await script.getByRole('button', { name: '历史对话', exact: true }).click();
 const popup = page.locator('.workspace-history'), search = popup.getByRole('searchbox', { name: '搜索对话全文', exact: true });
 await expect(popup.locator('[aria-current="true"]')).toHaveText(/原话题里的用户原文/);
 await search.fill('较慢关键词'); await search.press('Enter'); await started;
 await expect(popup.getByText('正在读取对话列表…', { exact: true })).toBeVisible();
 await assertUnchanged();
 await search.fill('没有匹配的关键词'); await search.press('Enter');
 await expect(popup.getByText('可读历史中没有找到匹配文字', { exact: true })).toBeVisible();
 await assertUnchanged();
 release(); await finished;
 await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))));
 await expect(popup.getByText('迟回旧命中', { exact: true })).toHaveCount(0);
 await expect(popup.getByText('可读历史中没有找到匹配文字', { exact: true })).toBeVisible();
 await assertUnchanged();
 await popup.getByRole('button', { name: '清除', exact: true }).click();
 await expect(popup.locator('[aria-current="true"]')).toHaveText(/原话题里的用户原文/);
 await assertUnchanged();
 await search.press('Escape'); await expect(popup).toBeHidden();
 await input.focus(); await assertUnchanged();
 expect(prepared.ledger.writes).toEqual([]); expect(prepared.ledger.unhandled).toEqual([]);
 expect(prepared.ledger.pageErrors).toEqual([]); expect(prepared.ledger.externalNavigation).toEqual([]); expect(prepared.ledger.popups).toBe(0);
 await page.screenshot({ path: `${evidence}/history-search-full-app.png` });
 await writeFile(`${evidence}/history-search-full-app.json`, JSON.stringify({
  scope: 'Actual ordinary App #editor shell with intercepted GET fixtures; no live business HTTP or provider.',
  identity: prepared.identity, url: page.url(), target, thread: `legacy:${topic}`, draftThread: 'new (existing ordinary script instruction)', before,
  phases: ['slow pending', 'empty search', 'old response ignored', 'clear restores legacy row', 'original input refocused'],
  fieldChanges: [], sameDOM: true, consoleErrors, ...prepared.ledger,
 }, null, 2));
});
