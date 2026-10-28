import { expect, test, type Page } from '@playwright/test';
import { prepare } from './help-test-fixtures';
import type { ModelMetadata, ModelMetadataSave } from '../web/lib/orafo/model-management';

const section = (page: Page) => page.getByRole('region', { name: '模型管理', exact: true });
async function fixture(page: Page, loseFirstSave = false, decision = false) {
  const setup = await prepare(page, { developer: true });
  let row: ModelMetadata = decision
    ? { id: 'decision-model-preview', revision: 0, modality: 'decision', name: '百炼决策模型', summary: '决策SDK资料；生产决策调用尚未开放。', tags: 'decision', status: 1, vendor: 'aliyun', endpoint: '', upstream: '' }
    : { id: 'image-01', revision: 0, modality: 'image', name: 'image-01', summary: '原说明', tags: 'image', status: 1, vendor: 'minimax', endpoint: '', upstream: '' };
  const receipts = new Map<string, ModelMetadata>(), posts: ModelMetadataSave[] = [];
  const reads: string[] = [];
  await page.route('**/api/v1/developer/models**', async route => {
    const url = new URL(route.request().url());
    expect(url.search).toBe('');
    if (route.request().method() === 'GET') reads.push(url.pathname);
    if (route.request().method() === 'GET' && url.pathname.includes('/commands/')) {
      const receipt = receipts.get(url.pathname.split('/').at(-1)!);
      return route.fulfill({ status: receipt ? 200 : 404, json: receipt ?? { code: 'not_found', message: '原命令未找到' } });
    }
    if (route.request().method() === 'GET') return route.fulfill({ json: { desk: { vendors: [{ id: row.vendor, name: decision ? '阿里云百炼' : 'MiniMax', count: 1 }], models: [{ ...row, ready: !decision && row.status === 1, recordedOn: '2026-10-18', wait: decision ? '库里有，生产决策调用尚未开放' : '', syncOfficial: row.revision === 0 ? 1 : 0, endpoints: decision ? ['decision.systemone', 'decision.choose', 'decision.score'] : ['image.generate'], patterns: [row.id], boundChannels: [], nameRule: 0, missing: false }], missing: [] }, missingMetadata: [] } });
    const request = route.request().postDataJSON() as ModelMetadataSave;
    posts.push(request);
    expect(request.metadata.id).toBe(row.id);
    expect(request.expectedRevision).toBe(row.revision);
    expect(request.metadata.endpoint).toBe(''); expect(request.metadata.upstream).toBe('');
    row = { ...request.metadata, revision: row.revision + 1 };
    receipts.set(request.commandId, { ...row });
    if (loseFirstSave && posts.length === 1) return route.fulfill({ status: 503, json: { code: 'fixture_lost_response', message: '保存回执丢失' } });
    return route.fulfill({ json: row });
  });
  await page.goto('/#developer/models');
  await expect(section(page).getByRole('heading', { name: '模型管理', exact: true })).toBeVisible();
  await expect(section(page).getByRole('button', { name: '编辑', exact: true })).toBeEnabled();
  return { ...setup, posts, receipts, reads };
}

test('model metadata edit, stop and refreshed readback fit desktop and narrow screens', async ({ page }, info) => {
  const f = await fixture(page);
  const name = '固定名称 · 长名称在窄屏完整换行';
  await section(page).getByRole('button', { name: '编辑', exact: true }).click();
  await section(page).getByRole('textbox', { name: '显示名称', exact: true }).fill(name);
  await section(page).getByRole('textbox', { name: '说明', exact: true }).fill('保留说明和标签，停用只阻止新的发送。');
  await section(page).getByRole('textbox', { name: '标签', exact: true }).fill('人物,角色,插画');
  await section(page).getByRole('checkbox', { name: '允许新的请求使用此模型', exact: true }).uncheck();
  for (const width of [1280, 390, 320]) {
    await page.setViewportSize({ width, height: width === 1280 ? 900 : 568 });
    await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
    await section(page).getByRole('button', { name: '保存资料', exact: true }).scrollIntoViewIfNeeded();
    if (width < 600) expect((await section(page).getByRole('button', { name: '保存资料', exact: true }).boundingBox())!.height).toBeGreaterThanOrEqual(44);
    await page.screenshot({ path: info.outputPath(`edit-${width}.png`) });
  }
  await section(page).getByRole('button', { name: '保存资料', exact: true }).click();
  await expect(section(page).locator('.model-management-list')).toContainText(name);
  await expect(section(page).locator('.model-management-list')).toContainText('已停用');
  await page.setViewportSize({ width: 1280, height: 900 });
  await expect(section(page).getByRole('group', { name: '供应商', exact: true })).toBeVisible();
  await page.screenshot({ path: info.outputPath('list-1280.png') });
  await page.setViewportSize({ width: 320, height: 568 });
  expect(f.posts).toHaveLength(1);
  expect(f.posts[0].metadata).toMatchObject({ name, summary: '保留说明和标签，停用只阻止新的发送。', tags: '人物,角色,插画', status: 0 });
  await page.reload();
  await expect(section(page).locator('.model-management-list')).toContainText(name);
  await expect(section(page).locator('.model-management-list')).toContainText('已停用');
  await section(page).locator('.model-management-list').scrollIntoViewIfNeeded();
  await expect(section(page).locator('.model-management-list')).toBeVisible();
  await page.screenshot({ path: info.outputPath('readback-320.png') });
  expect(f.posts).toHaveLength(1); expect(f.ledger.pageErrors).toEqual([]);
  expect(f.ledger.writes).toEqual([]); // POST is fulfilled only by this test's in-memory model fixture.
});

test('a lost save response survives reload and recovers only the original receipt', async ({ page }) => {
  const f = await fixture(page, true);
  await section(page).getByRole('button', { name: '编辑', exact: true }).click();
  await section(page).getByRole('textbox', { name: '显示名称', exact: true }).fill('已保存但丢回执');
  await section(page).getByRole('button', { name: '保存资料', exact: true }).click();
  await expect(section(page)).toContainText('有一笔保存结果待核对');
  expect(f.posts).toHaveLength(1);
  const originalID = f.posts[0].commandId;
  await page.reload();
  await expect(section(page)).toContainText(originalID);
  await expect(section(page).getByRole('button', { name: '编辑', exact: true })).toBeDisabled();
  await section(page).getByRole('button', { name: '查询原保存结果', exact: true }).click();
  await expect(section(page).locator('.model-management-pending')).toHaveCount(0);
  await expect(section(page).locator('.model-management-list')).toContainText('已保存但丢回执');
  expect(f.posts).toHaveLength(1); expect(f.receipts.has(originalID)).toBe(true); expect(f.ledger.pageErrors).toEqual([]);
});

test('clicking a model card opens its recorded detail', async ({ page }, info) => {
  await fixture(page);
  await section(page).getByRole('button', { name: '查看 image-01 的详情', exact: true }).click();
  const detail = section(page).getByRole('article', { name: 'image-01 的详情', exact: true });
  for (const name of ['供应商', '接入状态', '接入方式', '配置信息', '模型参数', '输入输出']) {
    await expect(detail.getByRole('heading', { name, exact: true })).toBeVisible();
  }
  await expect(detail).toContainText('MiniMax');
  await expect(detail).toContainText('image.generate');
  await expect(detail).toContainText('文字。这条端点不接收参考图。');
  await expect(detail).toContainText('候选图片。');
  await expect(detail).toContainText('已接入');
  await expect(detail).toContainText('精确');
  for (const width of [1280, 320]) {
    await page.setViewportSize({ width, height: width === 1280 ? 900 : 568 });
    await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
    if (width < 600) expect((await detail.getByRole('button', { name: '返回列表', exact: true }).boundingBox())!.height).toBeGreaterThanOrEqual(44);
    await page.screenshot({ path: info.outputPath(`detail-${width}.png`) });
  }
  await detail.getByRole('button', { name: '返回列表', exact: true }).click();
  await expect(section(page).getByRole('button', { name: '编辑', exact: true })).toBeVisible();
  await section(page).getByRole('button', { name: '编辑', exact: true }).click();
  await expect(section(page).getByRole('textbox', { name: '显示名称', exact: true })).toBeVisible();
});

test('a recorded decision model filters read-only and recovers a lost metadata receipt by its original ID without Runtime writes', async ({ page }, info) => {
  const f = await fixture(page, true, true);
  const types = section(page).getByRole('group', { name: '类型', exact: true });
  await types.getByRole('button', { name: /^决策\s*1$/ }).click();
  await expect(section(page).getByRole('button', { name: '查看 百炼决策模型 的详情', exact: true })).toBeVisible();
  await expect(section(page).locator('.model-management-list')).toContainText('已记录');
  await expect(section(page).locator('.model-management-list')).not.toContainText('已接入');
  expect(f.posts).toEqual([]); expect(f.ledger.writes).toEqual([]);
  await section(page).getByRole('button', { name: '查看 百炼决策模型 的详情', exact: true }).click();
  const detail = section(page).getByRole('article', { name: '百炼决策模型 的详情', exact: true });
  await expect(detail).toContainText('决策');
  await expect(detail.getByText('库里有，生产决策调用尚未开放', { exact: true })).toBeVisible();
  await expect(detail).not.toContainText('当前通道没有接住这个上游名字');
  for (const endpoint of ['decision.systemone', 'decision.choose', 'decision.score']) await expect(detail.getByText(endpoint, { exact: true }).first()).toBeVisible();
  await expect(detail.getByText('概率/置信度答案（不生成文本）', { exact: true })).toBeVisible();
  for (const width of [1280, 390, 320]) {
    await page.setViewportSize({ width, height: width === 1280 ? 900 : 568 });
    await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
    await page.screenshot({ path: info.outputPath(`recorded-decision-${width}.png`) });
  }
  await detail.getByRole('button', { name: '编辑资料', exact: true }).click();
  await section(page).getByRole('textbox', { name: '说明', exact: true }).fill('只修改记录说明，生产决策调用继续未开放。');
  await section(page).getByRole('button', { name: '保存资料', exact: true }).click();
  await expect(section(page)).toContainText('有一笔保存结果待核对');
  expect(f.posts).toHaveLength(1);
  const original = f.posts[0];
  expect(original.metadata).toMatchObject({ id: 'decision-model-preview', modality: 'decision', status: 1, endpoint: '', upstream: '' });
  await page.reload();
  await expect(section(page)).toContainText(original.commandId);
  await expect(section(page).getByRole('button', { name: '编辑', exact: true })).toBeDisabled();
  const before = f.reads.length;
  await section(page).getByRole('button', { name: '查询原保存结果', exact: true }).click();
  await expect(section(page).locator('.model-management-pending')).toHaveCount(0);
  expect(f.reads.slice(before)).toEqual([`/api/v1/developer/models/commands/${original.commandId}`, '/api/v1/developer/models']);
  expect(f.posts).toEqual([original]);
  expect(f.ledger.writes).toEqual([]); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
  expect(f.ledger.popups).toBe(0); expect(f.ledger.externalNavigation).toEqual([]);
});
