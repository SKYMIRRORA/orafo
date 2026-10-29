import { expect, test } from '@playwright/test';
import { prepare } from './help-test-fixtures';
import type { ManagedModel } from '../web/lib/orafo/model-catalog';
import { ids } from '../web/lib/orafo/fixtures';

test('explicit decision quote, original Run recovery and structured result fit three widths', async ({ page }, info) => {
  const setup = await prepare(page, { developer: true, listedProject: true });
  const model: ManagedModel = { id: 'decision-model-preview', name: '百炼决策模型', modality: 'decision', vendor: 'aliyun', summary: '显式单次决策。', tags: 'decision', status: 1, ready: true, syncOfficial: 1, endpoints: ['decision.systemone'], patterns: ['decision-model-preview'], boundChannels: [{ name: '决策', type: 'bailian' }], nameRule: 0, missing: false };
  await page.route('**/api/v1/developer/models', route => route.fulfill({ json: { desk: { vendors: [{ id: 'aliyun', name: '阿里云', count: 1 }], models: [model], missing: [] }, capabilities: [], official: [], missingMetadata: [] } }));
  const quote = { configurationId: 'a'.repeat(64), version: 'fixture-only-v1', model: model.id, credits: 12, inputTokenBound: 1200, inputCreditsPerMillion: 10000 };
  let quotes = 0, posts = 0, original: Record<string, any> | undefined;
  let finished = false;
  await page.route('**/api/v1/runtime/decision-quotes', async route => {
    quotes++; expect(route.request().method()).toBe('POST');
    expect(route.request().postDataJSON()).toMatchObject({ projectId: ids.project, branchId: ids.branch });
    return route.fulfill({ json: quote });
  });
  const result = { model: model.id, request_id: 'fixture-provider-original', answers: { meets_goal: { type: 'noul', noul: 0.75 } }, input_tokens: 12, usage_reported: true };
  const run = () => ({ ...original, state: finished ? 'succeeded' : 'running', planRevision: 1, revision: 1, scope: { projectId: ids.project, branchId: ids.branch, workspaceId: setup.session.workspace.id, actorId: setup.session.user.id, objectIds: [], allowedTools: [], allowGeneration: true }, result: finished ? { decision: result } : null });
  await page.route('**/api/v1/runtime/runs**', async route => {
    const req = route.request(), url = new URL(req.url());
    if (req.method() === 'POST' && url.pathname === '/api/v1/runtime/runs') {
      posts++; original = req.postDataJSON();
      expect(original).toMatchObject({ modality: 'decision', mode: 'delegate', budget: { maxSteps: 1, maxImages: 0, maxAudio: 0, maxVideos: 0 }, decision: { configurationId: quote.configurationId, quoteCredits: 12 } });
      return route.fulfill({ status: 503, json: { error: { code: 'RUNTIME_UNAVAILABLE', message: '接单回执丢失，请读取原任务。' } } });
    }
    expect(req.method()).toBe('GET');
    if (!original || !url.pathname.startsWith(`/api/v1/runtime/runs/${original.id}`)) return route.fulfill({ status: 404, json: { error: { code: 'NOT_FOUND', message: '原任务暂未找到' } } });
    if (url.pathname.endsWith('/attempts')) return route.fulfill({ json: { attempts: finished ? [{ operationId: `${original.id}-step-0001`, runId: original.id, step: 1, status: 'succeeded', request: { decision: original.decision }, result: { decision: result } }] : [] } });
    return route.fulfill({ json: run() });
  });
  const open = async () => {
    await page.goto('/#developer/models');
    await page.getByRole('row').filter({ hasText: 'decision-model-preview' }).getByRole('button', { name: '百炼决策模型', exact: true }).click();
    await expect(page.getByRole('region', { name: '独立决策工作台', exact: true })).toBeVisible();
  };
  await open();
  const work = page.getByRole('region', { name: '独立决策工作台', exact: true });
  await work.getByRole('combobox', { name: '所属工程', exact: true }).selectOption(ids.project);
  for (const width of [1440, 390, 320]) {
    await page.setViewportSize({ width, height: width === 1440 ? 1000 : 760 });
    await work.getByRole('button', { name: '查看本次报价', exact: true }).scrollIntoViewIfNeeded();
    await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
    expect((await work.getByRole('button', { name: '查看本次报价', exact: true }).boundingBox())!.height).toBeGreaterThanOrEqual(44);
    await page.screenshot({ path: info.outputPath(`decision-input-${width}.png`), fullPage: true });
  }
  await work.getByRole('button', { name: '查看本次报价', exact: true }).click();
  await expect(work).toContainText('本次最多冻结'); expect(quotes).toBe(1); expect(posts).toBe(0);
  await work.getByRole('button', { name: '确认本次 12 积分并运行', exact: true }).click();
  await expect(work).toContainText('原运行');
  await expect.poll(() => posts).toBe(1);
  const originalId = original!.id;
  await expect(work).toContainText(originalId);
  finished = true;
  await page.reload();
  await page.getByRole('row').filter({ hasText: 'decision-model-preview' }).getByRole('button', { name: '百炼决策模型', exact: true }).click();
  await expect(work).toContainText('原始结构化答案');
  await expect(work).toContainText(`${originalId}-step-0001`);
  await expect(work).toContainText('0.75'); expect(posts).toBe(1);
  await page.screenshot({ path: info.outputPath('decision-result-320.png'), fullPage: true });
  await work.getByRole('button', { name: '读取原任务', exact: true }).click();
  expect(posts).toBe(1); expect(quotes).toBe(1);
  expect(setup.ledger.pageErrors).toEqual([]); expect(setup.ledger.unhandled).toEqual([]); expect(setup.ledger.writes).toEqual([]);
});

test('an undeployed decision route gives a clear boundary without generating', async ({ page }) => {
  const setup = await prepare(page, { developer: true, listedProject: true });
  const model = { id: 'decision-model-preview', name: '百炼决策模型', modality: 'decision', vendor: 'aliyun', summary: '', tags: 'decision', status: 1, ready: false, syncOfficial: 1, endpoints: ['decision.systemone'], patterns: ['decision-model-preview'], boundChannels: [], nameRule: 0, missing: false };
  await page.route('**/api/v1/developer/models', route => route.fulfill({ json: { desk: { vendors: [{ id: 'aliyun', name: '阿里云', count: 1 }], models: [model], missing: [] }, capabilities: [], official: [], missingMetadata: [] } }));
  await page.route('**/api/v1/runtime/decision-quotes', route => route.fulfill({ status: 404, json: { error: { code: 'NOT_FOUND', message: '接口未部署' } } }));
  await page.goto('/#developer/models'); await page.getByRole('row').filter({ hasText: 'decision-model-preview' }).getByRole('button', { name: '百炼决策模型', exact: true }).click();
  const work = page.getByRole('region', { name: '独立决策工作台', exact: true });
  await work.getByRole('combobox', { name: '所属工程', exact: true }).selectOption(ids.project);
  await work.getByRole('button', { name: '查看本次报价', exact: true }).click();
  await expect(work.getByRole('alert')).toContainText('当前服务尚未提供决策入口');
  await expect(work.getByRole('button', { name: /确认本次/ })).toHaveCount(0);
  expect(setup.ledger.writes).toEqual([]); expect(setup.ledger.pageErrors).toEqual([]);
});
