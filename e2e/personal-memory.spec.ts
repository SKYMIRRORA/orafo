import { expect, test, type Page } from '@playwright/test';
import { recordLedger } from './help-test-fixtures';
import { memoryFixture } from './personal-memory-fixture';
const settings = (page: Page) => page.getByLabel('个人智能体设置', { exact: true });
const personal = (page: Page) => page.getByRole('dialog', { name: '个人智能体', exact: true });
const workspace = (page: Page) => personal(page).getByRole('region', { name: '小拍个人智能体工作区', exact: true });
test.afterEach(recordLedger);
async function openSettings(page: Page) {
  if (!(await page.getByRole('button', { name: '设置', exact: true }).isVisible())) await page.getByRole('button', { name: 'Toggle Sidebar', exact: true }).click();
  await page.getByRole('button', { name: '设置', exact: true }).click();
  await page.getByRole('tab', { name: '个人智能体', exact: true }).click();
  await expect(settings(page).getByRole('textbox', { name: '助手名字', exact: true })).toBeEnabled();
}
async function rememberIntent(page: Page, text: string) {
  await workspace(page).getByRole('textbox', { name: '给个人智能体的请求', exact: true }).fill(text);
  await workspace(page).getByRole('button', { name: '发送给个人智能体', exact: true }).click();
  await expect(page.getByRole('region', { name: '个人记忆审阅', exact: true })).toBeVisible();
}
test('correction-chain and CAS refusals preserve successful read state and original input', async ({ page }) => {
  const f = await memoryFixture(page, true); await openSettings(page);
  const old = settings(page).locator('.pa-memories>li').filter({ hasText: f.original.text });
  await old.getByRole('button', { name: '启用', exact: true }).click();
  await expect(settings(page).getByRole('alert')).toContainText('更正链已有启用');
  await expect(settings(page)).not.toContainText('内容还没有读出来'); await expect(settings(page).getByRole('region', { name: '下一轮怎么用', exact: true })).toBeVisible();
  const current = settings(page).locator('.pa-memories>li').filter({ hasText: f.corrected.text });
  await current.getByRole('button', { name: '编辑', exact: true }).click(); const text = settings(page).getByRole('textbox', { name: '修改个人记忆', exact: true }); await text.fill('保留当前修改'); f.failNextCAS();
  await settings(page).getByRole('button', { name: '保存修改', exact: true }).click();
  await expect(settings(page).getByRole('alert')).toContainText('版本已变化'); await expect(text).toHaveValue('保留当前修改'); await expect(settings(page)).not.toContainText('内容还没有读出来');
  expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

test('successful mutation and failed current read remain distinct until explicit refresh', async ({ page }) => {
  const f = await memoryFixture(page, true); await openSettings(page); f.failReads(503);
  const current = settings(page).locator('.pa-memories>li').filter({ hasText: f.corrected.text });
  await current.getByRole('button', { name: '停用', exact: true }).click();
  await expect(settings(page).locator('.pa-notice')).toContainText('个人记忆已更新');
  await expect(settings(page)).toContainText('待读取 / 256');
  await expect(settings(page).getByRole('region', { name: '下一轮怎么用', exact: true })).toHaveCount(0);
  expect(f.rows(f.session.user.id).find(value => value.id === f.corrected.id)?.status).toBe('inactive');
  const before = f.commands.length; f.failReads();
  await settings(page).getByRole('button', { name: '刷新', exact: true }).click();
  await expect(settings(page).getByRole('region', { name: '下一轮怎么用', exact: true })).toBeVisible();
  await expect(current.getByRole('button', { name: '启用', exact: true })).toBeEnabled(); expect(f.commands).toHaveLength(before);
  expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

for (const width of [1280, 390, 320]) test(`normal App natural remember correct cancel forget and refresh at ${width}`, async ({ page }) => {
  await page.setViewportSize({ width, height: 900 }); const f = await memoryFixture(page); await openSettings(page);
  await settings(page).getByRole('button', { name: '打开个人智能体对话', exact: true }).click();
  await workspace(page).getByRole('checkbox', { name: '使用个人记忆', exact: true }).uncheck();
  await expect(workspace(page).getByRole('checkbox', { name: '使用个人记忆', exact: true })).not.toBeChecked();
  await rememberIntent(page, '记住：我偏好自然光'); const review = page.getByRole('region', { name: '个人记忆审阅', exact: true });
  await review.getByRole('button', { name: '保存这条记忆', exact: true }).click();
  await expect(review).toHaveCount(0); expect(f.commands).toHaveLength(1); const first = f.rows(f.session.user.id)[0];
  await rememberIntent(page, '更正偏好：我偏好侧光'); await review.getByRole('combobox', { name: '选择已有个人记忆', exact: true }).selectOption(first.id);
  await review.getByRole('button', { name: '审阅更正', exact: true }).click();
  await review.getByRole('button', { name: '返回编辑', exact: true }).click(); expect(f.commands).toHaveLength(1);
  await review.getByRole('button', { name: '取消', exact: true }).click(); await expect(review).toHaveCount(0); expect(f.commands).toHaveLength(1);
  await rememberIntent(page, '更正偏好：我偏好侧光'); await review.getByRole('combobox', { name: '选择已有个人记忆', exact: true }).selectOption(first.id);
  await review.getByRole('button', { name: '审阅更正', exact: true }).click(); await review.getByRole('button', { name: '确认并执行', exact: true }).click(); await expect(review).toHaveCount(0);
  const current = f.rows(f.session.user.id).find(value => value.status === 'active')!; expect(current.supersedesId).toBe(first.id); expect(first.status).toBe('inactive'); expect(f.commands).toHaveLength(2);
  await rememberIntent(page, '忘掉：我偏好侧光'); await review.getByRole('combobox', { name: '选择已有个人记忆', exact: true }).selectOption(current.id);
  await review.getByRole('button', { name: '审阅遗忘', exact: true }).click(); await review.getByRole('button', { name: '确认并执行', exact: true }).click(); await expect(review).toHaveCount(0);
  expect(current.text).toBe(''); expect(current.status).toBe('deleted'); expect(f.commands).toHaveLength(3);
  await page.reload(); await openSettings(page); await expect(settings(page)).toContainText(first.text); await expect(settings(page)).not.toContainText('我偏好侧光');
  expect(f.ledger.writes.every(value => /personal-agent\/memories|cache\/drafts/.test(value))).toBe(true);
  expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

for (const kind of ['read', 'write'] as const) test(`account B rejects account A late ${kind} without changing B`, async ({ page }) => {
  const f = await memoryFixture(page, true); await openSettings(page);
  const held = kind === 'read' ? f.holdRead() : f.holdWrite();
  if (kind === 'read') await settings(page).getByRole('button', { name: '刷新', exact: true }).click();
  else await settings(page).locator('.pa-memories>li').filter({ hasText: f.corrected.text }).getByRole('button', { name: '停用', exact: true }).click();
  await held.started;
  const b = { ...f.session, user: { ...f.session.user, id: 'c1111111-1111-4111-8111-111111111111', name: '私有账号B' } }; f.setSession(b);
  await page.evaluate(() => window.dispatchEvent(new StorageEvent('storage', { key: 'orafo:session-change:v1', newValue: JSON.stringify({ version: 1, source: 'personal-memory-account-b', nonce: crypto.randomUUID() }) })));
  await expect(page.getByRole('button', { name: '设置', exact: true })).toBeVisible();
  if (!(await settings(page).isVisible())) await openSettings(page);
  await expect(settings(page)).toContainText('还没有个人记忆'); held.release();
  await expect(settings(page)).not.toContainText(f.original.text); await expect(settings(page)).not.toContainText(f.corrected.text); await expect(settings(page)).not.toContainText('个人记忆已更新');
  expect(f.rows(b.user.id)).toEqual([]); expect(f.commands.every(value => value.actor === f.session.user.id)).toBe(true);
  expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

