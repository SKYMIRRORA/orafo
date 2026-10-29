import { mkdir } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import { expect, test } from '@playwright/test';
import { signIn } from './helpers';

const evidence = process.env.ORAFO_SHORTCUT_EVIDENCE_DIR ?? fileURLToPath(new URL('../evidence/canvas-shortcuts-20261018/', import.meta.url));

for (const size of [
  { width: 2545, height: 1199 },
  { width: 2048, height: 983 },
  { width: 1440, height: 900 },
  { width: 1024, height: 768 },
  { width: 390, height: 844 },
  { width: 320, height: 640 },
]) {
  test.describe(`shortcuts ${size.width}`, () => {
    test.use({ viewport: size, hasTouch: size.width <= 390 });
    test('anchored reference, responsive scrolling and keyboard focus', async ({ page }) => {
      await mkdir(evidence, { recursive: true });
      const errors: string[] = [];
      const generation: string[] = [];
      page.on('pageerror', error => errors.push(error.message));
      await page.route('**/__orafo/dev-session', route => route.fulfill({ status: 404, json: {} }));
      await page.route(/\/api\/v1\/runtime\/runs(?:\?.*)?$/, route => {
        if (route.request().method() !== 'POST') return route.fallback();
        generation.push(route.request().postData() ?? '');
        return route.fulfill({ status: 409, json: { code: 'unexpected_generation' } });
      });
      await page.setViewportSize({ width: 1440, height: 900 });
      await signIn(page);
      await page.getByRole('button', { name: '画布工作台：打开空白画布开始创作', exact: true }).click();
      await expect(page.locator('.free-workspace')).toHaveClass(/workspace-start/);
      await page.getByRole('tab', { name: '工作流', exact: true }).click();
      await page.setViewportSize(size);
      const trigger = page.getByRole('button', { name: '画布快捷键', exact: true });
      const panel = page.getByRole('dialog', { name: '画布快捷键', exact: true });
      const close = page.getByRole('button', { name: '关闭快捷键', exact: true });
      await trigger.click();
      await expect(panel).toBeVisible();
      await expect(close).toBeFocused();
      await expect(trigger).toHaveAttribute('aria-expanded', 'true');
      for (const name of ['创作', '缩放', '移动画布', '其他']) await expect(panel.getByRole('heading', { name, exact: true })).toBeAttached();
      await expect(panel.getByText('成组', { exact: true })).toHaveCount(0);
      const box = (await panel.boundingBox())!;
      expect(box.x).toBeGreaterThanOrEqual(15);
      expect(box.y).toBeGreaterThanOrEqual(15);
      expect(box.x + box.width).toBeLessThanOrEqual(size.width - 15);
      expect(box.y + box.height).toBeLessThanOrEqual(size.height - 15);
      expect(await panel.evaluate(element => element.scrollWidth <= element.clientWidth)).toBe(true);
      expect(await panel.locator('.canvas-shortcut-grid').evaluate(element => element.scrollWidth <= element.clientWidth)).toBe(true);
      const columns = await panel.locator('.canvas-shortcut-grid').evaluate(element => getComputedStyle(element).gridTemplateColumns.split(' ').length);
      expect(columns).toBe(size.width > 1100 ? 4 : size.width > 540 ? 2 : 1);
      if (size.width > 1100) {
        expect(box.width).toBe(Math.min(1440, size.width - 64));
        expect(box.height).toBeGreaterThanOrEqual(546);
        expect(await panel.locator('.canvas-shortcut-label').first().evaluate(element => getComputedStyle(element).fontSize)).toBe('16px');
        expect((await panel.locator('kbd').first().boundingBox())!.height).toBe(34);
      }
      if (size.width <= 390) {
        const target = (await close.boundingBox())!;
        expect(target.width).toBeGreaterThanOrEqual(44);
        expect(target.height).toBeGreaterThanOrEqual(44);
      }
      await page.mouse.move(0, 0);
      await expect(page.locator('[data-sonner-toast]')).toHaveCount(0, { timeout: 12_000 });
      await page.screenshot({ path: `${evidence}/${size.width}x${size.height}.png`, animations: 'disabled' });
      await panel.getByText('保存', { exact: true }).scrollIntoViewIfNeeded();
      await expect(panel.getByText('保存', { exact: true })).toBeVisible();
      await close.click();
      await expect(panel).toHaveCount(0);
      await expect(trigger).toBeFocused();
      await trigger.click();
      await trigger.click();
      await expect(panel).toHaveCount(0);
      await page.keyboard.press('?');
      await expect(panel).toBeVisible();
      await page.keyboard.press('n');
      await expect(page.locator('article.free-node:visible')).toHaveCount(0);
      await page.keyboard.press('Escape');
      await expect(panel).toHaveCount(0);
      await expect(trigger).toBeFocused();
      await trigger.click();
      const title = page.getByRole('textbox', { name: '项目名称', exact: true });
      // Taller responsive panels can overlap the header; click the visible canvas margin.
      if (size.width <= 1100) await page.mouse.click(5, 120);
      else await title.click();
      await expect(panel).toHaveCount(0);
      if (size.width > 1100) await expect(title).toBeFocused();
      if (size.width === 1440) {
        await page.getByRole('tab', { name: '故事板', exact: true }).click();
        const more = page.getByRole('button', { name: '项目更多操作', exact: true });
        await more.click();
        await page.getByRole('menuitem', { name: '快捷键', exact: false }).click();
        await expect(panel).toBeVisible();
        await expect(close).toBeFocused();
        await close.click();
        await expect(more).toBeFocused();
      }
      expect(generation).toEqual([]);
      expect(errors).toEqual([]);
    });
  });
}
