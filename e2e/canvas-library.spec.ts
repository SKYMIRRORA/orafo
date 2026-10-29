import { mkdir } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import { expect, test, type Locator, type Page } from '@playwright/test';
import { projectSnapshot, signIn } from './helpers';

const evidence = fileURLToPath(new URL('../evidence/canvas-library-20261018/', import.meta.url));

async function geometry(panel: Locator, page: Page) {
  const box = (await panel.boundingBox())!;
  const viewport = page.viewportSize()!;
  expect(box.width).toBeGreaterThan(0);
  expect(box.x).toBeGreaterThanOrEqual(0);
  expect(box.y).toBeGreaterThanOrEqual(0);
  expect(box.x + box.width).toBeLessThanOrEqual(viewport.width + 1);
  expect(box.y + box.height).toBeLessThanOrEqual(viewport.height + 1);
  expect(await panel.evaluate(element => element.scrollWidth <= element.clientWidth + 1)).toBe(true);
}

async function capture(page: Page, panel: Locator, name: string) {
  await geometry(panel, page);
  await page.mouse.move(0, 0);
  await expect(page.locator('[data-sonner-toast]')).toHaveCount(0, { timeout: 12_000 });
  await page.screenshot({ path: `${evidence}/${page.viewportSize()!.width}-${name}.png`, animations: 'disabled' });
}

async function populateOwnProject(page: Page, projectId: string) {
  // All writes target the new test-profile project, using existing APIs and local originals.
  return page.evaluate(async id => {
    const session = await (await fetch('/api/v1/auth/session')).json();
    const initial = await (await fetch(`/api/v1/projects/${id}`)).json();
    const headers = { 'Content-Type': 'application/json', 'X-CSRF-Token': session.csrfToken };
    async function command(type: string, payload: Record<string, unknown>, entityIds: string[], expectedRevisions = {}) {
      const response = await fetch(`/api/v1/projects/${id}/commands`, { method: 'POST', headers, body: JSON.stringify({ schemaVersion: 1, commandId: crypto.randomUUID(), correlationId: crypto.randomUUID(), type, workspaceId: session.workspace.id, projectId: id, branchId: initial.project.branchId, actor: { kind: 'user', id: session.user.id }, scope: { entityIds }, expectedRevisions, payload }) });
      if (!response.ok) throw new Error(`fixture command ${type}: ${response.status}`);
    }
    const pictures = ['city.jpg', 'forest.jpg', 'desert.jpg', 'ocean.jpg', 'dreamscape.jpg', 'perfume.jpg'];
    const ids: string[] = [];
    for (let index = 0; index < 7; index++) {
      const entityId = crypto.randomUUID();
      ids.push(entityId);
      await command('entity.create', { id: entityId, type: 'character', title: `验收角色 ${index + 1}`, content: `第 ${index + 1} 位角色的测试造型说明`, x: 100 + index % 4 * 220, y: 150 + Math.floor(index / 4) * 380 }, [entityId]);
      if (index === 6) continue;
      const source = await (await fetch(`/images/${pictures[index]}`)).blob();
      const form = new FormData();
      form.append('branchId', initial.project.branchId);
      form.append('entityId', entityId);
      form.append('file', source, `test-look-${index + 1}.jpg`);
      const response = await fetch(`/api/v1/projects/${id}/assets`, { method: 'POST', headers: { 'X-CSRF-Token': session.csrfToken, 'Idempotency-Key': crypto.randomUUID() }, body: form });
      if (!response.ok) throw new Error(`fixture asset: ${response.status}`);
      const uploaded = await response.json();
      if (index < 4) {
        const snapshot = await (await fetch(`/api/v1/projects/${id}`)).json();
        const entity = snapshot.entities.find((row: { id: string }) => row.id === entityId);
        const take = snapshot.takes.find((row: { id: string }) => row.id === uploaded.take.id);
        await command('take.select', { id: take.id }, [entityId], { [entityId]: entity.revision, [take.id]: take.revision });
      }
    }
    return ids;
  }, projectId);
}

for (const size of [{ width: 2048, height: 983 }, { width: 1440, height: 900 }, { width: 390, height: 844 }, { width: 320, height: 640 }]) {
  test.describe(`libraries ${size.width}`, () => {
    test.use({ viewport: size, hasTouch: size.width < 500 });
    test('history, character density and tutorial preserve real project data', async ({ page }) => {
      test.setTimeout(120_000);
      await mkdir(evidence, { recursive: true });
      const runtime: string[] = [];
      const errors: string[] = [];
      page.on('pageerror', error => errors.push(error.message));
      await page.route('**/__orafo/dev-session', route => route.fulfill({ status: 404, json: {} }));
      await page.route(/\/api\/v1\/runtime\/runs(?:\?.*)?$/, route => {
        if (route.request().method() !== 'POST') return route.fallback();
        runtime.push(route.request().postData() ?? '');
        return route.fulfill({ status: 409, json: { code: 'unexpected_generation' } });
      });
      await page.setViewportSize({ width: 1440, height: 900 });
      await signIn(page);
      await page.getByRole('button', { name: '画布工作台：打开空白画布开始创作', exact: true }).click();
      await expect(page.locator('.free-workspace')).toHaveClass(/workspace-start/);
      const projectId = await page.evaluate(() => location.hash.slice('#editor/'.length));
      const projectTitle = `[验收] 素材与教程 ${size.width} ${Date.now()}`;
      await page.getByRole('textbox', { name: '项目名称', exact: true }).fill(projectTitle);
      await page.getByRole('textbox', { name: '项目名称', exact: true }).blur();
      await expect.poll(async () => (await projectSnapshot(page, projectId)).project.name).toBe(projectTitle);
      await populateOwnProject(page, projectId);
      await page.reload();
      await page.getByRole('tab', { name: '工作流', exact: true }).click();
      await page.setViewportSize(size);
      const original = await projectSnapshot(page, projectId);
      expect(original.entities.filter((row: { type: string }) => row.type === 'character')).toHaveLength(7);
      if (size.width < 500) {
        const dock = page.locator('.canvas-tool-dock');
        const bar = (await dock.boundingBox())!;
        expect(bar.width).toBeGreaterThan(bar.height * 3);
        await expect.poll(() => page.evaluate(() => {
          const panel = document.querySelector('.node-prompt')?.getBoundingClientRect();
          const dock = document.querySelector('.canvas-tool-dock')?.getBoundingClientRect();
          return !panel || Boolean(dock && panel.bottom <= dock.top - 12);
        })).toBe(true);
        await page.screenshot({ path: `${evidence}/${size.width}-workflow-controls.png`, animations: 'disabled' });
        await page.getByRole('button', { name: '打开创作对话', exact: true }).click();
        await expect(page.getByRole('complementary', { name: '创作助手', exact: true })).toBeVisible();
        const chat = (await page.getByRole('complementary', { name: '创作助手', exact: true }).boundingBox())!;
        expect(chat.y + chat.height).toBeLessThanOrEqual(bar.y - 12);
        await page.screenshot({ path: `${evidence}/${size.width}-workflow-chat.png`, animations: 'disabled' });
        await page.getByRole('button', { name: '收起对话浮窗', exact: true }).click();
      }
      // Component-specific assertions follow the shared navigation setup.
      await page.getByRole('button', { name: '生成历史', exact: true }).click();
      const history = page.getByRole('dialog', { name: '生成历史', exact: true });
      await expect(history).toBeVisible();
      await expect(history.locator('.generation-history-card')).toHaveCount(6);
      const historyDensity = history.getByRole('slider', { name: '网格密度', exact: true });
      await historyDensity.focus();
      await historyDensity.press('Home');
      const sparseHistory = await history.locator('.generation-history-grid').first().evaluate(element => getComputedStyle(element).gridTemplateColumns.split(' ').length);
      await historyDensity.press('End');
      await expect.poll(() => history.locator('.generation-history-grid').first().evaluate(element => getComputedStyle(element).gridTemplateColumns.split(' ').length)).toBeGreaterThan(sparseHistory);
      await historyDensity.press('Home');
      await history.getByRole('textbox', { name: '搜索生成记录', exact: true }).fill('验收角色 1');
      await expect(history.locator('.generation-history-card')).toHaveCount(1);
      await history.getByRole('textbox', { name: '搜索生成记录', exact: true }).fill('');
      await history.getByRole('button', { name: '仅已采用', exact: true }).click();
      await expect(history.locator('.generation-history-card')).toHaveCount(4);
      await history.getByRole('button', { name: '仅已采用', exact: true }).click();
      await history.getByRole('combobox', { name: '时间排序', exact: true }).selectOption('asc');
      await history.getByRole('combobox', { name: '时间排序', exact: true }).selectOption('desc');
      await history.getByRole('button', { name: /^视频/ }).click();
      await expect(history.locator('.generation-history-card')).toHaveCount(0);
      await history.getByRole('button', { name: '清除筛选', exact: true }).click();
      await expect(history.locator('.generation-history-card')).toHaveCount(6);
      await capture(page, history, 'history');
      await page.keyboard.press('Escape');
      await expect(history).toHaveCount(0);
      await expect(page.getByRole('button', { name: '生成历史', exact: true })).toBeFocused();
      await page.getByRole('button', { name: '角色造型', exact: true }).click();
      const characters = page.getByRole('dialog', { name: '角色造型', exact: true });
      await expect(characters).toBeVisible();
      expect(await characters.evaluate(element => getComputedStyle(element).backgroundColor)).toBe('rgb(36, 36, 36)');
      await expect(characters.locator('.character-library-card')).toHaveCount(7);
      const roleDensity = characters.getByRole('slider', { name: '角色每行显示数量', exact: true });
      await roleDensity.focus();
      await roleDensity.press('Home');
      const sparseRoles = await characters.locator('.character-library-grid').evaluate(element => getComputedStyle(element).gridTemplateColumns.split(' ').length);
      await roleDensity.press('End');
      await expect.poll(() => characters.locator('.character-library-grid').evaluate(element => getComputedStyle(element).gridTemplateColumns.split(' ').length)).toBeGreaterThan(sparseRoles);
      await characters.getByRole('combobox', { name: '角色状态', exact: true }).selectOption('empty');
      await expect(characters.locator('.character-library-card')).toHaveCount(1);
      await characters.getByRole('combobox', { name: '角色状态', exact: true }).selectOption('ready');
      await expect(characters.locator('.character-library-card')).toHaveCount(6);
      await characters.getByRole('combobox', { name: '角色状态', exact: true }).selectOption('all');
      await characters.getByRole('textbox', { name: '搜索人物', exact: true }).fill('没有这位人物');
      await expect(characters.getByRole('button', { name: '定位到画布', exact: true })).toBeDisabled();
      await characters.getByRole('button', { name: '清除筛选', exact: true }).click();
      await characters.getByRole('button', { name: '大图浏览', exact: true }).click();
      await expect(characters.locator('.character-library-gallery')).toBeVisible();
      await characters.getByRole('button', { name: '下一个角色', exact: true }).click();
      await characters.getByRole('button', { name: '网格浏览', exact: true }).click();
      await capture(page, characters, 'characters');
      await characters.getByRole('tab', { name: '官方角色库', exact: true }).click();
      await expect(characters).toContainText('官方角色库还没有开放');
      await expect(characters.locator('.character-library-card')).toHaveCount(0);
      await characters.getByRole('button', { name: '查看我的角色库', exact: false }).click();
      if (size.width === 1440) await page.mouse.click(2, 2);
      else await page.keyboard.press('Escape');
      await expect(characters).toHaveCount(0);
      await expect(page.getByRole('button', { name: '角色造型', exact: true })).toBeFocused();
      await page.getByRole('button', { name: '帮助与教程', exact: true }).click();
      await page.getByRole('menuitem', { name: '使用教程', exact: true }).click();
      const tutorial = page.getByRole('dialog', { name: '使用教程', exact: true });
      await expect(tutorial).toBeVisible();
      await capture(page, tutorial, 'tutorial');
      await tutorial.getByRole('navigation', { name: '教程主题', exact: true }).getByRole('button', { name: /生成历史/ }).click();
      const read = tutorial.getByRole('button', { name: '标记为已读', exact: true });
      await read.click();
      await expect(tutorial.getByRole('button', { name: '已标为已读', exact: true })).toHaveAttribute('aria-pressed', 'true');
      await tutorial.getByRole('button', { name: '查看生成历史', exact: true }).click();
      await expect(tutorial).toHaveCount(0);
      await expect(history).toBeVisible();
      await expect(page.getByRole('dialog')).toHaveCount(1);
      await page.keyboard.press('Escape');
      await expect(history).toHaveCount(0);
      await page.reload();
      await page.getByRole('button', { name: '帮助与教程', exact: true }).click();
      await page.getByRole('menuitem', { name: '使用教程', exact: true }).click();
      await expect(tutorial).toBeVisible();
      await expect(tutorial.getByRole('button', { name: '已标为已读', exact: true })).toHaveAttribute('aria-pressed', 'true');
      await page.keyboard.press('Escape');
      await expect(tutorial).toHaveCount(0);
      await expect(page.getByRole('button', { name: '帮助与教程', exact: true })).toBeFocused();
      if (size.width === 1440) {
        await page.getByRole('button', { name: '帮助与教程', exact: true }).click();
        await page.getByRole('menuitem', { name: '使用教程', exact: true }).click();
        await tutorial.getByRole('navigation', { name: '教程主题', exact: true }).getByRole('button', { name: /素材与角色/ }).click();
        await tutorial.getByRole('button', { name: '打开项目素材', exact: true }).click();
        await expect(tutorial).toHaveCount(0);
        await expect(page.getByRole('region', { name: '项目素材', exact: true })).toBeVisible();
        await page.getByRole('tab', { name: '工作流', exact: true }).click();
      }
      const after = await projectSnapshot(page, projectId);
      expect(after.entities).toEqual(original.entities);
      expect(after.takes).toEqual(original.takes);
      expect(after.boardItems).toEqual(original.boardItems);
      expect(runtime).toEqual([]);
      expect(errors).toEqual([]);
    });
  });
}
