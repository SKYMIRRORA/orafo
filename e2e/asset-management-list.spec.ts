import { expect, test, type Page } from '@playwright/test';
import { prepare, recordLedger } from './help-test-fixtures';
import { initialOrganizationRules, type OrganizationPreview } from '../web/lib/orafo/asset-management';

async function largeLibrary(page: Page) {
 const f = await prepare(page, { listedProject: true, mutateSnapshot(snapshot) {
  snapshot.assets = Array.from({ length: 2101 }, (_, i) => ({ id: `77777777-7777-4777-8777-${String(i + 1).padStart(12, '0')}`, projectId: snapshot.project.id, workspaceId: snapshot.project.workspaceId, mimeType: 'text/plain', name: `原件${String(i + 1).padStart(4, '0')}.txt` }));
 } });
 const base = `/api/v1/projects/${f.snapshot.project.id}`;
 const previews: { branchId: string; assetIds: string[]; rules: typeof initialOrganizationRules }[] = [];
 await page.route(`**${base}/asset-metadata`, route => route.request().method() === 'GET' ? route.fulfill({ json: { items: [] } }) : route.fallback());
 await page.route(`**${base}/asset-organization/batches`, route => route.request().method() === 'GET' ? route.fulfill({ json: { items: [], nextCursor: '' } }) : route.fallback());
 await page.route('**/api/v1/assets/trash?limit=50&cursor=', route => route.request().method() === 'GET' ? route.fulfill({ json: { items: [], nextCursor: '', workspaceId: f.session.workspace.id, retainsOriginals: true, releasesQuota: false } }) : route.fallback());
 await page.route(`**${base}/asset-organization/preview`, async route => {
  if (route.request().method() !== 'POST') return route.fallback();
  const body = route.request().postDataJSON() as typeof previews[number];
  previews.push(body);
  const preview: OrganizationPreview = { ...body, digest: 'e'.repeat(64), expectedRevisions: { metadata: 0 }, changedCount: body.assetIds.length, noChange: false, warnings: [], items: body.assetIds.map(id => {
   const file = f.snapshot.assets.find(asset => asset.id === id)!;
   return { assetId: id, originalName: file.name!, before: { displayName: file.name!, tags: [], purpose: '' }, after: { displayName: '整理' + file.name, tags: [], purpose: '' }, changedFields: ['displayName'] };
  }) };
  return route.fulfill({ json: preview });
 });
 await page.evaluate(() => { location.hash = '#asset-management'; });
 await expect(page.getByRole('region', { name: '资产管理', exact: true })).toBeVisible();
 await expect(page.locator('.asset-management-row')).toHaveCount(50);
 return { ...f, previews };
}

test.afterEach(recordLedger);

for (const width of [1280, 390, 320]) test(`large original library keeps explicit cross-page selection and frozen preview at ${width}`, async ({ page }, info) => {
 await page.setViewportSize({ width, height: 900 });
 const f = await largeLibrary(page);
 const selectPage = page.getByRole('checkbox', { name: '选择本页原件', exact: true });
 await expect(selectPage).toBeEnabled(); await selectPage.check();
 await expect(page.locator('#asset-organization-selection')).toContainText('已选择 50 份');
 await page.getByRole('button', { name: '下一页原件', exact: true }).click();
 await page.getByRole('checkbox', { name: '选择 原件0051.txt', exact: true }).check();
 const search = page.getByRole('searchbox', { name: '查找原件名称', exact: true });
 await search.fill('原件2101');
 await expect(page.locator('.asset-management-row')).toHaveCount(1);
 await expect(page.locator('#asset-organization-selection')).toContainText('51 份不在当前搜索结果中');
 await selectPage.check();
 await search.fill('完全不存在的原件');
 await expect(page.getByRole('heading', { name: '没有匹配的原件', exact: true })).toBeVisible();
 await expect(page.locator('#asset-organization-selection')).toContainText('已选择 52 份');
 await page.getByRole('button', { name: '清除原件搜索', exact: true }).click();
 await page.getByRole('combobox', { name: '原件排序', exact: true }).selectOption('name-desc');
 await expect(page.locator('.asset-management-row').first()).toContainText('原件2101.txt');
 await expect(page.locator('.asset-management-row')).toHaveCount(50);
 await expect(page.locator('#asset-organization-selection')).toContainText('每批最多 2000 份');
 expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
 await page.screenshot({ path: info.outputPath(`large-originals-${width}.png`) });
 await page.getByLabel('显示名称', { exact: true }).selectOption('prefix');
 await page.getByRole('textbox', { name: '名称文字', exact: true }).fill('整理');
 await page.getByRole('button', { name: '预览整理', exact: true }).click();
 await expect(page.getByRole('dialog', { name: '核对整理差异', exact: true })).toBeVisible();
 expect(f.previews).toHaveLength(1);
 expect(f.previews[0].branchId).toBe(f.snapshot.project.branchId);
 expect(f.previews[0].assetIds).toEqual([...f.snapshot.assets.slice(0, 51).map(asset => asset.id), f.snapshot.assets[2100].id]);
 expect(f.previews[0].rules.name).toEqual({ mode: 'prefix', text: '整理', start: 1, digits: 3 });
 expect(f.ledger.writes).toEqual([]); // The one explicitly intercepted preview above does not execute a command.
 expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
 expect(f.ledger.popups).toBe(0); expect(f.ledger.externalNavigation).toEqual([]);
});

test('page selections stop at the unchanged2000 batch boundary and can release one item', async ({ page }) => {
 const f = await largeLibrary(page);
 const selectPage = page.getByRole('checkbox', { name: '选择本页原件', exact: true });
 const next = page.getByRole('button', { name: '下一页原件', exact: true });
 for (let i = 0; i < 40; i++) { await selectPage.check(); await next.click(); }
 await expect(page.locator('#asset-organization-selection')).toContainText('已选择 2000 份');
 await expect(selectPage).toBeDisabled();
 await expect(page.getByRole('checkbox', { name: '选择 原件2001.txt', exact: true })).toBeDisabled();
 await page.getByRole('searchbox', { name: '查找原件名称', exact: true }).fill('原件0001');
 await page.getByRole('checkbox', { name: '选择 原件0001.txt', exact: true }).uncheck();
 await page.getByRole('searchbox', { name: '查找原件名称', exact: true }).fill('原件2101');
 await page.getByRole('checkbox', { name: '选择 原件2101.txt', exact: true }).check();
 await expect(page.locator('#asset-organization-selection')).toContainText('已选择 2000 份');
 expect(f.previews).toEqual([]); expect(f.ledger.writes).toEqual([]); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});
