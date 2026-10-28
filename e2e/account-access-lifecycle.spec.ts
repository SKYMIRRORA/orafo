import { expect, test, type Page } from '@playwright/test';
import type { LifecycleProbe } from './account-access-lifecycle.probe';

const commit = (page: Page) => page.evaluate(() => new Promise<void>(resolve => requestAnimationFrame(() => requestAnimationFrame(() => resolve()))));

async function prepare(page: Page, kind: 'keys' | 'members') {
  let posts = 0;
  await page.route('**/api/v1/**', route => {
    if (route.request().method() === 'GET') return route.fulfill({ json: { items: [] } });
    const body = route.request().postDataJSON(); posts++;
    if (kind === 'keys') return route.fulfill({ json: { id: body.clientRequestId, name: body.name, scope: body.scope, expiresAt: '2099-11-25T00:00:00Z', token: `lifecycle-key-${posts}`, replayed: false } });
    return route.fulfill({ json: { invitation: { id: body.clientRequestId, role: body.role, status: 'active', workspaceId: '22222222-2222-4222-8222-222222222222', createdBy: '11111111-1111-4111-8111-111111111111', createdAt: '2099-11-22T00:00:00Z', expiresAt: '2099-11-25T00:00:00Z' }, acceptUrl: `/invite#token=${String(posts).repeat(43)}`, token: String(posts).repeat(43), replayed: false } });
  });
  await page.goto('/');
  const open = () => page.getByRole('button', { name: kind === 'keys' ? '打开密钥管理' : '打开成员管理', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: kind === 'keys' ? '访问密钥' : '工作室成员', exact: true });
  const close = () => dialog.getByRole('button', { name: kind === 'keys' ? '关闭密钥管理' : '关闭成员管理', exact: true }).click();
  const content = dialog.getByRole('textbox', { name: kind === 'keys' ? '新签发的密钥' : '邀请链接', exact: true });
  const create = async () => {
    if (kind === 'keys') await dialog.getByRole('textbox', { name: '密钥名称', exact: true }).fill('生命周期原密钥');
    else await dialog.getByRole('tab', { name: '邀请', exact: true }).click();
    await dialog.getByRole('button', { name: kind === 'keys' ? '签发密钥' : '生成邀请链接', exact: true }).click();
    await expect(content).toHaveValue(kind === 'keys' ? /lifecycle-key-/ : /token=/);
  };
  return { open, dialog, close, content, create, posts: () => posts };
}

for (const kind of ['keys', 'members'] as const) {
  test(`retired ${kind} root close cannot dismiss the next window`, async ({ page }) => {
    const f = await prepare(page, kind); await f.open();
    await page.evaluate(kind => { const probe: LifecycleProbe = window.accountAccessLifecycle; probe.retiredRoot = probe.roots.findLast(entry => entry.kind === kind && entry.open)!.callback; }, kind);
    await f.close(); await expect(f.dialog).toBeHidden(); await f.open();
    await expect(f.dialog).toHaveAttribute('data-state', 'open');
    await page.evaluate(() => window.accountAccessLifecycle.retiredRoot!(false));
    // A visible element can still be in its exit animation. Commit React and
    // assert the primitive remains open, rather than merely matching opacity.
    await commit(page);
    await expect(f.dialog).toHaveAttribute('data-state', 'open'); expect(f.posts()).toBe(0);
  });
  test(`retired ${kind} saved-close cannot discard the next one-time result`, async ({ page }) => {
    const f = await prepare(page, kind); await f.open(); await f.create(); await f.close();
    await expect(page.getByRole('alertdialog')).toBeVisible();
    await page.evaluate(() => { const probe = window.accountAccessLifecycle; probe.retiredSaved = probe.saved.at(-1); });
    await page.getByRole('alertdialog').getByRole('button', { name: '我已保存，关闭', exact: true }).click();
    await expect(f.dialog).toBeHidden(); await f.open(); await f.create(); const original = await f.content.inputValue();
    await page.evaluate(() => window.accountAccessLifecycle.retiredSaved!({ preventDefault() {} } as Parameters<NonNullable<LifecycleProbe['retiredSaved']>>[0]));
    await commit(page);
    await expect(f.dialog).toHaveAttribute('data-state', 'open'); await expect(f.content).toHaveValue(original); expect(f.posts()).toBe(2);
  });
  test(`current identity-pending ${kind} window can still close`, async ({ page }) => {
    const f = await prepare(page, kind); await f.open();
    // This fixture control sits behind the real modal, so Radix correctly hides
    // it from the accessibility tree. Invoke its real handler through its DOM.
    await page.locator('button').filter({ hasText: '开始身份核对' }).evaluate(button => (button as HTMLButtonElement).click());
    await expect(f.dialog.getByText('正在核对当前账号与工作室…', { exact: true })).toBeVisible();
    await f.close(); await expect(f.dialog).toBeHidden(); expect(f.posts()).toBe(0);
  });
}
