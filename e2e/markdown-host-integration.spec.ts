import { expect, test, type Locator, type Page, type TestInfo } from '@playwright/test';
import { prepare, recordLedger } from './help-test-fixtures';
import { skills } from '../web/lib/studio';
import { compileSkillDocument } from '../web/lib/orafo/skill-content';

const widths = [1280, 720, 390, 320];
const paragraph = '这一段保留创作背景、角色动机、具体行动与检查依据，让长文阅读可以核到真实末尾，而不是截断后的摘要。';
const messageBody = '# 长文阅读验收\n\n[跳到第二章](#second-section)\n\n'
  + Array.from({ length: 12 }, (_, index) => `前段 ${index + 1}。${paragraph}`).join('\n\n')
  + '\n\n## Second section\n\n这里是必须避开固定工具栏的章节目标。[^evidence]\n\n'
  + Array.from({ length: 14 }, (_, index) => `后段 ${index + 1}。${paragraph}`).join('\n\n')
  + '\n\n| 原始对象 | 当前边界 |\n| --- | --- |\n| 阅读样本 | 没有发布或采用 |\n\n[^evidence]: 这是同源脚注，返回正文仍保留消息路由。\n\n**END：原始正文末尾完整保留。**';
const message = {
  id: '4f66f608-4638-4c20-884e-470713a734d2', kind: 'notice', title: '只读长文消息', summary: '隔离普通 App 的已保存消息读取样本，不是真实用户发布记录。',
  body: messageBody, modelId: '', replacementModelId: '', subject: 'studio', action: 'none', pinned: false,
  publishedAt: '2026-10-26T00:00:00Z', read: false, revision: 7,
};

async function assertInlineLauncher(page: Page) {
  const launcher = page.locator('.xiaopai-inline-launcher .xiaopai-launcher');
  await expect(launcher).toHaveCount(1);
  await expect(page.locator('.xiaopai-launcher:visible')).toHaveCount(1);
  await expect(page.locator('.xiaopai-surface .xiaopai-launcher')).toHaveCount(0);
  await launcher.click();
  await expect(page.locator('section[aria-label="小拍页面助手"]')).toBeVisible();
  await expect(launcher).toHaveAttribute('aria-expanded', 'true');
  await launcher.click();
  await expect(page.locator('section[aria-label="小拍页面助手"]')).toBeHidden();
  await expect(launcher).toHaveAttribute('aria-expanded', 'false');
  await expect(page.locator('.xiaopai-launcher:visible')).toHaveCount(1);
}

async function assertNoPageOverflow(page: Page) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(1);
}

async function followAnchor(page: Page, link: Locator, testInfo: TestInfo, name: string) {
  const targetId = await link.getAttribute('data-markdown-target');
  expect(targetId).toBeTruthy();
  const target = page.locator(`[id="${targetId}"]`);
  await link.click();
  await expect(target).toBeFocused();
  const geometry = () => target.evaluate(element => {
    const targetBox = element.getBoundingClientRect();
    const toolbar = element.closest('.platform-message-reading')!.querySelector('.platform-message-reading-toolbar')!;
    const toolbarBox = toolbar.getBoundingClientRect();
    const toolbarVisible = toolbarBox.bottom > 0 && toolbarBox.top < innerHeight;
    const hit = document.elementFromPoint(targetBox.left + Math.min(targetBox.width / 2, 20), targetBox.top + Math.min(targetBox.height / 2, 2));
    return { targetTop: targetBox.top, targetBottom: targetBox.bottom, toolbarTop: toolbarBox.top, toolbarBottom: toolbarBox.bottom, toolbarVisible, hitTarget: !!hit && element.contains(hit), hash: location.hash };
  });
  const initial = await geometry();
  await testInfo.attach(name, { body: Buffer.from(JSON.stringify(initial)), contentType: 'application/json' });
  await expect.poll(async () => { const box = await geometry(); return box.targetTop - (box.toolbarVisible ? box.toolbarBottom : 0); }).toBeGreaterThanOrEqual(initial.toolbarVisible ? 8 : 0);
  await expect.poll(async () => (await geometry()).hitTarget).toBe(true);
  expect((await geometry()).hash).toBe('#messages');
}

for (const width of widths) {
  test(`普通 Skill 正文、头部和单 inline 入口 ${width}`, async ({ page }, testInfo) => {
    await page.setViewportSize({ width, height: 840 });
    const f = await prepare(page, { startPath: '/#skill/hit-writer', savedDraft: '' });
    try {
      const root = page.locator('.skill-detail.skill-redesign');
      await expect(root.locator('.skill-head h1')).toBeVisible();
      const header = await root.evaluate(element => {
        const rect = (selector: string) => { const box = element.querySelector(selector)!.getBoundingClientRect(); return { x: box.x, y: box.y, bottom: box.bottom }; };
        return { copy: rect('.skill-head-copy'), heading: rect('.skill-head h1'), actions: rect('.skill-head-actions'), back: rect('.skill-back') };
      });
      await testInfo.attach('header', { body: Buffer.from(JSON.stringify(header)), contentType: 'application/json' });
      if (width === 720) {
        expect(header.actions.y).toBeGreaterThanOrEqual(header.copy.bottom + 8);
        expect(Math.abs(header.actions.x - header.copy.x)).toBeLessThanOrEqual(1);
        expect(Math.abs(header.heading.y - header.back.y)).toBeLessThanOrEqual(8);
      }
      const primary = await root.locator('.skill-open-use').evaluate(element => {
        const button = element.getBoundingClientRect(), range = document.createRange();
        range.selectNodeContents(element);
        const text = range.getBoundingClientRect();
        return { buttonLeft: button.left, buttonRight: button.right, buttonWidth: button.width, textLeft: text.left, textRight: text.right, textWidth: text.width };
      });
      await testInfo.attach('primary-label', { body: Buffer.from(JSON.stringify(primary)), contentType: 'application/json' });
      expect(primary.textLeft).toBeGreaterThanOrEqual(primary.buttonLeft + 1);
      expect(primary.textRight).toBeLessThanOrEqual(primary.buttonRight - 1);
      await assertInlineLauncher(page);
      await root.getByRole('button', { name: '完整指令', exact: true }).click();
      const viewer = root.locator('.markdown-viewer');
      await expect(viewer).toHaveCount(1);
      await expect(viewer.locator('.markdown-content')).toContainText('怎样检查');
      const style = await viewer.locator('.markdown-content p').first().evaluate(element => {
        const css = getComputedStyle(element); return { fontSize: css.fontSize, fontWeight: css.fontWeight, lineHeight: css.lineHeight };
      });
      expect(style).toEqual({ fontSize: '16px', fontWeight: '400', lineHeight: '28px' });
      await viewer.getByRole('button', { name: '原文', exact: true }).click();
      const canonical = compileSkillDocument(skills.find(item => item.id === 'hit-writer')!);
      expect(await viewer.locator('.markdown-viewer-source').textContent()).toBe(canonical);
      await viewer.getByRole('button', { name: '阅读', exact: true }).click();
      await viewer.locator('.markdown-content > :last-child').scrollIntoViewIfNeeded();
      await expect(viewer.locator('.markdown-content > :last-child')).toBeVisible();
      expect(new URL(page.url()).hash).toBe('#skill/hit-writer');
      await root.locator('.skill-open-use').click();
      const dialog = page.getByRole('dialog', { name: '用于你的创作', exact: true });
      await expect(dialog).toBeVisible();
      await expect(dialog.locator('.skill-idea-label')).toContainText('0 / 600');
      await expect(dialog.locator('textarea')).toHaveAttribute('aria-invalid', 'false');
      await page.keyboard.press('Escape');
      await expect(dialog).toBeHidden();
      await assertNoPageOverflow(page);
      expect(f.ledger.writes).toEqual([]);
      expect(f.ledger.unhandled).toEqual([]);
      expect(f.ledger.pageErrors).toEqual([]);
      await testInfo.attach('ordinary-skill', { body: await page.screenshot(), contentType: 'image/png' });
    } finally { await recordLedger({ page }, testInfo); }
  });

  test(`普通消息正文锚点、脚注和单 inline 入口 ${width}`, async ({ page }, testInfo) => {
    await page.setViewportSize({ width, height: 840 });
    const f = await prepare(page, { savedDraft: '' });
    await page.route('**/api/v1/messages**', async route => {
      if (route.request().method() !== 'GET') return route.fallback();
      const url = new URL(route.request().url());
      if (url.pathname !== '/api/v1/messages' && url.pathname !== '/api/v1/messages/unread') return route.fallback();
      f.ledger.reads.push(url.pathname + url.search);
      return route.fulfill({ json: url.pathname.endsWith('/unread') ? { count: 1 } : { items: [message], unread: 1, truncated: false } });
    });
    try {
      await page.evaluate(() => { location.hash = '#messages'; });
      await expect(page.locator('.platform-messages')).toBeVisible();
      await assertInlineLauncher(page);
      await page.locator('.platform-message-row').filter({ hasText: message.title }).click();
      const body = page.locator('.platform-message-body');
      await expect(body).toContainText('END：原始正文末尾完整保留。');
      await expect(page.locator('.platform-message-read-status')).toContainText('未读');
      const style = await body.locator('p').first().evaluate(element => {
        const css = getComputedStyle(element); return { fontSize: css.fontSize, fontWeight: css.fontWeight, lineHeight: css.lineHeight };
      });
      expect(style).toEqual({ fontSize: '16px', fontWeight: '400', lineHeight: '28px' });
      await followAnchor(page, body.getByRole('link', { name: '跳到第二章', exact: true }), testInfo, 'chapter-anchor');
      await followAnchor(page, body.locator('[data-footnote-ref]').first(), testInfo, 'footnote-anchor');
      await followAnchor(page, body.locator('[data-footnote-backref]').first(), testInfo, 'footnote-backref');
      await assertNoPageOverflow(page);
      expect(f.ledger.writes).toEqual([]);
      expect(f.ledger.unhandled).toEqual([]);
      expect(f.ledger.pageErrors).toEqual([]);
      expect(message.read).toBe(false);
      await testInfo.attach('ordinary-message', { body: await page.screenshot(), contentType: 'image/png' });
    } finally { await recordLedger({ page }, testInfo); }
  });
}
