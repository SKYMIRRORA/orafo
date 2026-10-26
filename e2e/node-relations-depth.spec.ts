import { mkdir, writeFile } from 'node:fs/promises';
import { resolve } from 'node:path';
import { expect, test, type Page } from '@playwright/test';
import { ids, prepare } from './help-test-fixtures';
import type { Snapshot } from '../web/lib/orafo/types';

const evidence = resolve(process.env.ORAFO_NODE_RELATIONS_EVIDENCE ?? '.local/node-relations-depth2/app');
const dialog = (page: Page) => page.getByRole('dialog', { name: '节点关系', exact: true });
const draftText = '两跳查看后继续创作：这份尚未发送的要求与编辑位置都保留。';
const names = ['起点角色甲', '中间节点乙的很长原始名称ABCDEFGHIJKLMNOPQRSTUVWXYZ', '二跳末端丙的很长原始名称ABCDEFGHIJKLMNOPQRSTUVWXYZ', '第三跳不纳入丁'];
const entityIds = [ids.char1, ids.shot1, ids.shot2, ids.shot3];
const edgeId = (n: number) => `d2820000-0000-4000-8000-${String(n).padStart(12, '0')}`;
const edge = (n: number, from: number, to: number) => ({ id: edgeId(n), sourceId: entityIds[from], targetId: entityIds[to], type: 'reference', revision: 1 });

function graph(snapshot: Snapshot) {
  snapshot.assets = []; snapshot.takes = []; snapshot.referenceBindings = []; snapshot.clips = [];
  snapshot.entities.forEach(row => { const index = entityIds.indexOf(row.id); if (index !== -1) row.title = names[index]; });
  snapshot.relations = [edge(1, 0, 1), edge(2, 2, 1), edge(3, 2, 3)];
}
async function open(page: Page, title = names[0]) {
  await page.getByRole('tab', { name: '工作流', exact: true }).click();
  await page.keyboard.press('Control+f');
  const finder = page.getByRole('dialog', { name: '查找画布节点', exact: true });
  await expect(finder).toBeVisible();
  await finder.getByRole('textbox', { name: '节点名称或描述', exact: true }).fill(title);
  await finder.getByRole('option').first().click();
  const trigger = page.locator('[data-node-relations-trigger]:visible');
  await trigger.focus(); await page.keyboard.press('Enter');
  await expect(dialog(page)).toBeVisible();
  await expect(dialog(page).getByRole('button', { name: '关闭节点关系', exact: true })).toBeFocused();
  return trigger;
}
async function depthTwo(page: Page) {
  const toggle = dialog(page).getByRole('button', { name: '查看两跳', exact: true });
  await expect(toggle).toBeEnabled(); await toggle.focus(); await page.keyboard.press('Space');
  await expect(toggle).toHaveAttribute('aria-pressed', 'true');
  return toggle;
}
async function frames(page: Page) { await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)))); }
function clean(ledger: Awaited<ReturnType<typeof prepare>>['ledger']) {
  expect(ledger.writes).toEqual([]); expect(ledger.unhandled).toEqual([]); expect(ledger.pageErrors).toEqual([]);
  expect(ledger.externalNavigation).toEqual([]); expect(ledger.popups).toBe(0);
}
async function receipt(name: string, value: unknown) { await mkdir(evidence, { recursive: true }); await writeFile(`${evidence}/${name}.json`, JSON.stringify(value, null, 2)); }

for (const width of [1280, 390, 320]) test(`explicit two-hop uses real directed records, RAM only and preserves input at ${width}px`, async ({ page }) => {
  await page.setViewportSize({ width, height: 840 });
  const f = await prepare(page, { project: true, savedDraft: draftText, mutateSnapshot: graph });
  const before = JSON.stringify(f.snapshot);
  const trigger = await open(page), panel = dialog(page);
  const input = page.getByRole('textbox', { name: '给创作助手的要求', exact: true });
  await expect(input).toHaveValue(draftText);
  const handle = await input.elementHandle();
  await input.evaluate(element => (element as HTMLTextAreaElement).setSelectionRange(2, 9));
  await expect(panel.getByRole('button', { name: '仅一跳', exact: true })).toHaveAttribute('aria-pressed', 'true');
  await expect(panel.locator('.node-relation-row')).toHaveCount(1);
  await expect(panel).not.toContainText(names[2]);
  const reads = [...f.ledger.reads];
  const toggle = await depthTwo(page);
  await expect(panel.locator('.node-relation-row')).toHaveCount(2);
  await expect(panel).toContainText('本次纳入 3 个可读对象、2 条记录');
  await expect(panel).not.toContainText(names[3]);
  const row = panel.locator('[data-relation-hop="2"]');
  await expect(row).toContainText(`第2跳 · 经${names[1]}`);
  await row.locator('.node-relation-expand').click();
  const steps = row.locator('.node-relation-witness li');
  await expect(steps).toHaveCount(2);
  await expect(steps.nth(0).locator('.node-relation-endpoint').nth(0)).toContainText(names[0]);
  await expect(steps.nth(0).locator('.node-relation-endpoint').nth(1)).toContainText(names[1]);
  await expect(steps.nth(1).locator('.node-relation-endpoint').nth(0)).toContainText(names[2]);
  await expect(steps.nth(1).locator('.node-relation-endpoint').nth(1)).toContainText(names[1]);
  await expect(steps.nth(0).locator('code')).toHaveText(`relation:${edgeId(1)}`);
  await expect(steps.nth(1).locator('code')).toHaveText(`relation:${edgeId(2)}`);
  await expect(row).toContainText('不表示起点与末端直接关联');
  await frames(page); expect(f.ledger.reads).toEqual(reads);
  await row.getByRole('button', { name: '定位来源', exact: true }).click();
  await expect(panel).toBeVisible();
  expect(await handle!.evaluate(element => element.isConnected && (element as HTMLTextAreaElement).value === '两跳查看后继续创作：这份尚未发送的要求与编辑位置都保留。' && (element as HTMLTextAreaElement).selectionStart === 2 && (element as HTMLTextAreaElement).selectionEnd === 9)).toBe(true);
  await toggle.scrollIntoViewIfNeeded();
  const geometry = await panel.evaluate(element => {
    const rect = element.getBoundingClientRect(), body = element.querySelector('.node-relations-body')!;
    return { x: rect.x, right: rect.right, y: rect.y, bottom: rect.bottom, overflow: element.scrollWidth - element.clientWidth, bodyOverflow: body.scrollWidth - body.clientWidth, documentOverflow: document.documentElement.scrollWidth - innerWidth, buttons: [...element.querySelectorAll<HTMLElement>('.node-relations-depth button')].map(button => button.getBoundingClientRect().height) };
  });
  expect(geometry.x).toBeGreaterThanOrEqual(0); expect(geometry.right).toBeLessThanOrEqual(width + 1);
  expect(geometry.y).toBeGreaterThanOrEqual(0); expect(geometry.bottom).toBeLessThanOrEqual(841);
  expect(geometry.overflow).toBeLessThanOrEqual(1); expect(geometry.bodyOverflow).toBeLessThanOrEqual(1); expect(geometry.documentOverflow).toBeLessThanOrEqual(1);
  if (width < 800) geometry.buttons.forEach(height => expect(height).toBeGreaterThanOrEqual(44));
  await panel.locator('.node-relations-body').evaluate(element => { element.scrollTop = 0; });
  await mkdir(evidence, { recursive: true }); await page.screenshot({ path: `${evidence}/two-hop-${width}.png` });
  await row.locator('.node-relation-witness h4').scrollIntoViewIfNeeded();
  await page.screenshot({ path: `${evidence}/two-hop-witness-${width}.png` });
  await panel.getByRole('button', { name: '仅一跳', exact: true }).focus(); await page.keyboard.press('Enter');
  await expect(panel.locator('.node-relation-row')).toHaveCount(1); await expect(panel).not.toContainText(names[2]);
  await page.keyboard.press('Escape'); await expect(panel).toHaveCount(0); await expect(trigger).toBeFocused();
  await trigger.click(); await expect(panel.getByRole('button', { name: '仅一跳', exact: true })).toHaveAttribute('aria-pressed', 'true');
  await expect(panel.locator('.node-relation-row')).toHaveCount(1);
  expect(JSON.stringify(f.snapshot)).toBe(before); clean(f.ledger);
  await receipt(`two-hop-${width}`, { geometry, inputPreserved: true, depthSwitchAddedReads: false, ...f.ledger });
});

test('two-hop caps at 200 original records and keeps the admitted 50-row continuation honest', async ({ page }) => {
  const f = await prepare(page, { project: true, savedDraft: draftText, mutateSnapshot(snapshot) { graph(snapshot); snapshot.relations = [edge(1, 0, 1), ...Array.from({ length: 230 }, (_, n) => edge(100 + n, 2, 1))]; } });
  const original = JSON.stringify(f.snapshot); await open(page); await depthTwo(page);
  const panel = dialog(page); await expect(panel).toContainText('本次纳入 3 个可读对象、200 条记录');
  await expect(panel).toContainText('仍有本快照内记录未纳入'); await expect(panel).toContainText('不是完整路径或影响分析');
  for (const count of [50, 100, 150, 200]) {
    await expect(panel.locator('.node-relation-row')).toHaveCount(count);
    await expect(panel).toContainText(`已显示 ${count} / 200 条本次纳入记录`);
    if (count < 200) await panel.getByRole('button', { name: '加载更多关系', exact: true }).click();
  }
  await expect(panel.getByRole('button', { name: '加载更多关系', exact: true })).toHaveCount(0);
  await panel.getByRole('button', { name: '仅一跳', exact: true }).click(); await expect(panel.locator('.node-relation-row')).toHaveCount(1);
  expect(JSON.stringify(f.snapshot)).toBe(original); clean(f.ledger); await receipt('record-cap', f.ledger);
});

test('an isolated node stays empty in explicit depth two without suggesting a full project search', async ({ page }) => {
  const f = await prepare(page, { project: true, savedDraft: draftText, mutateSnapshot(snapshot) { graph(snapshot); snapshot.relations = []; } });
  await open(page); const reads = [...f.ledger.reads]; await depthTwo(page);
  await expect(dialog(page)).toContainText('本次纳入 1 个可读对象、0 条记录');
  await expect(dialog(page)).toContainText('尚无已记录的联系'); await expect(dialog(page).locator('.node-relation-row')).toHaveCount(0);
  await frames(page); expect(f.ledger.reads).toEqual(reads); clean(f.ledger); await receipt('isolated', f.ledger);
});

test('refresh denial clears both depths, witnesses and related highlights', async ({ page }) => {
  const f = await prepare(page, { project: true, savedDraft: draftText, mutateSnapshot: graph });
  await open(page); await depthTwo(page); await expect(dialog(page).locator('[data-relation-hop="2"]')).toHaveCount(1);
  await page.route(`**/api/v1/projects/${ids.project}`, route => route.fulfill({ status: 403, json: { code: 'forbidden', message: 'not authorized' } }));
  await dialog(page).getByRole('button', { name: '刷新记录', exact: true }).click();
  await expect(dialog(page).getByRole('alert')).toContainText('关系暂时没有读出来');
  await expect(dialog(page).locator('.node-relation-row, .node-relation-witness')).toHaveCount(0);
  await expect(dialog(page)).not.toContainText(names[1]); await expect(dialog(page)).not.toContainText(names[2]);
  await expect(dialog(page).getByRole('button', { name: '查看两跳', exact: true })).toBeDisabled();
  await expect(page.locator('[data-relation-related=true]')).toHaveCount(0);
  clean(f.ledger); await receipt('refresh-denied', f.ledger);
});

test('a late refreshed two-hop snapshot cannot restore a closed view', async ({ page }) => {
  const f = await prepare(page, { project: true, savedDraft: draftText, mutateSnapshot: graph });
  await open(page); await depthTwo(page);
  const delayed = f.delayNextSnapshot(); await dialog(page).getByRole('button', { name: '刷新记录', exact: true }).click(); await delayed.started;
  await page.getByRole('tab', { name: '故事板', exact: true }).click(); await expect(dialog(page)).toHaveCount(0);
  delayed.release(); await delayed.completed; await frames(page);
  await expect(page.locator('[data-relation-related=true]')).toHaveCount(0);
  await expect(page.getByRole('textbox', { name: '给创作助手的要求', exact: true })).toHaveValue(draftText);
  clean(f.ledger); await receipt('late-closed', f.ledger);
});

test('a different origin starts at one hop and does not inherit the previous path or depth', async ({ page }) => {
  const f = await prepare(page, { project: true, savedDraft: draftText, mutateSnapshot: graph });
  await open(page); await depthTwo(page); await page.keyboard.press('Escape');
  await open(page, names[2]);
  await expect(dialog(page).getByRole('button', { name: '仅一跳', exact: true })).toHaveAttribute('aria-pressed', 'true');
  await expect(dialog(page).locator('.node-relation-row')).toHaveCount(2);
  await expect(dialog(page).locator('[data-relation-hop="2"], .node-relation-witness')).toHaveCount(0);
  await expect(dialog(page)).not.toContainText(names[0]);
  await expect(page.getByRole('textbox', { name: '给创作助手的要求', exact: true })).toHaveValue(draftText);
  clean(f.ledger); await receipt('new-origin', f.ledger);
});

test('an account change fences a late two-hop read and a fresh account opens at one hop', async ({ page }) => {
  const f = await prepare(page, { project: true, savedDraft: draftText, mutateSnapshot: graph });
  await open(page); await depthTwo(page);
  const delayed = f.delayNextSnapshot(); await dialog(page).getByRole('button', { name: '刷新记录', exact: true }).click(); await delayed.started;
  f.setSession({ ...f.session, csrfToken: 'relations-B', user: { ...f.session.user, id: 'fa417fb5-0d37-482d-851f-991adbf98512', name: '另一个账号B' } });
  await page.evaluate(() => window.dispatchEvent(new StorageEvent('storage', { key: 'orafo:session-change:v1', newValue: JSON.stringify({ version: 1, source: 'relations-account-switch', nonce: crypto.randomUUID() }) })));
  await expect(dialog(page)).toHaveCount(0);
  delayed.release(); await delayed.completed; await frames(page);
  await expect(dialog(page)).toHaveCount(0); await expect(page.locator('[data-relation-related=true]')).toHaveCount(0);
  await open(page);
  await expect(dialog(page).getByRole('button', { name: '仅一跳', exact: true })).toHaveAttribute('aria-pressed', 'true');
  await expect(dialog(page).locator('.node-relation-row')).toHaveCount(1);
  await expect(dialog(page).locator('[data-relation-hop="2"], .node-relation-witness')).toHaveCount(0);
  clean(f.ledger); await receipt('account-late', f.ledger);
});
