import { test, expect, type Page } from '@playwright/test';
import { mkdir } from 'node:fs/promises';
import { prepare, recordLedger } from './help-test-fixtures';

const currentId = '22be2406-10e4-48b8-850c-53d28e59468c', otherId = '66150da7-8b23-46e5-9f5a-2816d740dc87';
const oldPassword = 'fixture-old-secret-1049', newPassword = 'fixture-new-secret-8273';
const panel = (page: Page) => page.locator('section[aria-labelledby="account-security-heading"]');
async function enterPassword(page: Page) {
  await panel(page).getByLabel('当前密码', { exact: true }).fill(oldPassword);
  await panel(page).getByLabel('新密码', { exact: true }).fill(newPassword);
  await panel(page).getByLabel('确认新密码', { exact: true }).fill(newPassword);
}
async function noDurablePassword(page: Page) {
  const raw = await page.evaluate(() => JSON.stringify({ local: { ...localStorage }, session: { ...sessionStorage } }));
  expect(raw).not.toContain(oldPassword); expect(raw).not.toContain(newPassword);
  expect(raw).not.toContain('currentPassword'); expect(raw).not.toContain('newPassword');
}
function row(id: string, workspaceId: string, current: boolean) { return { id, workspaceId, current, createdAt: '2026-10-28T00:00:00Z', expiresAt: '2026-11-28T00:00:00Z' }; }
test.afterEach(recordLedger);

for (const width of [1440, 390, 320]) test(`editor manages only own sessions and password at ${width}`, async ({ page }) => {
  await page.setViewportSize({ width, height: 900 });
  const prepared = await prepare(page, { role: 'editor', startPath: '/#account' });
  let sessions = [row(currentId, prepared.session.workspace.id, true), row(otherId, prepared.session.workspace.id, false)];
  const writes: { method: string; path: string; body: Record<string, unknown>; csrf: string | undefined }[] = [];
  await page.route('**/api/v1/auth/security/**', async route => {
    const request = route.request(), path = new URL(request.url()).pathname;
    if (request.method() === 'GET' && path.endsWith('/sessions')) return route.fulfill({ json: { sessions, truncated: false } });
    expect(request.method()).toBe('POST');
    const body = request.postDataJSON();
    writes.push({ method: request.method(), path, body, csrf: request.headers()['x-csrf-token'] });
    sessions = sessions.filter(value => value.current);
    return route.fulfill({ json: { requestId: body.requestId, kind: path.endsWith('/password') ? 'password' : 'revoke_sessions', revokedSessions: 1 } });
  });
  await expect(panel(page)).toBeVisible();
  await panel(page).getByRole('button', { name: '重新读取会话', exact: true }).click();
  await expect(panel(page).getByText('其他网页登录', { exact: true })).toBeVisible();
  await panel(page).getByRole('button', { name: '撤销此登录', exact: true }).click();
  expect(writes).toHaveLength(0);
  await panel(page).getByRole('button', { name: '确认撤销', exact: true }).click();
  await expect(panel(page).getByText('其他网页登录', { exact: true })).toHaveCount(0);
  expect(writes).toHaveLength(1); expect(writes[0].body.targetSessionId).toBe(otherId);
  sessions.push(row(otherId, prepared.session.workspace.id, false));
  await panel(page).getByRole('button', { name: '重新读取会话', exact: true }).click();
  await expect(panel(page).getByText('其他网页登录', { exact: true })).toBeVisible();
  await enterPassword(page); await noDurablePassword(page);
  await panel(page).getByRole('button', { name: '核对当前密码并修改', exact: true }).click();
  await expect(panel(page).getByText('密码已修改，已撤销 1 个其他网页登录。当前登录保留。', { exact: true })).toBeVisible();
  await expect(panel(page).getByLabel('当前密码', { exact: true })).toHaveValue('');
  expect(writes).toHaveLength(2); expect(writes[1].body.currentPassword).toBe(oldPassword); expect(writes[1].body.newPassword).toBe(newPassword);
  expect(writes.every(value => value.csrf === prepared.session.csrfToken)).toBe(true);
  await noDurablePassword(page);
  await panel(page).getByRole('button', { name: '重新读取会话', exact: true }).focus(); await page.keyboard.press('Tab');
  await expect(panel(page).getByLabel('当前密码', { exact: true })).toBeFocused();
  const geometry = await panel(page).evaluate(element => ({ width: element.clientWidth, scroll: element.scrollWidth, left: element.getBoundingClientRect().left, right: element.getBoundingClientRect().right }));
  expect(geometry.scroll).toBeLessThanOrEqual(geometry.width + 1); expect(geometry.left).toBeGreaterThanOrEqual(0); expect(geometry.right).toBeLessThanOrEqual(width + 1);
  await mkdir(process.env.ORAFO_HELP_EVIDENCE!, { recursive: true }); await page.screenshot({ path: `${process.env.ORAFO_HELP_EVIDENCE}/account-security-${width}.png`, fullPage: true });
  expect(prepared.ledger.writes).toEqual([]); expect(prepared.ledger.unhandled).toEqual([]); expect(prepared.ledger.pageErrors).toEqual([]);
});

test('lost password acknowledgement survives reload without replay or retained password', async ({ page }) => {
  const prepared = await prepare(page, { role: 'editor', startPath: '/#account' });
  let posts = 0, receiptReads = 0, receipt: { requestId: string; kind: string; revokedSessions: number } | null = null;
  await page.route('**/api/v1/auth/security/**', async route => {
    const request = route.request(), path = new URL(request.url()).pathname;
    if (request.method() === 'GET' && path.endsWith('/sessions')) return route.fulfill({ json: { sessions: [row(currentId, prepared.session.workspace.id, true)], truncated: false } });
    if (request.method() === 'GET' && path.includes('/commands/')) { receiptReads++; expect(path.endsWith(receipt!.requestId)).toBe(true); return route.fulfill({ json: receipt }); }
    expect(request.method()).toBe('POST'); expect(path.endsWith('/password')).toBe(true); posts++;
    receipt = { requestId: request.postDataJSON().requestId, kind: 'password', revokedSessions: 0 }; return route.abort('failed');
  });
  await expect(panel(page)).toBeVisible(); await enterPassword(page);
  await panel(page).getByRole('button', { name: '核对当前密码并修改', exact: true }).click();
  await expect(panel(page).getByRole('button', { name: '查询原操作结果', exact: true })).toBeEnabled();
  await noDurablePassword(page); expect(posts).toBe(1); expect(receiptReads).toBe(0);
  await page.reload(); await expect(panel(page).getByRole('button', { name: '查询原操作结果', exact: true })).toBeVisible();
  await expect(panel(page).getByRole('button', { name: '核对当前密码并修改', exact: true })).toBeDisabled();
  await expect(panel(page).getByLabel('当前密码', { exact: true })).toHaveValue(''); expect(posts).toBe(1); expect(receiptReads).toBe(0);
  await panel(page).getByRole('button', { name: '查询原操作结果', exact: true }).click();
  await expect(panel(page).getByText('密码已修改，已撤销 0 个其他网页登录。当前登录保留。', { exact: true })).toBeVisible();
  expect(posts).toBe(1); expect(receiptReads).toBe(1); await noDurablePassword(page);
  expect(prepared.ledger.writes).toEqual([]); expect(prepared.ledger.unhandled).toEqual([]); expect(prepared.ledger.pageErrors).toEqual([]);
});

test('suspended identity and a different actor never submit the previous security draft', async ({ page }) => {
  const prepared = await prepare(page, { role: 'editor', startPath: '/#account' });
  let posts = 0, receiptReads = 0;
  await page.route('**/api/v1/auth/security/**', async route => {
    const request = route.request(), path = new URL(request.url()).pathname;
    if (request.method() === 'GET' && path.endsWith('/sessions')) return route.fulfill({ json: { sessions: [], truncated: false } });
    if (request.method() === 'GET') { receiptReads++; return route.fulfill({ status: 404, json: { code: 'not_found', message: 'original not confirmed' } }); }
    posts++; return route.abort('failed');
  });
  await expect(panel(page)).toBeVisible(); await enterPassword(page);
  await panel(page).getByRole('button', { name: '核对当前密码并修改', exact: true }).click();
  await expect(panel(page).getByRole('button', { name: '查询原操作结果', exact: true })).toBeEnabled();
  const oldJournal = await page.evaluate(() => Object.entries(localStorage).filter(([key]) => key.includes('account-security-command')));
  expect(oldJournal).toHaveLength(1);
  prepared.setSession({ ...prepared.session, user: { ...prepared.session.user, id: 'e2f0cf82-7f88-4610-a168-7166e8690fe4', name: '另一个隔离用户' }, csrfToken: 'other-actor-fixture' });
  await page.evaluate(() => window.dispatchEvent(new StorageEvent('storage', { key: 'orafo:session-change:v1', newValue: JSON.stringify({ version: 1, source: 'separate-window-fixture', nonce: 'suspend-1' }) })));
  await expect(page.getByText('另一个隔离用户', { exact: true }).first()).toBeVisible();
  await expect(panel(page)).toBeVisible(); await expect(panel(page).getByRole('button', { name: '查询原操作结果', exact: true })).toHaveCount(0);
  await expect(panel(page).getByLabel('当前密码', { exact: true })).toHaveValue('');
  expect(posts).toBe(1); expect(receiptReads).toBe(0); await noDurablePassword(page);
  expect(await page.evaluate(() => Object.entries(localStorage).filter(([key]) => key.includes('account-security-command')))).toEqual(oldJournal);
  expect(prepared.ledger.writes).toEqual([]); expect(prepared.ledger.unhandled).toEqual([]); expect(prepared.ledger.pageErrors).toEqual([]);
});

test('a definite password-check rate limit keeps inputs and permits a later explicit attempt', async ({ page }) => {
  const prepared = await prepare(page, { role: 'editor', startPath: '/#account' });
  let posts = 0;
  await page.route('**/api/v1/auth/security/password', async route => {
    expect(route.request().method()).toBe('POST'); posts++;
    return route.fulfill({ status: 429, json: { code: 'rate_limited', message: '密码核对次数过多，请十五分钟后再试' } });
  });
  await expect(panel(page)).toBeVisible(); await enterPassword(page);
  await panel(page).getByRole('button', { name: '核对当前密码并修改', exact: true }).click();
  await expect(panel(page).getByText('密码核对次数过多，请十五分钟后再试。输入仍保留。', { exact: true })).toBeVisible();
  await expect(panel(page).getByLabel('当前密码', { exact: true })).toHaveValue(oldPassword);
  await expect(panel(page).getByRole('button', { name: '核对当前密码并修改', exact: true })).toBeEnabled();
  await expect(panel(page).getByRole('button', { name: '查询原操作结果', exact: true })).toHaveCount(0);
  expect(posts).toBe(1); await noDurablePassword(page);
  expect(prepared.ledger.writes).toEqual([]); expect(prepared.ledger.unhandled).toEqual([]); expect(prepared.ledger.pageErrors).toEqual([]);
});

test('same account changing workspace keeps the unresolved account-wide operation query-only', async ({ page }) => {
  const prepared = await prepare(page, { role: 'editor', startPath: '/#account' });
  let posts = 0, receiptReads = 0, original = '';
  await page.route('**/api/v1/auth/security/**', async route => {
    const request = route.request(), path = new URL(request.url()).pathname;
    if (request.method() === 'GET' && path.endsWith('/sessions')) return route.fulfill({ json: { sessions: [], truncated: false } });
    if (request.method() === 'GET') { receiptReads++; expect(path.endsWith(original)).toBe(true); return route.fulfill({ json: { requestId: original, kind: 'password', revokedSessions: 0 } }); }
    posts++; original = request.postDataJSON().requestId; return route.abort('failed');
  });
  await expect(panel(page)).toBeVisible(); await enterPassword(page);
  await panel(page).getByRole('button', { name: '核对当前密码并修改', exact: true }).click();
  await expect(panel(page).getByRole('button', { name: '查询原操作结果', exact: true })).toBeEnabled();
  prepared.setSession({ ...prepared.session, workspace: { ...prepared.session.workspace, id: '5d087827-3d14-4ce5-9870-7ae955df5876', name: '同账号另一工作室' }, csrfToken: 'same-actor-other-workspace-fixture' });
  await page.evaluate(() => window.dispatchEvent(new StorageEvent('storage', { key: 'orafo:session-change:v1', newValue: JSON.stringify({ version: 1, source: 'separate-window-fixture', nonce: 'workspace-change-1' }) })));
  await expect(page.getByText('同账号另一工作室', { exact: true }).first()).toBeVisible();
  await expect(panel(page).getByRole('button', { name: '查询原操作结果', exact: true })).toBeEnabled();
  await expect(panel(page).getByRole('button', { name: '核对当前密码并修改', exact: true })).toBeDisabled();
  expect(posts).toBe(1); expect(receiptReads).toBe(0);
  await panel(page).getByRole('button', { name: '查询原操作结果', exact: true }).click();
  await expect(panel(page).getByText('密码已修改，已撤销 0 个其他网页登录。当前登录保留。', { exact: true })).toBeVisible();
  expect(posts).toBe(1); expect(receiptReads).toBe(1); await noDurablePassword(page);
  expect(prepared.ledger.writes).toEqual([]); expect(prepared.ledger.unhandled).toEqual([]); expect(prepared.ledger.pageErrors).toEqual([]);
});

test('an already open window recovers another window original without a new POST or clearing its unsent passwords', async ({ page, context }) => {
  const prepared = await prepare(page, { role: 'editor', startPath: '/#account' });
  const other = await context.newPage();
  const second = await prepare(other, { role: 'editor', startPath: '/#account' });
  let posts = 0, receiptReads = 0, original = '';
  const routes = async (target: Page) => target.route('**/api/v1/auth/security/**', async route => {
    const request = route.request(), path = new URL(request.url()).pathname;
    if (request.method() === 'GET' && path.endsWith('/sessions')) return route.fulfill({ json: { sessions: [row(currentId, prepared.session.workspace.id, true)], truncated: false } });
    if (request.method() === 'GET') {
      receiptReads++; expect(path).toBe('/api/v1/auth/security/commands/' + original);
      return route.fulfill({ json: { requestId: original, kind: 'password', revokedSessions: 0 } });
    }
    expect(request.method()).toBe('POST'); expect(path).toBe('/api/v1/auth/security/password');
    posts++; if (!original) original = request.postDataJSON().requestId;
    return route.abort('failed');
  });
  await routes(page); await routes(other);
  try {
    await expect(panel(page)).toBeVisible(); await expect(panel(other)).toBeVisible();
    await enterPassword(page); await enterPassword(other);
    await panel(page).getByRole('button', { name: '核对当前密码并修改', exact: true }).click();
    await expect(panel(page).getByRole('button', { name: '查询原操作结果', exact: true })).toBeEnabled();
    // Wait for the browser's real storage event to expose the foreign original.
    await expect(panel(other).getByText('另有 1 份窗口草稿，均已保留', { exact: true })).toBeVisible();
    const submit = panel(other).getByRole('button', { name: '核对当前密码并修改', exact: true });
    if (await submit.isEnabled()) await submit.click();
    await expect.poll(() => posts, { message: 'An unresolved account-wide original forbids a new command from another open window' }).toBe(1);
    await expect(submit).toBeDisabled(); await expect(panel(other)).toContainText(original);
    expect(receiptReads).toBe(0); await noDurablePassword(page); await noDurablePassword(other);
    await panel(other).getByRole('button', { name: '查询原操作结果', exact: true }).click();
    await expect(panel(other).getByText('密码已修改，已撤销 0 个其他网页登录。当前登录保留。', { exact: true })).toBeVisible();
    await expect(panel(other).getByLabel('当前密码', { exact: true })).toHaveValue(oldPassword);
    await expect(panel(other).getByLabel('新密码', { exact: true })).toHaveValue(newPassword);
    await expect(panel(other).getByLabel('确认新密码', { exact: true })).toHaveValue(newPassword);
    await expect(submit).toBeEnabled(); expect(posts).toBe(1); expect(receiptReads).toBe(1);
    await noDurablePassword(page); await noDurablePassword(other);
    for (const fixture of [prepared, second]) {
      expect(fixture.ledger.writes).toEqual([]); expect(fixture.ledger.unhandled).toEqual([]); expect(fixture.ledger.pageErrors).toEqual([]);
    }
  } finally { await other.close(); }
});
