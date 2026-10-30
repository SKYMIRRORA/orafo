import { expect, test, type Page, type TestInfo } from '@playwright/test';
import { prepare } from './help-test-fixtures';
import type { ModelMetadata, ModelMetadataSave } from '../web/lib/orafo/model-management';
import type { ManagedModel } from '../web/lib/orafo/model-catalog';

const section = (page: Page) => page.getByRole('region', { name: '模型管理', exact: true });
async function modelFilters(page:Page){
 const root=section(page),drawer=root.locator('.model-management-filters-drawer');
 if(await drawer.isVisible()){if(!await drawer.evaluate(element=>element instanceof HTMLDetailsElement&&element.open))await drawer.locator(':scope > summary').click();return drawer;}
 return root.locator('.model-management-filters-inline');
}
async function chooseModelFilter(page:Page,label:string,value:string){await (await modelFilters(page)).getByRole('combobox',{name:label,exact:true}).selectOption(value);}

async function expectReadableCapsule(page: Page, width: number, info: TestInfo) {
  const capsule = section(page).locator('article.model-management-capsule');
  await capsule.scrollIntoViewIfNeeded();
  const geometry = await capsule.evaluate(element => {
    const title = element.querySelector('.skill-row-copy > strong')!, actions = element.querySelector('.skill-row-actions')!;
    const rect = (value: Element | DOMRect) => { const r = value instanceof Element ? value.getBoundingClientRect() : value; return { x: r.x, y: r.y, right: r.right, bottom: r.bottom, width: r.width, height: r.height }; };
    const range = document.createRange(); range.selectNodeContents(title);
    return { capsule: rect(element), title: rect(title), actions: rect(actions), text: [...range.getClientRects()].map(rect) };
  });
  await info.attach(`capsule-geometry-${width}`, { body: JSON.stringify(geometry), contentType: 'application/json' });
  for (const box of [geometry.title, geometry.actions]) {
    expect(box.x).toBeGreaterThanOrEqual(geometry.capsule.x - 1);
    expect(box.right).toBeLessThanOrEqual(geometry.capsule.right + 1);
  }
  if (width < 600) for (const box of geometry.text) {
    expect(box.x).toBeGreaterThanOrEqual(geometry.title.x - 1);
    expect(box.right, 'Every model-name glyph remains visible on a phone').toBeLessThanOrEqual(geometry.title.right + 1);
    expect(box.bottom).toBeLessThanOrEqual(geometry.title.bottom + 1);
    const overlap = Math.max(0, Math.min(box.right, geometry.actions.right) - Math.max(box.x, geometry.actions.x)) * Math.max(0, Math.min(box.bottom, geometry.actions.bottom) - Math.max(box.y, geometry.actions.y));
    expect(overlap, 'Model name and its actions remain separate').toBe(0);
  }
  for (const name of ['编辑', '复制模型编号']) {
    const button = capsule.getByRole('button', { name, exact: true });
    await button.scrollIntoViewIfNeeded();
    expect(await button.evaluate(element => { const box = element.getBoundingClientRect(); const hit = document.elementFromPoint(box.x + box.width / 2, box.y + box.height / 2); return hit === element || element.contains(hit); }), `${name} remains reachable at ${width}`).toBe(true);
  }
}

async function expectSingleLineBreadcrumb(page: Page, width: number, info: TestInfo) {
  const home = page.getByRole('navigation', { name: '当前位置', exact: true }).getByRole('button', { name: '创作空间', exact: true });
  await home.scrollIntoViewIfNeeded();
  const geometry = await home.evaluate(element => {
    const range = document.createRange(); range.selectNodeContents(element);
    return { text: element.textContent, lines: [...range.getClientRects()].map(rect => ({ x: rect.x, y: rect.y, right: rect.right, bottom: rect.bottom })), width: element.getBoundingClientRect().width };
  });
  await info.attach(`breadcrumb-geometry-${width}`, { body: JSON.stringify(geometry), contentType: 'application/json' });
  expect(geometry.text).toBe('创作空间');
  expect(geometry.lines, 'The breadcrumb must not become a vertical stack').toHaveLength(1);
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
}

test('opening channel keys during the first catalog read keeps both independent reads recoverable', async ({ page }) => {
  const f = await prepare(page, { developer: true });
  let releaseCatalog!: () => void;
  const catalogGate = new Promise<void>(resolve => { releaseCatalog = resolve; });
  let catalogReads = 0, keyReads = 0;
  const row: ManagedModel = { id: 'image-01', revision: 0, modality: 'image', name: 'image-01', summary: '读取代次隔离', tags: 'image', status: 1, vendor: 'minimax', ready: true, syncOfficial: 1, endpoints: ['image.generate'], patterns: ['image-01'], boundChannels: [], nameRule: 0, missing: false };
  await page.route('**/api/v1/developer/models**', async route => {
    const url = new URL(route.request().url());
    expect(route.request().method()).toBe('GET');
    expect(url.search).toBe('');
    if (url.pathname === '/api/v1/developer/models/channel-keys') {
      keyReads++;
      return route.fulfill({ json: { slots: [] } });
    }
    expect(url.pathname).toBe('/api/v1/developer/models');
    catalogReads++;
    await catalogGate;
    return route.fulfill({ json: { desk: { vendors: [{ id: 'minimax', name: 'MiniMax', count: 1 }], models: [row], missing: [] }, missingMetadata: [] } });
  });
  try {
    await page.goto('/#developer/models');
    await expect.poll(() => catalogReads).toBe(1);
    await expect(section(page).getByRole('button', { name: '通道钥匙', exact: true })).toBeEnabled();
    await section(page).getByRole('button', { name: '通道钥匙', exact: true }).click();
    const keys = page.getByRole('dialog', { name: '通道钥匙', exact: true });
    await expect(keys).toBeVisible();
    await expect.poll(() => keyReads).toBe(1);
    await expect(keys.getByText('正在读取钥匙槽…', { exact: true })).toHaveCount(0);
    await keys.getByRole('button', { name: '关闭', exact: true }).click();
    releaseCatalog();
    await expect(section(page).getByRole('button', { name: '刷新中…', exact: true })).toHaveCount(0);
    await expect(section(page).getByRole('button', { name: '刷新资料', exact: true })).toBeEnabled();
    await expect(section(page).getByRole('button', { name: 'image-01，查看模型详情', exact: true })).toBeVisible();
    expect(catalogReads).toBe(1); expect(keyReads).toBe(1);
    expect(f.ledger.writes).toEqual([]); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
    expect(f.ledger.popups).toBe(0); expect(f.ledger.externalNavigation).toEqual([]);
  } finally {
    releaseCatalog();
  }
});

async function fixture(page: Page, loseFirstSave = false, decision = false, options: Pick<ManagedModel, 'wait' | 'billingModes' | 'activeBilling'> & { status?: 0 | 1; items?: ManagedModel[] } = {}) {
  const setup = await prepare(page, { developer: true });
  let row: ModelMetadata = decision
    ? { id: 'decision-model-preview', revision: 0, modality: 'decision', name: '百炼决策模型', summary: '决策SDK资料；生产决策调用尚未开放。', tags: 'decision', status: 1, vendor: 'aliyun', endpoint: '', upstream: '' }
    : { id: 'image-01', revision: 0, modality: 'image', name: 'image-01', summary: '原说明', tags: 'image', status: 1, vendor: 'minimax', endpoint: '', upstream: '' };
  if (options.status !== undefined) row.status = options.status;
  const receipts = new Map<string, ModelMetadata>(), posts: ModelMetadataSave[] = [];
  const reads: string[] = [];
  const models: ManagedModel[] = [];
  await page.route('**/api/v1/developer/models**', async route => {
    const url = new URL(route.request().url());
    expect(url.search).toBe('');
    if (route.request().method() === 'GET') reads.push(url.pathname);
    if (route.request().method() === 'GET' && url.pathname.includes('/commands/')) {
      const receipt = receipts.get(url.pathname.split('/').at(-1)!);
      return route.fulfill({ status: receipt ? 200 : 404, json: receipt ?? { code: 'not_found', message: '原命令未找到' } });
    }
    if (route.request().method() === 'GET') {
      // Exact Gateway.ManagedModel projection: wait/recordedOn are not fields
      // of the ordinary management response. Do not inherit CatalogModel's
      // extra fields or spread writable metadata into this read-only DTO.
      const model: ManagedModel = { id: row.id, revision: row.revision, modality: decision ? 'decision' : 'image', name: row.name, summary: row.summary, tags: row.tags, status: row.status, vendor: row.vendor, ready: !decision && row.status === 1, syncOfficial: row.revision === 0 ? 1 : 0, endpoints: decision ? ['decision.systemone', 'decision.choose', 'decision.score'] : ['image.generate'], patterns: [row.id], boundChannels: [], nameRule: 0, missing: false, ...(options.wait === undefined ? {} : { wait: options.wait }), ...(options.billingModes ? { billingModes: options.billingModes } : {}), ...(options.activeBilling ? { activeBilling: options.activeBilling } : {}) };
      const items=options.items??[model];models.push(...structuredClone(items));
      const vendorNames:Record<string,string>={minimax:'MiniMax',aliyun:'阿里云百炼',volcengine:'火山引擎'};
      const vendors=[...new Set(items.map(item=>item.vendor))].map(id=>({id,name:vendorNames[id]??id,count:items.filter(item=>item.vendor===id).length}));
      return route.fulfill({ json: { desk: { vendors, models: items, missing: [] }, missingMetadata: [] } });
    }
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
  await expect(section(page).getByRole('button', { name: '编辑', exact: true }).first()).toBeEnabled();
  return { ...setup, posts, receipts, reads, models };
}

test('model metadata edit, stop and refreshed readback fit desktop and narrow screens', async ({ page }, info) => {
  const f = await fixture(page);
  const name = '固定名称 · 长名称在窄屏完整换行 · UnbrokenASCIIModelIdentifierWithoutWhitespace';
  await section(page).getByRole('button', { name: '编辑', exact: true }).click();
  await section(page).getByRole('textbox', { name: '显示名称', exact: true }).fill(name);
  await section(page).getByRole('textbox', { name: '说明', exact: true }).fill('保留说明和标签，停用只阻止新的发送。');
  await section(page).getByRole('textbox', { name: '标签', exact: true }).fill('人物,角色,插画');
  await section(page).getByRole('checkbox', { name: '允许新的请求使用此模型', exact: true }).uncheck();
  expect(f.posts).toEqual([]);
  const localRecords=await page.evaluate(()=>Object.entries(localStorage).filter(([key])=>key.startsWith('orafo:editor-draft:v1:')&&key.includes('model-metadata-editor')).map(([,raw])=>JSON.parse(raw).value).filter(Boolean));
  expect(localRecords.some(value=>value.name===name&&value.status===0)).toBe(true);
  for(const value of localRecords)expect(Object.keys(value).sort()).toEqual(['id','revision','modality','name','summary','tags','status','vendor','endpoint','upstream'].sort());
  await page.reload();await section(page).getByRole('button',{name:'继续编辑本机草稿',exact:true}).click();
  await expect(section(page).getByRole('textbox',{name:'显示名称',exact:true})).toHaveValue(name);
  await expect(section(page).getByRole('textbox',{name:'说明',exact:true})).toHaveValue('保留说明和标签，停用只阻止新的发送。');
  await expect(section(page).getByRole('textbox',{name:'标签',exact:true})).toHaveValue('人物,角色,插画');
  await expect(section(page).getByRole('checkbox',{name:'允许新的请求使用此模型',exact:true})).not.toBeChecked();expect(f.posts).toEqual([]);

  for (const width of [1280, 390, 320]) {
    await page.setViewportSize({ width, height: width === 1280 ? 900 : 568 });
    await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
    await section(page).getByRole('button', { name: '保存资料', exact: true }).scrollIntoViewIfNeeded();
    if (width < 600) expect((await section(page).getByRole('button', { name: '保存资料', exact: true }).boundingBox())!.height).toBeGreaterThanOrEqual(44);
    await page.screenshot({ path: info.outputPath(`edit-${width}.png`) });
  }
  await section(page).getByRole('button', { name: '保存资料', exact: true }).click();
  await expect(section(page).locator('.model-management-capsules')).toContainText(name);
  await expect(section(page).locator('.model-management-capsules')).toContainText('已停用');
  await expect(section(page).locator('.model-management-billing')).toHaveCount(0);
  for (const width of [1280, 390, 320]) {
    await page.setViewportSize({ width, height: width === 1280 ? 900 : 568 });
    const feedback = await section(page).locator('.model-management-message').evaluate(element => {
      const range = document.createRange(); range.selectNodeContents(element);
      const box = element.getBoundingClientRect();
      return { x: box.x, right: box.right, text: [...range.getClientRects()].map(rect => ({ x: rect.x, right: rect.right })) };
    });
    await info.attach(`save-feedback-geometry-${width}`, { body: JSON.stringify(feedback), contentType: 'application/json' });
    for (const box of feedback.text) {
      expect(box.x).toBeGreaterThanOrEqual(feedback.x - 1);
      expect(box.right, 'Saved model name remains readable in the receipt').toBeLessThanOrEqual(feedback.right + 1);
    }
    await expectReadableCapsule(page, width, info);
    await page.screenshot({ path: info.outputPath(`capsule-name-${width}.png`) });
  }
  await page.setViewportSize({ width: 1280, height: 900 });
  await expect(section(page).getByRole('combobox', { name: '供应商', exact: true })).toBeVisible();
  await page.screenshot({ path: info.outputPath('list-1280.png') });
  await page.setViewportSize({ width: 320, height: 568 });
  expect(f.posts).toHaveLength(1);
  expect(f.posts[0].metadata).toMatchObject({ name, summary: '保留说明和标签，停用只阻止新的发送。', tags: '人物,角色,插画', status: 0 });
  await page.reload();
  await expect(section(page).locator('.model-management-capsules')).toContainText(name);
  await expect(section(page).locator('.model-management-capsules')).toContainText('已停用');
  await section(page).locator('.model-management-capsules').scrollIntoViewIfNeeded();
  await expect(section(page).locator('.model-management-capsules')).toBeVisible();
  await page.screenshot({ path: info.outputPath('readback-320.png') });
  expect(f.posts).toHaveLength(1); expect(f.ledger.pageErrors).toEqual([]);
  expect(f.ledger.writes).toEqual([]); // POST is fulfilled only by this test's in-memory model fixture.
});

test('a lost save response survives reload and recovers only the original receipt', async ({ page }) => {
  const f = await fixture(page, true, false, { billingModes: ['subscription', 'paygo'], activeBilling: 'subscription' });
  await expect(section(page).locator('.model-management-billing')).toHaveText('订阅优先');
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
  await expect(section(page).locator('.model-management-capsules')).toContainText('已保存但丢回执');
  await expect(section(page).locator('.model-management-billing')).toHaveText('订阅优先');
  expect(f.posts).toHaveLength(1); expect(f.receipts.has(originalID)).toBe(true); expect(f.ledger.pageErrors).toEqual([]);
});

test('clicking a model card opens its recorded detail', async ({ page }, info) => {
  await fixture(page, false, false, {billingModes:['subscription'],activeBilling:'subscription'});
  await expect(section(page).locator('.model-management-billing')).toHaveText('订阅优先');
  for (const width of [1280, 320]) {
    await page.setViewportSize({ width, height: width === 1280 ? 900 : 568 });
    await section(page).locator('.model-management-billing').scrollIntoViewIfNeeded();
    const badge = (await section(page).locator('.model-management-billing').boundingBox())!;
    expect(badge.x).toBeGreaterThanOrEqual(0); expect(badge.x + badge.width).toBeLessThanOrEqual(width + 1);
    await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
    await page.screenshot({ path: info.outputPath(`billing-config-${width}.png`) });
  }
  await section(page).getByRole('button', { name: 'image-01，查看模型详情', exact: true }).click();
  const detail = section(page).getByRole('article', { name: 'image-01 的详情', exact: true });
  for (const name of ['供应商', '接入状态', '连接（只读）', '计费模式', '配置信息', '模型参数', '输入输出']) {
    await expect(detail.getByRole('heading', { name, exact: true })).toBeVisible();
  }
  await expect(detail).toContainText('MiniMax');
  await expect(detail).toContainText('image.generate');
  await expect(detail).toContainText('文字。这条端点不接收参考图。');
  await expect(detail).toContainText('候选图片。');
  await expect(detail).toContainText('已接入');
  await expect(detail).toContainText('精确');
  await expect(detail).toContainText('订阅优先');
  await expect(detail).toContainText('实际资格、报价和执行结果仍需各自核对');
  await expect(detail).toContainText('不选择通道或触发计费');
  for (const width of [1280, 390, 320]) {
    await page.setViewportSize({ width, height: width === 1280 ? 900 : 568 });
    await expectSingleLineBreadcrumb(page, width, info);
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
  await chooseModelFilter(page,'类型','decision');
  await expect(section(page).getByRole('button', { name: '百炼决策模型，查看模型详情', exact: true })).toBeVisible();
  await expect(section(page).locator('.model-management-capsules')).toContainText('部分就绪');
  await expect(section(page).locator('.model-management-capsules')).not.toContainText('已接入');
  expect(f.posts).toEqual([]); expect(f.ledger.writes).toEqual([]);
  await section(page).getByRole('button', { name: '百炼决策模型，查看模型详情', exact: true }).click();
  const detail = section(page).getByRole('article', { name: '百炼决策模型 的详情', exact: true });
  await expect(detail).toContainText('决策');
  await expect(detail.getByRole('region',{name:'独立决策工作台',exact:true}).getByRole('button',{name:'查看本次报价',exact:true})).toBeDisabled();
  expect(Object.hasOwn(f.models[0], 'wait')).toBe(false); expect(Object.hasOwn(f.models[0], 'recordedOn')).toBe(false);
  await expect(detail.getByText('独立决策需配置通道和版本化价格，再核对本次报价。资料启用不等于当前服务已可派发。', { exact: true })).toBeVisible();
  await expect(detail.getByRole('region', { name: '独立决策工作台', exact: true })).toBeVisible();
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

for (const example of [
  { label: 'explicit public wait', wait: '决策 SDK 资料已登记；原 Run、费用和未知结果保护完成前不开放生产调用。', status: 1, expected: '决策 SDK 资料已登记；原 Run、费用和未知结果保护完成前不开放生产调用。' },
  { label: 'empty public wait', wait: '  ', status: 1, expected: '独立决策需配置通道和版本化价格，再核对本次报价。资料启用不等于当前服务已可派发。' },
  { label: 'stopped status before public wait', wait: '这条可选说明不能覆盖停用状态。', status: 0, expected: '资料已停用。新的发送会被拦住。已经发出的任务和未知结果仍按原编号查询。' },
] as const) test(`decision detail preserves ${example.label} without a metadata or Runtime write`, async ({ page }) => {
  const f = await fixture(page, false, true, { wait: example.wait, status: example.status });
  await section(page).getByRole('button', { name: '百炼决策模型，查看模型详情', exact: true }).click();
  const detail = section(page).getByRole('article', { name: '百炼决策模型 的详情', exact: true });
  await expect(detail.getByText(example.expected, { exact: true })).toBeVisible();
  await expect(detail).toContainText(example.status === 0 ? '已停用' : '部分就绪');
  expect(f.posts).toEqual([]); expect(f.ledger.writes).toEqual([]); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

test('billing classification is read-only at three widths and never grants readiness or selects a billing route', async ({ page }, info) => {
  const options: Pick<ManagedModel, 'billingModes' | 'activeBilling'> = {};
  const f = await fixture(page, false, true, options);
  const cases = [
    { billingModes: undefined, activeBilling: undefined, label: '' },
    { billingModes: ['subscription', 'paygo'], activeBilling: 'subscription', label: '订阅优先' },
    { billingModes: ['subscription', 'paygo'], activeBilling: 'paygo', label: '按量优先' },
    { billingModes: ['subscription', 'paygo'], activeBilling: undefined, label: '双计费' },
    { billingModes: ['subscription'], activeBilling: undefined, label: '订阅' },
    { billingModes: ['paygo'], activeBilling: undefined, label: '按量' },
  ];
  for (const [index, example] of cases.entries()) {
    options.billingModes = example.billingModes; options.activeBilling = example.activeBilling;
    if (index) await page.reload();
    const card = section(page).locator('article.model-management-capsule');
    await expect(card).toHaveCount(1); await expect(card).toContainText('部分就绪'); await expect(card).not.toContainText('已接入');
    if (example.label) await expect(card.locator('.model-management-billing')).toHaveText(example.label);
    else await expect(card.locator('.model-management-billing')).toHaveCount(0);
    for (const width of [1280, 390, 320]) {
      await page.setViewportSize({ width, height: width === 1280 ? 900 : 568 });
      await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
      const footer = card.locator('.model-management-capsule-meta');
      await footer.scrollIntoViewIfNeeded();
      await expect.poll(() => footer.evaluate(element => element.scrollWidth <= element.clientWidth + 1)).toBe(true);
      await expect.poll(() => card.locator('.skill-row-actions').evaluate(element => element.scrollWidth <= element.clientWidth + 1)).toBe(true);
      await expect(card.getByRole('button', { name: '编辑', exact: true })).toBeEnabled();
      if(example.label){const badge=await card.locator('.model-management-billing').boundingBox(),edit=await card.getByRole('button',{name:'编辑',exact:true}).boundingBox();expect(badge).not.toBeNull();expect(edit).not.toBeNull();expect(badge!.x+badge!.width<=edit!.x+1||edit!.x+edit!.width<=badge!.x+1||badge!.y+badge!.height<=edit!.y+1||edit!.y+edit!.height<=badge!.y+1).toBe(true);}
      await page.screenshot({ path: info.outputPath(`billing-${index}-${width}.png`) });
    }
  }
  expect(f.posts).toEqual([]); expect(f.ledger.writes).toEqual([]); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
  expect(f.ledger.popups).toBe(0); expect(f.ledger.externalNavigation).toEqual([]);
});

test('vendor and modality selectors intersect all five filters and recover an empty query without any mutation',async({page},info)=>{
 const items:ManagedModel[]=[
  {id:'filter-image-a',revision:1,modality:'image',name:'图片 Alpha',summary:'只读筛选图像',tags:'fast,pro',status:1,vendor:'minimax',ready:true,syncOfficial:1,endpoints:['image.generate'],patterns:['mini-image-a'],upstream:'mini-image-a',boundChannels:[{name:'图像通道',type:'image'}],nameRule:0,missing:false,billingModes:['subscription','paygo'],activeBilling:'subscription'},
  {id:'filter-audio-b',revision:1,modality:'audio',name:'音频 Beta',summary:'只读筛选音频',tags:'draft',status:1,vendor:'minimax',ready:false,syncOfficial:1,endpoints:['audio.minimax-hd'],patterns:['-audio-b'],upstream:'mini-audio-b',boundChannels:[],nameRule:3,missing:false,billingModes:['paygo']},
  {id:'filter-decision-c',revision:1,modality:'decision',name:'决策 Gamma',summary:'SDK资料，生产未开放',tags:'decision,pro',status:1,vendor:'aliyun',ready:false,syncOfficial:1,endpoints:['decision.choose'],patterns:['decision-c'],upstream:'decision-c',boundChannels:[],nameRule:0,missing:false,billingModes:['subscription','paygo'],activeBilling:'paygo'},
  {id:'filter-video-d',revision:1,modality:'video',name:'视频 Delta',summary:'已停用的资料',tags:'archive',status:0,vendor:'volcengine',ready:false,syncOfficial:1,endpoints:['video.generate'],patterns:['video-d'],upstream:'video-d',boundChannels:[],nameRule:0,missing:false,billingModes:['subscription']},
 ];
 const f=await fixture(page,false,false,{items}),root=section(page),cards=root.locator('article.model-management-capsule');
 await expect(cards).toHaveCount(4);
 const initialFilters=await modelFilters(page);
 await expect(initialFilters.getByRole('combobox',{name:'供应商',exact:true}).locator('option[value="minimax"]')).toHaveText('MiniMax (2)');
 await expect(initialFilters.getByRole('combobox',{name:'类型',exact:true}).locator('option[value="audio"]')).toHaveText('音频 (1)');
 await expect(cards.filter({hasText:'图片 Alpha'}).locator('.model-management-modality-chip')).toHaveText('图片');
 await expect(cards.filter({hasText:'音频 Beta'}).locator('.model-management-modality-chip')).toHaveText('音频');
 await expect(root.locator('.model-management-stats li').filter({hasText:'已接入'}).locator('strong')).toHaveText('1');
 await expect(root.locator('.model-management-stats li').filter({hasText:'部分就绪'}).locator('strong')).toHaveText('2');
 await expect(root.locator('.model-management-stats li').filter({hasText:'已记录'}).locator('strong')).toHaveText('0');
 await expect(root.locator('.model-management-stats li').filter({hasText:'已停用'}).locator('strong')).toHaveText('1');
 await expect(root.locator('.model-management-stats li').filter({hasText:'双计费'}).locator('strong')).toHaveText('2');
 for(const width of [1280,390,320]){
  await page.setViewportSize({width,height:width===1280?900:568});
  const panel=await modelFilters(page);await expect.poll(()=>panel.evaluate(element=>element.tagName)).toBe(width<=960?'DETAILS':'DIV');
  await chooseModelFilter(page,'供应商','minimax');await chooseModelFilter(page,'类型','audio');await chooseModelFilter(page,'状态','partial');await chooseModelFilter(page,'计费','paygo');await chooseModelFilter(page,'标签','draft');
  const search=root.getByRole('searchbox',{name:'搜索模型',exact:true});await search.fill('mini-audio-b');
  await expect(cards).toHaveCount(1);await expect(cards).toContainText('音频 Beta');await expect(cards).toContainText('部分就绪');
  await page.screenshot({path:info.outputPath(`filters-intersection-${width}.png`)});
  const geometry=await search.evaluate(input=>{
   const box=input.getBoundingClientRect(),style=getComputedStyle(input),icon=input.closest('label')?.querySelector('svg')?.getBoundingClientRect(),clear=input.closest('.model-management-search')?.querySelector(':scope > button')?.getBoundingClientRect();
   return {value:(input as HTMLInputElement).value,viewport:innerWidth,paddingLeft:parseFloat(style.paddingLeft),paddingRight:parseFloat(style.paddingRight),input:{left:box.left,right:box.right,width:box.width},textStart:box.left+parseFloat(style.borderLeftWidth)+parseFloat(style.paddingLeft)-input.scrollLeft,contentRight:box.right-parseFloat(style.borderRightWidth)-parseFloat(style.paddingRight),icon:icon?{left:icon.left,right:icon.right,width:icon.width}:null,clear:clear?{left:clear.left,right:clear.right,width:clear.width}:null};
  });
  await info.attach('model-search-geometry-'+width,{body:Buffer.from(JSON.stringify(geometry,null,2)),contentType:'application/json'});
  expect(geometry.icon).not.toBeNull();expect(geometry.clear).not.toBeNull();
  expect(geometry.textStart,'search text starts after its visible search icon').toBeGreaterThanOrEqual(geometry.icon!.right+4);
  expect(geometry.contentRight,'search text area reserves the visible clear control').toBeLessThanOrEqual(geometry.clear!.left-4);
  await chooseModelFilter(page,'计费','dual');await expect(cards).toHaveCount(0);
  await expect(root.getByText('没有找到匹配的模型。可以换个关键词，或清除搜索后调整筛选。',{exact:true})).toBeVisible();
  await root.locator('.model-management-empty').getByRole('button',{name:'重置筛选',exact:true}).click();
  await expect(search).toHaveValue('mini-audio-b');await expect(cards).toHaveCount(1);
  await expect((await modelFilters(page)).getByRole('combobox',{name:'计费',exact:true})).toHaveValue('all');
  await root.getByRole('button',{name:'清除搜索',exact:true}).click();await expect(search).toHaveValue('');await expect(cards).toHaveCount(4);
  await expect.poll(()=>root.evaluate(element=>element.scrollWidth<=element.clientWidth+1)).toBe(true);
  await root.getByRole('button',{name:'音频 Beta，查看模型详情',exact:true}).click();
  const detail=root.getByRole('article',{name:'音频 Beta 的详情',exact:true});await expect(detail).toContainText('后缀');
  await expect(detail).toContainText('不选择通道或触发计费');await expect(detail).not.toContainText('会按网关策略切换');
  await detail.getByRole('button',{name:'返回列表',exact:true}).click();
 }
 expect(f.posts).toEqual([]);expect(f.reads).toEqual(['/api/v1/developer/models']);
 expect(f.ledger.writes).toEqual([]);expect(f.ledger.unhandled).toEqual([]);expect(f.ledger.pageErrors).toEqual([]);expect(f.ledger.popups).toBe(0);expect(f.ledger.externalNavigation).toEqual([]);
});
