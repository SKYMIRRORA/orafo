import { test, expect, type Page } from '@playwright/test';
import { prepare, recordLedger } from './help-test-fixtures';
import { defaultAuthoring, type AuthoringDocument } from '../web/lib/orafo/account-authoring';

const tools = (page: Page) => page.getByRole('dialog', { name: '账号与创作设置', exact: true });
async function openTools(page: Page) {
  await page.getByRole('button', { name: '打开个人中心', exact: true }).click();
  await page.getByRole('button', { name: '外观设置', exact: true }).click();
  await expect(tools(page).getByRole('button', { name: '浅色', exact: true })).toBeEnabled();
  return tools(page);
}
async function delayFileText(page: Page) {
  await page.evaluate(() => {
    const state = window as Window & { releasePersonalImport?: () => Promise<void> };
    const native = File.prototype.text;
    File.prototype.text = function () {
      if (!this.name.startsWith('delayed-')) return native.call(this);
      return new Promise<string>(resolve => { state.releasePersonalImport = async () => resolve(await native.call(this)); });
    };
  });
}
async function importResource(page: Page, name = 'delayed-method') {
  await page.locator('input[type=file][accept="application/json,.json"]').last().setInputFiles({ name: 'delayed-private.json', mimeType: 'application/json', buffer: Buffer.from(JSON.stringify({ schemaVersion: 1, skills: [{ name, instruction: '原文\r\n“保护这一句”\r\n末尾' }], plugins: [] }), 'utf8') });
}
async function releaseFile(page: Page) { await page.evaluate(async () => { await (window as Window & { releasePersonalImport?: () => Promise<void> }).releasePersonalImport?.(); }); }
test.afterEach(recordLedger);

test('late PUT acknowledges its frozen snapshot while preserving later edits and imported input', async ({ page }) => {
  const prepared = await prepare(page); let saved = defaultAuthoring(), writes = 0, release!: () => void;
  let started!: () => void; const requestStarted = new Promise<void>(resolve => { started = resolve; });
  const gate = new Promise<void>(resolve => { release = resolve; });
  await page.route('**/api/v1/auth/authoring', async route => {
    if (route.request().method() === 'GET') return route.fulfill({ json: saved });
    const value = route.request().postDataJSON(); writes++; expect(value.expectedRevision).toBe(saved.revision);
    saved = { revision: saved.revision + 1, preferences: value.preferences, skills: value.skills, plugins: value.plugins };
    if (writes === 1) { started(); await gate; }
    return route.fulfill({ json: saved });
  });
  const dialog = await openTools(page); await dialog.getByRole('tab', { name: '水印', exact: true }).click(); await dialog.getByLabel('文字', { exact: true }).fill('原保存副本水印');
  await dialog.getByRole('button', { name: '保存设置与资源', exact: true }).click(); await requestStarted;
  await dialog.getByRole('tab', { name: '水印', exact: true }).click(); await dialog.getByLabel('文字', { exact: true }).fill('发送后继续编辑');
  await dialog.getByRole('tab', { name: '私有技能', exact: true }).click(); await importResource(page, '等待回执时导入');
  await expect(dialog.getByRole('heading', { name: '等待回执时导入', exact: true })).toBeVisible(); release();
  await expect(dialog.getByText('原保存已确认；等待期间的新编辑仍保留，请另行审阅后保存。', { exact: true })).toBeVisible();
  await expect(dialog.getByRole('heading', { name: '等待回执时导入', exact: true })).toBeVisible();
  await dialog.getByRole('tab', { name: '水印', exact: true }).click(); await expect(dialog.getByLabel('文字', { exact: true })).toHaveValue('发送后继续编辑');
  await dialog.getByRole('button', { name: '保存设置与资源', exact: true }).click(); await expect.poll(() => writes).toBe(2);
  expect(saved.preferences.watermark.text).toBe('发送后继续编辑'); expect(saved.skills[0].instruction).toBe('原文\r\n“保护这一句”\r\n末尾');
  expect(prepared.ledger.writes).toEqual([]); expect(prepared.ledger.unhandled).toEqual([]); expect(prepared.ledger.pageErrors).toEqual([]);
});

test('late confirmation GET never replaces edits made while its original snapshot is being read', async ({ page }) => {
  const prepared = await prepare(page); let saved = defaultAuthoring(), writes = 0, holdRead = false, release!: () => void, started!: () => void;
  const gate = new Promise<void>(resolve => { release = resolve; }), requestStarted = new Promise<void>(resolve => { started = resolve; });
  await page.route('**/api/v1/auth/authoring', async route => {
    if (route.request().method() === 'GET') { const original = structuredClone(saved); if (holdRead) { holdRead = false; started(); await gate; } return route.fulfill({ json: original }); }
    const value = route.request().postDataJSON(); writes++; expect(value.expectedRevision).toBe(saved.revision);
    saved = { revision: saved.revision + 1, preferences: value.preferences, skills: value.skills, plugins: value.plugins };
    return writes === 1 ? route.abort('failed') : route.fulfill({ json: saved });
  });
  const dialog = await openTools(page); await dialog.getByRole('tab', { name: '水印', exact: true }).click(); await dialog.getByLabel('文字', { exact: true }).fill('原保存副本水印'); await dialog.getByRole('button', { name: '保存设置与资源', exact: true }).click();
  await expect(dialog.getByRole('button', { name: '核对原保存结果', exact: true })).toBeEnabled(); holdRead = true;
  await dialog.getByRole('button', { name: '核对原保存结果', exact: true }).click(); await requestStarted;
  await dialog.getByLabel('文字', { exact: true }).fill('读取期间的新副本水印'); release();
  await expect(dialog.getByText('原保存已确认；等待期间的新编辑仍保留，请另行审阅后保存。', { exact: true })).toBeVisible();
  await expect(dialog.getByLabel('文字', { exact: true })).toHaveValue('读取期间的新副本水印');
  expect(writes).toBe(1); await dialog.getByRole('button', { name: '保存设置与资源', exact: true }).click(); await expect.poll(() => writes).toBe(2); expect(saved.preferences.watermark.text).toBe('读取期间的新副本水印');
  expect(prepared.ledger.writes).toEqual([]); expect(prepared.ledger.unhandled).toEqual([]); expect(prepared.ledger.pageErrors).toEqual([]);
});

test('unadded instructions trigger close protection and can be explicitly recovered after reload', async ({ page }) => {
  const prepared = await prepare(page); const dialog = await openTools(page);
  await dialog.getByRole('tab', { name: '私有技能', exact: true }).click(); await dialog.getByLabel('名称', { exact: true }).fill('尚未加入资源');
  await dialog.getByLabel('完整指令（最多64 KiB）', { exact: true }).fill('未提交原句\n“不可改写”\n末尾');
  await dialog.getByRole('button', { name: '关闭', exact: true }).click(); await expect(dialog.getByRole('button', { name: '继续编辑', exact: true })).toBeVisible();
  await dialog.getByRole('button', { name: '继续编辑', exact: true }).click(); await expect(dialog.getByLabel('名称', { exact: true })).toHaveValue('尚未加入资源');
  await page.reload(); const reopened = await openTools(page); await expect(reopened.getByRole('button', { name: '取回本机创作草稿', exact: true })).toBeVisible();
  await reopened.getByRole('button', { name: '取回本机创作草稿', exact: true }).click(); await reopened.getByRole('tab', { name: '私有技能', exact: true }).click();
  await expect(reopened.getByLabel('名称', { exact: true })).toHaveValue('尚未加入资源'); await expect(reopened.getByRole('textbox', { name: '完整指令（最多64 KiB）', exact: true })).toHaveValue('未提交原句\n“不可改写”\n末尾');
  expect(prepared.ledger.writes).toEqual([]); expect(prepared.ledger.unhandled).toEqual([]); expect(prepared.ledger.pageErrors).toEqual([]);
});

test('delayed import uses current limits and reports rejection instead of false success', async ({ page }) => {
  const prepared = await prepare(page); const saved: AuthoringDocument = defaultAuthoring();
  saved.skills = Array.from({ length: 19 }, (_, index) => ({ id: `10000000-0000-4000-8000-${String(index).padStart(12, '0')}`, name: '已有方法' + index, instruction: '既有原文' }));
  await page.route('**/api/v1/auth/authoring', route => { expect(route.request().method()).toBe('GET'); return route.fulfill({ json: saved }); });
  const dialog = await openTools(page); await dialog.getByRole('tab', { name: '私有技能', exact: true }).click(); await delayFileText(page); await importResource(page);
  await expect(dialog.getByText('正在读取资源文件；关闭前会保留当前输入并确认是否停止本次导入。', { exact: true })).toBeVisible();
  await dialog.getByLabel('名称', { exact: true }).fill('第20项'); await dialog.getByLabel('完整指令（最多64 KiB）', { exact: true }).fill('第20项原文');
  await dialog.getByRole('button', { name: '加入技能草稿', exact: true }).click(); await releaseFile(page);
  await expect(dialog.getByText('导入后每类不能超过20项，当前输入和原文件保持，请先整理后重新选择文件。', { exact: true })).toBeVisible();
  await expect(dialog.getByRole('heading', { name: '第20项', exact: true })).toBeVisible(); await expect(dialog.getByRole('heading', { name: 'delayed-method', exact: true })).toHaveCount(0);
  expect(prepared.ledger.writes).toEqual([]); expect(prepared.ledger.unhandled).toEqual([]); expect(prepared.ledger.pageErrors).toEqual([]);
});

test('closing and reopening invalidates an older File.text completion even in the same account', async ({ page }) => {
  const prepared = await prepare(page); const dialog = await openTools(page); await dialog.getByRole('tab', { name: '私有技能', exact: true }).click();
  await delayFileText(page); await importResource(page); await expect(dialog.getByText('正在读取资源文件；关闭前会保留当前输入并确认是否停止本次导入。', { exact: true })).toBeVisible();
  await dialog.getByRole('button', { name: '关闭', exact: true }).click(); await dialog.getByRole('button', { name: '放弃本页更改并关闭', exact: true }).click(); await expect(dialog).toBeHidden();
  const reopened = await openTools(page); await reopened.getByRole('tab', { name: '私有技能', exact: true }).click(); await releaseFile(page);
  await expect(reopened.getByRole('heading', { name: 'delayed-method', exact: true })).toHaveCount(0); await expect(reopened.getByText('还没有私有资源。可以编写指令或导入JSON包。', { exact: true })).toBeVisible();
  expect(prepared.ledger.writes).toEqual([]); expect(prepared.ledger.unhandled).toEqual([]); expect(prepared.ledger.pageErrors).toEqual([]);
});

test('original save confirmation after reload preserves an un-restored later local draft', async ({ page }) => {
  const prepared = await prepare(page); let saved = defaultAuthoring(), writes = 0;
  await page.route('**/api/v1/auth/authoring', async route => {
    if (route.request().method() === 'GET') return route.fulfill({ json: saved });
    const value = route.request().postDataJSON(); writes++; saved = { revision: saved.revision + 1, preferences: value.preferences, skills: value.skills, plugins: value.plugins }; return route.abort('failed');
  });
  const dialog = await openTools(page); await dialog.getByRole('tab', { name: '水印', exact: true }).click(); await dialog.getByLabel('文字', { exact: true }).fill('原保存副本水印'); await dialog.getByRole('button', { name: '保存设置与资源', exact: true }).click();
  await expect(dialog.getByRole('button', { name: '核对原保存结果', exact: true })).toBeEnabled();
  await dialog.getByRole('tab', { name: '水印', exact: true }).click(); await dialog.getByLabel('文字', { exact: true }).fill('丢回执后继续写的水印');
  await page.reload(); const reopened = await openTools(page); await reopened.getByRole('button', { name: '核对原保存结果', exact: true }).click();
  await expect(reopened.getByText('已核对：服务端保存的是本页内容。', { exact: true })).toBeVisible();
  await reopened.getByRole('button', { name: '取回本机创作草稿', exact: true }).click(); await reopened.getByRole('tab', { name: '水印', exact: true }).click();
  await expect(reopened.getByLabel('文字', { exact: true })).toHaveValue('丢回执后继续写的水印'); expect(writes).toBe(1);
  expect(prepared.ledger.writes).toEqual([]); expect(prepared.ledger.unhandled).toEqual([]); expect(prepared.ledger.pageErrors).toEqual([]);
});

test('unadded plugin version and tool survive a late settings acknowledgement and explicit draft recovery', async ({ page }) => {
  const prepared = await prepare(page); let saved = defaultAuthoring(), writes = 0, release!: () => void, started!: () => void;
  const gate = new Promise<void>(resolve => { release = resolve; }), requestStarted = new Promise<void>(resolve => { started = resolve; });
  await page.route('**/api/v1/auth/authoring', async route => {
    if (route.request().method() === 'GET') return route.fulfill({ json: saved });
    expect(route.request().method()).toBe('PUT');
    const value = route.request().postDataJSON(); writes++; expect(value.expectedRevision).toBe(saved.revision);
    saved = { revision: saved.revision + 1, preferences: value.preferences, skills: value.skills, plugins: value.plugins };
    started(); await gate; return route.fulfill({ json: saved });
  });
  try {
    const dialog = await openTools(page); await dialog.getByRole('tab', { name: '水印', exact: true }).click();
    await dialog.getByLabel('文字', { exact: true }).fill('已送出的水印设置');
    await dialog.getByRole('button', { name: '保存设置与资源', exact: true }).click(); await requestStarted;
    await dialog.getByRole('tab', { name: '扩展', exact: true }).click();
    await dialog.getByLabel('版本', { exact: true }).fill('2.7.3');
    const tool = dialog.getByRole('combobox', { name: '调用工具', exact: true });
    const target = (await tool.locator('option').nth(1).getAttribute('value'))!;
    expect(target).not.toBe(await tool.inputValue());
    await tool.selectOption(target);
    await expect(dialog.getByLabel('名称', { exact: true })).toHaveValue('');
    await expect(dialog.getByLabel('工作流指令（最多16 KiB）', { exact: true })).toHaveValue('');
    release();
    await expect(dialog.getByText('原保存已确认；等待期间的新编辑仍保留，请另行审阅后保存。', { exact: true })).toBeVisible();
    await expect(dialog.getByRole('button', { name: '取回本机创作草稿', exact: true })).toBeVisible();
    await dialog.getByRole('button', { name: '关闭', exact: true }).click();
    await expect(dialog.getByRole('button', { name: '继续编辑', exact: true })).toBeVisible();
    await dialog.getByRole('button', { name: '继续编辑', exact: true }).click();
    await page.reload();
    const reopened = await openTools(page); await reopened.getByRole('button', { name: '取回本机创作草稿', exact: true }).click();
    await reopened.getByRole('tab', { name: '扩展', exact: true }).click();
    await expect(reopened.getByLabel('版本', { exact: true })).toHaveValue('2.7.3');
    await expect(reopened.getByRole('combobox', { name: '调用工具', exact: true })).toHaveValue(target);
    expect(writes).toBe(1); expect(saved.plugins).toEqual([]);
    await reopened.getByLabel('名称', { exact: true }).fill('已完成的扩展');
    await reopened.getByLabel('工作流指令（最多16 KiB）', { exact: true }).fill('完整工作流\r\n“保留原句”');
    await reopened.getByRole('button', { name: '加入扩展草稿', exact: true }).click();
    await reopened.getByRole('button', { name: '保存设置与资源', exact: true }).click();
    await expect(reopened.getByText('设置已保存到当前账号与工作室。', { exact: true })).toBeVisible();
    expect(writes).toBe(2); expect(saved.plugins[0]).toMatchObject({ name: '已完成的扩展', version: '2.7.3', toolId: target, instructions: '完整工作流\n“保留原句”' });
    await expect(reopened.getByRole('button', { name: '使用已保存版本', exact: true })).toBeEnabled();
    await reopened.getByRole('button', { name: '关闭', exact: true }).click(); await expect(reopened).toBeHidden();
    expect(prepared.ledger.writes).toEqual([]); expect(prepared.ledger.unhandled).toEqual([]); expect(prepared.ledger.pageErrors).toEqual([]);
  } finally { release(); }
});
