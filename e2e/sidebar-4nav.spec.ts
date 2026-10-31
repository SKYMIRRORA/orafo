import { test, expect, type Page } from '@playwright/test';
import { mkdir } from 'node:fs/promises';

const evidence = '.local/web5-sidebar-reconcile';
const primaryLabels = ['首页', '项目', '发现', 'Bot/助手'];
const diagnostics = new WeakMap<Page, { errors: string[]; rejected: string[] }>();
const primary = (page: Page) => page.getByRole('navigation', { name: '主导航', exact: true });
async function four(page: Page, selected: string) {
  const nav = primary(page);
  await expect(nav.getByRole('button')).toHaveCount(4);
  await expect(nav.getByRole('button')).toHaveText(primaryLabels);
  for (const label of primaryLabels) await expect(nav.getByRole('button', { name: label, exact: true })).toBeVisible();
  await expect(nav.locator('[aria-current="page"]')).toHaveAttribute('aria-label', selected);
}
async function discovery(page: Page) {
  const nav = page.getByRole('navigation', { name: '发现二级导航' });
  await expect(nav.getByRole('link')).toHaveText(['知识库', '创意示例', '社区', '素材', '创作管理员']);
  return nav;
}
async function stableDrawer(page: Page) {
  const sheet = page.locator('[data-slot="sidebar"][data-mobile="true"]');
  await expect.poll(async () => {
    const box = await sheet.boundingBox();
    return !!box && Math.abs(box.x) < 1 && box.width >= 280 && box.width <= 300;
  }).toBe(true);
  await expect.poll(() => primary(page).getByRole('button').evaluateAll(nodes => nodes.every(node => {
    const box = node.getBoundingClientRect();
    const x = box.left + box.width / 2;
    const y = box.top + box.height / 2;
    return box.left >= 0 && box.right <= innerWidth && box.top >= 0 && box.bottom <= innerHeight && document.elementFromPoint(x, y)?.closest('button') === node;
  }))).toBe(true);
}

test.beforeEach(async ({ page }) => {
  await mkdir(evidence, { recursive: true });
  const errors: string[] = [];
  const rejected: string[] = [];
  diagnostics.set(page, { errors, rejected });
  page.on('pageerror', error => errors.push(error.message));
  await page.route('**/*', route => {
    const request = route.request();
    const url = new URL(request.url());
    if (url.origin === 'http://127.0.0.1:54084' && request.method() === 'GET' && !url.pathname.startsWith('/api')) return route.continue();
    rejected.push(request.method() + ' ' + request.url());
    return route.abort();
  });
});
test.afterEach(async ({ page }) => {
  expect(diagnostics.get(page)?.errors).toEqual([]);
  expect(diagnostics.get(page)?.rejected).toEqual([]);
});

for (const mode of ['agent', 'bot']) test(`${mode}: four permanent entries and every secondary callback`, async ({ page }) => {
  await page.goto('/?mode=' + mode);
  await expect(page.getByTestId('mode')).toHaveText(mode);
  await four(page, '首页');
  await page.getByRole('button', { name: '首页新建菜单' }).click();
  await page.getByRole('menuitem', { name: '新建创作', exact: true }).click();
  await expect(page.getByTestId('action')).toHaveText('new');
  await page.getByRole('button', { name: '首页新建菜单' }).click();
  await page.getByRole('menuitem', { name: '空白画布', exact: true }).click();
  await expect(page.getByTestId('action')).toHaveText('blank');
  await primary(page).getByRole('button', { name: '项目', exact: true }).click();
  await four(page, '项目');
  await page.getByRole('button', { name: '进入隔离项目工作台' }).click();
  await page.getByRole('button', { name: '项目工作台添加' }).click();
  await page.getByRole('menuitem', { name: /3D导演台/ }).click();
  await expect(page.getByTestId('action')).toHaveText('canvas:director');
  await four(page, '项目');
  await primary(page).getByRole('button', { name: '项目', exact: true }).click();
  await expect(page.getByTestId('view')).toHaveText('projects');
  await primary(page).getByRole('button', { name: '发现', exact: true }).click();
  await four(page, '发现');
  const nav = await discovery(page);
  const knowledge = page.getByRole('navigation', { name: '知识库二级导航' });
  await expect(knowledge.getByRole('link')).toHaveText(['知识文档', '创作资源']);
  await knowledge.getByRole('link', { name: '创作资源', exact: true }).click();
  await expect(page.getByTestId('view')).toHaveText('skills');
  await four(page, '发现');
  await expect(knowledge.getByRole('link', { name: '创作资源' })).toHaveAttribute('aria-current', 'page');
  await nav.getByRole('link', { name: '创意示例', exact: true }).click();
  await expect(page.getByTestId('view')).toHaveText('explore');
  await expect(knowledge).toHaveCount(0);
  await nav.getByRole('link', { name: '素材', exact: true }).click();
  await expect(page.getByTestId('view')).toHaveText('assets');
  await nav.getByRole('link', { name: '创作管理员', exact: true }).click();
  await expect(page.getByTestId('view')).toHaveText('creative-admin');
  await four(page, '发现');
  await nav.getByRole('link', { name: '社区', exact: true }).click();
  await expect(page.getByTestId('action')).toHaveText('community');
  await nav.getByRole('link', { name: '知识库', exact: true }).click();
  await page.screenshot({ path: `${evidence}/${mode}-discover-1440.png`, fullPage: true });
  await primary(page).getByRole('button', { name: 'Bot/助手', exact: true }).click();
  await four(page, 'Bot/助手');
  await expect(page.getByTestId('view')).toHaveText('bot');
  await expect(page.getByRole('button', { name: '首页新建菜单' })).toHaveCount(0);
});

for (const developer of [false, true]) test(`workspace menu developer=${developer} stays outside permanent navigation`, async ({ page }) => {
  await page.goto('/?developer=' + developer);
  await four(page, '首页');
  await expect(primary(page).getByText('开发者中心')).toHaveCount(0);
  await page.getByRole('button', { name: '工作室菜单', exact: true }).click();
  const menu = page.getByRole('menu');
  await expect(menu.getByRole('menuitem', { name: '设置', exact: true })).toBeVisible();
  await expect(menu.getByRole('menuitem', { name: '帮助', exact: true })).toBeVisible();
  await expect(menu.getByRole('menuitem', { name: '功能与进度', exact: true })).toHaveCount(developer ? 1 : 0);
  await expect(menu.getByRole('menuitem', { name: '开发者中心', exact: true })).toHaveCount(developer ? 1 : 0);
  if (developer) {
    await menu.getByRole('menuitem', { name: '开发者中心', exact: true }).click();
    await expect(page.getByTestId('view')).toHaveText('developer');
  } else {
    await menu.getByRole('menuitem', { name: '设置', exact: true }).click();
    await expect(page.getByTestId('action')).toHaveText('settings');
  }
  await expect(primary(page).getByRole('button')).toHaveCount(4);
});

test('collapsed rail preserves four labels and active discovery parent', async ({ page }) => {
  await page.goto('/');
  await page.getByRole('button', { name: '收起侧边栏', exact: true }).click();
  await expect(page.locator('.studio-sidebar-shell')).toHaveClass(/is-rail/);
  // In a collapsed rail the labels are accessible names, not visible spans.
  const nav = primary(page);
  await expect(nav.getByRole('button')).toHaveCount(4);
  expect(await nav.getByRole('button').evaluateAll(nodes => nodes.map(node => node.getAttribute('aria-label')))).toEqual(primaryLabels);
  await nav.getByRole('button', { name: '发现', exact: true }).click();
  await expect(nav.locator('[aria-current="page"]')).toHaveAttribute('aria-label', '发现');
  await discovery(page);
  await page.screenshot({ path: `${evidence}/collapsed-discover-1440.png`, fullPage: true });
});

for (const width of [320, 390]) test(`mobile ${width}: four drawer destinations and secondary menu reachability`, async ({ page }) => {
  await page.setViewportSize({ width, height: 844 });
  await page.goto('/?mode=bot');
  await page.getByRole('button', { name: '打开侧栏', exact: true }).click();
  await four(page, '首页');
  await stableDrawer(page);
  await page.screenshot({ path: `${evidence}/mobile-drawer-${width}.png`, fullPage: true });
  await primary(page).getByRole('button', { name: '发现', exact: true }).click();
  await page.keyboard.press('Escape');
  const nav = await discovery(page);
  await nav.getByRole('link', { name: '创作管理员', exact: true }).click();
  await expect(page.getByTestId('view')).toHaveText('creative-admin');
  await nav.getByRole('link', { name: '知识库', exact: true }).click();
  await page.getByRole('navigation', { name: '知识库二级导航' }).getByRole('link', { name: '创作资源', exact: true }).click();
  await expect(page.getByTestId('view')).toHaveText('skills');
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  await page.screenshot({ path: `${evidence}/mobile-discover-${width}.png`, fullPage: true });
  await page.getByRole('group', { name: '工作室模式' }).getByRole('button', { name: 'Agent', exact: true }).click();
  await expect(page.getByTestId('mode')).toHaveText('agent');
  await expect(nav.getByRole('link', { name: '创作管理员', exact: true })).toBeVisible();
  await page.screenshot({ path: `${evidence}/agent-discover-${width}.png`, fullPage: true });
  await page.getByRole('group', { name: '工作室模式' }).getByRole('button', { name: 'Bot', exact: true }).click();
  await expect(page.getByTestId('mode')).toHaveText('bot');
  await page.getByRole('button', { name: '打开侧栏', exact: true }).click();
  await primary(page).getByRole('button', { name: '项目', exact: true }).click();
  await expect(primary(page)).toBeHidden();
  await page.getByRole('button', { name: '进入隔离项目工作台' }).click();
  await page.getByRole('button', { name: '项目工作台添加' }).click();
  await page.getByRole('menuitem', { name: /3D导演台/ }).click();
  await expect(page.getByTestId('action')).toHaveText('canvas:director');
  await page.getByRole('button', { name: '打开侧栏', exact: true }).click();
  await primary(page).getByRole('button', { name: '首页', exact: true }).click();
  await page.getByRole('button', { name: '首页新建菜单' }).click();
  await page.getByRole('menuitem', { name: '空白画布', exact: true }).click();
  await expect(page.getByTestId('action')).toHaveText('blank');
  await page.getByRole('button', { name: '打开侧栏', exact: true }).click();
  await page.getByRole('button', { name: '工作室菜单', exact: true }).click();
  await page.getByRole('menuitem', { name: '设置', exact: true }).click();
  await expect(page.getByTestId('action')).toHaveText('settings');
  await expect(primary(page)).toBeHidden();
});

test('keyboard can open home creation and workspace menus with visible focus', async ({ page }) => {
  await page.goto('/');
  const trigger = page.getByRole('button', { name: '首页新建菜单', exact: true });
  await trigger.focus();
  await page.keyboard.press('Enter');
  await expect(page.getByRole('menuitem', { name: '新建创作', exact: true })).toBeFocused();
  await page.keyboard.press('ArrowDown');
  await expect(page.getByRole('menuitem', { name: '空白画布', exact: true })).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(page.getByTestId('action')).toHaveText('blank');
  await expect(trigger).toBeFocused();
  await page.getByRole('button', { name: '工作室菜单', exact: true }).focus();
  await page.keyboard.press('Enter');
  await expect(page.getByRole('menuitem', { name: '消息，3 条未读', exact: true })).toBeFocused();
  await page.keyboard.press('Escape');
  await expect(page.getByRole('button', { name: '工作室菜单', exact: true })).toBeFocused();
});
