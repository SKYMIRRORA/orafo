import { expect, test } from '@playwright/test';
import { evidence, catalog, actions, homeDraft, projectDraft, scriptDraft, secondProjectId, ids, prepare, help, reader, original, returnHelp, settle, openHelp, entry, launch, expectReading, capture, expectDraft, proof, expectDestination, newProjectReturnLayout, recordLedger, openWorkbenchHelp } from './help-test-fixtures';

test.afterEach(recordLedger);

test('entry round trips and browser history preserve the home input DOM, caret and help position', async ({ page }) => {
  const prepared = await prepare(page);
  const field = page.getByRole('textbox', { name: '你的创作想法', exact: true });
  const saved = await capture(field, homeDraft);
  await openHelp(page);
  const source = await launch(page, 'nav.tools');
  await expect(page.getByRole('searchbox', { name: '搜索创作工具', exact: true })).toBeVisible();
  await expect(page.locator('[role="dialog"][aria-label="个人中心菜单"]:visible')).toHaveCount(0);
  await page.screenshot({ path: `${evidence}/entry-home-tools-target.png` });
  await returnHelp(page).click();
  await expectReading(page, source);
  await source.link.click();
  await expect(help(page)).toBeHidden();
  await original(page).click();
  await expectDraft(field, saved);
  expect(new URL(page.url()).hash).toBe('#home');
  await openHelp(page);
  const messageSource = await launch(page, 'nav.messages');
  await page.goBack();
  await expectReading(page, messageSource);
  expect(new URL(page.url()).hash).toBe('#home');
  await page.goForward();
  await expect(help(page)).toBeHidden();
  await expect(returnHelp(page)).toBeVisible();
  await original(page).click();
  await expectDraft(field, saved);
  await proof(page, 'entry-home-history', prepared, { actions: ['nav.tools', 'nav.messages'], sourceArticle: messageSource.article.id, sourceScroll: messageSource.scroll });
});

test('retained project ignores hidden Delete and paste and preserves unsent canvas and script instructions', async ({ page }) => {
  const prepared = await prepare(page, { project: true, savedDraft: scope => scope.targetObjectId === ids.story ? scriptDraft : projectDraft });
  const field = page.getByRole('textbox', { name: '给创作助手的要求', exact: true });
  const saved = await capture(field, projectDraft);
  const cards = await page.locator('.free-workspace article.free-node').count();
  await openWorkbenchHelp(page);
  await settle(help(page));
  await launch(page, 'nav.messages');
  await returnHelp(page).focus();
  await page.keyboard.press('Delete');
  await page.evaluate(() => { const data = new DataTransfer(); data.setData('text/plain', '这段粘贴不能进入隐藏工程'); document.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true, cancelable: true })); });
  expect(await page.locator('.free-workspace article.free-node').count()).toBe(cards);
  await original(page).click();
  await expectDraft(field, saved);
  await page.getByRole('button', { name: '故事', exact: true }).click();
  const instruction = page.getByRole('textbox', { name: '剧本创作指令', exact: true });
  const writing = await capture(instruction, scriptDraft);
  await page.getByRole('button', { name: '查看剧本帮助', exact: true }).click();
  await settle(help(page));
  await launch(page, 'nav.tools');
  await original(page).click();
  await settle(page.locator('.script-editor-dialog:visible'));
  await expectDraft(instruction, writing);
  await page.screenshot({ path: `${evidence}/entry-script-source-restored.png` });
  expect(new URL(page.url()).hash).toBe(`#editor/${ids.project}`);
  await proof(page, 'entry-project-drafts', prepared, { projectId: ids.project, branchId: ids.branch, cards, actions: ['nav.messages', 'nav.tools'], unsentScriptInstruction: true });
});

test('settings source dialog retains its unsaved preference DOM and caret across help destinations', async ({ page }) => {
  const prepared = await prepare(page);
  await page.getByRole('button', { name: '打开个人中心', exact: true }).click();
  await page.getByRole('button', { name: '个人中心', exact: true }).click();
  await page.getByRole('main', { name: '个人中心', exact: true }).getByRole('button', { name: '工作室设置', exact: true }).click();
  await page.getByRole('tab', { name: '个人智能体', exact: true }).click();
  const preferences = page.getByRole('textbox', { name: '协作偏好', exact: true });
  const preferenceDraft = await capture(preferences, '还没保存的偏好，请先给我三个具体选择。');
  await page.locator('.account-settings:visible [data-help-topic="personal-settings"]').click();
  await settle(help(page));
  await launch(page, 'nav.tools');
  const toolsSearch = page.getByRole('searchbox', { name: '搜索创作工具', exact: true });
  await toolsSearch.click();
  await toolsSearch.fill('图像');
  await expect(toolsSearch).toHaveValue('图像');
  await expect(toolsSearch).toBeFocused();
  await toolsSearch.clear();
  await returnHelp(page).click();
  await launch(page, 'nav.messages');
  await original(page).click();
  await settle(page.locator('.account-settings:visible'));
  await expectDraft(preferences, preferenceDraft);
  await page.screenshot({ path: `${evidence}/entry-settings-source-restored.png` });
  await proof(page, 'entry-settings-source', prepared, { actions: ['nav.tools', 'nav.messages'] });
});

test('new-project source dialog retains its unsubmitted name, idea, DOM and caret across help destinations', async ({ page }) => {
  const prepared = await prepare(page);
  await page.getByRole('button', { name: '新建创作', exact: true }).click();
  const form = page.getByRole('dialog', { name: '新建', exact: true });
  const title = form.getByRole('textbox', { name: '项目名称', exact: true });
  const titleDraft = await capture(title, '还没提交的新工程名称');
  const idea = form.getByPlaceholder('画面里有谁？故事在哪里发生？你希望它带来什么感受？', { exact: true });
  const ideaDraft = await capture(idea, '这段材料仍在新建表单里，不能因入口跳转而覆盖。');
  await form.getByRole('button', { name: '查看新建帮助', exact: true }).click();
  await settle(help(page));
  await launch(page, 'nav.messages');
  await returnHelp(page).click();
  await launch(page, 'nav.tools');
  const toolsSearch = page.getByRole('searchbox', { name: '搜索创作工具', exact: true });
  await toolsSearch.click();
  await toolsSearch.fill('图像');
  await expect(toolsSearch).toHaveValue('图像');
  await expect(toolsSearch).toBeFocused();
  await toolsSearch.clear();
  await original(page).click();
  await settle(form);
  await expectDraft(title, titleDraft, false);
  await expectDraft(idea, ideaDraft);
  await page.screenshot({ path: `${evidence}/entry-new-form-source-restored.png` });
  await proof(page, 'entry-new-form-source', prepared, { actions: ['nav.messages', 'nav.tools'] });
});

test('project entries without a current project keep help open and offer the existing-project list', async ({ page }) => {
  // A listed and readable project is deliberately not the current project.
  const prepared = await prepare(page, { listedProject: true });
  await openHelp(page);
  const blocked: string[] = [];
  for (const [id, definition] of Object.entries(actions).filter(([, value]) => value.project)) {
    const source = await entry(page, id);
    await source.link.click();
    await expect(help(page)).toBeVisible();
    await expect(help(page).getByRole('alert')).toBeVisible();
    await expect(help(page).getByRole('button', { name: '选择已有工程', exact: true })).toBeVisible();
    expect(new URL(page.url()).hash).toBe('#home');
    blocked.push(id);
    expect(definition.project).toBe(true);
  }
  await help(page).getByRole('button', { name: '选择已有工程', exact: true }).click();
  await expect(help(page)).toBeHidden();
  expect(new URL(page.url()).hash).toBe('#projects');
  await original(page).click();
  await expect(page.getByRole('navigation', { name: '帮助功能返回', exact: true })).toHaveCount(0);
  await proof(page, 'entry-no-project', prepared, { blocked });
});

test('a non-owner cannot open workspace member management through a public help entry', async ({ page }) => {
  const prepared = await prepare(page, { role: 'editor' });
  await openHelp(page);
  const source = await entry(page, 'open.team');
  await source.link.click();
  await expect(help(page)).toBeVisible();
  await expect(help(page).getByRole('alert')).toContainText('所有者');
  await expect(page.getByRole('dialog', { name: '工作室成员', exact: true })).toHaveCount(0);
  await expect(help(page).getByRole('button', { name: '选择已有工程', exact: true })).toHaveCount(0);
  expect(prepared.ledger.reads.some(url => /^\/api\/v1\/(?:members|invitations)(?:\?|$)/.test(url))).toBe(false);
  expect(new URL(page.url()).hash).toBe('#home');
  await proof(page, 'entry-member-permission', prepared, { role: 'editor', blocked: 'open.team' });
});

test('all registered global entries open concrete read-only destinations without creating or submitting work', async ({ page }) => {
  test.setTimeout(180_000);
  const prepared = await prepare(page);
  const field = page.getByRole('textbox', { name: '你的创作想法', exact: true });
  const saved = await capture(field, homeDraft);
  const visited: string[] = [];
  let newProjectLayout: Awaited<ReturnType<typeof newProjectReturnLayout>> | undefined;
  for (const [id] of Object.entries(actions).filter(([, definition]) => !definition.project)) {
    await test.step(id, async () => {
    await openHelp(page);
    await launch(page, id);
    await expectDestination(page, id);
    if (id === 'open.new-project') newProjectLayout = await newProjectReturnLayout(page);
    visited.push(id);
    await original(page).click();
    await expect(help(page)).toBeHidden();
    await expect(page.locator('[role="dialog"]:visible, [role="alertdialog"]:visible')).toHaveCount(0);
    await expectDraft(field, saved);
    });
  }
  expect(newProjectLayout).toBeDefined();
  await proof(page, 'entry-global-targets', prepared, { visited, newProjectLayout });
});

test('all registered project entries open the current project without replacing its draft or writing commands', async ({ page }) => {
  test.setTimeout(180_000);
  const prepared = await prepare(page, { project: true, savedDraft: projectDraft });
  const workspace = await page.locator('.free-workspace:visible').elementHandle();
  const field = page.getByRole('textbox', { name: '给创作助手的要求', exact: true });
  const saved = await capture(field, projectDraft);
  const visited: string[] = [];
  for (const [id] of Object.entries(actions).filter(([, definition]) => definition.project)) {
    await test.step(id, async () => {
    await openWorkbenchHelp(page);
    await settle(help(page));
    await launch(page, id);
    await expectDestination(page, id);
    visited.push(id);
    await original(page).click();
    await expect(page.locator('[role="dialog"]:visible, [role="alertdialog"]:visible')).toHaveCount(0);
    await expect(page.locator('.free-workspace:visible')).toHaveAttribute('data-view', 'dialogue');
    expect(await workspace!.evaluate(element => element.isConnected)).toBe(true);
    await expectDraft(field, saved);
    expect(new URL(page.url()).hash).toBe(`#editor/${ids.project}`);
    });
  }
  await proof(page, 'entry-project-targets', prepared, { visited, projectId: ids.project, branchId: ids.branch });
});

for (const status of [403, 404] as const) {
  test(`a ${status} project read cannot grant a project entry or create a replacement project`, async ({ page }) => {
    const prepared = await prepare(page, { project: true, unavailable: status });
    await openHelp(page);
    const source = await entry(page, 'project.script');
    await source.link.click();
    await expect(help(page)).toBeVisible();
    await expect(help(page).getByRole('alert')).toBeVisible();
    await expect(help(page).getByRole('button', { name: '选择已有工程', exact: true })).toBeVisible();
    await expect(page.locator('.free-workspace:visible')).toHaveCount(0);
    expect(prepared.ledger.reads.some(url => url === `/api/v1/projects/${ids.project}`)).toBe(true);
    await proof(page, `entry-project-${status}`, prepared, { refusedStatus: status, blocked: 'project.script' });
  });
}

for (const destination of ['forward', 'another-project'] as const) {
  test(`a delayed timeline read cannot launch after ordinary history navigation to ${destination}`, async ({ page }) => {
    const prepared = await prepare(page, { listedProject: true, twoProjects: true });
    await page.getByRole('button', { name: '项目', exact: true }).click();
    await page.locator('.project-card:visible').filter({ has: page.getByRole('heading', { level: 3, name: '帮助入口只读工程', exact: true }) }).locator('.project-open').click();
    await expect(page.locator('.free-workspace:visible')).toBeVisible();
    await openWorkbenchHelp(page);
    await settle(help(page));
    const source = await entry(page, 'project.timeline');
    const length = await page.evaluate(() => history.length);
    const gate = prepared.delayNextSnapshot();
    const response = page.waitForResponse(item => item.request().method() === 'GET' && new URL(item.url()).pathname === `/api/v1/projects/${ids.project}`);
    try {
      await source.link.click();
      await expect.poll(() => gate.received).toBe(true);
      await page.goBack();
      await expect.poll(() => new URL(page.url()).hash).toBe('#projects');
      if (destination === 'forward') {
        await page.goForward();
        await expect.poll(() => new URL(page.url()).hash).toBe(`#editor/${ids.project}`);
      } else {
        await help(page).getByRole('button', { name: '关闭帮助', exact: true }).click();
        await page.locator('.project-card:visible').filter({ has: page.getByRole('heading', { level: 3, name: '另一个只读工程', exact: true }) }).locator('.project-open').click();
        await expect(page.locator('.free-workspace:visible')).toBeVisible();
        await expect.poll(() => new URL(page.url()).hash).toBe(`#editor/${secondProjectId}`);
      }
      gate.release();
      await gate.completed;
      await response;
      await page.evaluate(async () => { await new Promise(requestAnimationFrame); await new Promise(requestAnimationFrame); });
      expect(new URL(page.url()).hash).toBe(`#editor/${destination === 'forward' ? ids.project : secondProjectId}`);
      expect(await page.evaluate(() => history.length)).toBe(length);
      expect(await page.evaluate(() => history.state?.orafoHelpJourney ?? null)).toBeNull();
      if (destination === 'forward') {
        await expect(help(page)).toBeVisible();
        await expect(help(page).getByRole('alert')).toBeVisible();
      } else {
        await expect(help(page)).toBeHidden();
        await expect(page.locator('.free-workspace:visible').getByRole('textbox', { name: '项目名称', exact: true })).toHaveValue('另一个只读工程');
      }
      await expect(returnHelp(page)).toBeHidden();
      await proof(page, `entry-late-timeline-${destination}`, prepared, { delayedProject: ids.project, destination, historyLength: length });
    } finally { gate.release(); }
  });
}
