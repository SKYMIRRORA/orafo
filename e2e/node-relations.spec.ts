import { mkdir, writeFile } from 'node:fs/promises';
import { resolve } from 'node:path';
import { expect, test } from '@playwright/test';
import { ids, prepare } from './help-test-fixtures';

// The real app and components run against in-browser GET fixtures. No API,
// model, adoption, layout-save or unknown-operation retry is started here.
const evidence = resolve(process.env.ORAFO_RELATIONS_EVIDENCE ?? '.local/node-relations-ui');
const panel = (page: import('@playwright/test').Page) => page.getByRole('dialog', { name: '节点关系', exact: true });
const savedDraft = '关系查看结束后继续这段尚未发送的创作要求。';
test.setTimeout(45_000);

for (const width of [1280, 390, 320]) test(`node relations remain readable, read only and dismissible at ${width}px`, async ({ page }) => {
  await page.setViewportSize({ width, height: 840 });
  const { snapshot, ledger } = await prepare(page, { project: true, savedDraft });
  snapshot.entities.find(row => row.id === ids.char1)!.title = '引路师姐的固定角色母版与很长的版本说明ABCDEFGHIJKLMNOPQRSTUVWXYZ';
  snapshot.relations = Array.from({ length: 63 }, (_, n) => ({ id: `50000000-0000-4000-8000-${String(n).padStart(12, '0')}`, sourceId: ids.char1, targetId: ids.shot2, type: 'character_in_shot', revision: 1 }));
  const original = JSON.stringify(snapshot);
  const input = page.getByRole('textbox', { name: '给创作助手的要求', exact: true });
  await expect(input).toHaveValue(savedDraft);
  const draft = await input.elementHandle();
  await page.getByRole('tab', { name: '工作流', exact: true }).click();
  const trigger = page.locator('[data-node-relations-trigger]:visible');
  await trigger.focus(); await page.keyboard.press('Enter');
  await expect(panel(page)).toBeVisible();
  await expect(panel(page).getByRole('button', { name: '关闭节点关系', exact: true })).toBeFocused();
  await expect(panel(page)).toContainText('已显示 50 / 63 条已读取记录');
  const first = panel(page).locator('.node-relation-expand').first();
  await first.click(); await expect(first).toHaveAttribute('aria-expanded', 'true');
  await expect(panel(page)).toContainText('结构关系记录');
  await panel(page).getByRole('button', { name: '定位来源', exact: true }).click();
  await expect(panel(page)).toBeVisible();
  await panel(page).getByRole('button', { name: '加载更多关系', exact: true }).click();
  await expect(panel(page)).toContainText('已显示 63 / 63 条已读取记录');
  await first.scrollIntoViewIfNeeded();
  const geometry = await panel(page).evaluate(element => {
    const box = element.getBoundingClientRect();
    return { x: box.x, right: box.right, y: box.y, bottom: box.bottom, width: box.width, scrollWidth: element.scrollWidth, clientWidth: element.clientWidth, bodyOverflow: document.documentElement.scrollWidth - innerWidth };
  });
  expect(geometry.x).toBeGreaterThanOrEqual(0); expect(geometry.right).toBeLessThanOrEqual(width + 1);
  expect(geometry.y).toBeGreaterThanOrEqual(0); expect(geometry.bottom).toBeLessThanOrEqual(841);
  expect(geometry.scrollWidth).toBeLessThanOrEqual(geometry.clientWidth + 1); expect(geometry.bodyOverflow).toBeLessThanOrEqual(1);
  await mkdir(evidence, { recursive: true });
  await page.screenshot({ path: `${evidence}/relations-${width}.png` });
  await page.keyboard.press('Escape'); await expect(panel(page)).toHaveCount(0); await expect(trigger).toBeFocused();
  await trigger.click(); await expect(panel(page)).toContainText('已显示 50 / 63 条已读取记录');
  // A different control both closes the panel and performs its own navigation.
  await page.getByRole('tab', { name: '故事板', exact: true }).click();
  await expect(panel(page)).toHaveCount(0);
  await expect(page.locator('.free-workspace')).toHaveAttribute('data-view', 'dialogue');
  expect(await draft!.evaluate((element, text) => element.isConnected && (element as HTMLTextAreaElement).value === text, savedDraft)).toBe(true);
  expect(JSON.stringify(snapshot)).toBe(original); expect(ledger.writes).toEqual([]); expect(ledger.unhandled).toEqual([]); expect(ledger.pageErrors).toEqual([]);
  await writeFile(`${evidence}/relations-${width}.json`, JSON.stringify({ geometry, ...ledger }, null, 2));
});

test('an unavailable project and a late response never reveal stale relations', async ({ page }) => {
  const { snapshot, ledger, delayNextSnapshot } = await prepare(page, { project: true, savedDraft });
  snapshot.relations = [{ id: ids.rel, sourceId: ids.char1, targetId: ids.shot2, type: 'reference', revision: 1 }];
  const delayed = delayNextSnapshot();
  await page.locator('[data-node-relations-trigger]:visible').click();
  await delayed.started;
  await page.getByRole('tab', { name: '工作流', exact: true }).click();
  await expect(panel(page)).toHaveCount(0);
  delayed.release(); await delayed.completed;
  await expect(page.locator('[data-relation-related=true]')).toHaveCount(0);
  await page.route(`**/api/v1/projects/${ids.project}`, route => route.fulfill({ status: 403, json: { code: 'forbidden', message: 'not authorized' } }));
  await page.locator('[data-node-relations-trigger]:visible').click();
  await expect(panel(page).getByRole('alert')).toContainText('关系暂时没有读出来');
  await expect(panel(page).locator('.node-relation-row')).toHaveCount(0);
  await panel(page).getByRole('button', { name: '重新读取关系', exact: true }).click();
  await expect(panel(page).getByRole('alert')).toBeVisible();
  expect(ledger.writes).toEqual([]); expect(ledger.pageErrors).toEqual([]);
});
