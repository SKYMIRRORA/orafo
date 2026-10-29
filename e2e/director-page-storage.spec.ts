import { readFile } from 'node:fs/promises';
import { expect, test } from '@playwright/test';
import { prepare, recordLedger } from './help-test-fixtures';
import { DIRECTOR_BOXES_KEY } from '../web/lib/orafo/director-stage';

test.afterEach(recordLedger);

for (const [name, raw] of [['damaged', '{'], ['future-version', '{\r\n  "version": 2, "boxes": [], "future": "保留原字节"\r\n}\r\n']] as const) test(`ordinary director page preserves and explicitly backs up unowned ${name} bytes`, async ({ page }, info) => {
 await page.addInitScript(({ key, raw }) => {
  localStorage.setItem(key, raw);
  const original = Storage.prototype.setItem;
  const writes: { key: string; value: string }[] = [];
  Object.assign(window, { __directorStorageWrites: writes });
  Storage.prototype.setItem = function (name, value) {
   if (name.startsWith('orafo.director.boxes.')) writes.push({ key: name, value });
   return original.call(this, name, value);
  };
 }, { key: DIRECTOR_BOXES_KEY, raw });
 const f = await prepare(page);
 await page.evaluate(() => { location.hash = '#director'; });
 await expect(page.getByRole('heading', { name: '先把片场摆清楚', exact: true })).toBeVisible();
 // Two actual paints allow the former mount effect to run; no fake timers or
 // mocked storage result. Old production code then records a destructive write.
 await page.evaluate(() => new Promise<void>(resolve => requestAnimationFrame(() => requestAnimationFrame(() => resolve()))));
 expect(await page.evaluate(() => (window as Window & { __directorStorageWrites: unknown[] }).__directorStorageWrites)).toEqual([]);
 expect(await page.evaluate(key => localStorage.getItem(key), DIRECTOR_BOXES_KEY)).toBe(raw);
 await expect(page.getByText('此浏览器留有未标记账号的旧版片场。原件未改动，也未归入当前账号；可先备份，暂不支持导入。', { exact: true })).toBeVisible();
 const downloadEvent = page.waitForEvent('download');
 await page.getByRole('button', { name: '备份旧版原件', exact: true }).click();
 const download = await downloadEvent, file = info.outputPath('unowned-original.json');
 await download.saveAs(file);
 expect(await readFile(file, 'utf8')).toBe(raw);
 await page.getByRole('button', { name: '关闭导演台', exact: true }).click();
 await page.getByRole('button', { name: '3D导演台', exact: true }).click();
 await expect(page.getByRole('heading', { name: '先把片场摆清楚', exact: true })).toBeVisible();
 expect(await page.evaluate(key => localStorage.getItem(key), DIRECTOR_BOXES_KEY)).toBe(raw);
 expect(await page.evaluate(() => (window as Window & { __directorStorageWrites: unknown[] }).__directorStorageWrites)).toEqual([]);
 expect(f.ledger.writes).toEqual([]); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
 expect(f.ledger.popups).toBe(0); expect(f.ledger.externalNavigation).toEqual([]);
});
