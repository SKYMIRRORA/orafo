import { expect, test as base } from '@playwright/test';
import { bounds, fillFeedback, openSupport, supportDialog, supportFixture } from './support-feedback-fixtures';
type Fixture = Awaited<ReturnType<typeof supportFixture>>;
const test = base.extend<{ support: Fixture }>({ support: async ({ context }, use, info) => {
  const support = await supportFixture(context); await use(support);
  await info.attach('isolated-api-ledger', { body: JSON.stringify({ writes: support.writes, reads: support.reads, unhandled: support.unhandled, pageErrors: support.errors, external: support.external }, null, 2), contentType: 'application/json' });
  expect(support.unhandled).toEqual([]); expect(support.errors).toEqual([]); expect(support.external).toEqual([]);
} });

for (const width of [1280, 390, 320]) test(`ordinary App accepts viewer feedback and preserves draft/receipt at ${width}`, async ({ page, support }, info) => {
  await page.setViewportSize({ width, height: 568 }); await support.goto(page);
  const home = page.getByRole('textbox', { name: '你的创作想法', exact: true }); await home.fill('这份原创作尚未发送，返回后继续。');
  let dialog = await openSupport(page); await expect(dialog.getByRole('button', { name: '提交站内反馈', exact: true })).toBeEnabled();
  await fillFeedback(dialog); await dialog.getByRole('textbox', { name: '反馈联系方式', exact: true }).fill('自愿留下的联系说明');
  await dialog.getByRole('button', { name: '提交站内反馈', exact: true }).click(); await expect(dialog.getByRole('region', { name: '当前反馈受理回执', exact: true })).toBeVisible();
  expect(support.writes).toHaveLength(1); const body = support.writes[0].body as { requestId: string; body: string };
  await expect(dialog.getByRole('region', { name: '当前反馈受理回执', exact: true })).toContainText(body.requestId);
  await bounds(page, dialog); await info.attach(`support-${width}`, { body: await dialog.screenshot(), contentType: 'image/png' });
  await dialog.getByRole('button', { name: '关闭反馈与联系', exact: true }).click();
  await page.getByRole('button', { name: '关闭帮助', exact: true }).click(); await expect(home).toHaveValue('这份原创作尚未发送，返回后继续。');
  await page.reload(); dialog = await openSupport(page); await expect(dialog.getByRole('region', { name: '本人反馈记录', exact: true })).toContainText(body.requestId); await expect(dialog.getByRole('textbox', { name: '反馈说明', exact: true })).toHaveValue(body.body);
  await dialog.getByRole('textbox', { name: '原反馈请求编号', exact: true }).fill(body.requestId); await dialog.getByRole('button', { name: '按编号查询反馈', exact: true }).click(); await expect(dialog.getByRole('region', { name: '当前反馈受理回执', exact: true })).toContainText(body.requestId);
  expect(support.writes).toHaveLength(1);
});

test('plain help has zero support API reads/writes; configured and absent contacts are explicit', async ({ page, support }) => {
  await support.goto(page); await page.getByRole('button', { name: '打开个人中心', exact: true }).click(); await page.getByRole('dialog', { name: '个人中心菜单', exact: true }).getByRole('button', { name: '帮助与反馈', exact: true }).click();
  await expect(page.getByRole('dialog', { name: '帮助中心', exact: true })).toBeVisible(); expect(support.reads.filter(path => path.includes('/support/'))).toEqual([]); expect(support.writes).toEqual([]);
  let dialog = await openSupport(page, '联系我们'); await expect(dialog).toContainText('还没有支持邮箱'); await expect(dialog).toContainText('配置支持邮箱'); await expect(dialog).not.toContainText('ORAFO_SUPPORT_EMAIL'); await expect(dialog.locator('a[href^="mailto:"]')).toHaveCount(0);
  support.contacts({ email: 'support@example.com', businessEmail: 'business@example.com' }); await dialog.getByRole('button', { name: '重新读取联系渠道', exact: true }).click();
  await expect(dialog.getByRole('link', { name: 'support@example.com', exact: true })).toHaveAttribute('href', 'mailto:support@example.com'); await expect(dialog.getByRole('link', { name: 'business@example.com', exact: true })).toHaveAttribute('href', 'mailto:business@example.com'); expect(support.writes).toEqual([]);
});

test('lost ACK recovers original ID after reload without replacing a newer editable draft', async ({ page, support }) => {
  await support.goto(page); let dialog = await openSupport(page); await fillFeedback(dialog, '原反馈标题', '原反馈说明'); support.loseAck();
  await dialog.getByRole('button', { name: '提交站内反馈', exact: true }).click(); await expect(dialog.getByRole('region', { name: '待核对的原反馈', exact: true })).toBeVisible();
  const original = support.writes[0].body as { requestId: string; body: string }; await fillFeedback(dialog, '还在编辑的新标题', '新草稿不会被原反馈回执覆盖');
  await page.reload(); dialog = await openSupport(page); await expect(dialog.getByRole('region', { name: '待核对的原反馈', exact: true })).toContainText(original.requestId); await expect(dialog.getByRole('button', { name: '提交站内反馈', exact: true })).toBeDisabled();
  await dialog.getByRole('button', { name: '核对原反馈', exact: true }).click(); await expect(dialog.getByRole('region', { name: '当前反馈受理回执', exact: true })).toContainText(original.requestId);
  await expect(dialog.getByRole('textbox', { name: '反馈说明', exact: true })).toHaveValue('新草稿不会被原反馈回执覆盖'); expect(support.writes).toHaveLength(1);
});

test('two real pages share the IDB original-operation CAS and cannot duplicate a pending POST', async ({ page, context, support }) => {
  await support.goto(page); const first = await openSupport(page); await fillFeedback(first, '窗口一', '第一份明确提交');
  const other = await context.newPage(); await support.goto(other); const second = await openSupport(other); await fillFeedback(second, '窗口二', '另一份未提交输入');
  await expect(second.getByRole('button', { name: '提交站内反馈', exact: true })).toBeEnabled(); const held = support.holdPost();
  await first.getByRole('button', { name: '提交站内反馈', exact: true }).click(); await held.ready;
  await second.getByRole('button', { name: '提交站内反馈', exact: true }).click(); await expect(second.getByRole('region', { name: '待核对的原反馈', exact: true })).toBeVisible(); expect(support.writes).toHaveLength(1);
  held.release(); await expect(first.getByRole('region', { name: '当前反馈受理回执', exact: true })).toBeVisible(); await second.getByRole('button', { name: '核对原反馈', exact: true }).click();
  await expect(second.getByRole('region', { name: '当前反馈受理回执', exact: true })).toContainText('窗口一'); await expect(second.getByRole('textbox', { name: '反馈说明', exact: true })).toHaveValue('另一份未提交输入'); expect(support.writes).toHaveLength(1);
});

for (const missing of ['idb', 'lock']) test(`unavailable ${missing} prevents every POST while preserving input`, async ({ page, support }) => {
  await page.addInitScript(kind => { if (kind === 'idb') Object.defineProperty(window, 'indexedDB', { configurable: true, value: undefined }); else Object.defineProperty(navigator, 'locks', { configurable: true, value: undefined }); }, missing);
  await support.goto(page); const dialog = await openSupport(page); await fillFeedback(dialog, '保留输入', '浏览器不具备可靠存储或协调能力');
  if (missing === 'lock') await dialog.getByRole('button', { name: '提交站内反馈', exact: true }).click();
  else await expect(dialog.getByRole('button', { name: '提交站内反馈', exact: true })).toBeDisabled();
  await expect(dialog.getByRole('alert')).toContainText('浏览器'); await expect(dialog.getByRole('textbox', { name: '反馈说明', exact: true })).toHaveValue('浏览器不具备可靠存储或协调能力'); expect(support.writes).toEqual([]);
});

test('a retired open lifetime cannot populate or close the successor dialog', async ({ page, support }) => {
  await support.goto(page); support.contacts({ email: 'retired@example.com', businessEmail: '' }); const held = support.holdContact(); let dialog = await openSupport(page, '联系我们'); await held.ready;
  await dialog.getByRole('button', { name: '关闭反馈与联系', exact: true }).click(); support.contacts({ email: 'current@example.com', businessEmail: '' }); dialog = await openSupport(page, '联系我们');
  await expect(dialog.getByRole('link', { name: 'current@example.com', exact: true })).toBeVisible(); held.release(); await expect(dialog.getByRole('link', { name: 'retired@example.com', exact: true })).toHaveCount(0); await expect(dialog).toBeVisible(); expect(support.writes).toEqual([]);
});

test('account switch during a delayed ACK isolates the old draft and original request', async ({ page, support }) => {
  await support.goto(page); let dialog = await openSupport(page); await fillFeedback(dialog, '仅原账号可见', '原账号的私人反馈正文'); const held = support.holdPost(); await dialog.getByRole('button', { name: '提交站内反馈', exact: true }).click(); await held.ready;
  await support.changeSession(page, true); await expect(supportDialog(page)).toBeHidden(); held.release();
  dialog = await openSupport(page); await expect(dialog.getByRole('textbox', { name: '反馈标题', exact: true })).toHaveValue(''); await expect(dialog.getByRole('region', { name: '本人反馈记录', exact: true })).not.toContainText('仅原账号可见'); await expect(dialog.getByRole('region', { name: '待核对的原反馈', exact: true })).toHaveCount(0); expect(support.writes).toHaveLength(1);
});

test('same-account credential renewal retires the pending UI and recovers by original ID only', async ({ page, support }) => {
  await support.goto(page); let dialog = await openSupport(page); await fillFeedback(dialog, '原会话反馈', '会话更新仍保留原编号'); const held = support.holdPost(); await dialog.getByRole('button', { name: '提交站内反馈', exact: true }).click(); await held.ready;
  const old = await dialog.elementHandle(); const requestId = (support.writes[0].body as { requestId: string }).requestId;
  await support.changeSession(page); await expect.poll(() => old!.evaluate(element => element.isConnected)).toBe(false); held.release(); dialog = supportDialog(page); await expect(dialog).toBeVisible(); await expect(dialog.getByRole('region', { name: '待核对的原反馈', exact: true })).toContainText(requestId); await expect(dialog.getByRole('region', { name: '当前反馈受理回执', exact: true })).toHaveCount(0);
  await dialog.getByRole('button', { name: '核对原反馈', exact: true }).click(); await expect(dialog.getByRole('region', { name: '当前反馈受理回执', exact: true })).toContainText('原会话反馈'); expect(support.writes).toHaveLength(1);
});

test('current member/read-credential refusal preserves the draft and does not retry the write', async ({ page, support }) => {
  support.refuse(403); await support.goto(page); const dialog = await openSupport(page); await fillFeedback(dialog, '成员权限拒绝', '原输入需要保留'); await dialog.getByRole('button', { name: '提交站内反馈', exact: true }).click();
  await expect(dialog.getByRole('alert')).toContainText('无权提交反馈'); await expect(dialog.getByRole('textbox', { name: '反馈说明', exact: true })).toHaveValue('原输入需要保留'); await expect(dialog.getByRole('region', { name: '待核对的原反馈', exact: true })).toHaveCount(0); expect(support.writes).toHaveLength(1); expect(support.items.size).toBe(0);
});

test('401 while reading feedback requires authentication and performs no business write', async ({ page, support }) => {
  await support.goto(page); const dialog = await openSupport(page); await expect(dialog.getByRole('button', { name: '刷新本人反馈', exact: true })).toBeEnabled(); support.listRefuse(401); support.denyAuth(true); await dialog.getByRole('button', { name: '刷新本人反馈', exact: true }).click();
  await expect(page.getByRole('dialog', { name: '重新登录', exact: true })).toBeVisible(); await expect(supportDialog(page)).toHaveCount(0); expect(support.writes).toEqual([]);
});

test('bounded list explains truncation and never claims a full workspace history', async ({ page, support }) => {
  support.truncate(); await support.goto(page); const dialog = await openSupport(page); await expect(dialog).toContainText('本人在当前工作室最新的 100 条反馈'); await expect(dialog.getByRole('status').filter({ hasText: '还有更早的反馈未显示' })).toBeVisible(); expect(support.writes).toEqual([]);
});
