import { expect, test, type Page } from '@playwright/test';

type Fixture = { calls: { method: string; path: string }[]; key: string };
const fixture = (page: Page) => page.evaluate(() => (window as unknown as { modelManagementFixture: Fixture }).modelManagementFixture);

test.beforeEach(async ({ context, page }) => {
  await context.route(url => ['http:', 'https:'].includes(url.protocol) && url.origin !== 'http://127.0.0.1:5537', route => route.abort('blockedbyclient'));
  const errors: string[] = [], foreign: string[] = [], httpAPI: string[] = [];
  page.on('pageerror', error => errors.push(error.message));
  page.on('request', request => {
    const url = new URL(request.url());
    if (['http:', 'https:'].includes(url.protocol) && url.origin !== 'http://127.0.0.1:5537') foreign.push(url.origin);
    if (url.pathname.startsWith('/api/')) httpAPI.push(url.pathname);
  });
  Object.assign(page, { modelFixtureErrors: { errors, foreign, httpAPI } });
});
test.afterEach(async ({ page }) => {
  const { errors, foreign, httpAPI } = (page as Page & { modelFixtureErrors: { errors: string[]; foreign: string[]; httpAPI: string[] } }).modelFixtureErrors;
  expect(errors).toEqual([]); expect(foreign).toEqual([]); expect(httpAPI).toEqual([]);
});

test('clearing a zero-match query retains the exact pending save and keeps editing blocked', async ({ page }) => {
  await page.goto('/?pending=1');
  await expect(page.getByRole('button', { name: '隔离模型，查看模型详情', exact: true })).toBeVisible();
  const { key } = await fixture(page);
  const original = await page.evaluate(key => localStorage.getItem(key), key);
  const stateFilter = page.locator('.model-management-filters-inline').getByRole('combobox', { name: '状态', exact: true });
  await stateFilter.selectOption('ready');
  await page.getByRole('searchbox', { name: '搜索模型' }).fill('没有这种模型的查询');
  await expect(page.getByText('没有找到匹配的模型。可以换个关键词，或清除搜索后调整筛选。')).toBeVisible();
  await expect(page.getByText('d694399e-a0e2-49a9-978f-f73c6ad040fa')).toBeVisible();
  await page.locator('.model-management-search').getByRole('button', { name: '清除搜索', exact: true }).click();
  await expect(page.getByRole('searchbox', { name: '搜索模型' })).toHaveValue('');
  await expect(page.getByRole('button', { name: '隔离模型，查看模型详情', exact: true })).toBeVisible();
  await expect(stateFilter).toHaveValue('ready');
  await expect(page.getByRole('button', { name: '编辑', exact: true })).toBeDisabled();
  expect(await page.evaluate(key => localStorage.getItem(key), key)).toBe(original);
  expect((await fixture(page)).calls).toEqual([{ method: 'GET', path: '/developer/models' }]);
});

test('clearing a zero-match query preserves the successful save receipt without another submission', async ({ page }) => {
  await page.goto('/');
  await expect(page.getByRole('button', { name: '隔离模型，查看模型详情', exact: true })).toBeVisible();
  await page.getByRole('button', { name: '编辑', exact: true }).click();
  await page.locator('.model-management form textarea').fill('本次明确编辑后的说明');
  await page.getByRole('button', { name: '保存资料', exact: true }).click();
  const receipt = '已保存「隔离模型」第 4 版。';
  await expect(page.getByText(receipt, { exact: true })).toBeVisible();
  await page.getByRole('searchbox', { name: '搜索模型' }).fill('另一个没有结果的查询');
  await page.locator('.model-management-search').getByRole('button', { name: '清除搜索', exact: true }).click();
  await expect(page.getByText(receipt, { exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: '隔离模型，查看模型详情', exact: true })).toBeVisible();
  const state = await fixture(page);
  expect(state.calls).toEqual([{ method: 'GET', path: '/developer/models' }, { method: 'POST', path: '/developer/models' }, { method: 'GET', path: '/developer/models' }]);
  expect(await page.evaluate(key => localStorage.getItem(key), state.key)).toBeNull();
});

for(const width of [1440,390])test(`channel network check shows transport scope and performs only one read at ${width}px`,async({page},testInfo)=>{
 await page.setViewportSize({width,height:900});await page.goto('/');
 await page.getByRole('button',{name:'通道钥匙',exact:true}).click();
 await expect(page.getByText('sk-api-••••0001',{exact:true})).toBeVisible();
 await page.getByRole('button',{name:'检查运行通道网络',exact:true}).click();
 await expect(page.getByText('网络连接正常。未发送钥匙或模型请求；鉴权、报价和实际生成仍需分别核对。',{exact:true})).toBeVisible();
 expect((await fixture(page)).calls).toEqual([{method:'GET',path:'/developer/models'},{method:'GET',path:'/developer/models/channel-keys'},{method:'GET',path:'/developer/models/channels/text/transport-check'}]);
 await page.screenshot({path:testInfo.outputPath(`channel-network-${width}.png`),fullPage:true});
});
