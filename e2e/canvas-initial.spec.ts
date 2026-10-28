import { mkdir } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import { expect, test, type Locator, type Page } from '@playwright/test';
import { projectSnapshot, signIn } from './helpers';

const evidence = fileURLToPath(new URL('../evidence/canvas-initial-20261018/final/', import.meta.url));
const sizes = [
  { width: 2545, height: 1199 },
  { width: 1440, height: 900 },
  { width: 390, height: 844 },
  { width: 320, height: 640 },
];
const entries = ['图片生成', '视频生成', '音频生成', '剧本生成', '智能剪辑'];
const suggestions = ['选择 Skill 开始创作', '从灵感开始剧本原创', '从故事开始改编'];
const workspace = (page: Page) => page.locator('.free-workspace');
const assistant = (page: Page) => page.getByRole('complementary', { name: '创作助手', exact: true });
const instruction = (page: Page) => assistant(page).getByRole('textbox', { name: '给创作助手的要求', exact: true });
const dock = (page: Page) => page.locator('.canvas-tool-dock');

async function bounds(target: Locator) {
  await expect(target).toBeVisible();
  const value = await target.boundingBox();
  expect(value, 'the control has a rendered box').not.toBeNull();
  return value!;
}

async function touchTarget(target: Locator) {
  const box = await bounds(target);
  expect(box.width, 'primary touch target width').toBeGreaterThanOrEqual(44);
  expect(box.height, 'primary touch target height').toBeGreaterThanOrEqual(44);
}

async function noHorizontalOverflow(page: Page) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth + 1), 'page horizontal overflow').toBe(true);
  expect(await workspace(page).evaluate(element => element.scrollWidth <= element.clientWidth + 1), 'canvas horizontal overflow').toBe(true);
  if (await assistant(page).isVisible()) {
    expect(await assistant(page).evaluate(element => element.scrollWidth <= element.clientWidth + 1), 'assistant horizontal overflow').toBe(true);
  }
}

async function mode(page: Page, name: '工作流' | '故事板') {
  const tab = page.getByRole('tab', { name, exact: true });
  if (await tab.isVisible()) await tab.click();
  else await page.locator('.workspace-mobile-modes').getByRole('button', { name, exact: true }).click();
  await expect(workspace(page)).toHaveClass(name === '工作流' ? /workspace-workflow/ : /workspace-dialogue/);
}

async function bottomDock(page: Page) {
  const root = await bounds(workspace(page));
  const bar = await bounds(dock(page));
  expect(bar.width, 'tools stay in a horizontal dock').toBeGreaterThan(bar.height * 3);
  expect(root.y + root.height - bar.y - bar.height, 'dock stays near the canvas bottom').toBeLessThanOrEqual(24);
  expect(bar.x).toBeGreaterThanOrEqual(root.x);
  expect(bar.x + bar.width).toBeLessThanOrEqual(root.x + root.width + 1);
  return bar;
}

async function screenshot(page: Page, name: string, size: { width: number; height: number }) {
  await noHorizontalOverflow(page);
  await expect(page.locator('[data-sonner-toast]')).toHaveCount(0, { timeout: 12_000 });
  await page.mouse.move(-10, -10);
  await page.screenshot({ path: `${evidence}/${size.width}x${size.height}-${name}.png`, animations: 'disabled' });
}

async function layoutIdentity(page: Page, projectId: string) {
  const snapshot = await projectSnapshot(page, projectId);
  return {
    entities: (snapshot.entities as { id: string }[]).map(entity => entity.id).sort(),
    items: (snapshot.boardItems as { entityId: string; x: number; y: number }[])
      .map(item => ({ entityId: item.entityId, x: item.x, y: item.y }))
      .sort((a, b) => a.entityId.localeCompare(b.entityId)),
  };
}

for (const size of sizes) {
  test.describe(`canvas initial ${size.width}x${size.height}`, () => {
    test.use({ viewport: size, hasTouch: size.width <= 390 });

    test('storyboard, collapsed workflow and floating dialogue preserve the same blank canvas and draft', async ({ page }) => {
      await mkdir(evidence, { recursive: true });
      const errors: string[] = [];
      const modelRequests: string[] = [];
      page.on('pageerror', error => errors.push(error.message));
      // Guard this navigation-only acceptance test against accidental paid calls.
      await page.route(/\/api\/v1\/runtime\/runs(?:\?.*)?$/, async route => {
        if (route.request().method() !== 'POST') return route.fallback();
        modelRequests.push(route.request().postData() ?? '');
        await route.fulfill({ status: 409, json: { code: 'unexpected_generation_during_initial_canvas_test' } });
      });
      // Creation uses the existing sidebar action, which creates blank:true.
      // Each run owns its new project; shared samples are never edited.
      await page.setViewportSize({ width: 1440, height: 900 });
      const projectsLoaded = page.waitForResponse(response => response.request().method() === 'GET' && new URL(response.url()).pathname === '/api/v1/projects/page' && response.ok());
      await signIn(page, { waitForIdle: false });
      await projectsLoaded;
      await page.getByRole('button', { name: '画布工作台：打开空白画布开始创作', exact: true }).click();
      await expect(workspace(page)).toHaveClass(/workspace-start/);
      await expect(workspace(page)).toHaveClass(/workspace-dialogue/);
      const projectId = await page.evaluate(() => location.hash.replace('#editor/', ''));
      expect(projectId).not.toBe('');
      await page.getByRole('textbox', { name: '项目名称', exact: true }).fill(`[验收] 画布初始态 ${size.width} ${Date.now()}`);
      await page.getByRole('textbox', { name: '项目名称', exact: true }).blur();
      const initialLayout = await layoutIdentity(page, projectId);
      await page.setViewportSize(size);

      const root = await bounds(workspace(page));
      const conversation = await bounds(assistant(page));
      expect(Math.abs(conversation.x - root.x), 'empty storyboard starts at the left edge').toBeLessThanOrEqual(2);
      expect(Math.abs(conversation.width - root.width), 'empty storyboard uses the full canvas width').toBeLessThanOrEqual(2);
      await expect(page.locator('.workspace-assets.is-rail')).toHaveCount(0);
      await expect(page.getByRole('button', { name: '故事板项目素材', exact: true })).toHaveCount(0);
      const welcome = assistant(page).locator('.workspace-start-welcome');
      await expect(welcome.getByRole('heading', { name: '让 ORAFO 辅助你的无限创意', exact: true })).toBeVisible();
      await expect(welcome.getByRole('button')).toHaveCount(3);
      for (const name of suggestions) await expect(welcome.getByRole('button', { name, exact: true })).toBeVisible();
      await expect(page.getByRole('button', { name: /批量创建分镜/ })).toHaveCount(0);
      await expect(page.locator('article.free-node:visible')).toHaveCount(0);
      const composer = await bounds(assistant(page).locator('.workspace-compose-surface'));
      expect(Math.abs(composer.x + composer.width / 2 - root.x - root.width / 2), 'composer is centered').toBeLessThanOrEqual(2);
      if (size.width <= 390) {
        for (const name of suggestions) await touchTarget(welcome.getByRole('button', { name, exact: true }));
        await touchTarget(page.getByRole('tab', { name: '工作流', exact: true }));
        await touchTarget(page.getByRole('tab', { name: '故事板', exact: true }));
      }
      await screenshot(page, 'storyboard', size);

      await mode(page, '工作流');
      await expect(workspace(page)).toHaveClass(/chat-collapsed/);
      await expect(assistant(page)).toBeHidden();
      const start = page.getByRole('region', { name: '开始画布创作', exact: true });
      for (const name of entries) await expect(start.getByRole('button', { name, exact: true })).toBeVisible();
      await expect(start.getByRole('button')).toHaveCount(5);
      await expect(page.locator('.canvas-zoom .zoom-value')).toHaveText('100%');
      const closedDock = await bottomDock(page);
      const reopen = page.getByRole('button', { name: '打开创作对话', exact: true });
      const orb = await bounds(reopen);
      if (size.width > 390) {
        expect(orb.x, 'reopen orb sits beside the dock').toBeGreaterThanOrEqual(closedDock.x + closedDock.width);
        expect(orb.x - closedDock.x - closedDock.width, 'reopen orb stays close to the dock').toBeLessThanOrEqual(32);
        expect(Math.abs(orb.y + orb.height / 2 - closedDock.y - closedDock.height / 2), 'reopen orb aligns with the dock').toBeLessThanOrEqual(6);
      } else {
        expect(orb.y + orb.height, 'mobile reopen orb leaves the touch toolbar clear').toBeLessThanOrEqual(closedDock.y - 8);
        expect(root.x + root.width - orb.x - orb.width, 'mobile reopen orb stays near the right edge').toBeLessThanOrEqual(16);
      }
      if (size.width <= 390) {
        await touchTarget(reopen);
        for (const name of entries) await touchTarget(start.getByRole('button', { name, exact: true }));
        await touchTarget(dock(page).getByRole('button', { name: '添加节点', exact: true }));
        await page.keyboard.press('Escape');
      }
      await screenshot(page, 'workflow-collapsed', size);
      await start.getByRole('button', { name: '智能剪辑', exact: true }).click();
      await expect(page.getByText(/智能剪辑还没有接上/)).toBeVisible();

      await reopen.click();
      await expect(assistant(page)).toBeVisible();
      await expect(workspace(page)).not.toHaveClass(/chat-collapsed/);
      const floating = await bounds(assistant(page));
      expect(floating.x + floating.width).toBeLessThanOrEqual(root.x + root.width);
      expect(root.x + root.width - floating.x - floating.width, 'float stays against the right edge').toBeLessThanOrEqual(24);
      const floatBottom = root.y + root.height - floating.y - floating.height;
      if (size.width > 390) expect(floatBottom, 'float stays near the bottom').toBeLessThanOrEqual(24);
      else {
        expect(floatBottom, 'mobile float leaves the touch toolbar clear').toBeGreaterThanOrEqual(64);
        expect(floatBottom, 'mobile float stays above the toolbar').toBeLessThanOrEqual(80);
      }
      if (size.width > 390) expect(floating.width, 'float leaves the canvas visible').toBeLessThan(root.width * 0.45);
      await screenshot(page, 'workflow-floating', size);

      await assistant(page).getByRole('button', { name: '收起对话浮窗', exact: true }).click();
      await start.getByRole('button', { name: '图片生成', exact: true }).click();
      await expect(page.getByRole('complementary', { name: '图片创作', exact: true })).toBeVisible();
      expect(await layoutIdentity(page, projectId), 'opening a media composer creates no nodes').toEqual(initialLayout);
      await page.getByRole('button', { name: '回到对话', exact: true }).click();
      const draft = `保留未发送的画布草稿 ${size.width}，先讨论雨夜码头的光线。`;
      await instruction(page).fill(draft);
      if (size.width > 390) {
        await assistant(page).getByRole('button', { name: '切换为侧栏', exact: true }).click();
        const sidebar = await bounds(assistant(page));
        expect(sidebar.y, 'sidebar extends above the floating window').toBeLessThan(floating.y);
        expect(Math.abs(sidebar.y - root.y), 'docked conversation starts at the top').toBeLessThanOrEqual(2);
        expect(Math.abs(sidebar.y + sidebar.height - root.y - root.height), 'docked conversation fills the right side').toBeLessThanOrEqual(2);
        expect(Math.abs(sidebar.x + sidebar.width - root.x - root.width)).toBeLessThanOrEqual(2);
        const preview = await bounds(page.getByRole('button', { name: '预览', exact: true }));
        expect(preview.x + preview.width, 'preview stays on the canvas').toBeLessThanOrEqual(sidebar.x + 1);
        const viewSwitch = await bounds(page.getByRole('tablist', { name: '画布显示方式', exact: true }));
        expect(viewSwitch.x + viewSwitch.width, 'view switch stays on the canvas').toBeLessThanOrEqual(sidebar.x + 1);
        await page.screenshot({ path: `${evidence}/${size.width}x${size.height}-workflow-dock.png`, animations: 'disabled' });
        await expect(instruction(page)).toHaveValue(draft);
        await assistant(page).getByRole('button', { name: '切换为浮窗', exact: true }).click();
      }
      const openDock = await bottomDock(page);
      if (size.width <= 390) await touchTarget(assistant(page).getByRole('button', { name: '收起对话浮窗', exact: true }));
      await assistant(page).getByRole('button', { name: '收起对话浮窗', exact: true }).click();
      const afterCollapse = await bottomDock(page);
      expect(Math.abs(afterCollapse.x - openDock.x), 'collapse preserves dock position').toBeLessThanOrEqual(1);
      expect(Math.abs(afterCollapse.y - openDock.y), 'collapse preserves dock position').toBeLessThanOrEqual(1);
      await page.reload();
      await expect(workspace(page)).toHaveClass(/workspace-workflow/);
      await expect(workspace(page)).toHaveClass(/chat-collapsed/);
      await reopen.click();
      await expect(instruction(page)).toHaveValue(draft);
      await mode(page, '故事板');
      await expect(instruction(page)).toHaveValue(draft);
      await page.reload();
      await expect(workspace(page)).toHaveClass(/workspace-dialogue/);
      await expect(instruction(page)).toHaveValue(draft);
      expect(await layoutIdentity(page, projectId), 'view changes and drafts preserve node positions').toEqual(initialLayout);
      await noHorizontalOverflow(page);

      // A deliberate local edit exits the start state; the normal storyboard
      // material rail and a node's Agent action must then work again.
      await mode(page, '工作流');
      await assistant(page).getByRole('button', { name: '收起对话浮窗', exact: true }).click();
      const count = await page.locator('article.graph-shot').count();
      await dock(page).getByRole('button', { name: '添加节点', exact: true }).click();
      await page.getByRole('menuitem', { name: '视频', exact: true }).click();
      await expect(workspace(page)).not.toHaveClass(/workspace-start/);
      await expect(page.locator('article.graph-shot')).toHaveCount(count + 1);
      const added = page.locator('article.graph-shot.free-node-selected');
      await added.hover();
      await added.getByRole('button', { name: 'Agent', exact: true }).click({ timeout: 10_000 });
      await expect(assistant(page)).toBeVisible();
      await expect(workspace(page)).not.toHaveClass(/chat-collapsed/);
      await mode(page, '故事板');
      if (size.width <= 390) await page.getByRole('button', { name: '故事板项目素材', exact: true }).click();
      await expect(page.locator('.workspace-assets.is-rail')).toBeVisible();
      await noHorizontalOverflow(page);
      await screenshot(page, 'started-storyboard', size);
      expect(modelRequests, 'initial canvas interactions never dispatch generation').toEqual([]);
      expect(errors, 'no browser runtime errors').toEqual([]);
    });
  });
}
