import { expect, test } from '@playwright/test';
import { resolve } from 'node:path';

test.use({ baseURL: 'http://localhost:5173' });
test('开发账户自动进入，Cookie失效后续登并保存当前修改', async ({ page, context }) => {
  test.skip(process.env.ORAFO_E2E_DEV_LOGIN !== '1', '明确选择本机开发档时运行，普通验收保持手动登录。');
  let mediaPosts = 0;
  let devLogins = 0;
  let refusedCommands = 0;
  let csrfRefusals = 0;
  page.on('response', response => {
    if (response.url().endsWith('/__orafo/dev-session') && response.status() === 200) devLogins++;
    if (response.url().endsWith('/commands') && response.status() === 401) refusedCommands++;
    if (response.url().endsWith('/commands') && response.status() === 403) csrfRefusals++;
  });
  await page.route(/\/api\/v1\/runtime\/runs(?:\?.*)?$/, route => {
    if (route.request().method() !== 'POST') return route.continue();
    mediaPosts++;
    return route.abort();
  });
  await page.addInitScript(() => {
    (window as unknown as { loginSeen: boolean }).loginSeen = false;
    new MutationObserver(() => {
      if (document.querySelector('.auth-card form, .auth-card input[type="password"], [aria-label="重新登录"]')) (window as unknown as { loginSeen: boolean }).loginSeen = true;
    }).observe(document, { subtree: true, childList: true });
  });
  await context.clearCookies();
  await page.goto('/');
  await expect(page.locator('.dashboard')).toBeVisible();
  await page.waitForLoadState('networkidle');
  expect(devLogins).toBe(1);
  await expect(page.locator('.auth-card')).toHaveCount(0);
  const privateFile = await page.request.get(`/@fs/${encodeURI(resolve('.local/deployment-login.json').replaceAll('\\', '/'))}`);
  expect(privateFile.status()).toBe(403);
  await page.getByRole('button', { name: '画布工作台：打开空白画布开始创作', exact: true }).click();
  await page.getByRole('tab', { name: '工作流', exact: true }).click();
  await expect(page.locator('article.graph-shot')).toHaveCount(1);
  const projectId = await page.evaluate(() => location.hash.slice('#editor/'.length));
  const node = page.locator('article.graph-shot').first();
  const cardId = await node.getAttribute('data-node');
  await page.getByRole('textbox', { name: '项目名称' }).fill(`[验收] 开发账户自动续登 ${Date.now()}`);
  await page.waitForTimeout(700);
  await node.locator('.free-frame').click({ position: { x: 12, y: 12 } });
  await page.getByRole('tab', { name: 'Prompt', exact: true }).click();
  await context.clearCookies();
  const prompt = `自动续登后的修改 ${Date.now()}`;
  await page.getByLabel('提示词', { exact: true }).fill(prompt);
  await expect.poll(async () => page.evaluate(async ({ projectId, cardId }) => {
    const response = await fetch(`/api/v1/projects/${projectId}`);
    if (!response.ok) return '';
    const snapshot = await response.json();
    return snapshot.entities.find((entity: { id: string }) => entity.id === cardId)?.content ?? '';
  }, { projectId, cardId }), { timeout: 15_000 }).toBe(prompt);
  expect(refusedCommands).toBeGreaterThanOrEqual(1);
  expect(devLogins).toBe(2);
  expect(await page.evaluate(() => (window as unknown as { loginSeen: boolean }).loginSeen)).toBe(false);
  await expect(page.getByRole('dialog', { name: '重新登录' })).toHaveCount(0);
  // A second tab shares the cookie but does not update this tab's in-memory CSRF.
  const rotated = await context.request.post('/__orafo/dev-session', { headers: { Origin: 'http://localhost:5173' }, data: {} });
  expect(rotated.status()).toBe(200);
  const acrossTabs = `${prompt}，跨标签继续编辑`;
  await page.getByLabel('提示词', { exact: true }).fill(acrossTabs);
  await expect.poll(async () => page.evaluate(async ({ projectId, cardId }) => {
    const snapshot = await (await fetch(`/api/v1/projects/${projectId}`)).json();
    return snapshot.entities.find((entity: { id: string }) => entity.id === cardId)?.content ?? '';
  }, { projectId, cardId }), { timeout: 15_000 }).toBe(acrossTabs);
  expect(csrfRefusals).toBe(1);
  expect(devLogins).toBe(2);
  await page.reload();
  await expect(page.locator(`article.graph-shot[data-node="${cardId}"]`)).toBeVisible();
  await page.getByRole('tab', { name: 'Prompt', exact: true }).click();
  await expect(page.getByLabel('提示词', { exact: true })).toHaveValue(acrossTabs);
  expect(mediaPosts).toBe(0);
});
