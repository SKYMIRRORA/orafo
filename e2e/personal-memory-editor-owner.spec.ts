import { expect, test, type Locator, type Page } from '@playwright/test';
import { recordLedger } from './help-test-fixtures';
import { memoryFixture } from './personal-memory-fixture';

const settings = (page: Page) => page.getByLabel('个人智能体设置', { exact: true });
test.afterEach(recordLedger);
async function openSettings(page: Page) {
  await page.getByRole('button', { name: '设置', exact: true }).click();
  await page.getByRole('tab', { name: '个人智能体', exact: true }).click();
  await expect(settings(page).getByRole('textbox', { name: '新增个人记忆', exact: true })).toBeEnabled();
}
async function position(input: Locator) {
  return input.evaluate((element: HTMLTextAreaElement) => ({ start: element.selectionStart, end: element.selectionEnd, direction: element.selectionDirection, scrollTop: element.scrollTop }));
}
const draft = '另一份尚未提交的记忆正文。\n'.repeat(12);

for (const action of ['toggle', 'delete'] as const) for (const lostACK of [false, true]) {
  test(`unrelated new editor draft survives list ${action} ${lostACK ? 'original GET' : 'ACK'}`, async ({ page }) => {
    const f = await memoryFixture(page, true); await openSettings(page);
    const input = settings(page).getByRole('textbox', { name: '新增个人记忆', exact: true }); await input.fill(draft);
    await input.evaluate((element: HTMLTextAreaElement) => { element.setSelectionRange(7, 19, 'backward'); element.scrollTop = 24; });
    const caret = await position(input);
    if (lostACK) f.loseNextWrite();
    const row = settings(page).locator('.pa-memories>li').filter({ hasText: f.corrected.text });
    await row.getByRole('button', { name: action === 'toggle' ? '停用' : '遗忘', exact: true }).click();
    if (action === 'delete') await row.getByRole('button', { name: '确认遗忘', exact: true }).click();
    if (lostACK) {
      await expect(settings(page).getByRole('region', { name: '原个人资料操作', exact: true })).toBeVisible();
      await settings(page).getByRole('button', { name: '查询原操作', exact: true }).click();
      await expect(settings(page)).toContainText('原操作已确认完成');
    } else await expect(settings(page).locator('.pa-notice')).toContainText(action === 'delete' ? '已遗忘' : '个人记忆已更新');
    await expect(input).toHaveValue(draft); expect(await position(input)).toEqual(caret);
    expect(f.commands).toHaveLength(1); expect(f.commands[0].body.text).toBeUndefined();
    expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
  });
}

for (const lostACK of [false, true]) test(`deleting the edited target clears only that target after ${lostACK ? 'original GET' : 'ACK'}`, async ({ page }) => {
  const f = await memoryFixture(page, true); await openSettings(page);
  const target = f.corrected.text, row = settings(page).locator('.pa-memories>li').filter({ hasText: target });
  await row.getByRole('button', { name: '编辑', exact: true }).click();
  await settings(page).getByRole('textbox', { name: '修改个人记忆', exact: true }).fill('这条将被遗忘的未提交修改');
  if (lostACK) f.loseNextWrite();
  await row.getByRole('button', { name: '遗忘', exact: true }).click(); await row.getByRole('button', { name: '确认遗忘', exact: true }).click();
  if (lostACK) {
    await expect(settings(page).getByRole('region', { name: '原个人资料操作', exact: true })).toBeVisible();
    await settings(page).getByRole('button', { name: '查询原操作', exact: true }).click();
  }
  await expect(settings(page).getByRole('textbox', { name: '新增个人记忆', exact: true })).toHaveValue('');
  await expect(settings(page).getByRole('textbox', { name: '修改个人记忆', exact: true })).toHaveCount(0);
  await expect(settings(page)).not.toContainText(target); expect(f.commands).toHaveLength(1);
  expect(f.rows(f.session.user.id).find(value => value.id === f.corrected.id)?.text).toBe('');
  expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

for (const lostACK of [false, true]) test(`an editor for another target survives list mutation ${lostACK ? 'original GET' : 'ACK'}`, async ({ page }) => {
  const f = await memoryFixture(page, true); await openSettings(page);
  const other = settings(page).locator('.pa-memories>li').filter({ hasText: f.original.text }); await other.getByRole('button', { name: '编辑', exact: true }).click();
  const input = settings(page).getByRole('textbox', { name: '修改个人记忆', exact: true }); await input.fill(draft);
  await input.evaluate((element: HTMLTextAreaElement) => { element.setSelectionRange(9, 21); element.scrollTop = 24; }); const caret = await position(input);
  if (lostACK) f.loseNextWrite();
  const row = settings(page).locator('.pa-memories>li').filter({ hasText: f.corrected.text }); await row.getByRole('button', { name: '遗忘', exact: true }).click(); await row.getByRole('button', { name: '确认遗忘', exact: true }).click();
  if (lostACK) {
    await expect(settings(page).getByRole('region', { name: '原个人资料操作', exact: true })).toBeVisible();
    await settings(page).getByRole('button', { name: '查询原操作', exact: true }).click();
  }
  await expect(input).toHaveValue(draft); expect(await position(input)).toEqual(caret);
  await expect(settings(page)).toContainText(`原记录 · 版本 ${f.original.revision}`);
  expect(f.commands).toHaveLength(1); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

for (const lostACK of [false, true]) test(`a submitted editor is consumed after its own ${lostACK ? 'original GET' : 'ACK'}`, async ({ page }) => {
  const f = await memoryFixture(page); await openSettings(page);
  const input = settings(page).getByRole('textbox', { name: '新增个人记忆', exact: true }); await input.fill('这份由表单明确提交的输入');
  if (lostACK) f.loseNextWrite();
  await settings(page).getByRole('button', { name: '记住', exact: true }).click();
  if (lostACK) {
    await expect(settings(page).getByRole('region', { name: '原个人资料操作', exact: true })).toBeVisible();
    await settings(page).getByRole('button', { name: '查询原操作', exact: true }).click();
    await expect(settings(page)).toContainText('原操作已确认完成');
  } else await expect(settings(page).locator('.pa-notice')).toContainText('个人记忆已更新');
  await expect(input).toHaveValue(''); await expect(settings(page).locator('.pa-memories')).toContainText('这份由表单明确提交的输入');
  expect(f.commands).toHaveLength(1); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});
