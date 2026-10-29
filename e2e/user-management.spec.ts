import { expect, test, type Locator, type Page } from '@playwright/test';
import { managementFixture } from './user-management-fixtures';
import { recordLedger } from './help-test-fixtures';

async function openManagement(page: Page, kind: 'members' | 'keys') {
  await page.locator('.account-management-list button').filter({ hasText: kind === 'members' ? '工作室成员' : '访问密钥' }).click();
  const dialog = page.getByRole('dialog', { name: kind === 'members' ? '工作室成员' : '访问密钥', exact: true });
  await expect(dialog).toBeVisible();
  await expect(dialog).toHaveAttribute('data-state', 'open');
  return dialog;
}
async function closeManagement(page: Page, dialog: Locator, kind: 'members' | 'keys', saved = false) {
  await dialog.getByRole('button', { name: kind === 'members' ? '关闭成员管理' : '关闭密钥管理', exact: true }).click();
  if (saved) {
    const confirm = page.getByRole('alertdialog');
    await expect(confirm).toBeVisible();
    await confirm.getByRole('button', { name: '我已保存，关闭', exact: true }).click();
  }
  await expect(dialog).toBeHidden();
}
async function assertBounds(page: Page, dialog: Locator) {
  const box = await dialog.boundingBox(); expect(box).not.toBeNull();
  const size = page.viewportSize()!;
  expect(box!.x).toBeGreaterThanOrEqual(-1); expect(box!.y).toBeGreaterThanOrEqual(-1);
  expect(box!.x + box!.width).toBeLessThanOrEqual(size.width + 1); expect(box!.y + box!.height).toBeLessThanOrEqual(size.height + 1);
  expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(1);
  expect(await dialog.evaluate(element => element.scrollWidth - element.clientWidth)).toBeLessThanOrEqual(1);
}
async function assertNoStoredSecret(page: Page, secrets: string[]) {
  const values = await page.evaluate(() => [localStorage, sessionStorage].flatMap(storage => Array.from({ length: storage.length }, (_, index) => storage.getItem(storage.key(index)!) ?? '')));
  for (const secret of secrets) expect(values.some(value => value.includes(secret))).toBe(false);
}

for (const width of [1280, 390, 320]) test(`普通App成员确认、邀请与本人密钥 ${width}`, async ({ page }, info) => {
  await page.setViewportSize({ width, height: 640 });
  const f = await managementFixture(page);
  try {
    let dialog = await openManagement(page, 'members');
    await dialog.getByRole('textbox', { name: '搜索成员', exact: true }).fill(f.owner.name);
    await expect(dialog.getByText('本人', { exact: true })).toBeVisible();
    await expect(dialog.getByRole('button', { name: '停用', exact: true })).toBeDisabled();
    await dialog.getByRole('textbox', { name: '搜索成员', exact: true }).fill(f.target.name);
    await dialog.getByRole('combobox', { name: `${f.target.name}的角色`, exact: true }).selectOption('editor');
    const change = page.getByRole('alertdialog'); await expect(change).toContainText(f.target.name);
    expect(f.writes).toEqual([]);
    await change.getByRole('button', { name: '确认更改角色', exact: true }).click();
    await expect.poll(() => f.target.role).toBe('editor');
    expect(f.writes[0]).toMatchObject({ method: 'PATCH', path: `/api/v1/members/${f.target.id}`, body: { role: 'editor', expectedRevision: 7 } });
    await assertBounds(page, dialog);
    await info.attach('members', { body: await dialog.screenshot(), contentType: 'image/png' });
    await dialog.getByRole('tab', { name: '邀请', exact: true }).click();
    await dialog.getByRole('button', { name: '生成邀请链接', exact: true }).click();
    await expect(dialog.getByRole('textbox', { name: '邀请链接', exact: true })).toHaveValue(/\/invite#token=fixture-only-invite-/);
    await expect(dialog.getByRole('textbox', { name: '邀请链接', exact: true })).toBeInViewport({ ratio: 1 });
    await expect(dialog.getByRole('textbox', { name: '邀请链接', exact: true })).toBeFocused();
    expect(f.invitations).toHaveLength(1);
    await assertNoStoredSecret(page, f.oneTimeValues);
    await assertBounds(page, dialog);
    await closeManagement(page, dialog, 'members', true);
    dialog = await openManagement(page, 'keys');
    const keyName = `批处理只读密钥${width}`;
    await dialog.getByRole('textbox', { name: '密钥名称', exact: true }).fill(keyName);
    await dialog.getByRole('button', { name: '签发密钥', exact: true }).click();
    await expect(dialog.getByRole('textbox', { name: '新签发的密钥', exact: true })).toHaveValue(/fixture-only-key-/);
    await expect(dialog.getByRole('textbox', { name: '新签发的密钥', exact: true })).toBeInViewport({ ratio: 1 });
    await expect(dialog.getByRole('textbox', { name: '新签发的密钥', exact: true })).toBeFocused();
    await assertNoStoredSecret(page, f.oneTimeValues);
    await assertBounds(page, dialog);
    await info.attach('keys', { body: await dialog.screenshot(), contentType: 'image/png' });
    await closeManagement(page, dialog, 'keys', true);
    dialog = await openManagement(page, 'keys');
    await expect(dialog.getByRole('textbox', { name: '新签发的密钥', exact: true })).toHaveCount(0);
    await dialog.getByRole('textbox', { name: '搜索密钥', exact: true }).fill(keyName);
    await dialog.getByRole('button', { name: '停用', exact: true }).click();
    expect(f.writes.filter(write => write.method === 'DELETE')).toHaveLength(0);
    await page.getByRole('alertdialog').getByRole('button', { name: '确认停用密钥', exact: true }).click();
    await expect.poll(() => f.keys.find(key => key.name === keyName)?.revokedAt).not.toBeNull();
    expect(f.writes.filter(write => write.method === 'POST')).toHaveLength(2);
    expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
  } finally { await recordLedger({ page }, info); }
});

for (const kind of ['keys', 'members'] as const) test(`创建${kind === 'keys' ? '密钥' : '邀请'}失响只核对原ID，不重复创建`, async ({ page }, info) => {
  const f = await managementFixture(page);
  const path = kind === 'keys' ? '/api/v1/auth/tokens' : '/api/v1/invitations';
  f.failNext('POST', path, 'lost');
  try {
    const dialog = await openManagement(page, kind);
    if (kind === 'keys') await dialog.getByRole('textbox', { name: '密钥名称', exact: true }).fill('原请求需要核对');
    else await dialog.getByRole('tab', { name: '邀请', exact: true }).click();
    await dialog.getByRole('button', { name: kind === 'keys' ? '签发密钥' : '生成邀请链接', exact: true }).click();
    const recover = dialog.getByRole('button', { name: kind === 'keys' ? '核对原密钥' : '核对原邀请', exact: true });
    await expect(recover).toBeVisible();
    const requests = () => f.writes.filter(write => write.method === 'POST' && write.path === path);
    expect(requests()).toHaveLength(1);
    const id = requests()[0].body!.clientRequestId as string; expect(id).toMatch(/^[0-9a-f-]{36}$/i);
    await recover.click();
    await expect(dialog.getByRole('button', { name: kind === 'keys' ? '停用原密钥' : '收回原邀请', exact: true })).toBeVisible();
    expect(f.ledger.reads).toContain(`${path}/${id}`);
    expect(requests()).toHaveLength(1);
    await expect(dialog.getByRole('textbox', { name: kind === 'keys' ? '新签发的密钥' : '邀请链接', exact: true })).toHaveCount(0);
    expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
  } finally { await recordLedger({ page }, info); }
});

for (const kind of ['keys', 'members'] as const) test(`保存后密集关闭重开${kind === 'keys' ? '密钥' : '成员'}窗口不被旧关闭影响`, async ({ page }, info) => {
  const f = await managementFixture(page), key = kind === 'keys';
  try {
    let dialog = await openManagement(page, kind);
    if (key) await dialog.getByRole('textbox', { name: '密钥名称', exact: true }).fill('密集重开原密钥');
    else await dialog.getByRole('tab', { name: '邀请', exact: true }).click();
    await dialog.getByRole('button', { name: key ? '签发密钥' : '生成邀请链接', exact: true }).click();
    const content = key ? '新签发的密钥' : '邀请链接';
    await expect(dialog.getByRole('textbox', { name: content, exact: true })).toHaveValue(key ? /fixture-only-key-/ : /fixture-only-invite-/);
    await closeManagement(page, dialog, kind, true);
    for (let count = 0; count < 8; count++) {
      dialog = await openManagement(page, kind);
      await expect(dialog.getByRole('textbox', { name: content, exact: true })).toHaveCount(0);
      await expect(dialog.getByRole('button', { name: key ? '关闭密钥管理' : '关闭成员管理', exact: true })).toBeEnabled();
      await closeManagement(page, dialog, kind);
    }
    expect(f.writes.filter(write => write.method === 'POST')).toHaveLength(1);
    await assertNoStoredSecret(page, f.oneTimeValues);
    expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
  } finally { await recordLedger({ page }, info); }
});

for (const width of [1280, 390, 320]) for (const kind of ['keys', 'members'] as const) test(`一次性${kind === 'keys' ? '密钥' : '邀请'}先明确保存再继续 ${width}`, async ({ page }, info) => {
  await page.setViewportSize({ width, height: 640 });
  const f = await managementFixture(page), key = kind === 'keys';
  try {
    const dialog = await openManagement(page, kind);
    if (key) await dialog.getByRole('textbox', { name: '密钥名称', exact: true }).fill('首个一次性内容A');
    else await dialog.getByRole('tab', { name: '邀请', exact: true }).click();
    const create = dialog.getByRole('button', { name: key ? '签发密钥' : '生成邀请链接', exact: true });
    const secret = dialog.getByRole('textbox', { name: key ? '新签发的密钥' : '邀请链接', exact: true });
    const posts = () => f.writes.filter(write => write.method === 'POST');
    await create.click();
    await expect(secret).toHaveValue(key ? /fixture-only-key-/ : /fixture-only-invite-/);
    await expect(secret).toBeInViewport({ ratio: 1 });
    const original = await secret.inputValue();
    await page.evaluate(() => Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText: async () => undefined } }));
    await dialog.getByRole('button', { name: key ? '复制密钥' : '复制链接', exact: true }).click();
    await expect(create).toBeDisabled();
    await expect(secret).toHaveValue(original);
    if (key) await dialog.getByRole('textbox', { name: '密钥名称', exact: true }).fill('待提交的新输入B');
    else await dialog.getByRole('combobox', { name: '邀请角色', exact: true }).selectOption('editor');
    await expect(create).toBeDisabled();
    // Exercise the actual submit handler as well as its disabled button.
    await dialog.locator('form').last().evaluate(form => form.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true })));
    await expect(secret).toHaveValue(original);
    expect(posts()).toHaveLength(1);
    await dialog.getByRole('button', { name: '我已保存，继续', exact: true }).click();
    await page.getByRole('alertdialog').getByRole('button', { name: '返回检查', exact: true }).click();
    await expect(secret).toHaveValue(original);
    expect(posts()).toHaveLength(1);
    await dialog.getByRole('button', { name: '我已保存，继续', exact: true }).click();
    await page.getByRole('alertdialog').getByRole('button', { name: '确认已保存，继续', exact: true }).click();
    await expect(secret).toHaveCount(0);
    await expect(create).toBeEnabled();
    expect(posts()).toHaveLength(1);
    if (key) await expect(dialog.getByRole('textbox', { name: '密钥名称', exact: true })).toHaveValue('待提交的新输入B');
    else await expect(dialog.getByRole('combobox', { name: '邀请角色', exact: true })).toHaveValue('editor');
    await create.click();
    await expect(secret).toHaveValue(key ? /fixture-only-key-/ : /fixture-only-invite-/);
    await expect(secret).not.toHaveValue(original);
    await expect(secret).toBeInViewport({ ratio: 1 });
    expect(posts()).toHaveLength(2);
    expect(posts()[1].body!.clientRequestId).not.toBe(posts()[0].body!.clientRequestId);
    await assertNoStoredSecret(page, f.oneTimeValues);
    expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
  } finally { await recordLedger({ page }, info); }
});

test('原角色版本冲突后保留当前事实，不静默再提交', async ({ page }, info) => {
  const f = await managementFixture(page);
  try {
    const dialog = await openManagement(page, 'members');
    const select = dialog.getByRole('combobox', { name: `${f.target.name}的角色`, exact: true });
    await expect(select).toHaveValue('viewer');
    f.target.revision = 8;
    await select.selectOption('reviewer');
    await page.getByRole('alertdialog').getByRole('button', { name: '确认更改角色', exact: true }).click();
    await expect.poll(() => f.writes.length).toBe(1);
    expect(f.writes[0].body).toMatchObject({ role: 'reviewer', expectedRevision: 7 });
    await expect(dialog.getByRole('alert')).toContainText(/版本|重新读取/);
    await expect(select).toHaveValue('viewer');
    expect(f.target.role).toBe('viewer'); expect(f.writes).toHaveLength(1);
    expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
  } finally { await recordLedger({ page }, info); }
});

test('离开后迟到的签发结果不回灌新窗口，不丢原请求', async ({ page }, info) => {
  const f = await managementFixture(page), gate = f.delayNext('POST', '/api/v1/auth/tokens');
  try {
    let dialog = await openManagement(page, 'keys');
    await dialog.getByRole('textbox', { name: '密钥名称', exact: true }).fill('等待中的原密钥');
    await dialog.getByRole('button', { name: '签发密钥', exact: true }).click(); await gate.started;
    await page.evaluate(() => { location.hash = '#projects'; }); await expect(dialog).toBeHidden();
    await page.evaluate(() => { location.hash = '#account'; }); dialog = await openManagement(page, 'keys');
    gate.release();
    await expect(dialog.getByRole('button', { name: '核对原密钥', exact: true })).toBeVisible();
    await expect(dialog.getByRole('textbox', { name: '新签发的密钥', exact: true })).toHaveCount(0);
    await dialog.getByRole('button', { name: '核对原密钥', exact: true }).click();
    await expect(dialog.getByRole('button', { name: '停用原密钥', exact: true })).toBeVisible();
    expect(f.writes.filter(write => write.method === 'POST')).toHaveLength(1);
    await assertNoStoredSecret(page, f.oneTimeValues);
    expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
  } finally { gate.release(); await recordLedger({ page }, info); }
});

test('非所有者只读成员，但仍能明确停用本人旧密钥', async ({ page }, info) => {
  const f = await managementFixture(page), owner = f.session;
  f.setSession({ ...owner, role: 'editor', user: { ...owner.user, role: 'editor' }, workspace: { ...owner.workspace, role: 'editor' } });
  const response = page.waitForResponse(value => new URL(value.url()).pathname === '/api/v1/auth/session' && value.status() === 200);
  await page.evaluate(() => window.dispatchEvent(new StorageEvent('storage', { key: 'orafo:session-change:v1', newValue: JSON.stringify({ version: 1, source: 'management-test', nonce: crypto.randomUUID() }) })));
  await response;
  try {
    let dialog = await openManagement(page, 'members');
    await expect(dialog.getByRole('tab', { name: '邀请', exact: true })).toHaveCount(0);
    await expect(dialog.getByRole('combobox', { name: `${f.target.name}的角色`, exact: true })).toHaveCount(0);
    await closeManagement(page, dialog, 'members');
    dialog = await openManagement(page, 'keys');
    await expect(dialog.locator('button[type="submit"]:enabled')).toHaveCount(0);
    await dialog.getByRole('button', { name: '停用', exact: true }).click();
    await page.getByRole('alertdialog').getByRole('button', { name: '确认停用密钥', exact: true }).click();
    await expect.poll(() => f.keys[0].revokedAt).not.toBeNull();
    expect(f.writes).toEqual([{ method: 'DELETE', path: `/api/v1/auth/tokens/${f.keys[0].id}`, body: null }]);
    expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
  } finally { await recordLedger({ page }, info); }
});

test('无法保存非秘密原请求时不发送新的签发', async ({ page }, info) => {
  await page.addInitScript(() => {
    const original = Storage.prototype.setItem;
    Storage.prototype.setItem = function(key, value) { if (key.startsWith('orafo:account-create:v1:')) throw new DOMException('Fixture storage is full', 'QuotaExceededError'); return original.call(this, key, value); };
  });
  const f = await managementFixture(page);
  try {
    const dialog = await openManagement(page, 'keys');
    await dialog.getByRole('textbox', { name: '密钥名称', exact: true }).fill('未发送的创建请求');
    await dialog.getByRole('button', { name: '签发密钥', exact: true }).click();
    await expect(dialog.getByRole('alert')).toContainText(/记录|保存|浏览器/);
    expect(f.writes).toEqual([]);
    expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
  } finally { await recordLedger({ page }, info); }
});

test('独立成员初读不被邀请创建失效，回成员继续显示真实加载结果', async ({ page }, info) => {
  const f = await managementFixture(page), gate = f.delayNext('GET', '/api/v1/members');
  try {
    const dialog = await openManagement(page, 'members'); await gate.started;
    await dialog.getByRole('tab', { name: '邀请', exact: true }).click();
    await dialog.getByRole('button', { name: '生成邀请链接', exact: true }).click();
    await expect(dialog.getByRole('textbox', { name: '邀请链接', exact: true })).toBeVisible();
    await dialog.getByRole('tab', { name: /^成员/ }).click();
    await expect(dialog.getByText(/正在读取成员/)).toBeVisible();
    gate.release();
    await expect(dialog.locator('.account-access-row').filter({ hasText: f.owner.name })).toBeVisible();
    await expect(dialog.getByText(/正在读取成员/)).toHaveCount(0);
    expect(f.writes.filter(write => write.method === 'POST')).toHaveLength(1);
    await assertNoStoredSecret(page, f.oneTimeValues);
    expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
  } finally { gate.release(); await recordLedger({ page }, info); }
});

test('邀请读取错误不伪装成空列表，重试不影响成员和不产生写入', async ({ page }, info) => {
  const f = await managementFixture(page);
  try {
    const dialog = await openManagement(page, 'members');
    await expect(dialog.locator('.account-access-row').filter({ hasText: f.owner.name })).toBeVisible();
    await dialog.getByRole('tab', { name: '邀请', exact: true }).click();
    const inviteSection = dialog.getByRole('region', { name: '工作室邀请', exact: true });
    await expect(inviteSection.getByText('当前没有符合条件的邀请。', { exact: true })).toBeVisible();
    // Opening a tab may intentionally refresh its initial read. Fail the visible
    // explicit refresh so this case checks an actual displayed error state.
    // The shared HTTP client retries transient GET once. Exhaust both reads;
    // the later explicit retry must then succeed without any mutation.
    f.failNext('GET', '/api/v1/invitations', 'unavailable', 2);
    await inviteSection.getByRole('button', { name: '刷新邀请', exact: true }).click();
    await expect(inviteSection.getByRole('alert')).toBeVisible();
    await expect(inviteSection.getByText('还没有邀请。')).toHaveCount(0);
    await inviteSection.getByRole('button', { name: '重读邀请', exact: true }).click();
    await expect(inviteSection.getByRole('alert')).toHaveCount(0);
    await dialog.getByRole('tab', { name: /^成员/ }).click();
    await expect(dialog.locator('.account-access-row').filter({ hasText: f.owner.name })).toBeVisible();
    expect(f.writes).toEqual([]);
    expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
  } finally { await recordLedger({ page }, info); }
});
