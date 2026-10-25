import { expect, test } from '@playwright/test';
import { prepare, recordLedger } from './help-test-fixtures';

const profile = (id: string, name: string) => ({ id, handle: name === 'A公开昵称' ? 'account-a' : 'account-b', displayName: name, bio: `${name}的本人资料`, revision: 1 });
const notice = (page: import('@playwright/test').Page) => page.evaluate(() => window.dispatchEvent(new StorageEvent('storage', { key: 'orafo:session-change:v1', newValue: JSON.stringify({ version: 1, source: 'community-account-other-tab', nonce: crypto.randomUUID() }) })));
const navigate = (page: import('@playwright/test').Page, hash: string) => page.evaluate(hash => { location.hash = hash; }, hash);
test.afterEach(recordLedger);

for (const width of [1280, 390, 320]) test(`ordinary public-route account profile is bound to its actor at ${width}`, async ({ page }) => {
 await page.setViewportSize({ width, height: 840 });
 const f = await prepare(page, { savedDraft: '' });
 await page.route('**/api/v1/community/**', async route => {
  const req = route.request(), path = new URL(req.url()).pathname;
  if (req.method() !== 'GET') { f.ledger.writes.push(`${req.method()} ${path}`); return route.abort('blockedbyclient'); }
  f.ledger.reads.push(path);
  expect(req.headers()['x-orafo-actor-id']).toBe(f.session.user.id);
  expect(req.headers()['x-orafo-workspace-id']).toBe(f.session.workspace.id);
  if (path === '/api/v1/community/me/capabilities') return route.fulfill({ json: { moderator: false } });
  if (path === '/api/v1/community/me/profile') return route.fulfill({ json: profile(f.session.user.id, 'A公开昵称') });
  f.ledger.unhandled.push(path); return route.abort('blockedbyclient');
 });
 await navigate(page, '#community-profile');
 await expect(page.getByLabel('公开昵称', { exact: true })).toHaveValue('A公开昵称');
 await expect(page.getByRole('textbox', { name: '简介', exact: true })).toHaveValue('A公开昵称的本人资料');
 expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
 expect(f.ledger.writes).toEqual([]); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

test('a real external account notice hides the previous community and rejects its late private profile', async ({ page }) => {
 const f = await prepare(page, { savedDraft: '' });
 const b = { ...f.session, user: { ...f.session.user, id: 'ba417fb5-0d37-482d-851f-991adbf98511', name: '社区B' }, csrfToken: 'community-B-fixture' };
 let aReads = 0, holdAuth = false;
 let startProfile!: () => void, finishProfile!: () => void, releaseProfile!: () => void, startAuth!: () => void, releaseAuth!: () => void;
 const profileStarted = new Promise<void>(r => { startProfile = r; }), profileGate = new Promise<void>(r => { releaseProfile = r; }), profileDone = new Promise<void>(r => { finishProfile = r; });
 const authStarted = new Promise<void>(r => { startAuth = r; }), authGate = new Promise<void>(r => { releaseAuth = r; });
 await page.route('**/api/v1/auth/session', async route => {
  if (!holdAuth) return route.fallback();
  f.ledger.reads.push('/api/v1/auth/session'); startAuth(); await authGate; return route.fulfill({ json: b });
 });
 await page.route('**/api/v1/community/**', async route => {
  const req = route.request(), path = new URL(req.url()).pathname, actor = req.headers()['x-orafo-actor-id'];
  if (req.method() !== 'GET') { f.ledger.writes.push(`${req.method()} ${path}`); return route.abort('blockedbyclient'); }
  f.ledger.reads.push(path);
  if (path === '/api/v1/community/me/capabilities') return route.fulfill({ json: { moderator: false } });
  if (path === '/api/v1/community/feed') return route.fulfill({ json: { items: [] } });
  if (path === '/api/v1/community/me/profile') {
   expect([f.session.user.id, b.user.id]).toContain(actor);
   if (actor === f.session.user.id && ++aReads === 2) {
    startProfile(); await profileGate;
    try { await route.fulfill({ json: profile(f.session.user.id, 'A公开昵称') }); } finally { finishProfile(); }
    return;
   }
   return route.fulfill({ json: profile(actor!, actor === b.user.id ? 'B公开昵称' : 'A公开昵称') });
  }
  f.ledger.unhandled.push(path); return route.abort('blockedbyclient');
 });
 await navigate(page, '#community-profile'); await expect(page.getByLabel('公开昵称', { exact: true })).toHaveValue('A公开昵称');
 const feed = page.waitForResponse(response => new URL(response.url()).pathname === '/api/v1/community/feed');
 await navigate(page, '#community'); await feed;
 await expect(page.getByLabel('公开昵称', { exact: true })).toHaveCount(0);
 await navigate(page, '#community-profile'); await profileStarted;
 holdAuth = true; f.setSession(b); await notice(page); await authStarted;
 await expect(page.getByLabel('公开昵称', { exact: true })).toHaveCount(0);
 await expect(page.getByText('正在打开社区…')).toBeVisible();
 holdAuth = false; releaseAuth();
 await expect(page.getByLabel('公开昵称', { exact: true })).toHaveValue('B公开昵称');
 releaseProfile(); await profileDone; await page.waitForLoadState('networkidle');
 await expect(page.getByLabel('公开昵称', { exact: true })).toHaveValue('B公开昵称');
 await expect(page.getByRole('textbox', { name: '简介', exact: true })).toHaveValue('B公开昵称的本人资料');
 f.setSession(f.session); await notice(page);
 await expect(page.getByLabel('公开昵称', { exact: true })).toHaveValue('A公开昵称');
 expect(f.ledger.writes).toEqual([]); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

test('an anonymous public reader does not request private community records', async ({ page }) => {
 const f = await prepare(page, { savedDraft: '' });
 await page.route('**/api/v1/auth/session', route => { f.ledger.reads.push('/api/v1/auth/session'); return route.fulfill({ status: 401, json: { code: 'unauthorized', message: '隔离匿名读者' } }); });
 await page.route('**/api/v1/community/**', route => {
  const req = route.request(), path = new URL(req.url()).pathname;
  if (req.method() !== 'GET') { f.ledger.writes.push(`${req.method()} ${path}`); return route.abort('blockedbyclient'); }
  f.ledger.reads.push(path);
  if (path === '/api/v1/community/feed') return route.fulfill({ json: { items: [] } });
  f.ledger.unhandled.push(path); return route.abort('blockedbyclient');
 });
 await page.goto('/#community');
 await expect(page.getByRole('button', { name: '登录', exact: true })).toBeVisible();
 expect(f.ledger.reads.filter(p => p.startsWith('/api/v1/community/me/'))).toEqual([]);
 await navigate(page, '#community-profile');
 await expect(page.getByRole('heading', { name: '登录后，接着看你的内容' })).toBeVisible();
 expect(f.ledger.writes).toEqual([]); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

test('a failed session recheck keeps old personal records hidden until explicit successful retry', async ({ page }) => {
 const f = await prepare(page, { savedDraft: '' });
 let fail = false;
 await page.route('**/api/v1/auth/session', route => {
  if (!fail) return route.fallback();
  f.ledger.reads.push('/api/v1/auth/session');
  return route.fulfill({ status: 503, json: { code: 'unavailable', message: '隔离登录状态读取失败' } });
 });
 await page.route('**/api/v1/community/**', route => {
  const req = route.request(), path = new URL(req.url()).pathname;
  if (req.method() !== 'GET') { f.ledger.writes.push(`${req.method()} ${path}`); return route.abort('blockedbyclient'); }
  f.ledger.reads.push(path);
  if (path === '/api/v1/community/me/capabilities') return route.fulfill({ json: { moderator: false } });
  if (path === '/api/v1/community/me/profile') return route.fulfill({ json: profile(f.session.user.id, 'A公开昵称') });
  f.ledger.unhandled.push(path); return route.abort('blockedbyclient');
 });
 await navigate(page, '#community-profile'); await expect(page.getByLabel('公开昵称', { exact: true })).toHaveValue('A公开昵称');
 fail = true; await notice(page);
 await expect(page.getByRole('button', { name: '重新读取登录状态', exact: true })).toBeVisible();
 await expect(page.getByLabel('公开昵称', { exact: true })).toHaveCount(0);
 fail = false; await page.getByRole('button', { name: '重新读取登录状态', exact: true }).click();
 await expect(page.getByLabel('公开昵称', { exact: true })).toHaveValue('A公开昵称');
 expect(f.ledger.writes).toEqual([]); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

test('quota failure before a community write retains the user input and sends no operation', async ({ page }) => {
 const f = await prepare(page, { savedDraft: '' });
 await page.evaluate(() => {
  const original = Storage.prototype.setItem;
  Storage.prototype.setItem = function(key: string, value: string) {
   if (this === sessionStorage && key.startsWith('orafo:community:pending:v2:')) throw new DOMException('fixture storage quota', 'QuotaExceededError');
   return original.call(this, key, value);
  };
 });
 await page.route('**/api/v1/community/**', route => {
  const req = route.request(), path = new URL(req.url()).pathname;
  if (req.method() !== 'GET') { f.ledger.writes.push(`${req.method()} ${path}`); return route.abort('blockedbyclient'); }
  f.ledger.reads.push(path);
  if (path === '/api/v1/community/me/capabilities') return route.fulfill({ json: { moderator: false } });
  if (path === '/api/v1/community/me/profile') return route.fulfill({ json: profile(f.session.user.id, 'A公开昵称') });
  f.ledger.unhandled.push(path); return route.abort('blockedbyclient');
 });
 await navigate(page, '#community-profile'); await expect(page.getByLabel('公开昵称', { exact: true })).toHaveValue('A公开昵称');
 await page.getByLabel('公开昵称', { exact: true }).fill('尚未发送的新名字');
 await page.getByRole('button', { name: '保存公开资料', exact: true }).click();
 await expect(page.getByText('原操作编号尚未安全保存或核对。输入已保留，没有发送新的操作。', { exact: true })).toBeVisible();
 await expect(page.getByLabel('公开昵称', { exact: true })).toHaveValue('尚未发送的新名字');
 expect(f.ledger.writes).toEqual([]); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});
