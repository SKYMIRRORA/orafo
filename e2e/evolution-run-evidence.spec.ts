import { mkdir, writeFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import { expect, test, type Locator, type Page } from '@playwright/test';
import { callsFor, card, chooseCount, frameImage, projectSnapshot, readMock, selectCard, setPrompt, signIn } from './helpers';

const base = fileURLToPath(new URL('../evidence/evolution-run-evidence-20261016/', import.meta.url));
const evidence = `${base}/browser-${Date.now()}`;
const results: Record<string, unknown>[] = [];
const statuses: { title: string; status: string | undefined }[] = [];

test.beforeAll(async () => { await mkdir(evidence, { recursive: true }); });
test.afterEach(async ({}, info) => { statuses.push({ title: info.title, status: info.status }); });
test.afterAll(async () => {
 const verification = {
  recordedAt: new Date().toISOString(), profile: 'test', provider: 'local mock on 8799',
  readOnlyResponseFixtures: false, sharedMockReset: false, sharedSamplesMutated: false,
  realProviderCalls: 0, evidence, statuses, passed: statuses.length === 2 && statuses.every(item => item.status === 'passed'), results,
 };
 await writeFile(`${evidence}/verification.json`, JSON.stringify(verification, null, 2));
 await writeFile(`${base}/verification.json`, JSON.stringify(verification, null, 2));
});

async function newImageProject(page: Page, marker: string) {
 await signIn(page);
 await page.getByRole('tab', { name: '图像', exact: true }).click();
 await expect(page.getByRole('button', { name: '张数', exact: true })).toContainText('张数 1');
 await page.getByLabel('你的创作想法', { exact: true }).fill(marker);
 await page.getByRole('button', { name: '开始创作', exact: true }).click();
 await page.getByRole('tab', { name: '工作流', exact: true }).click();
 await expect(page.locator('article.graph-shot').first()).toBeVisible();
 const projectId = await page.evaluate(() => location.hash.slice('#editor/'.length));
 const snapshot = await projectSnapshot(page, projectId);
 const entity = snapshot.entities.find((row: { type: string }) => row.type === 'design');
 expect(entity).toBeTruthy();
 await selectCard(page, entity.id);
 await chooseCount(page, 1);
 return { projectId, entityId: entity.id as string };
}

async function readRun(page: Page, runId: string) {
 const response = await page.request.get(`/api/v1/runtime/runs/${encodeURIComponent(runId)}`);
 expect(response.ok()).toBe(true);
 return response.json();
}

async function generateOne(page: Page, entityId: string) {
 const response = page.waitForResponse(response => {
  if (response.request().method() !== 'POST' || !/\/api\/v1\/runtime\/runs$/.test(new URL(response.url()).pathname)) return false;
  return response.request().postDataJSON()?.targetObjectId === entityId;
 });
 await card(page, entityId).getByRole('button', { name: '生成', exact: true }).click();
 const accepted = await response;
 expect(accepted.ok()).toBe(true);
 return accepted.json();
}

async function openSource(page: Page) {
 await page.getByRole('tab', { name: '项目素材', exact: true }).click();
 const library = page.getByRole('region', { name: '项目素材', exact: true });
 await library.getByRole('navigation', { name: '媒体类型' }).getByRole('button', { name: /^图片/ }).click();
 await library.locator('.workspace-asset-card').getByRole('button', { name: /^预览/ }).first().click();
 const preview = page.getByRole('dialog').filter({ has: page.getByRole('region', { name: '素材来源' }) });
 await expect(preview).toBeVisible();
 await preview.getByText('查看来源记录', { exact: true }).click();
 return preview;
}

async function captureBoth(page: Page, visible: Locator, name: string, focus: Locator) {
 await expect(visible).toBeVisible();
 await focus.scrollIntoViewIfNeeded();
 await expect(focus).toBeVisible();
 await page.screenshot({ path: `${evidence}/${name}-1440.png`, fullPage: false });
 await page.setViewportSize({ width: 390, height: 844 });
 await focus.scrollIntoViewIfNeeded();
 await expect(focus).toBeVisible();
 expect(await visible.evaluate(element => element.scrollWidth <= element.clientWidth + 1)).toBe(true);
 await page.screenshot({ path: `${evidence}/${name}-390.png`, fullPage: false });
}

test('普通慢出图保留旧目标候选，手改不被覆盖且目标版本可核对', async ({ page }) => {
 const marker = `[验收] 目标依据 ${Date.now()} [[slow]]`;
 const posts: string[] = [];
 page.on('request', request => {
  if (request.method() === 'POST' && /\/api\/v1\/runtime\/runs$/.test(new URL(request.url()).pathname)) posts.push(request.postDataJSON()?.modality ?? 'unknown');
 });
 const { projectId, entityId } = await newImageProject(page, marker);
 const before = await projectSnapshot(page, projectId);
 const initial = before.entities.find((row: { id: string }) => row.id === entityId);
 const accepted = await generateOne(page, entityId);
 expect(accepted.targetSnapshot).toEqual({ schemaVersion: 1, entityId, revision: initial.revision });
 await expect.poll(async () => callsFor(await readMock(), marker).length, { timeout: 20_000 }).toBe(1);
 const manual = '手改保留内容。只调整这张卡的文字，不覆盖或自动采用画面。';
 await setPrompt(page, entityId, manual);
 await expect.poll(async () => (await projectSnapshot(page, projectId)).entities.find((row: { id: string }) => row.id === entityId)?.content, { timeout: 15_000 }).toBe(manual);
 const duringEdit = await readRun(page, accepted.id);
 expect(['queued', 'running']).toContain(duringEdit.state);
 await expect(card(page, entityId).locator('.node-candidate')).toHaveCount(1, { timeout: 45_000 });
 await expect(card(page, entityId).locator('.node-candidate-tags')).toContainText('目标已更新');
 await expect(page.getByLabel('提示词', { exact: true })).toHaveValue(manual);
 const after = await projectSnapshot(page, projectId);
 const current = after.entities.find((row: { id: string }) => row.id === entityId);
 const takes = after.takes.filter((row: { entityId: string }) => row.entityId === entityId);
 expect(takes).toHaveLength(1);
 expect(takes[0].selected).toBe(false);
 expect(takes[0].provenance.targetSnapshot).toEqual(accepted.targetSnapshot);
 expect(current.revision).toBeGreaterThan(accepted.targetSnapshot.revision);
 expect(current.content).toBe(manual);
 await page.screenshot({ path: `${evidence}/target-candidate-1440.png`, fullPage: false });

 await page.reload();
 await selectCard(page, entityId);
 await expect(card(page, entityId).locator('.node-candidate')).toHaveCount(1);
 await expect(card(page, entityId).locator('.node-candidate-tags')).toContainText('目标已更新');
 const preview = await openSource(page);
 await expect(preview).toContainText('目标对象已更新');
 const source = preview.locator('.workspace-asset-source-record');
 await expect(source).toContainText(`${entityId} · 第 ${accepted.targetSnapshot.revision} 版`);
 await expect(source).toContainText(takes[0].provenance.providerModel);
 await expect(source).toContainText(takes[0].provenance.providerAdapter);
 await captureBoth(page, preview, 'target-source', source.getByText(takes[0].provenance.providerModel, { exact: true }));

 // Even an older candidate remains adoptable; explicit adoption changes the
 // picture only and must not restore the old description or submit a model.
 await page.setViewportSize({ width: 1440, height: 900 });
 await preview.getByRole('button', { name: 'Close', exact: true }).click();
 await page.getByRole('tab', { name: '工作流', exact: true }).click();
 await selectCard(page, entityId);
 await card(page, entityId).getByRole('button', { name: '查看候选', exact: true }).click();
 const candidate = page.getByRole('dialog', { name: '候选', exact: true });
 await expect(candidate).toContainText('目标已更新');
 await candidate.getByRole('button', { name: '采用', exact: true }).click();
 await expect.poll(async () => (await projectSnapshot(page, projectId)).takes.find((row: { id: string }) => row.id === takes[0].id)?.selected).toBe(true);
 expect((await projectSnapshot(page, projectId)).entities.find((row: { id: string }) => row.id === entityId)?.content).toBe(manual);
 await candidate.getByRole('button', { name: 'Close', exact: true }).click();
 await expect(frameImage(page, entityId)).toHaveCount(1);
 expect(callsFor(await readMock(), marker)).toHaveLength(1);
 expect(posts).toEqual(['image']);
 results.push({ case: 'target-update', projectId, entityId, runId: accepted.id, targetSnapshot: accepted.targetSnapshot, currentRevision: current.revision, takeId: takes[0].id, stateDuringManualSave: duringEdit.state, descriptionPreserved: true, resultRetainedAndExplicitlyAdopted: true, mockCalls: 1, runtimePosts: posts });
});

test('普通失败出图展示实际尝试摘要，查看和刷新不再发送模型', async ({ page }) => {
 const marker = `[验收] 失败依据 ${Date.now()} [[fail]]`;
 const posts: string[] = [];
 page.on('request', request => {
  if (request.method() === 'POST' && /\/api\/v1\/runtime\/runs$/.test(new URL(request.url()).pathname)) posts.push(request.postDataJSON()?.modality ?? 'unknown');
 });
 const { projectId, entityId } = await newImageProject(page, marker);
 const accepted = await generateOne(page, entityId);
 await expect.poll(async () => (await readRun(page, accepted.id)).state, { timeout: 45_000 }).toBe('failed');
 const failed = await readRun(page, accepted.id);
 expect(failed.result.execution).toMatchObject({ schemaVersion: 1, modality: 'image', providerModel: 'image-01', providerAdapter: 'minimax-image-generation-json-v1', dispatchState: 'attempted' });
 expect(failed.result.execution.operationId).toBeTruthy();
 expect(failed.targetSnapshot.entityId).toBe(entityId);
 expect((await projectSnapshot(page, projectId)).takes.filter((row: { entityId: string }) => row.entityId === entityId)).toEqual([]);

 await expect(page.locator('.canvas-progress-pill')).toContainText('1 个失败');
 // The count is in the top pill; the drawer's failed group is labelled 失败.
 await page.locator('.canvas-progress-pill').click();
 let drawer = page.locator('.progress-drawer');
 await drawer.getByText('查看失败调用记录', { exact: true }).click();
 const record = drawer.locator('details').filter({ has: page.getByText('查看失败调用记录', { exact: true }) });
 await expect(record).toContainText('尝试发送');
 await expect(record).toContainText(failed.result.execution.providerModel);
 await expect(record).toContainText(failed.result.execution.providerAdapter);
 await expect(record).toContainText(failed.result.execution.operationId);
 await expect(record).toContainText(`${entityId} · 第 ${failed.targetSnapshot.revision} 版`);
 if (failed.result.providerRequestId) await expect(record).toContainText(failed.result.providerRequestId);
 else await expect(record.locator('dt').filter({ hasText: '供应商请求' }).locator('+ dd')).toHaveText('未记录');
 for (const incorrect of ['已送达', '已计费', '已成功']) await expect(record).not.toContainText(incorrect);
 await captureBoth(page, drawer, 'failure-source', record.getByText(failed.result.execution.providerModel, { exact: true }));

 await page.setViewportSize({ width: 1440, height: 900 });
 await page.reload();
 await expect(page.locator('.canvas-progress-pill')).toContainText('1 个失败');
 await page.locator('.canvas-progress-pill').click();
 drawer = page.locator('.progress-drawer');
 await drawer.getByText('查看失败调用记录', { exact: true }).click();
 await expect(drawer).toContainText(failed.result.execution.providerModel);
 await expect(drawer).toContainText(failed.result.execution.operationId);
 expect(callsFor(await readMock(), marker)).toHaveLength(1);
 expect(posts).toEqual(['image']);
 results.push({ case: 'failed-attempt', projectId, entityId, runId: accepted.id, state: failed.state, targetSnapshot: failed.targetSnapshot, execution: failed.result.execution, providerRequestId: failed.result.providerRequestId ?? null, candidateCount: 0, noRetryOnRead: true, mockCalls: 1, runtimePosts: posts });
});
