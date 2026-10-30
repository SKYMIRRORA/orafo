import { readFile } from 'node:fs/promises';
import { expect, test } from '@playwright/test';
import { ids, recordLedger } from './help-test-fixtures';
import { deliveryID, deliveryNote, deliveryWorkbenchFixture } from './delivery-workbench.fixture';

test.afterEach(recordLedger);

for (const width of [1440, 390, 320]) test(`ordinary delivery binds the original brief, retains unsent text, recovers lost acknowledgement and explicitly reviews/seals/downloads at ${width}`, async ({ page }, info) => {
  const f = await deliveryWorkbenchFixture(page, { loseDraftResponse: true });
  await page.setViewportSize({ width, height: 900 }); await page.goto(`/#editor/${ids.project}`, { waitUntil: 'networkidle' }); await page.reload({ waitUntil: 'networkidle' });
  let dialog = await f.open();
  await expect(dialog).toContainText('原简报修订 2');
  await dialog.getByRole('textbox', { name: '固定交付说明 完成标准', exact: true }).fill('逐字核对原说明，保留原换行和空格');
  await dialog.getByRole('button', { name: '保存交付要求与指定审核人', exact: true }).click();
  await expect.poll(() => f.native.filter(call => call.type === 'brief.updateDocument').length).toBe(1);
  await expect(dialog).toContainText('原简报修订 3');
  const notes = dialog.getByRole('textbox', { name: '固定交付说明 固定说明正文', exact: true });
  await notes.fill(deliveryNote); await dialog.getByRole('textbox', { name: '固定交付说明 语言声明', exact: true }).fill('中文');
  await dialog.getByRole('combobox', { name: '本次交付用途', exact: true }).selectOption('internal_review');
  await dialog.getByRole('combobox', { name: '是否商业使用', exact: true }).selectOption('no');
  await page.reload({ waitUntil: 'networkidle' }); dialog = await f.open();
  await expect(dialog.getByRole('textbox', { name: '固定交付说明 固定说明正文', exact: true })).toHaveValue(deliveryNote);
  await expect(dialog).toContainText('已恢复本机草稿');
  expect(f.native).toHaveLength(1);
  await page.screenshot({ animations:'disabled', timeout: 20_000, path: info.outputPath(`delivery-unsent-restored-${width}.png`) });
  await dialog.getByRole('button', { name: '保存原清单绑定并预检', exact: true }).click();
  await expect.poll(() => f.native.filter(call => call.type === 'delivery.saveDraft').length).toBe(1);
  await expect(dialog).toContainText('有原交付提交待核对');
  const originalDraft = f.native.find(call => call.type === 'delivery.saveDraft')!;
  await page.reload({ waitUntil: 'networkidle' }); dialog = await f.open();
  await expect(dialog.getByRole('button', { name: '保存原清单绑定并预检', exact: true })).toBeDisabled();
  await dialog.getByRole('button', { name: '原提交恢复', exact: true }).click();
  const original = dialog.locator(`[data-delivery-command="${originalDraft.commandId}"]`);
  await expect(original).toContainText('待核对'); await original.getByRole('button', { name: '只查询此原提交', exact: true }).click();
  await expect(original).toContainText('原完整回执已核对'); expect(f.receiptReads).toEqual([originalDraft.commandId]);
  expect(f.native.filter(call => call.type === 'delivery.saveDraft')).toHaveLength(1);
  await dialog.getByRole('button', { name: '清单与绑定', exact: true }).click();
  await expect(dialog.getByRole('textbox', { name: '固定交付说明 固定说明正文', exact: true })).toHaveValue(deliveryNote);
  await expect(dialog).not.toContainText('简报或服务器清单已变化');
  const freeze = dialog.getByRole('button', { name: '固定此版文件并交原正式审核', exact: true }); await expect(freeze).toBeDisabled();
  await dialog.getByRole('checkbox', { name: '我已核对这次真实文件、用途声明和指定审核人，明确固定版本送审。', exact: true }).check();
  await freeze.click(); await expect.poll(() => f.native.filter(call => call.type === 'delivery.freeze').length).toBe(1);
  await expect(dialog.getByRole('heading', { name: 'D1 · 原正式审核 open', exact: true })).toBeVisible();
  await expect(dialog).toContainText('本人自检'); expect(f.native.filter(call => call.type === 'review.decide')).toHaveLength(0); expect(f.downloads).toEqual([]);
  await dialog.getByRole('textbox', { name: '正式审核说明', exact: true }).fill('仅功能夹具：本人逐字核对固定原说明，不冒独立人评。');
  const approve = dialog.getByRole('button', { name: '本人批准此固定版本', exact: true }); await expect(approve).toBeDisabled();
  await dialog.getByRole('checkbox', { name: '我已实际核对本固定版本全部文件和简报要求，以本人身份提交正式审核。', exact: true }).check(); await approve.click();
  await expect(dialog.getByRole('heading', { name: 'D1 · 原正式审核 approved', exact: true })).toBeVisible();
  expect(f.native.filter(call => call.type === 'delivery.seal')).toHaveLength(0); expect(f.downloads).toEqual([]);
  await dialog.getByRole('checkbox', { name: '指定审核和当前用途条件均已核对，明确形成本工作室内部固定包。', exact: true }).check();
  await dialog.getByRole('button', { name: '核验全部原件并封包', exact: true }).click();
  const link = dialog.getByRole('link', { name: '下载此原固定交付包', exact: true }); await expect(link).toBeVisible(); expect(f.downloads).toEqual([]);
  const downloaded = page.waitForEvent('download'); await link.click(); const file = await downloaded;
  expect(file.suggestedFilename()).toBe('ORAFO-fixed-D1.zip'); const bytes = await readFile((await file.path())!);
  expect(bytes).toEqual(f.getDownloadBytes()); expect(bytes.readUInt32LE(0)).toBe(0x04034b50); expect(bytes.includes(Buffer.from(deliveryNote))).toBe(true);
  expect(f.native.map(call => call.type)).toEqual(['brief.updateDocument', 'delivery.saveDraft', 'delivery.freeze', 'review.decide', 'delivery.seal']);
  expect(new Set(f.native.map(call => call.commandId)).size).toBe(5); expect(f.preflights).toHaveLength(5); expect(f.downloads).toHaveLength(1);
  expect(await dialog.evaluate(element => element.scrollWidth <= element.clientWidth + 1)).toBe(true);
  await page.screenshot({ animations:'disabled', timeout: 20_000, path: info.outputPath(`delivery-fixed-package-${width}.png`) });
  expect(f.ledger.writes).toEqual([]); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]); expect(f.ledger.popups).toBe(0); expect(f.ledger.externalNavigation).toEqual([]);
});

test('ordinary existing-brief delivery selects only real successful output IDs for all six binding roles and stores no raw render reports', async ({ page }, info) => {
  const f = await deliveryWorkbenchFixture(page, { allKinds: true }); await page.goto(`/#editor/${ids.project}`, { waitUntil: 'networkidle' }); await page.reload({ waitUntil: 'networkidle' }); const dialog = await f.open();
  for (const title of ['固定成片', '独立声音', '固定字幕', '固定源工程']) await dialog.getByRole('combobox', { name: `${title} 固定输出来源`, exact: true }).selectOption(`${title === '独立声音' ? 'audio' : 'video'}:${deliveryID(title === '独立声音' ? 121 : 120)}`);
  await dialog.getByRole('combobox', { name: '固定封面 实际封面原件', exact: true }).selectOption(deliveryID(122));
  await dialog.getByRole('combobox', { name: '固定封面 封面归属成片', exact: true }).selectOption(deliveryID(120));
  await dialog.getByRole('textbox', { name: '固定交付说明 固定说明正文', exact: true }).fill(deliveryNote);
  for (const title of ['固定成片', '独立声音', '固定封面', '固定字幕', '固定源工程', '固定交付说明']) await dialog.getByRole('textbox', { name: `${title} 语言声明`, exact: true }).fill('中文');
  await dialog.getByRole('button', { name: '保存原清单绑定并预检', exact: true }).click(); await expect.poll(() => f.native.length).toBe(1);
  const bindings = f.native[0].body.payload.bindings as { kind: string; renderId?: string; audioRenderId?: string; assetId?: string }[];
  expect(new Set(bindings.map(binding => binding.kind))).toEqual(new Set(['video', 'audio', 'cover', 'subtitles', 'source-project', 'notes'])); expect(bindings.find(binding => binding.kind === 'audio')?.audioRenderId).toBe(deliveryID(121)); expect(bindings.find(binding => binding.kind === 'source-project')?.renderId).toBe(deliveryID(120)); expect(bindings.find(binding => binding.kind === 'cover')?.assetId).toBe(deliveryID(122));
  expect(f.native[0].type).toBe('delivery.saveDraft'); expect(f.native.some(call => call.type === 'delivery.freeze')).toBe(false);
  const persisted = await page.evaluate(() => Object.keys(localStorage).map(key => localStorage.getItem(key)).join('\n')); expect(persisted).not.toContain('RAW_RENDER_REPORT_MUST_NOT_PERSIST'); expect(persisted).not.toContain('RAW_AUDIO_REPORT_MUST_NOT_PERSIST');
  await page.screenshot({ animations:'disabled', timeout: 20_000, path: info.outputPath('delivery-six-original-bindings.png') }); expect(f.ledger.writes).toEqual([]); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

test('missing actual exports stay explicit and cannot create a pretend fixed package', async ({ page }) => {
  const f = await deliveryWorkbenchFixture(page, { allKinds: true, noOutputs: true }); await page.goto(`/#editor/${ids.project}`, { waitUntil: 'networkidle' }); await page.reload({ waitUntil: 'networkidle' }); const dialog = await f.open();
  await expect(dialog).toContainText('尚无符合此项的实际成功正式输出'); await expect(dialog.getByRole('combobox', { name: '固定成片 固定输出来源', exact: true }).locator('option')).toHaveCount(1); await expect(dialog.getByRole('button', { name: '固定此版文件并交原正式审核', exact: true })).toBeDisabled(); await expect(dialog.getByRole('link', { name: '下载此原固定交付包', exact: true })).toHaveCount(0); expect(f.native).toEqual([]); expect(f.ledger.writes).toEqual([]); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

for (const role of ['viewer', 'editor', 'reviewer'] as const) test(`ordinary ${role} delivery honors current write role and exact assigned reviewer`, async ({ page }) => {
  const f = await deliveryWorkbenchFixture(page, { role, fixed: true, assigned: role !== 'editor' }); await page.goto(`/#editor/${ids.project}`, { waitUntil: 'networkidle' }); await page.reload({ waitUntil: 'networkidle' }); const dialog = await f.open();
  if (role !== 'editor') { await expect(dialog.getByRole('textbox', { name: '固定交付说明 固定说明正文', exact: true })).toBeDisabled(); await expect(dialog.getByRole('button', { name: '保存原清单绑定并预检', exact: true })).toBeDisabled(); }
  await dialog.getByRole('button', { name: '固定版本与审核', exact: true }).click(); await expect(dialog.getByRole('heading', { name: 'D1 · 原正式审核 open', exact: true })).toBeVisible();
  if (role === 'reviewer') { await dialog.getByRole('checkbox', { name: '我已实际核对本固定版本全部文件和简报要求，以本人身份提交正式审核。', exact: true }).check(); await dialog.getByRole('button', { name: '本人批准此固定版本', exact: true }).click(); await expect(dialog.getByRole('heading', { name: 'D1 · 原正式审核 approved', exact: true })).toBeVisible(); await expect(dialog.getByRole('button', { name: '核验全部原件并封包', exact: true })).toBeDisabled(); expect(f.native.map(call => call.type)).toEqual(['review.decide']); }
  else { await expect(dialog.getByRole('button', { name: '本人批准此固定版本', exact: true })).toHaveCount(0); expect(f.native).toEqual([]); }
  expect(f.ledger.writes).toEqual([]); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

test('fresh server changes preserve local WIP and require explicit baseline choice before native CAS', async ({ page }) => {
  const f = await deliveryWorkbenchFixture(page); await page.goto(`/#editor/${ids.project}`, { waitUntil: 'networkidle' }); await page.reload({ waitUntil: 'networkidle' }); const dialog = await f.open();
  await dialog.getByRole('textbox', { name: '固定交付说明 固定说明正文', exact: true }).fill(deliveryNote);
  f.context.brief.revision = 4; f.context.document.goal = '服务端后来新增的目标必须保留'; f.context.document.facts = [{ id: deliveryID(21), value: '后来的人工作品事实' }]; f.context.document.deliverables[0].title = '服务器后来要求';
  await dialog.getByRole('button', { name: '重新读取原清单', exact: true }).click(); await expect(dialog).toContainText('简报或服务器清单已变化'); await expect(dialog.getByRole('textbox', { name: '固定交付说明 固定说明正文', exact: true })).toHaveValue(deliveryNote); await expect(dialog.getByRole('button', { name: '保存原清单绑定并预检', exact: true })).toBeDisabled(); expect(f.native).toEqual([]);
  await dialog.getByRole('button', { name: '我已核对两边，保留本机选择并更新基线', exact: true }).click(); await dialog.getByRole('button', { name: '保存交付要求与指定审核人', exact: true }).click(); await expect.poll(() => f.native.length).toBe(1); expect(f.native[0].body.expectedRevisions).toEqual({ [ids.brief]: 4 }); expect(f.native[0].body.payload.document.goal).toBe('服务端后来新增的目标必须保留'); expect(f.native[0].body.payload.document.facts).toEqual([{ id: deliveryID(21), value: '后来的人工作品事实' }]); await expect(dialog.getByRole('textbox', { name: '固定交付说明 固定说明正文', exact: true })).toHaveValue(deliveryNote); expect(f.ledger.writes).toEqual([]); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});
