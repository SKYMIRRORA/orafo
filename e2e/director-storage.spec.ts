import { expect, test, type Page, type Download } from '@playwright/test';

const actorA = 'cccccccc-cccc-4ccc-8ccc-cccccccccccc', actorB = 'dddddddd-dddd-4ddd-8ddd-dddddddddddd';
const workspaceA = 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb', workspaceB = 'eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee';
const key = 'orafo.director.boxes.v2:aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa:1:' + workspaceA + ':' + actorA;
const legacyKey = 'orafo.director.boxes.v1';
const violations: string[] = [], errors: string[] = [];
test.beforeEach(async ({ context, page }) => {
 violations.length = 0; errors.length = 0;
 await context.route('**/*', route => {
  const request = route.request(), url = new URL(request.url());
  if (url.origin !== 'http://127.0.0.1:5443' || request.method() !== 'GET' || url.pathname.startsWith('/api/')) { violations.push(request.method() + ' ' + request.url()); return route.abort(); }
  return route.continue();
 });
 page.on('pageerror', error => errors.push(error.message));
 context.on('page', next => next.on('pageerror', error => errors.push(error.message)));
});
test.afterEach(async () => { expect(violations).toEqual([]); expect(errors).toEqual([]); });
async function open(page: Page) { await page.goto('/'); await expect(page.getByRole('heading', { name: '先把片场摆清楚', exact: true })).toBeVisible(); }
async function newStage(page: Page, name: string) { await page.getByRole('button', { name: '新建空白片场', exact: true }).click(); await page.getByRole('textbox', { name: '片场名称', exact: true }).fill(name); await expect(page.getByRole('status')).toHaveText('本页片场已保存到当前浏览器。'); }
async function raw(page: Page, name = key) { return page.evaluate(name => localStorage.getItem(name), name); }
async function body(download: Download) { const stream = await download.createReadStream(); if (!stream) throw new Error('Missing native browser download'); const chunks: Buffer[] = []; for await (const chunk of stream) chunks.push(Buffer.from(chunk)); return Buffer.concat(chunks).toString('utf8'); }
async function download(page: Page, label: string) { const pending = page.waitForEvent('download'); await page.getByRole('button', { name: label, exact: true }).click(); return body(await pending); }

test('isolates verified identities and shares one shelf between the actual page and overlay component', async ({ page }) => {
 const legacy = '旧版原件\r\n不自动归属';
 await page.addInitScript(({ legacyKey, legacy }) => localStorage.setItem(legacyKey, legacy), { legacyKey, legacy });
 await open(page); await newStage(page, '甲工作室片场');
 await page.getByRole('button', { name: '关闭导演台', exact: true }).click();
 await page.evaluate(() => window.directorFixture.open('overlay'));
 await expect(page.getByRole('textbox', { name: '片场名称', exact: true })).toHaveValue('甲工作室片场');
 await page.getByRole('textbox', { name: '片场名称', exact: true }).fill('甲窗口改稿');
 await expect(page.getByRole('status')).toHaveText('本页片场已保存到当前浏览器。');
 await page.evaluate(actorId => window.directorFixture.switchScope({ actorId }), actorB);
 await expect(page.getByRole('textbox', { name: '片场名称', exact: true })).not.toHaveValue('甲窗口改稿');
 await page.getByRole('textbox', { name: '片场名称', exact: true }).fill('乙工作室片场'); await expect(page.getByRole('status')).toHaveText('本页片场已保存到当前浏览器。');
 await page.evaluate(workspaceId => window.directorFixture.switchScope({ workspaceId }), workspaceB);
 await expect(page.getByRole('textbox', { name: '片场名称', exact: true })).not.toHaveValue('乙工作室片场');
 await page.getByRole('textbox', { name: '片场名称', exact: true }).fill('乙第二工作室'); await expect(page.getByRole('status')).toHaveText('本页片场已保存到当前浏览器。');
 await page.evaluate(({ actorId, workspaceId }) => window.directorFixture.switchScope({ actorId, workspaceId }), { actorId: actorA, workspaceId: workspaceB });
 await expect(page.getByRole('textbox', { name: '片场名称', exact: true })).not.toHaveValue('乙第二工作室');
 await page.evaluate(({ actorId, workspaceId }) => window.directorFixture.switchScope({ actorId, workspaceId }), { actorId: actorA, workspaceId: workspaceA });
 await expect(page.getByRole('textbox', { name: '片场名称', exact: true })).toHaveValue('甲窗口改稿');
 expect(await raw(page, legacyKey)).toBe(legacy);
});

test('keeps damaged scoped and unowned legacy originals exact, exporting them separately from new RAM edits', async ({ page }, info) => {
 const damaged = '  {\r\n"broken":', legacy = '{"private":"旧片场原始文本\\n不可丢"}';
 await page.addInitScript(({ key, legacyKey, damaged, legacy }) => { localStorage.setItem(key, damaged); localStorage.setItem(legacyKey, legacy); }, { key, legacyKey, damaged, legacy });
 await open(page); await expect(page.getByRole('alert')).toContainText('无法解析');
 expect(await page.evaluate(() => window.directorWrites)).toEqual([]); expect(await raw(page)).toBe(damaged);
 expect(await download(page, '备份原存档')).toBe(damaged); expect(await download(page, '备份旧版原件')).toBe(legacy);
 await page.getByRole('button', { name: '新建空白片场', exact: true }).click();
 await page.getByRole('textbox', { name: '片场名称', exact: true }).fill('仅本页恢复稿');
 await expect(page.getByRole('alert')).toContainText('本页修改请导出');
 await expect(page.getByRole('textbox', { name: '片场名称', exact: true })).toHaveValue('仅本页恢复稿');
 const exported = JSON.parse(await download(page, '导出本页片场')); expect(exported.boxes[0].name).toBe('仅本页恢复稿');
 expect(await raw(page)).toBe(damaged); expect(await raw(page, legacyKey)).toBe(legacy); expect(await page.evaluate(() => window.directorWrites)).toEqual([]);
 for (const width of [1440, 390, 320]) { await page.setViewportSize({ width, height: 900 }); await expect(page.getByRole('button', { name: '导出本页片场', exact: true })).toBeVisible(); expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true); await page.screenshot({ path: info.outputPath(`storage-error-${width}.png`), fullPage: true }); }
});

test('retains edited input on quota and readback errors, then explicitly retries within its original scope', async ({ page }) => {
 await open(page); await newStage(page, '原已保存片场'); const original = await raw(page);
 await page.evaluate(() => { window.directorFault = 'write'; });
 await page.getByRole('textbox', { name: '片场名称', exact: true }).fill('配额失败的新稿');
 await expect(page.getByRole('alert')).toContainText('空间不足'); expect(await raw(page)).toBe(original);
 expect(JSON.parse(await download(page, '导出本页片场')).boxes[0].name).toBe('配额失败的新稿');
 await page.evaluate(() => { window.directorFault = 'none'; }); await page.getByRole('button', { name: '重试保存', exact: true }).click();
 await expect(page.getByRole('status')).toHaveText('本页片场已保存到当前浏览器。');
 await page.evaluate(() => { window.directorFault = 'readback'; }); await page.getByRole('textbox', { name: '片场名称', exact: true }).fill('回读未知仍保留');
 await expect(page.getByRole('alert')).toContainText('尚不能确认已保存');
 await expect(page.getByRole('textbox', { name: '片场名称', exact: true })).toHaveValue('回读未知仍保留');
 await page.getByRole('button', { name: '重试保存', exact: true }).click(); await expect(page.getByRole('status')).toHaveText('本页片场已保存到当前浏览器。');
 await page.reload(); await expect(page.getByRole('button', { name: '回读未知仍保留 0 个物体 · 1 台机位', exact: true })).toBeVisible();
});

test('read denial has an explicit blocked state and performs zero persistent writes', async ({ page }) => {
 await page.addInitScript(() => { window.directorFault = 'read'; });
 await open(page); await expect(page.getByRole('alert')).toContainText('无法读取片场存档');
 await page.getByRole('button', { name: '新建空白片场', exact: true }).click(); await page.getByRole('textbox', { name: '片场名称', exact: true }).fill('禁读时只在本页');
 expect(JSON.parse(await download(page, '导出本页片场')).boxes[0].name).toBe('禁读时只在本页'); expect(await page.evaluate(() => window.directorWrites)).toEqual([]);
});

test('two native pages use exact-byte CAS and keep the losing draft without overwriting the other shelf', async ({ page, context }) => {
 await open(page); const other = await context.newPage(); await open(other);
 await newStage(page, '窗口甲持久稿'); const saved = await raw(page);
 await other.getByRole('button', { name: '新建空白片场', exact: true }).click(); await other.getByRole('textbox', { name: '片场名称', exact: true }).fill('窗口乙未保存稿');
 await expect(other.getByRole('alert')).toContainText('其他窗口已更新');
 expect(await raw(other)).toBe(saved); expect(JSON.parse(await download(other, '导出本页片场')).boxes[0].name).toBe('窗口乙未保存稿');
 await other.close();
});

test('a native pending lock is retired by session suspension and same-identity return preserves input for a fresh retry', async ({ page, context }, info) => {
 await open(page); await newStage(page, '锁前原稿'); const saved = await raw(page);
 const holder = await context.newPage(); await open(holder); await holder.evaluate(() => window.directorFixture.hold());
 await page.getByRole('textbox', { name: '片场名称', exact: true }).fill('锁内未保存的新稿');
 await expect.poll(async () => { const state = await page.evaluate(() => navigator.locks.query()); return state.held?.length === 1 && state.pending?.length === 1 ? state : null; }).not.toBeNull();
 const proof = await page.evaluate(() => navigator.locks.query()); expect(proof.held![0].clientId).not.toBe(proof.pending![0].clientId); await info.attach('native-lock-held-and-pending', { body: JSON.stringify(proof), contentType: 'application/json' });
 await page.evaluate(() => window.directorFixture.suspend()); await expect(page.getByRole('heading', { name: '正在核对片场范围', exact: true })).toBeVisible(); await expect(page.getByRole('textbox', { name: '片场名称', exact: true })).toHaveCount(0);
 await holder.evaluate(() => window.directorFixture.release()); await expect.poll(async () => (await page.evaluate(() => navigator.locks.query())).pending?.length ?? 0).toBe(0);
 expect(await raw(page)).toBe(saved);
 await page.evaluate(() => window.directorFixture.resume()); await expect(page.getByRole('textbox', { name: '片场名称', exact: true })).toHaveValue('锁内未保存的新稿');
 await page.getByRole('button', { name: '重试保存', exact: true }).click(); await expect(page.getByRole('status')).toHaveText('本页片场已保存到当前浏览器。');
 expect(JSON.parse((await raw(page))!).boxes[0].name).toBe('锁内未保存的新稿'); await holder.close();
});

test('undo restores a deleted stage beside later edits, then retires the one local undo across scope and refresh', async ({ page }) => {
 await open(page); await newStage(page, '可恢复原片场');
 const original = JSON.parse((await raw(page))!).boxes[0];
 await page.getByRole('button', { name: '片场', exact: true }).click();
 await page.getByRole('button', { name: '删除可恢复原片场', exact: true }).click();
 await expect(page.getByText('已删除片场「可恢复原片场」。只可撤销本页最后一次删除，刷新或关闭后不能撤销。', { exact: true })).toBeVisible();
 await newStage(page, '删除后新增的当前稿');
 await page.getByRole('button', { name: '撤销上次删除', exact: true }).click();
 await expect(page.getByRole('status')).toHaveText('本页片场已保存到当前浏览器。');
 const restored = JSON.parse((await raw(page))!).boxes;
 expect(restored.find((stage: { id: string }) => stage.id === original.id)).toEqual(original);
 expect(restored.find((stage: { name: string }) => stage.name === '删除后新增的当前稿')).toBeTruthy();
 await expect(page.getByRole('button', { name: '撤销上次删除', exact: true })).toHaveCount(0);
 await page.getByRole('button', { name: '片场', exact: true }).click(); await page.getByRole('button', { name: '删除可恢复原片场', exact: true }).click();
 await expect(page.getByRole('status')).toHaveText('本页片场已保存到当前浏览器。');
 await page.evaluate(actorId => window.directorFixture.switchScope({ actorId }), actorB); await expect(page.getByRole('button', { name: '撤销上次删除', exact: true })).toHaveCount(0);
 await page.evaluate(actorId => window.directorFixture.switchScope({ actorId }), actorA); await expect(page.getByRole('button', { name: '撤销上次删除', exact: true })).toHaveCount(0);
 expect(JSON.parse((await raw(page))!).boxes.some((stage: { id: string }) => stage.id === original.id)).toBe(false);
 await page.getByRole('button', { name: '删除删除后新增的当前稿', exact: true }).click(); await expect(page.getByRole('status')).toHaveText('本页片场已保存到当前浏览器。');
 await page.reload(); await expect(page.getByRole('button', { name: '撤销上次删除', exact: true })).toHaveCount(0); expect(JSON.parse((await raw(page))!).boxes).toEqual([]);
});

test('button and keyboard object deletion retain one explicit undo while later scene edits remain current', async ({ page }) => {
 await open(page); await newStage(page, '物体恢复测试');
 const list = page.getByRole('complementary', { name: '片场清单', exact: true });
 await list.getByRole('button', { name: '素模', exact: true }).click(); await expect(page.getByRole('status')).toHaveText('本页片场已保存到当前浏览器。');
 const original = JSON.parse((await raw(page))!).boxes[0].actors.find((actor: { kind: string }) => actor.kind === 'figure');
 await list.getByRole('button', { name: '删除', exact: true }).click(); await expect(list.getByRole('button', { name: '人物 1', exact: true })).toHaveCount(0);
 await page.getByRole('textbox', { name: '片场名称', exact: true }).fill('删物体后继续改的名称');
 await page.getByRole('button', { name: '撤销上次删除', exact: true }).click(); await expect(page.getByRole('status')).toHaveText('本页片场已保存到当前浏览器。');
 const restored = JSON.parse((await raw(page))!).boxes[0]; expect(restored.name).toBe('删物体后继续改的名称'); expect(restored.actors.find((actor: { id: string }) => actor.id === original.id)).toEqual(original);
 await list.getByRole('button', { name: '人物 1', exact: true }).click(); await page.keyboard.press('Delete');
 await expect(list.getByRole('button', { name: '人物 1', exact: true })).toHaveCount(0); await expect(page.getByRole('button', { name: '撤销上次删除', exact: true })).toBeVisible();
 await page.getByRole('button', { name: '撤销上次删除', exact: true }).click(); await expect(list.getByRole('button', { name: '人物 1', exact: true })).toBeVisible();
 await expect(page.getByRole('status')).toHaveText('本页片场已保存到当前浏览器。');
});

test('closing the original component retires its native pending save and a reopened overlay reads the original shelf', async ({ page, context }) => {
 await open(page); await newStage(page, '关闭前已保存原稿'); const saved = await raw(page);
 const holder = await context.newPage(); await open(holder); await holder.evaluate(() => window.directorFixture.hold());
 await page.getByRole('textbox', { name: '片场名称', exact: true }).fill('关闭前仍在等锁的稿');
 await expect.poll(async () => (await page.evaluate(() => navigator.locks.query())).pending?.length ?? 0).toBe(1);
 await page.getByRole('button', { name: '关闭导演台', exact: true }).click(); await expect(page.getByText('导演台已关闭', { exact: true })).toBeVisible();
 await holder.evaluate(() => window.directorFixture.release()); await expect.poll(async () => (await page.evaluate(() => navigator.locks.query())).pending?.length ?? 0).toBe(0);
 expect(await raw(page)).toBe(saved);
 await page.evaluate(() => window.directorFixture.open('overlay')); await expect(page.getByRole('textbox', { name: '片场名称', exact: true })).toHaveValue('关闭前已保存原稿'); await holder.close();
});
