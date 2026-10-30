import { expect, test, type Page } from '@playwright/test';
import { expectStrictFixture, fixtureIds, prepareSetter } from './script-setter-fixture';

const dialog = (page: Page) => page.getByRole('dialog', { name: '剧本设定器', exact: true });
const story = (page: Page) => dialog(page).getByRole('textbox', { name: '补充故事', exact: true });
const submit = (page: Page) => dialog(page).getByRole('button', { name: '写一场分镜', exact: true });
const parse = (page: Page) => dialog(page).getByRole('button', { name: '解析预览', exact: true });
const panel = (page: Page) => dialog(page).locator('[data-setter-pop]');
async function section(page: Page, name: string) {
  await dialog(page).locator('[data-setter-chip]').filter({ has: page.locator('small', { hasText: name }) }).click();
  await expect(panel(page).getByRole('heading', { name, exact: true })).toBeVisible();
  return panel(page);
}
async function closePanel(page: Page, name: string) { await panel(page).getByRole('button', { name: `收起${name}`, exact: true }).click(); }
async function parsed(page: Page) {
  await expect(parse(page)).toBeEnabled(); await parse(page).click();
  await expect(dialog(page).getByRole('region', { name: '设定解析结果', exact: true })).toBeVisible();
  await expect(submit(page)).toBeEnabled();
}
const draftWrites = (fixture: Awaited<ReturnType<typeof prepareSetter>>) => fixture.ledger.writes.filter(write => write.method === 'PUT');

test('real Workspace binds multiple role tags to people and combines structure axes without expanding one scene to twenty runs', async ({ page }, info) => {
  const f = await prepareSetter(page);
  await expect(story(page)).toBeVisible();
  await expect(dialog(page)).toContainText('先选设定，再解析预览');
  await expect(dialog(page)).not.toContainText('设定草稿已保存到服务器');
  expect(draftWrites(f)).toHaveLength(0);
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.screenshot({ path: info.outputPath('setter-1440-default.png') });
  await dialog(page).getByRole('group', { name: '创作方向', exact: true }).getByRole('button', { name: '都市情感', exact: true }).click();
  await story(page).fill('林岚在药铺里识破一张被改动的货单，周衡决定暂时保留真相。');
  let p = await section(page, '目标受众');
  await p.getByRole('button', { name: '女频', exact: true }).click();
  await p.getByRole('button', { name: '银发', exact: true }).click();
  await expect(p.getByRole('button', { name: '泛人群', exact: true })).toBeDisabled();
  await closePanel(page, '目标受众');
  p = await section(page, '角色设定');
  await p.getByRole('button', { name: '添加人物', exact: true }).click();
  await p.getByRole('combobox', { name: '绑定现有角色', exact: true }).selectOption('44444444-4444-4444-8444-444444444442');
  await p.getByRole('textbox', { name: '人名', exact: true }).fill('林岚');
  for (const tag of ['医者', '专业型', '不完美成长型']) await p.getByRole('group', { name: '这位人物的标签', exact: true }).getByRole('button', { name: tag, exact: true }).click();
  await p.getByRole('button', { name: '添加人物', exact: true }).click();
  await p.getByRole('textbox', { name: '人名', exact: true }).fill('周衡');
  await p.getByRole('group', { name: '这位人物的标签', exact: true }).getByRole('button', { name: '腹黑', exact: true }).click();
  await p.getByRole('checkbox', { name: '双强', exact: true }).check();
  const pair = p.getByRole('group', { name: '双强绑定人物', exact: true });
  await pair.getByRole('button', { name: '林岚', exact: true }).click();
  await pair.getByRole('button', { name: '周衡', exact: true }).click();
  // Five distinct tags are already selected; sharing an occupation remains legal.
  await p.getByRole('group', { name: '这位人物的标签', exact: true }).getByRole('button', { name: '医者', exact: true }).click();
  await expect(p.getByRole('group', { name: '这位人物的标签', exact: true }).getByRole('button', { name: '天才', exact: true })).toBeDisabled();
  await page.screenshot({ path: info.outputPath('setter-1440-role-bindings.png') });
  await closePanel(page, '角色设定');
  p = await section(page, '核心看点');
  await p.getByRole('group', { name: '看点标签', exact: true }).getByRole('button', { name: '真实成长', exact: true }).click();
  await closePanel(page, '核心看点');
  p = await section(page, '剧本结构');
  await p.getByRole('slider', { name: '篇幅集数', exact: true }).focus(); await page.keyboard.press('End');
  const structures = p.getByRole('group', { name: 'scene结构标签', exact: true });
  for (const label of ['三幕式', '非线性结构', '环形结构']) await structures.getByRole('button', { name: label, exact: true }).click();
  await structures.getByRole('button', { name: '五幕式', exact: true }).click();
  await expect(structures.getByRole('button', { name: '三幕式', exact: true })).toHaveAttribute('aria-pressed', 'false');
  await expect(structures.getByRole('button', { name: '非线性结构', exact: true })).toHaveAttribute('aria-pressed', 'true');
  await structures.getByRole('button', { name: '三幕式', exact: true }).click();
  await closePanel(page, '剧本结构');
  await parsed(page);
  expect(f.previews).toHaveLength(1);
  const selection = f.previews[0].selection;
  expect(selection.characters).toEqual([
    expect.objectContaining({ localId: 'person1', displayName: '林岚', entityRef: { entityId: '44444444-4444-4444-8444-444444444442', revision: 7 }, tagIds: ['doctor', 'pro', 'flawed'] }),
    expect.objectContaining({ localId: 'person2', displayName: '周衡', tagIds: ['sly', 'doctor'] }),
  ]);
  expect(selection.relationships[0].characterIds).toEqual(['person1', 'person2']);
  expect(selection.plannedEpisodes).toBe(20); expect(selection.outputScope.kind).toBe('scene');
  expect(selection.structure.scopes).toContainEqual(expect.objectContaining({ scopeId: 'scene', plotArc: 'three', chronology: 'nonlinear', closure: 'ring' }));
  await submit(page).click();
  await expect(dialog(page)).toContainText('写作已受理');
  const submitted = await page.evaluate(() => window.scriptSetterFixture.events.filter(event => event.kind === 'submit'));
  expect(submitted).toHaveLength(1); expect(submitted[0].preview?.compiledText).toBe(f.previews[0].response.compiledText);
  expectStrictFixture(f);
});

test('world state stays on one track, a second era needs a declared relation, and an accent can target only that era', async ({ page }) => {
  const f = await prepareSetter(page);
  let p = await section(page, '时代背景');
  await p.getByRole('button', { name: '添加时空线', exact: true }).click();
  await p.getByRole('group', { name: '世界属性', exact: true }).getByRole('button', { name: '末世', exact: true }).click();
  await p.getByRole('button', { name: '添加时空线', exact: true }).click();
  await p.getByRole('group', { name: '所处时代', exact: true }).getByRole('button', { name: '古代', exact: true }).click();
  await expect(parse(page)).toBeDisabled();
  await p.getByRole('textbox', { name: '两条时空线的关系', exact: true }).fill('现代为主角前史，当前古代药铺是本场唯一实景，知识保留但不带现代设备。');
  await closePanel(page, '时代背景');
  p = await section(page, '画风');
  await p.getByRole('group', { name: '主画风', exact: true }).getByRole('button', { name: '都市写实', exact: true }).click();
  await p.getByRole('group', { name: '辅助画风', exact: true }).getByRole('button', { name: '柔光古装言情', exact: true }).click();
  const scopes = p.getByRole('group', { name: 'romance画风的范围', exact: true });
  await scopes.getByRole('button', { name: /world2/ }).click();
  await scopes.getByRole('button', { name: '本场', exact: true }).click();
  await closePanel(page, '画风');
  await parsed(page);
  expect(f.previews[0].selection.world.tracks).toEqual([
    { id: 'world1', eraId: 'modern', attributes: ['apocalypse'] },
    { id: 'world2', eraId: 'ancient', attributes: [] },
  ]);
  expect(f.previews[0].selection.look.accents).toEqual([{ id: 'romance', dimension: 'light', scopeIds: ['world2'] }]);
  expectStrictFixture(f);
});

test('an immediate reload, close/reopen and node or actor changes retain only the correct private draft', async ({ page }) => {
  const f = await prepareSetter(page);
  const original = '作者甲的原始未发送设定，立即刷新也必须保留。';
  await story(page).fill(original);
  await page.reload(); // Do not wait for the 450ms save debounce.
  await expect(story(page)).toHaveValue(original);
  await dialog(page).getByRole('button', { name: '关闭剧本设定', exact: true }).click();
  await page.getByRole('button', { name: '打开剧本设定器', exact: true }).click();
  await expect(story(page)).toHaveValue(original);
  await page.evaluate(() => window.scriptSetterFixture.switchNode());
  await expect(story(page)).toHaveValue('');
  await story(page).fill('另一个节点的独立草稿');
  await page.evaluate(() => window.scriptSetterFixture.switchNode());
  await expect(story(page)).toHaveValue(original);
  await page.evaluate(() => window.scriptSetterFixture.switchActor());
  await expect(story(page)).toHaveValue('');
  await story(page).fill('作者乙的独立草稿');
  await page.evaluate(() => window.scriptSetterFixture.switchActor());
  await expect(story(page)).toHaveValue(original);
  await expect.poll(() => draftWrites(f).length).toBeGreaterThan(0);
  expect(draftWrites(f).every(write => [fixtureIds.actorA, fixtureIds.actorB].includes(write.actorId))).toBe(true);
  expectStrictFixture(f);
});

test('a lost draft save response survives reload and queries only the original operation', async ({ page }) => {
  const f = await prepareSetter(page, { loseFirstDraftAck: true });
  await story(page).fill('已保存但首响丢失的原设定');
  await expect(dialog(page)).toContainText('原草稿保存结果待核对');
  expect(draftWrites(f)).toHaveLength(1);
  const command = String(draftWrites(f)[0].body.commandId);
  await page.reload();
  await expect(story(page)).toHaveValue('已保存但首响丢失的原设定');
  await expect(dialog(page)).toContainText('设定草稿已保存到服务器');
  expect(draftWrites(f)).toHaveLength(1);
  expect(f.ledger.reads.some(path => path.includes(`/operations/${command}?`) && path.includes('kind=draft'))).toBe(true);
  expectStrictFixture(f);
});

test('an old preview cannot authorize the same default selection after an authority or actor switch', async ({ page }) => {
  const f = await prepareSetter(page);
  await parsed(page);
  await page.evaluate(() => window.scriptSetterFixture.switchAuthority());
  await expect(submit(page)).toBeDisabled();
  await expect(dialog(page).getByRole('region', { name: '设定解析结果', exact: true })).toHaveCount(0);
  await parsed(page);
  const gate = f.delayNextPreview();
  await parse(page).click(); await gate.started;
  await page.evaluate(() => window.scriptSetterFixture.switchActor());
  gate.release();
  await expect(submit(page)).toBeDisabled();
  await expect(dialog(page).getByRole('region', { name: '设定解析结果', exact: true })).toHaveCount(0);
  expect(await page.evaluate(() => window.scriptSetterFixture.events.filter(event => event.kind === 'submit'))).toEqual([]);
  expectStrictFixture(f);
});

test('editing during a pending preview keeps the new draft and rejects the late old preview', async ({ page }) => {
  const f = await prepareSetter(page);
  await story(page).fill('旧版故事要求');
  await expect(parse(page)).toBeEnabled();
  const gate = f.delayNextPreview();
  await parse(page).click(); await gate.started;
  await story(page).fill('新版故事要求，旧解析不能覆盖');
  gate.release();
  await expect(story(page)).toHaveValue('新版故事要求，旧解析不能覆盖');
  await expect(submit(page)).toBeDisabled();
  await parsed(page);
  expect(f.previews.at(-1)?.selection.creativeIdea).toBe('新版故事要求，旧解析不能覆盖');
  expectStrictFixture(f);
});

test('a preset fills only empty fields and its explicit undo restores the authored values with zero generation', async ({ page }) => {
  const f = await prepareSetter(page);
  await story(page).fill('作者已经明确的故事，不得被配方改写');
  await dialog(page).getByRole('group', { name: '创作方向', exact: true }).getByRole('button', { name: '悬疑', exact: true }).click();
  await dialog(page).getByRole('button', { name: /现实职场成长/ }).click();
  await expect(dialog(page).getByRole('region', { name: '预设变更预览', exact: true })).toBeVisible();
  await dialog(page).getByRole('button', { name: '补入空项', exact: true }).click();
  await expect(story(page)).toHaveValue('作者已经明确的故事，不得被配方改写');
  await expect(dialog(page).getByRole('group', { name: '创作方向', exact: true }).getByRole('button', { name: '悬疑', exact: true })).toHaveAttribute('aria-pressed', 'true');
  await expect.poll(() => (draftWrites(f).at(-1)?.body.selection as { presetRef?: { id: string } } | undefined)?.presetRef?.id).toBe('career');
  const filled = draftWrites(f).at(-1)!.body.selection as { characters: unknown[]; world: unknown; look: unknown; structure: unknown };
  expect(filled.characters).toHaveLength(2);
  expect(filled.world).toMatchObject({ tracks: [{ eraId: 'modern', attributes: [] }], transitions: [] });
  expect(filled.look).toEqual({ primaryId: 'urban', accents: [] });
  expect(filled.structure).toEqual({ scopes: [{ scopeId: 'scene', plotArc: 'three' }] });
  await dialog(page).getByRole('button', { name: '撤销这次配方', exact: true }).click();
  await expect(story(page)).toHaveValue('作者已经明确的故事，不得被配方改写');
  await expect.poll(() => (draftWrites(f).at(-1)?.body.selection as { presetRef?: unknown } | undefined)?.presetRef).toBeUndefined();
  const undone = draftWrites(f).at(-1)!.body.selection as { characters: unknown[]; world: unknown; look: unknown; structure: unknown };
  expect(undone.characters).toEqual([]); expect(undone.world).toEqual({ tracks: [], transitions: [] });
  expect(undone.look).toEqual({ primaryId: '', accents: [] });
  expect(undone.structure).toEqual({ scopes: [{ scopeId: 'scene' }] });
  expect(f.previews).toHaveLength(0);
  expect(await page.evaluate(() => window.scriptSetterFixture.events)).toEqual([]);
  expectStrictFixture(f);
});

test('all controls remain reachable at 320px and nested Escape restores the section trigger', async ({ page }, info) => {
  const f = await prepareSetter(page);
  await page.setViewportSize({ width: 320, height: 568 });
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
  const p = await section(page, '画风');
  await p.getByRole('textbox', { name: '搜索画风', exact: true }).fill('没有匹配的画风名字');
  await expect(p).toContainText('没有匹配的画风');
  await page.keyboard.press('Escape');
  await expect(panel(page)).toHaveCount(0);
  await expect(dialog(page).locator('[data-setter-chip]').filter({ has: page.locator('small', { hasText: '画风' }) })).toBeFocused();
  await dialog(page).getByRole('button', { name: '解析预览', exact: true }).scrollIntoViewIfNeeded();
  const button = await parse(page).boundingBox();
  expect(button!.height).toBeGreaterThanOrEqual(44);
  await page.screenshot({ path: info.outputPath('setter-320.png') });
  expectStrictFixture(f);
});

test('loading and unavailable-catalog dialogs trap keyboard focus and recover through the real retry control', async ({ page }) => {
  const f = await prepareSetter(page, { delayCatalog: true });
  await expect(dialog(page)).toContainText('正在读取设定目录');
  const close = dialog(page).getByRole('button', { name: '关闭', exact: true });
  await close.focus(); await page.keyboard.press('Tab'); await expect(close).toBeFocused();
  await page.keyboard.press('Shift+Tab'); await expect(close).toBeFocused();
  f.setCatalogAvailable(false); f.releaseCatalog();
  await expect(dialog(page).getByRole('alert')).toContainText('当前服务尚未提供剧本设定器，请保留输入并等待页面与服务一并更新。');
  const retry = dialog(page).getByRole('button', { name: '重新读取设定目录', exact: true });
  await retry.focus(); await page.keyboard.press('Shift+Tab'); await expect(close).toBeFocused();
  await page.keyboard.press('Tab'); await expect(retry).toBeFocused();
  f.setCatalogAvailable(true); await retry.click();
  await expect(story(page)).toHaveValue('');
  expect(f.previews).toEqual([]); expect(draftWrites(f)).toEqual([]);
  expectStrictFixture(f);
});

test('a scoped cast intent binds actual revisions once and cannot add the previous actor’s cast after a switch', async ({ page }) => {
  const f = await prepareSetter(page);
  await expect(story(page)).toBeVisible();
  await page.evaluate(() => window.scriptSetterFixture.applyCast('cast-click-once'));
  let p = await section(page, '角色设定');
  const people = p.getByRole('group', { name: '草稿人物', exact: true });
  await expect(people.getByRole('button', { name: '原角色林岚', exact: true })).toBeVisible();
  await expect(people.getByRole('button', { name: '原角色周衡', exact: true })).toBeVisible();
  await people.getByRole('button', { name: '原角色林岚', exact: true }).click();
  await expect(p.getByRole('combobox', { name: '绑定现有角色', exact: true })).toHaveValue('44444444-4444-4444-8444-444444444442');
  await p.getByRole('button', { name: '移除这位草稿人物', exact: true }).click();
  await closePanel(page, '角色设定');
  await dialog(page).getByRole('button', { name: '关闭剧本设定', exact: true }).click();
  await page.getByRole('button', { name: '打开剧本设定器', exact: true }).click();
  await page.evaluate(() => window.scriptSetterFixture.applyCast('cast-click-once'));
  p = await section(page, '角色设定');
  await expect(p.getByRole('group', { name: '草稿人物', exact: true }).getByRole('button', { name: '原角色林岚', exact: true })).toHaveCount(0);
  await expect(p.getByRole('group', { name: '草稿人物', exact: true }).getByRole('button', { name: '原角色周衡', exact: true })).toBeVisible();
  await page.evaluate(() => window.scriptSetterFixture.switchActor());
  p = await section(page, '角色设定');
  await expect(p.getByRole('group', { name: '草稿人物', exact: true }).getByRole('button', { name: /原角色/ })).toHaveCount(0);
  await closePanel(page, '角色设定');
  await page.evaluate(() => window.scriptSetterFixture.applyCast('cast-click-new-actor'));
  p = await section(page, '角色设定');
  await expect(p.getByRole('group', { name: '草稿人物', exact: true }).getByRole('button', { name: /原角色/ })).toHaveCount(2);
  expect(f.previews).toEqual([]);
  expectStrictFixture(f);
});

test('pending result recovery needs no new preview and rejects a different returned Run without submitting', async ({ page }) => {
  const f = await prepareSetter(page);
  const runId = 'cccccccc-cccc-4ccc-8ccc-ccccccccccc1', wrongRun = 'cccccccc-cccc-4ccc-8ccc-ccccccccccc2';
  await expect(story(page)).toBeVisible();
  await page.evaluate(({ runId, wrongRun }) => window.scriptSetterFixture.setPending(runId, wrongRun), { runId, wrongRun });
  await expect(dialog(page)).toContainText('已恢复原任务编号');
  await expect(dialog(page)).not.toContainText('写作已受理');
  await expect(submit(page)).toBeDisabled();
  await dialog(page).getByRole('button', { name: '核对原写作结果', exact: true }).click();
  await expect(dialog(page).getByRole('alert')).toContainText('原');
  await expect(dialog(page)).not.toContainText('写作已受理');
  await page.evaluate(runId => window.scriptSetterFixture.setPending(runId, runId), runId);
  await dialog(page).getByRole('button', { name: '核对原写作结果', exact: true }).click();
  await expect(dialog(page)).toContainText('写作已受理');
  const events = await page.evaluate(() => window.scriptSetterFixture.events);
  expect(events.filter(event => event.kind === 'submit')).toEqual([]);
  expect(events.filter(event => event.kind === 'recover')).toEqual([{ kind: 'recover', runId }, { kind: 'recover', runId }]);
  expect(f.previews).toEqual([]); expect(draftWrites(f)).toEqual([]);
  expectStrictFixture(f);
});
