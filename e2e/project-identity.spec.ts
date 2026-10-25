import { writeFile } from 'node:fs/promises';
import { expect, test, type Locator, type Page } from '@playwright/test';
import { evidence, ids, prepare, recordLedger, secondProjectId } from './help-test-fixtures';

test.afterEach(recordLedger);
test('diagnoses project identities in the ordinary editor shell', async ({ page }) => {
 const consoleErrors: string[] = [];
 page.on('console', message => { if (message.type() === 'error') consoleErrors.push(message.text()); });
 const responses: unknown[] = [];
 page.on('response', async response => {
  const url = new URL(response.url());
  if (url.pathname === '/api/v1/projects/page') { const body = await response.json(); responses.push({ path: url.pathname, ids: body.projects?.map((row: { id: string }) => row.id) }); }
 });
 const prepared = await prepare(page, { project: true, savedDraft: '原工程尚未发送的指令' });
 await expect(page.getByRole('textbox', { name: '给创作助手的要求', exact: true })).toHaveValue('原工程尚未发送的指令');
 await page.waitForLoadState('networkidle');
 const rendered = await page.evaluate(() => {
  const root = document.getElementById('root') as HTMLElement & Record<string, any>;
  const key = Object.keys(root).find(key => key.startsWith('__reactContainer$'));
  const first = key ? root[key].stateNode?.current ?? root[key] : undefined;
  const name = (fiber: any) => typeof fiber?.type === 'string' ? fiber.type : fiber?.type?.displayName || fiber?.type?.name || String(fiber?.tag);
  const duplicates: unknown[] = [], projectSets: unknown[] = [];
  const walk = (fiber: any) => {
   if (!fiber) return;
   const seen = new Map<string, string>();
   if (Array.isArray(fiber.memoizedProps?.projects)) projectSets.push({ type: name(fiber), ids: fiber.memoizedProps.projects.map((project: { id: string }) => project.id) });
   for (let child = fiber.child; child; child = child.sibling) {
    if (child.key !== null && seen.has(child.key)) duplicates.push({ key: child.key, first: seen.get(child.key), second: name(child), parent: name(fiber), owner: name(fiber._debugOwner) });
    if (child.key !== null) seen.set(child.key, name(child));
    walk(child);
   }
  };
  walk(first);
  return { duplicates, projectSets, selects: [...document.querySelectorAll('select')].map(select => ({ label: select.getAttribute('aria-label'), options: [...select.options].map(option => ({ value: option.value, text: option.text })) })) };
 });
 await writeFile(`${evidence}/project-identity-diagnostic.json`, JSON.stringify({ ids, responses, consoleErrors, rendered, ...prepared.ledger }, null, 2));
 expect(consoleErrors).toEqual([]); expect(rendered.duplicates).toEqual([]);
 expect(prepared.ledger.writes).toEqual([]); expect(prepared.ledger.unhandled).toEqual([]); expect(prepared.ledger.pageErrors).toEqual([]);
});

const originalDraft = '第一工程未发送的原指令🙂。\n'.repeat(20);
const secondDraft = '第二工程独立的未发送指令🙂。\n'.repeat(20);
const input = (page: Page) => page.getByRole('textbox', { name: '给创作助手的要求', exact: true });
async function state(field: Locator) {
 return field.evaluate(element => { const node = element as HTMLTextAreaElement; return { field: node.dataset.draftField, value: node.value, start: node.selectionStart, end: node.selectionEnd, direction: node.selectionDirection, top: node.scrollTop }; });
}
async function closeImport(page: Page) {
 await page.getByRole('button', { name: '项目更多操作', exact: true }).click();
 await page.getByRole('menuitem', { name: '导入完整工程', exact: true }).click();
 const dialog = page.getByRole('dialog', { name: '导入完整工程', exact: true });
 await expect(dialog).toBeVisible();
 await dialog.getByRole('button', { name: '关闭', exact: true }).click();
 await expect(dialog).toBeHidden();
}
async function navigate(page: Page, hash: string) { await page.evaluate(hash => { location.hash = hash; }, hash); }

test('out-of-order project list refreshes preserve editor identity, order and both project drafts', async ({ page }) => {
 const consoleErrors: string[] = [];
 page.on('console', message => { if (message.type() === 'error') consoleErrors.push(message.text()); });
 const initialList = page.waitForResponse(response => new URL(response.url()).pathname === '/api/v1/projects/page');
 const f = await prepare(page, { project: true, twoProjects: true, savedDraft: scope => scope.projectId === secondProjectId ? secondDraft : originalDraft });
 await expect(input(page)).toHaveValue(originalDraft);
 await page.waitForLoadState('networkidle');
 const rows: { id: string; name: string }[] = (await (await initialList).json()).projects; expect(rows.map(row => row.id)).toEqual([ids.project, secondProjectId]);
 const field = input(page), handle = await field.elementHandle();
 await field.focus(); await field.evaluate(element => { const node = element as HTMLTextAreaElement; node.setSelectionRange(7, 19, 'forward'); node.scrollTop = 120; node.dispatchEvent(new Event('select', { bubbles: true })); node.dispatchEvent(new Event('scroll')); });
 const before = await state(field);
 let start!: () => void, release!: () => void, finish!: () => void, calls = 0;
 const started = new Promise<void>(resolve => { start = resolve; }), held = new Promise<void>(resolve => { release = resolve; }), completed = new Promise<void>(resolve => { finish = resolve; });
 await page.route('**/api/v1/projects/page?*', async route => {
  if (route.request().method() !== 'GET') return route.fallback();
  f.ledger.reads.push(new URL(route.request().url()).pathname + new URL(route.request().url()).search);
  const n = ++calls;
  if (n === 1) { start(); await held; }
  try { await route.fulfill({ json: { projects: n === 1 ? [...rows].reverse() : rows, hasMore: false } }); }
  finally { if (n === 1) finish(); }
 });
 await closeImport(page); await started;
 await closeImport(page); await expect.poll(() => calls).toBe(2); await page.waitForTimeout(100);
 expect(await handle!.evaluate(node => node.isConnected)).toBe(true);
 expect(await field.evaluate((node, original) => node === original, handle)).toBe(true);
 await expect.poll(() => state(field)).toEqual(before);
 // Repeated reads return one persisted ID each; they do not create list rows
 // or provide any write/adoption authority.
 const repeated = await page.evaluate(async id => Promise.all([1, 2].map(async () => (await (await fetch(`/api/v1/projects/${id}`)).json()).project.id)), ids.project);
 expect(repeated).toEqual([ids.project, ids.project]);
 release(); await completed; await page.waitForLoadState('networkidle');
 await expect.poll(() => state(field)).toEqual(before);
 expect(await handle!.evaluate(node => node.isConnected)).toBe(true);
 await navigate(page, 'projects');
 await expect(page.locator('.project-card h3')).toHaveText(rows.map(row => row.name));
 await page.locator('.project-card').nth(1).locator('.project-open').click();
 await expect(input(page)).toHaveValue(secondDraft);
 expect(await handle!.evaluate(node => node.isConnected)).toBe(false);
 expect((await state(input(page))).field).not.toBe(before.field);
 await navigate(page, `editor/${ids.project}`); await expect(input(page)).toHaveValue(originalDraft);
 expect(consoleErrors).toEqual([]); expect(f.ledger.writes).toEqual([]); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
 await writeFile(`${evidence}/project-identity-list-race.json`, JSON.stringify({ before, repeated, calls, order: rows.map(row => row.id), consoleErrors, ...f.ledger }, null, 2));
});

test('an old account list response cannot restore the old editor or replace the new account draft', async ({ page }) => {
 const consoleErrors: string[] = [];
 const verifiedActors: string[] = [];
 let draft = originalDraft;
 page.on('pageerror', error => { void writeFile(`${evidence}/project-identity-account-error-stack.txt`, error.stack ?? error.message); });
 page.on('console', message => { if (message.type() === 'error') consoleErrors.push(message.text()); });
 const initialList = page.waitForResponse(response => new URL(response.url()).pathname === '/api/v1/projects/page');
 page.on('request', request => { if (new URL(request.url()).pathname === '/api/v1/cache/bootstrap') verifiedActors.push(request.headers()['x-orafo-actor-id']); });
 const f = await prepare(page, { project: true, twoProjects: true, savedDraft: () => draft });
 await expect(input(page)).toHaveValue(originalDraft); await page.waitForLoadState('networkidle');
 const originalHandle = await input(page).elementHandle(), rows: { id: string; name: string }[] = (await (await initialList).json()).projects;
 let start!: () => void, release!: () => void, finish!: () => void, delayed = false;
 const started = new Promise<void>(resolve => { start = resolve; }), held = new Promise<void>(resolve => { release = resolve; }), completed = new Promise<void>(resolve => { finish = resolve; });
 const b = { ...f.session, user: { ...f.session.user, id: 'ba417fb5-0d37-482d-851f-991adbf98511', name: 'B独立用户' }, workspace: { ...f.session.workspace, name: 'B账号同工作室' }, csrfToken: 'project-identity-B-fixture' };
 await page.route('**/api/v1/projects/page?*', async route => {
  if (route.request().method() !== 'GET') return route.fallback();
  const request = route.request(), url = new URL(request.url()), actor = request.headers()['x-orafo-actor-id'];
  f.ledger.reads.push(url.pathname + url.search);
  if (actor === f.session.user.id && !delayed) {
   delayed = true; start(); await held;
   try { await route.fulfill({ json: { projects: [...rows].reverse(), hasMore: false } }); }
   finally { finish(); }
  } else await route.fulfill({ json: { projects: rows, hasMore: false } });
 });
 await closeImport(page); await started;
 draft = secondDraft; f.setSession(b);
 await page.evaluate(() => window.dispatchEvent(new StorageEvent('storage', { key: 'orafo:session-change:v1', newValue: JSON.stringify({ version: 1, source: 'project-identity-other-account', nonce: crypto.randomUUID() }) })));
 await expect.poll(() => verifiedActors.includes(b.user.id)).toBe(true);
 await navigate(page, `editor/${ids.project}`); await expect(input(page)).toHaveValue(secondDraft);
 const newHandle = await input(page).elementHandle();
 expect(await originalHandle!.evaluate(node => node.isConnected)).toBe(false);
 release(); await completed; await page.waitForLoadState('networkidle');
 await expect(input(page)).toHaveValue(secondDraft);
 expect(await input(page).evaluate((node, previous) => node === previous, newHandle)).toBe(true);
 draft = originalDraft; f.setSession(f.session);
 await page.evaluate(() => window.dispatchEvent(new StorageEvent('storage', { key: 'orafo:session-change:v1', newValue: JSON.stringify({ version: 1, source: 'project-identity-return-account', nonce: crypto.randomUUID() }) })));
 await expect.poll(() => verifiedActors.at(-1)).toBe(f.session.user.id);
 await navigate(page, `editor/${ids.project}`); await expect(input(page)).toHaveValue(originalDraft);
 expect(await newHandle!.evaluate(node => node.isConnected)).toBe(false);
 expect(consoleErrors).toEqual([]); expect(f.ledger.writes).toEqual([]); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
 await writeFile(`${evidence}/project-identity-account-race.json`, JSON.stringify({ oldActor: f.session.user.id, newActor: b.user.id, verifiedActors, originalDOMRemoved: true, newDraftRetained: true, returnAccountDraftRetained: true, consoleErrors, ...f.ledger }, null, 2));
});
