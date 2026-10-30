import { expect, test, type Page } from '@playwright/test';
import { prepare } from './help-test-fixtures';
import type { ModelMetadata, ModelMetadataSave } from '../web/lib/orafo/model-management';

const section = (page: Page) => page.getByRole('region', { name: '模型管理', exact: true });
async function fixture(page: Page, loseFirstSave = false, billing = { billingModes: ['subscription'], activeBilling: 'subscription' }) {
  const setup = await prepare(page, { developer: true });
  let row = { id: 'image-01', revision: 0, modality: 'image', name: 'image-01', summary: '原说明', tags: 'image', status: 1, vendor: 'minimax', endpoint: '', upstream: '' } satisfies ModelMetadata;
  const receipts = new Map<string, ModelMetadata>(), posts: ModelMetadataSave[] = [];
  await page.route('**/api/v1/developer/models**', async route => {
    const url = new URL(route.request().url());
    if (route.request().method() === 'GET' && url.pathname.includes('/commands/')) {
      const receipt = receipts.get(url.pathname.split('/').at(-1)!);
      return route.fulfill({ status: receipt ? 200 : 404, json: receipt ?? { code: 'not_found', message: '原命令未找到' } });
    }
    if (route.request().method() === 'GET') return route.fulfill({ json: { desk: { vendors: [{ id: 'minimax', name: 'MiniMax', count: 1 }], models: [{ ...row, ...billing, ready: row.status === 1, recordedOn: '2026-10-28', wait: '', syncOfficial: row.revision === 0 ? 1 : 0, endpoints: ['image.generate'], patterns: ['image-01'], boundChannels: [], nameRule: 0, missing: false }], missing: [] }, missingMetadata: [] } });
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
  return { ...setup, posts, receipts };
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
  await expect(section(page).locator('.model-management-billing')).toHaveCount(0);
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
  const f = await fixture(page, true, { billingModes: ['subscription', 'paygo'], activeBilling: 'subscription' });
  await expect(section(page).locator('.model-management-billing')).toHaveText('单通道 · 计费待核对');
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
  await expect(section(page).locator('.model-management-billing')).toHaveText('单通道 · 计费待核对');
  expect(f.posts).toHaveLength(1); expect(f.receipts.has(originalID)).toBe(true); expect(f.ledger.pageErrors).toEqual([]);
});

test('clicking a model card opens its recorded detail', async ({ page }, info) => {
  await fixture(page);
  await expect(section(page).locator('.model-management-billing')).toHaveText('单通道 · 订阅推测');
  for (const width of [1280, 320]) {
    await page.setViewportSize({ width, height: width === 1280 ? 900 : 568 });
    await section(page).locator('.model-management-billing').scrollIntoViewIfNeeded();
    const badge = (await section(page).locator('.model-management-billing').boundingBox())!;
    expect(badge.x).toBeGreaterThanOrEqual(0); expect(badge.x + badge.width).toBeLessThanOrEqual(width + 1);
    await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
    await page.screenshot({ path: info.outputPath(`billing-config-${width}.png`) });
  }
  await section(page).getByRole('button', { name: '查看 image-01 的详情', exact: true }).click();
  const detail = section(page).getByRole('article', { name: 'image-01 的详情', exact: true });
  for (const name of ['供应商', '接入状态', '接入方式', '计费提示', '配置信息', '模型参数', '输入输出']) {
    await expect(detail.getByRole('heading', { name, exact: true })).toBeVisible();
  }
  await expect(detail).toContainText('MiniMax');
  await expect(detail).toContainText('image.generate');
  await expect(detail).toContainText('文字。这条端点不接收参考图。');
  await expect(detail).toContainText('候选图片。');
  await expect(detail).toContainText('已接入');
  await expect(detail).toContainText('精确');
  await expect(detail).toContainText('单通道 · 订阅推测');
  await expect(detail).toContainText('尚未核对供应商账户、套餐余额或实际账单');
  await expect(detail).toContainText('不会自动换到另一计费通道');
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
