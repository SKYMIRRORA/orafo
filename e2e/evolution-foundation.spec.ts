import { mkdir } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import { expect, test, type Page } from '@playwright/test';
import { signIn, solidPng } from './helpers';

const evidence = fileURLToPath(new URL(`../evidence/evolution-foundation-20261016/browser-${Date.now()}/`, import.meta.url));
const usage = {
 caps: { images: 80 }, used: { images: 3, videoSeconds: 0, speechSeconds: 0, textTokens: 120 }, project: null,
 measurements: {
  images: { unit: 'image', countingPolicy: 'pre_dispatch_reservation', certainty: 'reserved' },
  videoSeconds: { unit: 'second', countingPolicy: 'not_collected', certainty: 'unknown' },
  speechSeconds: { unit: 'second', countingPolicy: 'not_collected', certainty: 'unknown' },
  textTokens: { unit: 'token', countingPolicy: 'provider_reported_only', certainty: 'reported' },
 },
};

async function settings(page: Page) {
 await signIn(page);
 await page.goto('/#projects');
 await expect(page.locator('.dashboard')).toBeVisible();
 await page.getByRole('button', { name: '设置', exact: true }).click();
 return page.getByRole('dialog').filter({ has: page.getByRole('heading', { name: '测试工作室' }) });
}

test('设置区分额度预记、报告用量与未采集，手机仍可阅读', async ({ page }) => {
 const generated: string[] = [];
 page.on('request', request => { if (request.method() === 'POST' && /\/runtime\/runs$/.test(new URL(request.url()).pathname)) generated.push(request.url()); });
 // Read-only response fixture for rendering. Real usage policies and access are
 // separately exercised against the Go handler and isolated PostgreSQL.
 await page.route('**/api/v1/runtime/usage*', route => route.fulfill({ json: usage }));
 const dialog = await settings(page);
 await expect(dialog).toContainText('开发期图片额度记录：3 / 80 张');
 await expect(dialog).toContainText('可能包含未实际发出的项目');
 await expect(dialog).toContainText('视频：暂未采集');
 await expect(dialog).toContainText('配音：暂未采集');
 await expect(dialog).toContainText('120 tokens（仅供应商已报告）');
 await expect(dialog).not.toContainText('已出图');
 await mkdir(evidence, { recursive: true });
 await page.screenshot({ path: `${evidence}/settings-desktop.png`, fullPage: false });
 await page.setViewportSize({ width: 390, height: 844 });
 await dialog.getByText('开发期图片额度记录：3 / 80 张').scrollIntoViewIfNeeded();
 await expect(dialog.getByText('开发期图片额度记录：3 / 80 张')).toBeVisible();
 await page.screenshot({ path: `${evidence}/settings-mobile.png`, fullPage: false });
 expect(generated).toEqual([]);
});

test('旧服务未返回统计口径时，不把零显示为真实音视频用量', async ({ page }) => {
 const { measurements: _measurements, ...legacy } = usage;
 await page.route('**/api/v1/runtime/usage*', route => route.fulfill({ json: legacy }));
 const dialog = await settings(page);
 await expect(dialog).toContainText('统计口径未提供');
 await expect(dialog).not.toContainText('视频 0 秒');
 await expect(dialog).not.toContainText('120 tokens');
});

test('素材来源缺失保持未知，已有历史模型记录按版本显示且刷新保留', async ({ page }) => {
 const generated: string[] = [];
 page.on('request', request => { if (request.method() === 'POST' && /\/runtime\/runs$/.test(new URL(request.url()).pathname)) generated.push(request.url()); });
 await signIn(page);
 const created = await page.evaluate(async ({ name, png }) => {
  const session = await (await fetch('/api/v1/auth/session')).json();
  const response = await fetch('/api/v1/projects', { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': session.csrfToken, 'Idempotency-Key': crypto.randomUUID() }, body: JSON.stringify({ name, kind: 'blank', description: '本地合成素材来源检查' }) });
  if (!response.ok) throw new Error(`project ${response.status}`);
  const project = await response.json();
  const form = new FormData();
  form.append('branchId', project.branchId);
  form.append('file', new Blob([Uint8Array.from(atob(png), value => value.charCodeAt(0))], { type: 'image/png' }), 'evolution-source.png');
  const uploaded = await fetch(`/api/v1/projects/${project.id}/assets`, { method: 'POST', headers: { 'X-CSRF-Token': session.csrfToken, 'Idempotency-Key': crypto.randomUUID() }, body: form });
  if (!uploaded.ok) throw new Error(`upload ${uploaded.status}`);
  return { projectId: project.id as string, assetId: (await uploaded.json()).asset.id as string };
 }, { name: `[验收] 进化基础来源 ${Date.now()}`, png: solidPng(64, 40).toString('base64') });

 let recorded = false;
 // Only the read projection of this newly created project's one asset is
 // varied. The actual uploaded file, commands and source database remain real.
 await page.route(`**/api/v1/projects/${created.projectId}`, async route => {
  if (route.request().method() !== 'GET') return route.fallback();
  const response = await route.fetch();
  const snapshot = await response.json();
  const provenance = recorded ? { runId: 'fixture-historical-run', providerModel: 'fixture-original-model', providerAdapter: 'fixture-image-v1', providerRequestId: 'fixture-original-receipt' } : {};
  for (const take of snapshot.takes ?? []) if (take.assetId === created.assetId) take.provenance = provenance;
  for (const asset of snapshot.assets ?? []) if (asset.id === created.assetId) asset.metadata = { ...asset.metadata, provenance };
  await route.fulfill({ response, json: snapshot });
 });

 const openAsset = async () => {
  await page.getByRole('tab', { name: '项目素材', exact: true }).click();
  const library = page.getByRole('region', { name: '项目素材' });
  await library.getByRole('navigation', { name: '媒体类型' }).getByRole('button', { name: /^图片/ }).click();
  await library.locator('.workspace-asset-card').getByRole('button', { name: /^预览/ }).first().click();
  const preview = page.getByRole('dialog').filter({ has: page.getByRole('region', { name: '素材来源' }) });
  await expect(preview).toBeVisible();
  await preview.getByText('查看来源记录', { exact: true }).click();
  return preview;
 };

 await page.goto(`/#editor/${created.projectId}`);
 const unknown = await openAsset();
 await expect(unknown.locator('.workspace-asset-source-summary')).toContainText('来源未记录');
 await expect(unknown).not.toContainText('fixture-original-model');
 recorded = true;
 await page.reload();
 const historical = await openAsset();
 await expect(historical.locator('.workspace-asset-source-summary')).toContainText('生成结果');
 await expect(historical).toContainText('fixture-original-model');
 await expect(historical).toContainText('fixture-image-v1');
 await expect(historical).toContainText('fixture-original-receipt');
 await mkdir(evidence, { recursive: true });
 await page.screenshot({ path: `${evidence}/source-desktop.png`, fullPage: true });
 await page.setViewportSize({ width: 390, height: 844 });
 await historical.getByText('fixture-original-model', { exact: true }).scrollIntoViewIfNeeded();
 await page.screenshot({ path: `${evidence}/source-mobile.png`, fullPage: true });
 expect(generated).toEqual([]);
});
